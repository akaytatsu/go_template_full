package handlers

import (
	"app/api/middleware"
	"app/entity"
	"app/web"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	usecase_account "app/usecase/account"
	usecase_mfa "app/usecase/mfa"

	"github.com/gin-gonic/gin"
)

// AccountHandlers atende os links públicos de ativação e redefinição e a
// troca obrigatória do primeiro login com senha temporária.
type AccountHandlers struct {
	Account  usecase_account.IUsecaseAccount
	MFA      usecase_mfa.IUsecaseMFA
	Renderer *web.Renderer
}

func NewAccountHandlers(account usecase_account.IUsecaseAccount, mfaUsecase usecase_mfa.IUsecaseMFA, renderer *web.Renderer) *AccountHandlers {
	return &AccountHandlers{Account: account, MFA: mfaUsecase, Renderer: renderer}
}

// ActivatePage valida o convite sem consumi-lo e mostra o formulário.
func (h *AccountHandlers) ActivatePage(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))

	user, expiresAt, err := h.Account.ValidateToken(c.Request.Context(), token, entity.ActionTokenActivation)
	if err != nil {
		h.handleTokenReadError(c, "activate", err)

		return
	}

	h.renderTokenForm(c, "activate", token, user, expiresAt, "", http.StatusOK)
}

// ActivateSubmit define a senha e emite o token pendente de MFA.
func (h *AccountHandlers) ActivateSubmit(c *gin.Context) {
	token := strings.TrimSpace(c.PostForm("token"))
	password := c.PostForm("password")
	confirm := c.PostForm("confirm_password")

	user, expiresAt, err := h.Account.ValidateToken(c.Request.Context(), token, entity.ActionTokenActivation)
	if err != nil {
		h.handleTokenReadError(c, "activate", err)

		return
	}

	if message := passwordFormError(password, confirm); message != "" {
		h.renderTokenForm(c, "activate", token, user, expiresAt, message, http.StatusBadRequest)

		return
	}

	activated, err := h.Account.Activate(c.Request.Context(), token, password, confirm)
	if err != nil {
		if errors.Is(err, entity.ErrInvalidActionToken) {
			h.renderInvalidToken(c, "activate")

			return
		}

		log.Printf("erro ao ativar conta: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	h.issuePendingAndRedirect(c, activated, "/dashboard")
}

// ResetPasswordPage valida o link de redefinição sem consumi-lo.
func (h *AccountHandlers) ResetPasswordPage(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))

	user, expiresAt, err := h.Account.ValidateToken(c.Request.Context(), token, entity.ActionTokenPasswordReset)
	if err != nil {
		h.handleTokenReadError(c, "reset", err)

		return
	}

	h.renderTokenForm(c, "reset", token, user, expiresAt, "", http.StatusOK)
}

// ResetPasswordSubmit troca a senha e volta ao login com um flash.
func (h *AccountHandlers) ResetPasswordSubmit(c *gin.Context) {
	token := strings.TrimSpace(c.PostForm("token"))
	password := c.PostForm("password")
	confirm := c.PostForm("confirm_password")

	user, expiresAt, err := h.Account.ValidateToken(c.Request.Context(), token, entity.ActionTokenPasswordReset)
	if err != nil {
		h.handleTokenReadError(c, "reset", err)

		return
	}

	if message := passwordFormError(password, confirm); message != "" {
		h.renderTokenForm(c, "reset", token, user, expiresAt, message, http.StatusBadRequest)

		return
	}

	if err := h.Account.ResetPassword(c.Request.Context(), token, password, confirm); err != nil {
		if errors.Is(err, entity.ErrInvalidActionToken) {
			h.renderInvalidToken(c, "reset")

			return
		}

		log.Printf("erro ao redefinir senha: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	web.ClearCSRFCookie(c.Writer)
	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Senha redefinida. Entre com a nova senha.",
	})

	c.Redirect(http.StatusSeeOther, "/login")
}

// ChangePasswordPage atende a troca obrigatória antes do MFA.
func (h *AccountHandlers) ChangePasswordPage(c *gin.Context) {
	flow, ok := middleware.CurrentMFAFlow(c)
	if !ok {
		c.Redirect(http.StatusSeeOther, "/login")

		return
	}

	h.renderChangeForm(c, flow.User, "", http.StatusOK)
}

// ChangePasswordSubmit troca a senha temporária e devolve o usuário ao MFA.
func (h *AccountHandlers) ChangePasswordSubmit(c *gin.Context) {
	flow, ok := middleware.CurrentMFAFlow(c)
	if !ok {
		c.Redirect(http.StatusSeeOther, "/login")

		return
	}

	password := c.PostForm("password")
	confirm := c.PostForm("confirm_password")

	if message := passwordFormError(password, confirm); message != "" {
		h.renderChangeForm(c, flow.User, message, http.StatusBadRequest)

		return
	}

	updated, err := h.Account.ChangeRequiredPassword(c.Request.Context(), flow.User.ID, password, confirm)
	if err != nil {
		if errors.Is(err, usecase_account.ErrPasswordChangeNotRequired) ||
			errors.Is(err, usecase_account.ErrAccountInactive) {
			c.Redirect(http.StatusSeeOther, "/login")

			return
		}

		log.Printf("erro ao trocar senha obrigatória do usuário %d: %v", flow.User.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	h.issuePendingAndRedirect(c, updated, flow.Next)
}

// OwnPasswordPage mostra a troca voluntária de senha para a sessão verificada.
func (h *AccountHandlers) OwnPasswordPage(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.Redirect(http.StatusSeeOther, "/login")

		return
	}

	h.renderOwnPasswordForm(c, user, "", http.StatusOK)
}

// OwnPasswordSubmit troca a senha do próprio usuário. O epoch sobe e encerra
// as outras sessões; este navegador recebe uma sessão nova já verificada.
func (h *AccountHandlers) OwnPasswordSubmit(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		c.Redirect(http.StatusSeeOther, "/login")

		return
	}

	current := c.PostForm("current_password")
	password := c.PostForm("password")
	confirm := c.PostForm("confirm_password")

	if current == "" {
		h.renderOwnPasswordForm(c, user, "Informe a senha atual.", http.StatusBadRequest)

		return
	}

	if message := passwordFormError(password, confirm); message != "" {
		h.renderOwnPasswordForm(c, user, message, http.StatusBadRequest)

		return
	}

	updated, err := h.Account.ChangeOwnPassword(c.Request.Context(), user.ID, current, password, confirm)
	if err != nil {
		switch {
		case errors.Is(err, usecase_account.ErrCurrentPasswordInvalid):
			h.renderOwnPasswordForm(c, user, "A senha atual está incorreta.", http.StatusUnauthorized)
		case errors.Is(err, usecase_account.ErrPasswordUnchanged):
			h.renderOwnPasswordForm(c, user, "A nova senha precisa ser diferente da atual.", http.StatusBadRequest)
		case errors.Is(err, usecase_account.ErrAccountInactive):
			web.ClearSessionCookie(c.Writer)
			c.Redirect(http.StatusSeeOther, "/login")
		default:
			log.Printf("erro ao trocar a senha do usuário %d: %v", user.ID, err)
			h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)
		}

		return
	}

	// A sessão atual carrega o epoch antigo e seria rejeitada no próximo
	// request; emite outra, já verificada, com o epoch novo.
	updated.MFAVerified = true

	token, err := updated.JWTTokenGenerator()
	if err != nil {
		log.Printf("erro ao emitir a sessão após a troca de senha (user_id=%d): %v", user.ID, err)
		web.ClearSessionCookie(c.Writer)
		c.Redirect(http.StatusSeeOther, "/login")

		return
	}

	log.Printf("senha alterada pelo próprio usuário (user_id=%d)", user.ID)

	web.SetSessionCookie(c.Writer, token)
	web.ClearCSRFCookie(c.Writer)
	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Senha alterada. As outras sessões abertas foram encerradas.",
	})
	c.Redirect(http.StatusSeeOther, "/mfa/setup")
}

func (h *AccountHandlers) renderOwnPasswordForm(c *gin.Context, user entity.EntityUser, message string, status int) {
	data := h.pageData(c, "Alterar senha")
	userView := web.NewUserView(user)
	data.User = &userView
	data.ActiveNav = "security"
	data.AccountPassword = &web.AccountPasswordView{
		Mode:        "own",
		Title:       "Alterar senha",
		Description: "Confirme a senha atual e defina a nova. As outras sessões abertas serão encerradas.",
		ActionURL:   "/account/password",
		SubmitLabel: "Salvar nova senha",
		Error:       message,
	}

	h.Renderer.Render(c.Writer, status, "account_password", data)
}

// issuePendingAndRedirect emite um token pendente comum e segue para o MFA.
func (h *AccountHandlers) issuePendingAndRedirect(c *gin.Context, user *entity.EntityUser, next string) {
	confirmed, err := h.MFA.MFAConfirmed(user.ID)
	if err != nil {
		log.Printf("erro ao consultar o status de MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	// A conta ativada pode estar sendo aberta no navegador de um admin; só
	// encerra a sessão quando ela pertence ao próprio usuário.
	if current, ok := middleware.CurrentUser(c); !ok || current.ID == user.ID {
		web.ClearSessionCookie(c.Writer)
	}

	pendingToken, _, err := user.MFAPendingToken(web.SafeNext(next, "/dashboard"))
	if err != nil {
		log.Printf("erro ao gerar o token pendente de MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	web.SetMFAPendingCookie(c.Writer, pendingToken)
	web.ClearCSRFCookie(c.Writer)

	target := "/mfa/setup"
	if confirmed {
		target = "/mfa/verify"
	}

	c.Redirect(http.StatusSeeOther, target)
}

func (h *AccountHandlers) renderTokenForm(c *gin.Context, mode, token string, user *entity.EntityUser, expiresAt time.Time, message string, status int) {
	data := h.pageData(c, tokenTitle(mode))
	data.AccountPassword = &web.AccountPasswordView{
		Mode:        mode,
		Title:       tokenTitle(mode),
		Description: tokenDescription(mode),
		ActionURL:   tokenAction(mode),
		SubmitLabel: tokenSubmit(mode),
		Token:       token,
		UserName:    user.Name,
		UserEmail:   user.Email,
		ExpiresAt:   expiresAt,
		Error:       message,
	}

	h.Renderer.Render(c.Writer, status, "account_password", data)
}

func (h *AccountHandlers) renderInvalidToken(c *gin.Context, mode string) {
	data := h.pageData(c, "Link inválido")
	data.AccountPassword = &web.AccountPasswordView{
		Mode:        mode,
		Title:       "Link inválido",
		Description: "Este link expirou ou já foi usado. Peça ao administrador um novo.",
		Invalid:     true,
	}

	h.Renderer.Render(c.Writer, http.StatusBadRequest, "account_password", data)
}

func (h *AccountHandlers) renderChangeForm(c *gin.Context, user entity.EntityUser, message string, status int) {
	data := h.pageData(c, "Trocar senha")
	data.AccountPassword = &web.AccountPasswordView{
		Mode:        "change",
		Title:       "Troque sua senha",
		Description: "Sua senha foi definida pelo administrador. Defina uma nova senha para continuar.",
		ActionURL:   "/password/change",
		SubmitLabel: "Salvar nova senha",
		UserName:    user.Name,
		UserEmail:   user.Email,
		Error:       message,
	}

	h.Renderer.Render(c.Writer, status, "account_password", data)
}

func (h *AccountHandlers) handleTokenReadError(c *gin.Context, mode string, err error) {
	if errors.Is(err, entity.ErrInvalidActionToken) {
		h.renderInvalidToken(c, mode)

		return
	}

	log.Printf("erro ao validar link de %s: %v", mode, err)
	h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)
}

func (h *AccountHandlers) pageData(c *gin.Context, title string) web.PageData {
	return web.PageData{
		Title:   title,
		AppName: appName(),
		CSRF:    middleware.CSRFToken(c),
		Flash:   web.PopFlash(c.Writer, c.Request),
	}
}

func passwordFormError(password, confirm string) string {
	if err := entity.ValidateRawPassword(password); err != nil {
		return "A senha deve ter entre 8 e 72 caracteres."
	}

	if password != confirm {
		return "As senhas não coincidem."
	}

	return ""
}

func tokenTitle(mode string) string {
	if mode == "reset" {
		return "Redefinir senha"
	}

	return "Ativar conta"
}

func tokenDescription(mode string) string {
	if mode == "reset" {
		return "Defina uma nova senha para sua conta."
	}

	return "Defina sua senha para ativar a conta. Depois você configura o segundo fator."
}

func tokenAction(mode string) string {
	if mode == "reset" {
		return "/reset-password"
	}

	return "/activate"
}

func tokenSubmit(mode string) string {
	if mode == "reset" {
		return "Redefinir senha"
	}

	return "Definir senha"
}
