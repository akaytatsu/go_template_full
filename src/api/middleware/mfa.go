package middleware

import (
	"app/entity"
	"app/web"
	"log"
	"net/http"

	usecase_mfa "app/usecase/mfa"
	usecase_user "app/usecase/user"

	"github.com/gin-gonic/gin"
)

// ContextMFAFlowKey guarda o estágio de MFA resolvido para a requisição.
const ContextMFAFlowKey = "mfa_flow"

// MFAFlow é o usuário no meio do segundo fator. FromSession diferencia uma
// sessão já emitida (mas ainda não verificada) de um token pendente.
type MFAFlow struct {
	User                   entity.EntityUser
	Next                   string
	FromSession            bool
	PasswordChangeRequired bool
}

// CurrentMFAFlow recupera o estágio colocado pelos middlewares.
func CurrentMFAFlow(c *gin.Context) (MFAFlow, bool) {
	value, exists := c.Get(ContextMFAFlowKey)
	if !exists {
		return MFAFlow{}, false
	}

	flow, ok := value.(MFAFlow)

	return flow, ok
}

// RequireMFAStage aceita uma sessão ou o token pendente do cookie `mfa`. Sem
// nenhum dos dois, manda o usuário ao login.
func RequireMFAStage(users usecase_user.IUsecaseUser, _ usecase_mfa.IUsecaseMFA) gin.HandlerFunc {
	return requireMFAStage(users, false)
}

// RequireMFAStageJSON é a variante que responde 401 JSON.
func RequireMFAStageJSON(users usecase_user.IUsecaseUser, _ usecase_mfa.IUsecaseMFA) gin.HandlerFunc {
	return requireMFAStage(users, true)
}

func requireMFAStage(users usecase_user.IUsecaseUser, asJSON bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		flow, ok := resolveMFAFlow(c, users)
		if !ok {
			if asJSON {
				c.Header("Cache-Control", "no-store")
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Sessão expirada."})
			} else {
				c.Redirect(http.StatusSeeOther, "/login")
				c.Abort()
			}

			return
		}

		// O login com senha temporária não pode pular a troca indo direto ao
		// cadastro/verificação de MFA.
		if flow.PasswordChangeRequired {
			if asJSON {
				c.Header("Cache-Control", "no-store")
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Troca de senha pendente."})
			} else {
				c.Redirect(http.StatusSeeOther, "/password/change")
				c.Abort()
			}

			return
		}

		c.Set(ContextMFAFlowKey, flow)
		c.Next()
	}
}

// RequirePasswordChangeStage aceita somente o token pendente marcado com
// PasswordChangeRequired. Uma sessão normal ou um token de MFA comum cai no
// login.
func RequirePasswordChangeStage(users usecase_user.IUsecaseUser) gin.HandlerFunc {
	return func(c *gin.Context) {
		flow, ok := resolveMFAFlow(c, users)
		if !ok || flow.FromSession || !flow.PasswordChangeRequired {
			c.Redirect(http.StatusSeeOther, "/login")
			c.Abort()

			return
		}

		c.Set(ContextMFAFlowKey, flow)
		c.Next()
	}
}

// resolveMFAFlow prefere a sessão; sem ela, valida o token pendente e confere
// o epoch do usuário para revogar tokens emitidos antes de um reset.
func resolveMFAFlow(c *gin.Context, users usecase_user.IUsecaseUser) (MFAFlow, bool) {
	if user, ok := CurrentUser(c); ok {
		return MFAFlow{User: user, FromSession: true}, true
	}

	token, err := c.Cookie(web.MFAPendingCookieName)
	if err != nil || token == "" {
		return MFAFlow{}, false
	}

	claims, err := (&entity.EntityUser{}).ValidateMFAPendingToken(token)
	if err != nil {
		return MFAFlow{}, false
	}

	user, err := users.GetUser(claims.ID)
	if err != nil || user == nil || !user.Active {
		return MFAFlow{}, false
	}

	if claims.MFAEpoch != user.MFAEpoch {
		return MFAFlow{}, false
	}

	return MFAFlow{
		User:                   *user,
		Next:                   claims.Next,
		FromSession:            false,
		PasswordChangeRequired: claims.PasswordChangeRequired,
	}, true
}

// RequireMFAVerified bloqueia sessões que não concluíram o segundo fator. Para
// sessões antigas (sem a claim), consulta o status uma única vez.
func RequireMFAVerified(mfa usecase_mfa.IUsecaseMFA) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := CurrentUser(c)
		if !ok {
			c.Redirect(http.StatusSeeOther, "/login")
			c.Abort()

			return
		}

		if user.MFAVerified {
			c.Next()

			return
		}

		confirmed, err := mfa.MFAConfirmed(user.ID)
		if err != nil {
			log.Printf("erro ao consultar MFA do usuário %d: %v", user.ID, err)
			c.AbortWithStatus(http.StatusInternalServerError)

			return
		}

		target := "/mfa/setup"
		if confirmed {
			target = "/mfa/verify"
		}

		c.Redirect(http.StatusSeeOther, target)
		c.Abort()
	}
}
