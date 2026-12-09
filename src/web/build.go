package web

import (
	"app/config"
	"app/pkg/buildinfo"
	"time"
)

// BuildView expõe a versão e a hora do build no rodapé da área logada. Em
// desenvolvimento só o marcador Dev é preenchido.
type BuildView struct {
	Dev     bool
	Version string
	Time    time.Time
}

// newBuildView resolve os metadados uma vez, no boot. O build é exibido apenas
// quando a aplicação está em produção; em dev o rodapé mostra "dev".
func newBuildView() *BuildView {
	if !config.IsProduction() {
		return &BuildView{Dev: true}
	}

	info := buildinfo.Resolve()
	if info.Version == "" {
		info.Version = "desconhecida"
	}

	return &BuildView{Version: info.Version, Time: info.Time}
}

// HasTime indica se há uma hora de build para exibir.
func (b *BuildView) HasTime() bool {
	return b != nil && !b.Time.IsZero()
}

// DateTimeISO devolve a hora em RFC3339 UTC para o atributo datetime.
func (b *BuildView) DateTimeISO() string {
	if b == nil {
		return ""
	}

	return b.Time.UTC().Format(time.RFC3339)
}

// TimeFallback é o texto exibido quando o JavaScript não roda.
func (b *BuildView) TimeFallback() string {
	if b == nil {
		return ""
	}

	return b.Time.UTC().Format("02/01/2006 15:04") + " UTC"
}
