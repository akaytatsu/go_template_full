package mfa

import (
	"app/entity"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// webauthnUser adapta a entidade à interface webauthn.User sem expor os campos
// internos à biblioteca.
type webauthnUser struct {
	user  *entity.EntityUser
	creds []webauthn.Credential
}

func newWebAuthnUser(user *entity.EntityUser, creds []webauthn.Credential) *webauthnUser {
	return &webauthnUser{user: user, creds: creds}
}

func (u *webauthnUser) WebAuthnID() []byte { return []byte(strconv.Itoa(u.user.ID)) }

func (u *webauthnUser) WebAuthnName() string { return u.user.Email }

func (u *webauthnUser) WebAuthnDisplayName() string { return displayName(u.user) }

func (u *webauthnUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func displayName(user *entity.EntityUser) string {
	if name := strings.TrimSpace(user.Name); name != "" {
		return name
	}

	return user.Email
}

// credentialsForUser desserializa as credenciais JSON guardadas no banco.
func (u *UseCaseMFA) credentialsForUser(userID int) ([]webauthn.Credential, error) {
	rows, err := u.repo.ListCredentials(userID)
	if err != nil {
		return nil, err
	}

	creds := make([]webauthn.Credential, 0, len(rows))

	for _, row := range rows {
		var credential webauthn.Credential

		if err := json.Unmarshal(row.CredentialJSON, &credential); err != nil {
			return nil, entity.ErrInvalidCredential
		}

		creds = append(creds, credential)
	}

	return creds, nil
}

// knownAuthenticators mapeia os AAGUIDs mais comuns de provedores de passkey
// (lista comunitária passkey-authenticator-aaguids) para um nome legível.
var knownAuthenticators = map[string]string{
	"fbfc3007154e4ecc8c0b6e020557d7bd": "Keychain do iCloud",
	"dd4ec289e01d41c9bb8970fa845d4bf2": "Keychain do iCloud",
	"ea9b8d664d011d213ce4b6b48cb575d4": "Gerenciador de Senhas do Google",
	"adce000235bcc60a648b0b25f1f05503": "Chrome no Mac",
	"08987058cadc4b81b6e130de50dcbe96": "Windows Hello",
	"9ddd1817af5a4672a2b93e3dd95000a9": "Windows Hello",
	"6028b017b1d44c02b4b3afcdafc96bb2": "Windows Hello",
	"bada5566a7aa401fbd9645619a55120d": "1Password",
	"d548826e79b4db40a3d811116f7e8349": "Bitwarden",
}

// defaultAuthenticatorName cobre AAGUID zerado (o Safari, por exemplo, não o
// informa sem atestação) ou desconhecido.
const defaultAuthenticatorName = "Chave de acesso"

func authenticatorName(aaguid []byte) string {
	if name, ok := knownAuthenticators[hex.EncodeToString(aaguid)]; ok {
		return name
	}

	return defaultAuthenticatorName
}

// ListWebAuthnCredentials descreve as credenciais do usuário: provedor (pelo
// AAGUID), se é sincronizável entre aparelhos (flag BE) e as datas de
// cadastro e último uso.
func (u *UseCaseMFA) ListWebAuthnCredentials(userID int) ([]entity.WebAuthnCredentialInfo, error) {
	rows, err := u.repo.ListCredentials(userID)
	if err != nil {
		return nil, err
	}

	list := make([]entity.WebAuthnCredentialInfo, 0, len(rows))

	for _, row := range rows {
		var credential webauthn.Credential

		if err := json.Unmarshal(row.CredentialJSON, &credential); err != nil {
			return nil, entity.ErrInvalidCredential
		}

		info := entity.WebAuthnCredentialInfo{
			ID:        row.ID,
			Provider:  authenticatorName(credential.Authenticator.AAGUID),
			Synced:    credential.Flags.BackupEligible,
			CreatedAt: row.CreatedAt,
		}

		// O UpdatedAt só muda numa asserção bem-sucedida.
		if row.UpdatedAt.After(row.CreatedAt) {
			info.LastUsedAt = row.UpdatedAt
		}

		list = append(list, info)
	}

	return list, nil
}

func adapterFor(user *entity.EntityUser, creds []webauthn.Credential) webauthn.User {
	return newWebAuthnUser(user, creds)
}

// exclusions monta o excludeCredentials do registro. A biblioteca não faz isso
// automaticamente.
func exclusions(creds []webauthn.Credential) []protocol.CredentialDescriptor {
	list := make([]protocol.CredentialDescriptor, 0, len(creds))

	for _, credential := range creds {
		list = append(list, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: protocol.URLEncodedBase64(credential.ID),
			Transport:    credential.Transport,
		})
	}

	return list
}

// BeginRegistration inicia o cadastro pedindo uma credencial descobrível e
// verificação do usuário.
func (u *UseCaseMFA) BeginRegistration(user *entity.EntityUser) (*protocol.CredentialCreation, *webauthn.SessionData, error) {
	creds, err := u.credentialsForUser(user.ID)
	if err != nil {
		return nil, nil, err
	}

	creation, session, err := u.wa.BeginRegistration(
		adapterFor(user, creds),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(exclusions(creds)),
	)
	if err != nil {
		return nil, nil, err
	}

	return creation, session, nil
}

// FinishRegistration valida a resposta e persiste a credencial. Exige que a
// cerimônia tenha verificado o usuário.
func (u *UseCaseMFA) FinishRegistration(user *entity.EntityUser, session webauthn.SessionData, r *http.Request) (*webauthn.Credential, error) {
	creds, err := u.credentialsForUser(user.ID)
	if err != nil {
		return nil, err
	}

	credential, err := u.wa.FinishRegistration(adapterFor(user, creds), session, r)
	if err != nil {
		return nil, err
	}

	if !credential.Flags.UserVerified {
		return nil, entity.ErrInvalidCredential
	}

	blob, err := json.Marshal(credential)
	if err != nil {
		return nil, err
	}

	row := &entity.EntityWebAuthnCredential{
		UserID:         user.ID,
		CredentialID:   credential.ID,
		CredentialJSON: blob,
		SignCount:      credential.Authenticator.SignCount,
	}

	if err := u.repo.CreateCredential(row); err != nil {
		if isUniqueViolation(err) {
			return nil, entity.ErrCredentialExists
		}

		return nil, err
	}

	return credential, nil
}

// BeginLogin inicia o segundo fator WebAuthn para um usuário conhecido.
func (u *UseCaseMFA) BeginLogin(user *entity.EntityUser) (*protocol.CredentialAssertion, *webauthn.SessionData, error) {
	creds, err := u.credentialsForUser(user.ID)
	if err != nil {
		return nil, nil, err
	}

	if len(creds) == 0 {
		return nil, nil, entity.ErrWebAuthnNotConfigured
	}

	assertion, session, err := u.wa.BeginLogin(
		adapterFor(user, creds),
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, nil, err
	}

	return assertion, session, nil
}

// FinishLogin valida a asserção do segundo fator e atualiza o contador.
func (u *UseCaseMFA) FinishLogin(user *entity.EntityUser, session webauthn.SessionData, r *http.Request) (*webauthn.Credential, error) {
	creds, err := u.credentialsForUser(user.ID)
	if err != nil {
		return nil, err
	}

	credential, err := u.wa.FinishLogin(adapterFor(user, creds), session, r)
	if err != nil {
		return nil, err
	}

	if credential.Authenticator.CloneWarning {
		log.Printf("webauthn: clone warning detectado (user_id=%d)", user.ID)

		return nil, entity.ErrCloneWarning
	}

	if err := u.persistAssertion(user.ID, credential); err != nil {
		return nil, err
	}

	return credential, nil
}

// BeginDiscoverableLogin inicia o login sem senha por passkey.
func (u *UseCaseMFA) BeginDiscoverableLogin() (*protocol.CredentialAssertion, *webauthn.SessionData, error) {
	return u.wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
}

// FinishDiscoverableLogin resolve o usuário pelo rawID, valida a asserção e
// atualiza o contador.
func (u *UseCaseMFA) FinishDiscoverableLogin(session webauthn.SessionData, r *http.Request) (*entity.EntityUser, *webauthn.Credential, error) {
	var resolved *entity.EntityUser

	handler := func(rawID, _ []byte) (webauthn.User, error) {
		row, err := u.repo.GetCredentialByCredentialID(rawID)
		if err != nil || row == nil {
			return nil, entity.ErrInvalidCredential
		}

		user, err := u.users.GetUser(row.UserID)
		if err != nil || user == nil || !user.Active {
			return nil, entity.ErrInvalidCredential
		}

		creds, err := u.credentialsForUser(user.ID)
		if err != nil {
			return nil, entity.ErrInvalidCredential
		}

		resolved = user

		return adapterFor(user, creds), nil
	}

	credential, err := u.wa.FinishDiscoverableLogin(handler, session, r)
	if err != nil {
		return nil, nil, err
	}

	if resolved == nil {
		return nil, nil, entity.ErrInvalidCredential
	}

	if credential.Authenticator.CloneWarning {
		log.Printf("webauthn: clone warning detectado (user_id=%d)", resolved.ID)

		return nil, nil, entity.ErrCloneWarning
	}

	if err := u.persistAssertion(resolved.ID, credential); err != nil {
		return nil, nil, err
	}

	return resolved, credential, nil
}

// persistAssertion atualiza o blob e o sign count de forma conditional. Uma
// corrida/replay deixa RowsAffected != 1 e vira ErrInvalidCredential.
func (u *UseCaseMFA) persistAssertion(userID int, credential *webauthn.Credential) error {
	row, err := u.repo.GetCredentialByCredentialID(credential.ID)
	if err != nil {
		return err
	}

	if row == nil || row.UserID != userID {
		return entity.ErrInvalidCredential
	}

	blob, err := json.Marshal(credential)
	if err != nil {
		return err
	}

	updated, err := u.repo.UpdateCredentialAfterAssertion(
		credential.ID,
		row.SignCount,
		blob,
		credential.Authenticator.SignCount,
	)
	if err != nil {
		return err
	}

	if !updated {
		return entity.ErrInvalidCredential
	}

	return nil
}

func isUniqueViolation(err error) bool {
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "23505") || strings.Contains(message, "duplicate key")
}
