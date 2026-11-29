package middleware

import (
	"app/entity"
	"app/web"
	"net/http"
	"net/url"

	usecase_user "app/usecase/user"

	"github.com/gin-gonic/gin"
)

// ContextUserKey é a chave sob a qual os middlewares guardam o usuário
// autenticado no contexto do Gin.
const ContextUserKey = "user"

// CurrentUser recupera o usuário autenticado colocado no contexto pelos
// middlewares. ok=false quando a rota não passou por um deles.
func CurrentUser(c *gin.Context) (entity.EntityUser, bool) {
	value, exists := c.Get(ContextUserKey)
	if !exists {
		return entity.EntityUser{}, false
	}

	user, ok := value.(entity.EntityUser)

	return user, ok
}

// LoadUser resolve o usuário do cookie de sessão e o coloca no contexto. Cookie
// ausente, inválido ou expirado não bloqueia a requisição: ela segue anônima e
// o cookie é limpo.
func LoadUser(usecase usecase_user.IUsecaseUser) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(web.SessionCookieName)
		if err == nil && token != "" {
			user, err := usecase.GetUserByToken(token)
			if err == nil && user != nil {
				c.Set(ContextUserKey, *user)
			} else {
				// Token inválido/expirado ou usuário desativado: remove o
				// cookie para não repetir a consulta a cada request.
				web.ClearSessionCookie(c.Writer)
			}
		}

		c.Next()
	}
}

// RequireAuth redireciona usuários anônimos para o login, preservando o destino
// em `next` (sanitizado depois pelo handler). POST /logout não leva `next` para
// não devolver o usuário à tela de logout.
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := CurrentUser(c); ok {
			c.Next()

			return
		}

		target := "/login"
		if c.Request.Method != http.MethodPost || c.Request.URL.Path != "/logout" {
			target = "/login?next=" + url.QueryEscape(c.Request.URL.RequestURI())
		}

		c.Redirect(http.StatusSeeOther, target)
		c.Abort()
	}
}

// RequireAdmin responde 403 HTML para quem não é administrador. Fica disponível
// para futuras rotas administrativas; nenhuma rota atual o usa.
func RequireAdmin(renderer *web.Renderer) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := CurrentUser(c)
		if !ok || !user.IsAdmin {
			renderer.RenderError(c.Writer, http.StatusForbidden)
			c.Abort()

			return
		}

		c.Next()
	}
}
