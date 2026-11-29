package web

import (
	"app/config"
	"app/entity"
	"bytes"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// defaultNext é o destino padrão depois de um login bem-sucedido.
const defaultNext = "/dashboard"

// UserView é a visão de usuário entregue aos templates. A entidade EntityUser
// nunca é passada adiante: o hash bcrypt fica de fora por construção.
type UserView struct {
	ID        int
	Name      string
	Email     string
	IsAdmin   bool
	Active    bool
	CreatedAt time.Time
}

// NewUserView converte a entidade num tipo explícito e seguro para templates.
func NewUserView(user entity.EntityUser) UserView {
	return UserView{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		IsAdmin:   user.IsAdmin,
		Active:    user.Active,
		CreatedAt: user.CreatedAt,
	}
}

// PageData é o conjunto de dados que todas as páginas recebem.
type PageData struct {
	Title   string
	AppName string
	Status  int
	User    *UserView
	CSRF    string
	Next    string
	Email   string
	Error   string
	Message string
	Flash   *Flash
}

// Renderer guarda um conjunto de templates por página. Cada página redefine o
// bloco `content`, por isso não podem compartilhar o mesmo *template.Template:
// parseamos o conjunto comum uma vez e clonamos por página.
type Renderer struct {
	pages map[string]*template.Template
}

// pageNames lista os arquivos de src/web/templates/pages sem a extensão.
var pageNames = []string{"login", "dashboard", "error"}

var templateFuncs = template.FuncMap{
	"formatDate": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}

		return t.Format("02/01/2006")
	},
	"formatDateTime": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}

		return t.Format("02/01/2006 15:04")
	},
	"year": func() int {
		return time.Now().Year()
	},
	"initials":   Initials,
	"isZeroTime": func(t time.Time) bool { return t.IsZero() },
}

// NewRenderer parseia layouts, partials e cada página. Chamado uma vez no boot.
func NewRenderer() (*Renderer, error) {
	common, err := template.New("base").Funcs(templateFuncs).
		ParseFS(Files, "templates/layouts/*.html", "templates/partials/*.html")
	if err != nil {
		return nil, err
	}

	pages := make(map[string]*template.Template, len(pageNames))

	for _, page := range pageNames {
		clone, err := common.Clone()
		if err != nil {
			return nil, err
		}

		clone, err = clone.ParseFS(Files, "templates/pages/"+page+".html")
		if err != nil {
			return nil, err
		}

		pages[page] = clone
	}

	return &Renderer{pages: pages}, nil
}

// Render executa a página num buffer antes de tocar na resposta. Assim, um erro
// de template vira uma página de erro 500 sem corpo parcial ou detalhe interno
// vazado.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data PageData) {
	tmpl, ok := r.pages[page]
	if !ok {
		log.Printf("template desconhecido: %q", page)
		r.RenderError(w, http.StatusInternalServerError)

		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", data); err != nil {
		log.Printf("erro ao renderizar %q: %v", page, err)
		r.RenderError(w, http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Printf("erro ao escrever a resposta: %v", err)
	}
}

// RenderError responde com a página HTML de erro e mensagens estáticas. Nenhum
// detalhe vindo do handler ou do banco chega ao navegador.
func (r *Renderer) RenderError(w http.ResponseWriter, status int) {
	title, message := errorMessages(status)

	appName := config.EnvironmentVariables.AppName
	if appName == "" {
		appName = "Go Template"
	}

	data := PageData{
		Title:   title,
		AppName: appName,
		Status:  status,
		Message: message,
	}

	tmpl, ok := r.pages["error"]
	if !ok {
		http.Error(w, http.StatusText(status), status)
		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", data); err != nil {
		log.Printf("erro ao renderizar a página de erro: %v", err)
		http.Error(w, http.StatusText(status), status)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if _, err := w.Write(buf.Bytes()); err != nil {
		log.Printf("erro ao escrever a resposta de erro: %v", err)
	}
}

// errorMessages devolve título e texto em português para cada status.
func errorMessages(status int) (string, string) {
	switch status {
	case http.StatusBadRequest:
		return "Requisição inválida", "Os dados enviados não puderam ser processados."
	case http.StatusForbidden:
		return "Acesso negado", "Você não tem permissão para acessar esta página."
	case http.StatusNotFound:
		return "Página não encontrada", "O endereço acessado não existe ou foi movido."
	case http.StatusMethodNotAllowed:
		return "Método não permitido", "Esta página não aceita o método de requisição usado."
	case http.StatusTooManyRequests:
		return "Muitas tentativas", "Aguarde um instante antes de tentar novamente."
	default:
		return "Erro interno", "Algo deu errado do nosso lado. Tente novamente em instantes."
	}
}

// SafeNext aceita apenas caminhos relativos do próprio site. Qualquer URL
// absoluta, esquema (javascript:, data:), protocol-relative (//evil) ou barra
// invertida cai no fallback, fechando o open redirect.
func SafeNext(raw, fallback string) string {
	if fallback == "" {
		fallback = defaultNext
	}

	raw = strings.TrimSpace(raw)

	if raw == "" || !strings.HasPrefix(raw, "/") {
		return fallback
	}

	// //evil e /\evil são interpretados como host por navegadores.
	if strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "/\\") {
		return fallback
	}

	// Caracteres de controle (incluindo CR/LF e NUL) permitem header splitting
	// e truques de parsing.
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return fallback
		}
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Scheme != "" {
		return fallback
	}

	// Percent-encoded control chars (ex.: %0d%0a) só aparecem decodificados no
	// Path/RawQuery depois do Parse.
	if hasControlChars(parsed.Path) || hasControlChars(parsed.RawQuery) {
		return fallback
	}

	// %2f%2f decodifica para //: se algum intermediário normalizar o path, ele
	// vira protocol-relative.
	if strings.HasPrefix(parsed.Path, "//") || strings.HasPrefix(parsed.Path, "/\\") {
		return fallback
	}

	return raw
}

// hasControlChars identifica bytes de controle que permitem header splitting.
func hasControlChars(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}

	return false
}

// Initials devolve até duas iniciais para o avatar. Retorna "?" quando não há
// nome utilizável.
func Initials(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return "?"
	}

	initials := make([]rune, 0, 2)

	for _, field := range fields {
		runes := []rune(field)
		if len(runes) == 0 {
			continue
		}

		initials = append(initials, []rune(strings.ToUpper(string(runes[0])))[0])
		if len(initials) == 2 {
			break
		}
	}

	if len(initials) == 0 {
		return "?"
	}

	return string(initials)
}
