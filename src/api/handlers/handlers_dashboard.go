package handlers

import (
	"app/api/middleware"
	"app/entity"
	"app/web"
	"log"
	"net/http"

	usecase_mfa "app/usecase/mfa"

	"github.com/gin-gonic/gin"
)

// DashboardHandlers renderiza o painel autenticado.
type DashboardHandlers struct {
	MFA      usecase_mfa.IUsecaseMFA
	Renderer *web.Renderer
}

func NewDashboardHandlers(mfaUsecase usecase_mfa.IUsecaseMFA, renderer *web.Renderer) *DashboardHandlers {
	return &DashboardHandlers{MFA: mfaUsecase, Renderer: renderer}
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

	mfaStatus := entity.MFAStatus{}
	if h.MFA != nil {
		status, err := h.MFA.MFAStatus(user.ID)
		if err != nil {
			log.Printf("erro ao consultar o status de MFA: %v", err)
			h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

			return
		}

		mfaStatus = status
	}

	mfaView := web.MFAView{
		TOTPConfirmed: mfaStatus.TOTPConfirmed,
		WebAuthnCount: mfaStatus.WebAuthnCount,
	}

	data := web.PageData{
		Title:     "Painel",
		AppName:   appName(),
		User:      &view,
		CSRF:      middleware.CSRFToken(c),
		Flash:     web.PopFlash(c.Writer, c.Request),
		MFA:       &mfaView,
		ActiveNav: "dashboard",
	}

	h.Renderer.Render(c.Writer, http.StatusOK, "dashboard", data)
}
