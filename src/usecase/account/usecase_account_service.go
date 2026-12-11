package usecase_account

import (
	"app/entity"
	"context"
	"errors"
	"log"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	defaultActivationTTL    = 24 * time.Hour
	defaultPasswordResetTTL = time.Hour

	// resendCooldown evita que um duplo clique no admin gere dois e-mails e
	// invalide o link que o usuário acabou de receber.
	resendCooldown = time.Minute
)

var (
	// ErrRecentlySent indica um reenvio dentro do cooldown.
	ErrRecentlySent = errors.New("email recently sent")
	// ErrActivationNotPending indica conta que não está pendente de ativação.
	ErrActivationNotPending = errors.New("account is not pending activation")
	// ErrAccountInactive indica conta desativada.
	ErrAccountInactive = errors.New("account is inactive")
	// ErrPasswordMismatch indica confirmação diferente da senha.
	ErrPasswordMismatch = errors.New("passwords do not match")
	// ErrPasswordChangeNotRequired indica troca obrigatória sem a flag.
	ErrPasswordChangeNotRequired = errors.New("password change is not required")
	// ErrCurrentPasswordInvalid indica senha atual incorreta na troca voluntária.
	ErrCurrentPasswordInvalid = errors.New("current password is invalid")
	// ErrPasswordUnchanged indica nova senha igual à atual.
	ErrPasswordUnchanged = errors.New("new password equals the current one")
)

// Config reúne a URL pública e as janelas de validade. Os defaults existem
// para que o serviço funcione em testes sem configurar o ambiente inteiro.
type Config struct {
	BaseURL          string
	ActivationTTL    time.Duration
	PasswordResetTTL time.Duration
}

func (c Config) withDefaults() Config {
	if c.ActivationTTL <= 0 {
		c.ActivationTTL = defaultActivationTTL
	}

	if c.PasswordResetTTL <= 0 {
		c.PasswordResetTTL = defaultPasswordResetTTL
	}

	return c
}

type UseCaseAccount struct {
	repo     IRepositoryAccount
	notifier EmailNotifier
	config   Config
}

func NewService(repo IRepositoryAccount, notifier EmailNotifier, cfg Config) *UseCaseAccount {
	return &UseCaseAccount{
		repo:     repo,
		notifier: notifier,
		config:   cfg.withDefaults(),
	}
}

// StartActivation cria o convite para uma conta administrativa recém-criada.
func (u *UseCaseAccount) StartActivation(ctx context.Context, user *entity.EntityUser) error {
	if user == nil {
		return gorm.ErrRecordNotFound
	}

	if !user.Active {
		return ErrAccountInactive
	}

	if !user.ActivationPending {
		return ErrActivationNotPending
	}

	return u.issue(ctx, user, entity.ActionTokenActivation, "/activate", u.config.ActivationTTL)
}

// ResendActivation regenera o convite de uma conta ainda pendente.
func (u *UseCaseAccount) ResendActivation(ctx context.Context, userID int) error {
	user, err := u.repo.GetByID(userID)
	if err != nil {
		return err
	}

	return u.StartActivation(ctx, user)
}

// SendPasswordReset envia o link de redefinição para uma conta já ativada.
func (u *UseCaseAccount) SendPasswordReset(ctx context.Context, userID int) error {
	user, err := u.repo.GetByID(userID)
	if err != nil {
		return err
	}

	if !user.Active {
		return ErrAccountInactive
	}

	if user.ActivationPending {
		return ErrActivationNotPending
	}

	return u.issue(ctx, user, entity.ActionTokenPasswordReset, "/reset-password", u.config.PasswordResetTTL)
}

// ValidateToken resolve o token sem consumi-lo. Usado pelo GET das páginas
// públicas para exibir o formulário.
func (u *UseCaseAccount) ValidateToken(_ context.Context, rawToken string, purpose entity.ActionTokenPurpose) (*entity.EntityUser, time.Time, error) {
	user, token, err := u.validate(rawToken, purpose)
	if err != nil {
		return nil, time.Time{}, err
	}

	return user, token.ExpiresAt, nil
}

// Activate troca a senha pendente e libera o fluxo de MFA. Consome o token na
// mesma transação que grava o usuário.
func (u *UseCaseAccount) Activate(_ context.Context, rawToken, password, confirm string) (*entity.EntityUser, error) {
	user, token, err := u.validate(rawToken, entity.ActionTokenActivation)
	if err != nil {
		return nil, err
	}

	if password != confirm {
		return nil, ErrPasswordMismatch
	}

	if err := user.UpdatePassword(password); err != nil {
		return nil, err
	}

	user.ActivationPending = false
	user.MustChangePassword = false
	user.MFAEpoch++

	ok, err := u.repo.CompleteUserActionToken(token.ID, user, time.Now())
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, entity.ErrInvalidActionToken
	}

	u.invalidateAll(user.ID)

	return user, nil
}

// ResetPassword define uma nova senha pelo link de redefinição. O MFA é
// mantido; o epoch sobe para encerrar sessões antigas.
func (u *UseCaseAccount) ResetPassword(_ context.Context, rawToken, password, confirm string) error {
	user, token, err := u.validate(rawToken, entity.ActionTokenPasswordReset)
	if err != nil {
		return err
	}

	if password != confirm {
		return ErrPasswordMismatch
	}

	if err := user.UpdatePassword(password); err != nil {
		return err
	}

	user.MustChangePassword = false
	user.MFAEpoch++

	ok, err := u.repo.CompleteUserActionToken(token.ID, user, time.Now())
	if err != nil {
		return err
	}

	if !ok {
		return entity.ErrInvalidActionToken
	}

	u.invalidateAll(user.ID)

	return nil
}

// ChangeRequiredPassword atende o login com senha temporária: troca a senha,
// limpa as flags e revoga os tokens pendentes.
func (u *UseCaseAccount) ChangeRequiredPassword(_ context.Context, userID int, password, confirm string) (*entity.EntityUser, error) {
	user, err := u.repo.GetByID(userID)
	if err != nil {
		return nil, err
	}

	if user == nil || !user.Active {
		return nil, ErrAccountInactive
	}

	if !user.MustChangePassword {
		return nil, ErrPasswordChangeNotRequired
	}

	if password != confirm {
		return nil, ErrPasswordMismatch
	}

	if err := user.UpdatePassword(password); err != nil {
		return nil, err
	}

	user.MustChangePassword = false
	user.ActivationPending = false
	user.MFAEpoch++

	if err := u.repo.UpdateUser(user); err != nil {
		return nil, err
	}

	u.invalidateAll(user.ID)

	return user, nil
}

// ChangeOwnPassword atende a troca voluntária de quem já está logado: exige a
// senha atual, sobe o epoch (encerra as outras sessões) e revoga os links
// pendentes. O handler emite uma sessão nova para o navegador atual.
func (u *UseCaseAccount) ChangeOwnPassword(_ context.Context, userID int, current, password, confirm string) (*entity.EntityUser, error) {
	user, err := u.repo.GetByID(userID)
	if err != nil {
		return nil, err
	}

	if user == nil || !user.Active {
		return nil, ErrAccountInactive
	}

	if err := user.ValidatePassword(current); err != nil {
		return nil, ErrCurrentPasswordInvalid
	}

	if password != confirm {
		return nil, ErrPasswordMismatch
	}

	if password == current {
		return nil, ErrPasswordUnchanged
	}

	if err := user.UpdatePassword(password); err != nil {
		return nil, err
	}

	user.MustChangePassword = false
	user.MFAEpoch++

	if err := u.repo.UpdateUser(user); err != nil {
		return nil, err
	}

	u.invalidateAll(user.ID)

	return user, nil
}

// InvalidateUserTokens invalida convite e redefinição (desativação, troca de
// e-mail, exclusão lógica de acesso).
func (u *UseCaseAccount) InvalidateUserTokens(userID int) error {
	return u.repo.InvalidateUserActionTokens(userID, "")
}

// InvalidatePasswordResetTokens invalida só os links de redefinição, mantendo
// o convite quando o admin gera uma senha temporária.
func (u *UseCaseAccount) InvalidatePasswordResetTokens(userID int) error {
	return u.repo.InvalidateUserActionTokens(userID, string(entity.ActionTokenPasswordReset))
}

func (u *UseCaseAccount) issue(ctx context.Context, user *entity.EntityUser, purpose entity.ActionTokenPurpose, path string, ttl time.Duration) error {
	last, err := u.repo.LastUserActionTokenAt(user.ID, string(purpose))
	if err != nil {
		return err
	}

	if !last.IsZero() && time.Since(last) < resendCooldown {
		return ErrRecentlySent
	}

	raw, hash, err := entity.NewActionToken()
	if err != nil {
		return err
	}

	if err := u.repo.InvalidateUserActionTokens(user.ID, string(purpose)); err != nil {
		return err
	}

	now := time.Now()
	expiresAt := now.Add(ttl)

	token := &entity.EntityUserActionToken{
		UserID:    user.ID,
		Purpose:   purpose,
		TokenHash: hash,
		ExpiresAt: expiresAt,
		CreatedAt: now,
	}

	if err := u.repo.CreateUserActionToken(token); err != nil {
		return err
	}

	actionURL := u.actionURL(path, raw)

	var sendErr error

	switch purpose {
	case entity.ActionTokenActivation:
		sendErr = u.notifier.SendActivation(ctx, *user, actionURL, expiresAt)
	case entity.ActionTokenPasswordReset:
		sendErr = u.notifier.SendPasswordReset(ctx, *user, actionURL, expiresAt)
	default:
		sendErr = entity.ErrInvalidActionToken
	}

	if sendErr != nil {
		// Não deixa um link válido que ninguém recebeu; o próximo reenvio
		// também não esbarra no cooldown.
		if err := u.repo.InvalidateUserActionToken(token.ID); err != nil {
			log.Printf("erro ao invalidar token não enviado do usuário %d: %v", user.ID, err)
		}

		return sendErr
	}

	return nil
}

func (u *UseCaseAccount) validate(rawToken string, purpose entity.ActionTokenPurpose) (*entity.EntityUser, *entity.EntityUserActionToken, error) {
	if !entity.IsValidActionTokenFormat(rawToken) {
		return nil, nil, entity.ErrInvalidActionToken
	}

	token, err := u.repo.GetUserActionTokenByHash(entity.HashActionToken(rawToken))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, entity.ErrInvalidActionToken
		}

		return nil, nil, err
	}

	if token.Purpose != purpose || token.UsedAt != nil || !token.ExpiresAt.After(time.Now()) {
		return nil, nil, entity.ErrInvalidActionToken
	}

	user, err := u.repo.GetByID(token.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, entity.ErrInvalidActionToken
		}

		return nil, nil, err
	}

	if user == nil || !user.Active {
		return nil, nil, entity.ErrInvalidActionToken
	}

	switch purpose {
	case entity.ActionTokenActivation:
		if !user.ActivationPending {
			return nil, nil, entity.ErrInvalidActionToken
		}
	case entity.ActionTokenPasswordReset:
		if user.ActivationPending {
			return nil, nil, entity.ErrInvalidActionToken
		}
	default:
		return nil, nil, entity.ErrInvalidActionToken
	}

	return user, token, nil
}

func (u *UseCaseAccount) actionURL(path, rawToken string) string {
	return strings.TrimRight(u.config.BaseURL, "/") + path + "?token=" + url.QueryEscape(rawToken)
}

// invalidateAll é melhor esforço: a troca de senha já foi concluída e não
// deve falhar por causa da limpeza dos outros links.
func (u *UseCaseAccount) invalidateAll(userID int) {
	if err := u.repo.InvalidateUserActionTokens(userID, ""); err != nil {
		log.Printf("erro ao invalidar tokens do usuário %d: %v", userID, err)
	}
}
