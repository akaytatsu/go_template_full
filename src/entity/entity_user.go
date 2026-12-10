package entity

import (
	"app/config"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	// ErrInvalidToken indica um token cuja assinatura ou estrutura não confere.
	ErrInvalidToken = errors.New("invalid token")
	// ErrInvalidClaims indica um token válido cujas claims não são SignedDetails.
	ErrInvalidClaims = errors.New("invalid token claims")
	// ErrInvalidCredentials cobre e-mail inexistente e senha errada. Devolver o
	// mesmo erro para os dois casos evita enumerar contas no login.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrInactiveUser indica uma conta desativada; tokens dela param de valer.
	ErrInactiveUser = errors.New("user is inactive")
	// ErrTOTPAlreadyConfirmed impede sobrescrever um TOTP já ativado.
	ErrTOTPAlreadyConfirmed = errors.New("totp already confirmed")
	// ErrTOTPNotConfigured indica ausência de segredo TOTP utilizável.
	ErrTOTPNotConfigured = errors.New("totp not configured")
	// ErrInvalidTOTP cobre código errado, replay e corrida de contador.
	ErrInvalidTOTP = errors.New("invalid totp code")
	// ErrInvalidCredential cobre credencial WebAuthn desconhecida ou inválida.
	ErrInvalidCredential = errors.New("invalid webauthn credential")
	// ErrCredentialExists indica que a credencial já está cadastrada.
	ErrCredentialExists = errors.New("webauthn credential already registered")
	// ErrWebAuthnNotConfigured indica ausência de credencial utilizável.
	ErrWebAuthnNotConfigured = errors.New("webauthn not configured")
	// ErrCloneWarning indica que o autenticador pode ter sido clonado.
	ErrCloneWarning = errors.New("webauthn authenticator clone warning")
)

const (
	// signingMethod é o único algoritmo aceito na validação de tokens.
	// Restringir a lista evita ataques de algorithm confusion.
	signingMethod = "HS256"

	// tokenIssuer identifica os tokens emitidos por esta aplicação.
	tokenIssuer = "app"
	// tokenTypeAccess marca tokens de sessão. Um refresh token, se um dia
	// existir, usaria outro valor e não passaria na validação de sessão.
	tokenTypeAccess = "access"

	// tokenTypeMFA marca o token pendente emitido depois da senha e antes do
	// segundo fator. Só vale em /mfa/*; nunca é aceito como sessão.
	tokenTypeMFA = "mfa"

	// sessionDuration é a duração do cookie e do JWT de sessão.
	sessionDuration = 24 * time.Hour

	// mfaPendingDuration é a janela para concluir o segundo fator.
	mfaPendingDuration = 5 * time.Minute

	// productionBcryptCost sobe o custo de 10 (padrão) para 12. Hashes antigos,
	// gravados com custo 10, continuam verificando normalmente.
	productionBcryptCost = 12

	// maxPasswordBytes é o teto do bcrypt: acima de 72 bytes a senha é
	// truncada silenciosamente, então rejeitamos em vez de aceitar um recorte.
	maxPasswordBytes = 72

	// temporaryPasswordBytes rende 16 caracteres em base64url (96 bits de
	// entropia) quando o administrador gera uma senha temporária.
	temporaryPasswordBytes = 12

	// unusablePasswordBytes rende 43 caracteres em base64url. O texto puro é
	// descartado: ele só existe para que a conta pendente tenha um hash
	// bcrypt válido que ninguém conhece.
	unusablePasswordBytes = 32
)

var signingMethodJWT = jwt.SigningMethodHS256

type SignedDetails struct {
	ID int `json:"id"`

	// TokenType é a claim `typ`. Sem ela, um token de outro propósito (ex.:
	// refresh) seria aceito como sessão.
	TokenType string `json:"typ"`

	// MFAVerified indica que o segundo fator foi concluído nesta sessão.
	MFAVerified bool `json:"mfa_verified"`

	// MFAEpoch é a versão de MFA do usuário. Um reset incrementa o valor no
	// banco, invalidando sessões e tokens emitidos antes.
	MFAEpoch int `json:"mfa_epoch"`

	// Next só é preenchido no token pendente de MFA.
	Next string `json:"next,omitempty"`

	// PasswordChangeRequired marca o token pendente emitido após um login com
	// senha temporária. Ele autoriza apenas a troca de senha, não o fluxo
	// /mfa/*, até a flag ser limpa.
	PasswordChangeRequired bool `json:"password_change_required,omitempty"`

	jwt.RegisteredClaims
}

type EntityUserFilters struct {
	IDs    []uint `json:"ids"`
	Search string `json:"search"`
	// Active filtra pelo status. nil devolve ativos e inativos.
	Active *bool `json:"active,omitempty"`
	// ActivationPending filtra as contas que ainda não definiram a senha.
	ActivationPending *bool `json:"activation_pending,omitempty"`

	// Page é 0-indexado. PageSize <= 0 desliga a paginação.
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// EntityUserStats agrega a base para a faixa de balanço da listagem
// administrativa. WithoutMFA conta apenas contas ativas: uma conta inativa já
// está fora de acesso, então não entra na fila de atenção.
type EntityUserStats struct {
	Total      int64 `json:"total"`
	Active     int64 `json:"active"`
	Inactive   int64 `json:"inactive"`
	WithoutMFA int64 `json:"without_mfa"`
}

type EntityUser struct {
	ID int

	Name     string `json:"name"     validate:"required,min=3,max=120"`
	Email    string `json:"email"    gorm:"uniqueIndex" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8,max=120"`
	IsAdmin  bool   `json:"is_admin" gorm:"default:false"`
	Active   bool   `json:"active"   gorm:"default:true"`

	// ActivationPending indica uma conta criada pelo administrador cuja
	// senha ainda não foi definida pelo usuário. O default false faz o
	// AutoMigrate tratar as contas existentes como já ativadas.
	ActivationPending bool `json:"activation_pending" gorm:"not null;default:false"`

	// MustChangePassword força a troca de senha no primeiro login depois que
	// o administrador gera uma senha temporária.
	MustChangePassword bool `json:"must_change_password" gorm:"not null;default:false"`

	// MFAVerified vem da claim do token; não é coluna do banco.
	MFAVerified bool `gorm:"-" json:"-"`

	// MFAEpoch é incrementado pelo reset de MFA e revoga tokens antigos.
	MFAEpoch int `gorm:"not null;default:0" json:"-"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MarshalJSON serializa o usuário omitindo Password: o hash bcrypt não deve
// sair em nenhuma resposta. Mantido como defesa em profundidade mesmo sem API
// JSON. O unmarshal segue usando as tags normais, então os payloads de criação
// e atualização continuam aceitando `password`.
func (u EntityUser) MarshalJSON() ([]byte, error) {
	type publicUser struct {
		ID        int       `json:"ID"`
		Name      string    `json:"name"`
		Email     string    `json:"email"`
		IsAdmin   bool      `json:"is_admin"`
		Active    bool      `json:"active"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
	}

	return json.Marshal(publicUser{
		ID:        u.ID,
		Name:      u.Name,
		Email:     u.Email,
		IsAdmin:   u.IsAdmin,
		Active:    u.Active,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	})
}

// NewUser valida a senha em texto puro e devolve um usuário com o hash já
// aplicado. O EntityUser retornado NÃO deve passar por GetValidated, que
// hashearia a senha uma segunda vez.
func NewUser(userParam EntityUser) (*EntityUser, error) {
	now := time.Now()

	if err := ValidateRawPassword(userParam.Password); err != nil {
		return nil, err
	}

	password, err := GeneratePassword(userParam.Password)
	if err != nil {
		return nil, err
	}

	u := &EntityUser{
		Name:      userParam.Name,
		Email:     userParam.Email,
		Password:  password,
		IsAdmin:   userParam.IsAdmin,
		Active:    userParam.Active,
		CreatedAt: now,
		UpdatedAt: now,
	}

	return u, nil
}

func (u *EntityUser) ValidatePassword(p string) error {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(p))
}

func (u *EntityUser) Validate() error {
	return validate.Struct(u)
}

// UpdatePassword valida a senha em texto puro e substitui u.Password pelo hash.
// Como a senha já sai hasheada, NÃO chame GetValidated depois desta função — o
// hash seria hasheado de novo e a senha nova nunca autenticaria.
func (u *EntityUser) UpdatePassword(newPassword string) error {
	if err := ValidateRawPassword(newPassword); err != nil {
		return err
	}

	hash, err := GeneratePassword(newPassword)
	if err != nil {
		return err
	}

	u.Password = hash

	return nil
}

// GetValidated valida o usuário e hasheia u.Password em texto puro.
//
// ATENÇÃO: não é idempotente. Chamar duas vezes gera bcrypt(bcrypt(senha)) e
// quebra a autenticação. Use apenas no caminho de criação, sobre um EntityUser
// que ainda tem a senha em texto puro.
func (u *EntityUser) GetValidated() error {
	if err := u.Validate(); err != nil {
		return err
	}

	pwd, err := GeneratePassword(u.Password)
	if err != nil {
		return err
	}
	u.Password = pwd

	return nil
}

// JWTTokenGenerator emite um único token de sessão de 24 horas. Não há refresh
// token: o usuário refaz login quando o cookie expira.
func (u *EntityUser) JWTTokenGenerator() (string, error) {
	jti, err := randomTokenID()
	if err != nil {
		return "", err
	}

	now := time.Now()

	claims := SignedDetails{
		ID:          u.ID,
		TokenType:   tokenTypeAccess,
		MFAVerified: u.MFAVerified,
		MFAEpoch:    u.MFAEpoch,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(sessionDuration)),
			ID:        jti,
		},
	}

	return jwt.NewWithClaims(signingMethodJWT, claims).SignedString([]byte(config.EnvironmentVariables.JWT_SECRET_KEY))
}

// MFAPendingToken emite o token de 5 minutos que autoriza apenas as rotas
// /mfa/*. `next` precisa chegar já sanitizado por web.SafeNext.
func (u *EntityUser) MFAPendingToken(next string) (token, jti string, err error) {
	return u.mfaPendingToken(next, false)
}

// MFAPendingTokenWithPasswordChange emite o token pendente que só autoriza a
// troca obrigatória de senha. Depois dela o handler emite um token comum.
func (u *EntityUser) MFAPendingTokenWithPasswordChange(next string) (token, jti string, err error) {
	return u.mfaPendingToken(next, true)
}

func (u *EntityUser) mfaPendingToken(next string, passwordChangeRequired bool) (token, jti string, err error) {
	jti, err = randomTokenID()
	if err != nil {
		return "", "", err
	}

	now := time.Now()

	claims := SignedDetails{
		ID:                     u.ID,
		TokenType:              tokenTypeMFA,
		MFAVerified:            false,
		MFAEpoch:               u.MFAEpoch,
		Next:                   next,
		PasswordChangeRequired: passwordChangeRequired,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(mfaPendingDuration)),
			ID:        jti,
		},
	}

	token, err = jwt.NewWithClaims(signingMethodJWT, claims).SignedString([]byte(config.EnvironmentVariables.JWT_SECRET_KEY))
	if err != nil {
		return "", "", err
	}

	return token, jti, nil
}

// ValidateMFAPendingToken valida o token pendente. Um token de sessão
// (`typ=access`) é rejeitado, assim como o contrário em ValidateToken.
func (u *EntityUser) ValidateMFAPendingToken(signedToken string) (*SignedDetails, error) {
	token, err := jwt.ParseWithClaims(
		signedToken,
		&SignedDetails{},
		func(token *jwt.Token) (any, error) {
			return []byte(config.EnvironmentVariables.JWT_SECRET_KEY), nil
		},
		jwt.WithValidMethods([]string{signingMethod}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(tokenIssuer),
	)
	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*SignedDetails)
	if !ok {
		return nil, ErrInvalidClaims
	}

	if claims.TokenType != tokenTypeMFA {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// ValidateToken devolve as claims de um token assinado. A expiração é validada
// pelo próprio jwt/v5, que retorna jwt.ErrTokenExpired. Exigimos expiração,
// emissor e o tipo `access` para reduzir a superfície de tokens aceitos.
func (u *EntityUser) ValidateToken(signedToken string) (*SignedDetails, error) {
	token, err := jwt.ParseWithClaims(
		signedToken,
		&SignedDetails{},
		func(token *jwt.Token) (any, error) {
			return []byte(config.EnvironmentVariables.JWT_SECRET_KEY), nil
		},
		jwt.WithValidMethods([]string{signingMethod}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(tokenIssuer),
	)
	if err != nil {
		return nil, err
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*SignedDetails)
	if !ok {
		return nil, ErrInvalidClaims
	}

	if claims.TokenType != tokenTypeAccess {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// randomTokenID gera o jti do token com crypto/rand. O valor aleatório garante
// que dois logins do mesmo usuário produzam tokens distintos (rotação de
// sessão) mesmo dentro do mesmo segundo.
func randomTokenID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}

// bcryptCost é o custo efetivo do bcrypt. Em produção é sempre
// productionBcryptCost. Somente dentro de um binário de teste (testing.Testing)
// cai para bcrypt.MinCost: o custo 12 leva ~250 ms por hash e dominava a suíte
// (cada hash/verificação de senha). É avaliado na inicialização do pacote, para
// valer também para variáveis de pacote que hasheiam no init (ex.: o hash
// "dummy" do login). Binários normais nunca entram nesse ramo.
var bcryptCost = func() int {
	if testing.Testing() {
		return bcrypt.MinCost
	}

	return productionBcryptCost
}()

func GeneratePassword(raw string) (string, error) {
	return generatePasswordWithCost(raw, bcryptCost)
}

func generatePasswordWithCost(raw string, cost int) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), cost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}

// NewTemporaryPassword devolve uma senha aleatória de 16 caracteres em
// base64url. O material vem de crypto/rand e nunca é derivado de dados do
// usuário. A senha em texto puro só existe durante a requisição que a exibe.
func NewTemporaryPassword() (string, error) {
	buf := make([]byte, temporaryPasswordBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// NewUnusablePassword devolve um segredo aleatório que nunca é revelado. O
// fluxo de criação hasheia esse valor com bcrypt para que a conta pendente
// tenha uma senha que ninguém conhece até a ativação.
func NewUnusablePassword() (string, error) {
	buf := make([]byte, unusablePasswordBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}
