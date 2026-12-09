package handlers

import (
	"app/api/middleware"
	"app/config"
	"app/entity"
	"app/web"
	"errors"
	"log"
	"net/http"
	"strings"

	usecase_mfa "app/usecase/mfa"
	usecase_user "app/usecase/user"

	"github.com/gin-gonic/gin"
)

// AuthHandlers concentra login, logout e a raiz da aplicação. Toda a saída é
// HTML; a autenticação viaja num cookie HttpOnly, nunca em JSON.
type AuthHandlers struct {
	Usecase  usecase_user.IUsecaseUser
	MFA      usecase_mfa.IUsecaseMFA
	Renderer *web.Renderer
}

func NewAuthHandlers(usecase usecase_user.IUsecaseUser, mfaUsecase usecase_mfa.IUsecaseMFA, renderer *web.Renderer) *AuthHandlers {
	return &AuthHandlers{Usecase: usecase, MFA: mfaUsecase, Renderer: renderer}
}

// Root manda o usuário autenticado ao painel e o anônimo ao login.
func (h *AuthHandlers) Root(c *gin.Context) {
	if _, ok := middleware.CurrentUser(c); ok {
		c.Redirect(http.StatusSeeOther, "/dashboard")
		return
	}

	c.Redirect(http.StatusSeeOther, "/login")
}

// LoginPage rende o formulário. Quem já tem sessão vai direto ao destino
// seguro (ou ao dashboard).
func (h *AuthHandlers) LoginPage(c *gin.Context) {
	next := web.SafeNext(c.Query("next"), "/dashboard")

	if _, ok := middleware.CurrentUser(c); ok {
		c.Redirect(http.StatusSeeOther, next)
		return
	}

	h.renderLogin(c, http.StatusOK, next, "", "")
}

// LoginSubmit autentica e grava o cookie de sessão. O campo `next` do formulário
// é sempre revalidado: o cliente não decide o destino.
func (h *AuthHandlers) LoginSubmit(c *gin.Context) {
	email := strings.TrimSpace(c.PostForm("email"))
	password := c.PostForm("password")
	next := web.SafeNext(c.PostForm("next"), "/dashboard")

	if email == "" || password == "" {
		h.renderLogin(c, http.StatusBadRequest, next, email, "Informe e-mail e senha.")
		return
	}

	user, err := h.Usecase.LoginUser(email, password)
	if err != nil {
		if errors.Is(err, entity.ErrInvalidCredentials) || errors.Is(err, entity.ErrInactiveUser) {
			h.renderLogin(c, http.StatusUnauthorized, next, email, "E-mail ou senha inválidos.")
			return
		}

		log.Printf("erro no login: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	if user == nil {
		log.Printf("login retornou usuário nulo sem erro")
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	// Uma senha temporária conhecida pelo admin precisa ser trocada antes do
	// segundo fator. O token pendente carrega a claim que bloqueia /mfa/*.
	if user.MustChangePassword {
		web.ClearSessionCookie(c.Writer)

		pendingToken, _, err := user.MFAPendingTokenWithPasswordChange(next)
		if err != nil {
			log.Printf("erro ao gerar o token de troca de senha: %v", err)
			h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

			return
		}

		web.SetMFAPendingCookie(c.Writer, pendingToken)
		web.ClearCSRFCookie(c.Writer)

		c.Redirect(http.StatusSeeOther, "/password/change")

		return
	}

	confirmed, err := h.MFA.MFAConfirmed(user.ID)
	if err != nil {
		log.Printf("erro ao consultar o status de MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	// Nenhuma sessão é emitida antes do segundo fator. O token pendente vale
	// somente em /mfa/* e o cookie de sessão anterior é limpo (fixation).
	web.ClearSessionCookie(c.Writer)

	pendingToken, _, err := user.MFAPendingToken(next)
	if err != nil {
		log.Printf("erro ao gerar o token pendente de MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	web.SetMFAPendingCookie(c.Writer, pendingToken)
	// Rotaciona o CSRF: o token do formulário não vale para a próxima etapa.
	web.ClearCSRFCookie(c.Writer)

	target := "/mfa/setup"
	if confirmed {
		target = "/mfa/verify"
	}

	c.Redirect(http.StatusSeeOther, target)
}

// Logout limpa sessão, token pendente, estado WebAuthn e CSRF e deixa uma
// mensagem de flash para a tela de login.
func (h *AuthHandlers) Logout(c *gin.Context) {
	web.ClearSessionCookie(c.Writer)
	web.ClearMFAPendingCookie(c.Writer)
	web.ClearWebAuthnSessionCookie(c.Writer)
	web.ClearCSRFCookie(c.Writer)
	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Sessão encerrada.",
	})

	c.Redirect(http.StatusSeeOther, "/login")
}

// renderLogin centraliza a renderização do formulário com os dados preservados.
func (h *AuthHandlers) renderLogin(c *gin.Context, status int, next, email, errorMessage string) {
	data := web.PageData{
		Title:   "Entrar",
		AppName: appName(),
		CSRF:    middleware.CSRFToken(c),
		Next:    next,
		Email:   email,
		Error:   errorMessage,
		Flash:   web.PopFlash(c.Writer, c.Request),
	}

	h.Renderer.Render(c.Writer, status, "login", data)
}

// appName devolve o nome exibido, com fallback para quando a configuração não
// foi carregada (ex.: testes de handler isolados).
func appName() string {
	if name := config.EnvironmentVariables.AppName; name != "" {
		return name
	}

	return "Go Template"
}
