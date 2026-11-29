package handlers

import (
	"app/api/middleware"
	"app/web"
	"net/http"

	"github.com/gin-gonic/gin"
)

// DashboardHandlers renderiza o painel autenticado.
type DashboardHandlers struct {
	Renderer *web.Renderer
}

func NewDashboardHandlers(renderer *web.Renderer) *DashboardHandlers {
	return &DashboardHandlers{Renderer: renderer}
}

// Dashboard exibe o perfil e as informações de sessão do usuário. O usuário
// chega pelo LoadUser; RequireAuth garante que ele exista.
func (h *DashboardHandlers) Dashboard(c *gin.Context) {
	user, ok := middleware.CurrentUser(c)
	if !ok {
		// Defensivo: a rota está atrás do RequireAuth.
		c.Redirect(http.StatusSeeOther, "/login")
		return
	}

	view := web.NewUserView(user)

	data := web.PageData{
		Title:   "Painel",
		AppName: appName(),
		User:    &view,
		CSRF:    middleware.CSRFToken(c),
		Flash:   web.PopFlash(c.Writer, c.Request),
	}

	h.Renderer.Render(c.Writer, http.StatusOK, "dashboard", data)
}
