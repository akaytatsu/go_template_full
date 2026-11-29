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

	usecase_user "app/usecase/user"

	"github.com/gin-gonic/gin"
)

// AuthHandlers concentra login, logout e a raiz da aplicação. Toda a saída é
// HTML; a autenticação viaja num cookie HttpOnly, nunca em JSON.
type AuthHandlers struct {
	Usecase  usecase_user.IUsecaseUser
	Renderer *web.Renderer
}

func NewAuthHandlers(usecase usecase_user.IUsecaseUser, renderer *web.Renderer) *AuthHandlers {
	return &AuthHandlers{Usecase: usecase, Renderer: renderer}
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

	token, err := user.JWTTokenGenerator()
	if err != nil {
		log.Printf("erro ao gerar o token de sessão: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	web.SetSessionCookie(c.Writer, token)
	// Rotaciona o CSRF: o token do formulário não vale para a sessão nova.
	web.ClearCSRFCookie(c.Writer)

	c.Redirect(http.StatusSeeOther, next)
}

// Logout limpa sessão e CSRF e deixa uma mensagem de flash para a tela de
// login.
func (h *AuthHandlers) Logout(c *gin.Context) {
	web.ClearSessionCookie(c.Writer)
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
