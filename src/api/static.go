package api

import (
	"bytes"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	staticPrefix = "/static/"

	// staticCacheControl vale apenas para a URL canônica (hash atual): o
	// conteúdo é imutável por construção, então o navegador pode guardar por
	// um ano sem revalidar.
	staticCacheControl = "public, max-age=31536000, immutable"

	// staticErrorCacheControl evita que 302/404/500 sejam guardados por
	// engano — principalmente por CDNs intermediárias.
	staticErrorCacheControl = "no-store"
)

// staticContentTypes fixa os tipos que dependem do runtime. O Go não conhece
// `.woff2`/`.woff` e a imagem distroless não tem /etc/mime.types; sem isto, as
// fontes podem sair como application/octet-stream e serem bloqueadas pelo
// nosniff.
var staticContentTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
}

// newStaticHandler serve os assets embutidos em /static/{hash}/<arquivo>. O
// hash identifica o conjunto servido pelo build; qualquer outro hash aponta
// para uma página de um deploy anterior e é redirecionado para a URL atual
// quando o arquivo existe.
func newStaticHandler(version string, staticFS fs.FS) gin.HandlerFunc {
	return func(c *gin.Context) {
		// O wildcard do Gin chega com a barra inicial ("/css/app.css").
		name := strings.TrimPrefix(c.Param("filepath"), "/")
		if !fs.ValidPath(name) {
			staticNotFound(c)
			return
		}

		if c.Param("hash") != version {
			// Rolling deploy: uma página do build antigo pode pedir o hash
			// anterior a uma réplica nova. Redirecionar para o hash atual
			// mantém a página funcionando e preserva o cache imutável na URL
			// canônica. Se o arquivo não existe mais, é 404.
			info, err := fs.Stat(staticFS, name)
			if err != nil || info.IsDir() {
				staticNotFound(c)
				return
			}

			c.Header("Cache-Control", staticErrorCacheControl)
			c.Redirect(http.StatusFound, staticPrefix+version+"/"+name)

			return
		}

		file, err := staticFS.Open(name)
		if err != nil {
			staticNotFound(c)
			return
		}

		defer func() {
			if err := file.Close(); err != nil {
				log.Printf("erro ao fechar o asset %q: %v", name, err)
			}
		}()

		info, err := file.Stat()
		if err != nil || info.IsDir() {
			staticNotFound(c)
			return
		}

		reader, ok := file.(io.ReadSeeker)
		if !ok {
			// Os arquivos do embed.FS sempre implementam Seek; o fallback
			// cobre outro fs.FS que venha a ser usado no futuro.
			data, readErr := io.ReadAll(file)
			if readErr != nil {
				log.Printf("erro ao ler o asset %q: %v", name, readErr)
				c.Header("Cache-Control", staticErrorCacheControl)
				c.Status(http.StatusInternalServerError)

				return
			}

			reader = bytes.NewReader(data)
		}

		if contentType, ok := staticContentTypes[strings.ToLower(path.Ext(name))]; ok {
			c.Header("Content-Type", contentType)
		}

		c.Header("Cache-Control", staticCacheControl)
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), reader)
	}
}

// staticNotFound responde como asset, não como página: texto puro e sem cache.
// A página HTML de erro só é usada nas rotas de navegação.
func staticNotFound(c *gin.Context) {
	c.Header("Cache-Control", staticErrorCacheControl)
	http.NotFound(c.Writer, c.Request)
}
