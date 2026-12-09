package web

import (
	"embed"
	"io/fs"
)

// Files embute templates e assets estáticos no binário. A imagem de runtime é
// distroless (sem sistema de arquivos com o código-fonte), então tudo o que a
// interface precisa deve estar aqui.
//
//go:embed templates/layouts templates/partials templates/pages templates/emails static
var Files embed.FS

// StaticFS devolve o subdiretório `static` como um fs.FS, pronto para o
// handler versionado em /static/{hash}/.
func StaticFS() (fs.FS, error) {
	return fs.Sub(Files, "static")
}
