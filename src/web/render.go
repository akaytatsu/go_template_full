package web

import (
	"app/config"
	"app/entity"
	"bytes"
	"fmt"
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

// MFAView é o estado de MFA exibido nas telas de setup, verificação e painel.
type MFAView struct {
	TOTPConfirmed bool
	WebAuthnCount int64
	Secret        string
	Next          string
	Error         string
	UserName      string
	UserEmail     string
	Pending       bool
	// Credentials só é preenchida na página de segurança com sessão ativa.
	Credentials []WebAuthnCredentialView
}

// WebAuthnCredentialView descreve uma credencial WebAuthn na página de
// segurança, sem o ID da credencial nem a chave pública.
type WebAuthnCredentialView struct {
	Provider   string
	Synced     bool
	CreatedAt  time.Time
	LastUsedAt time.Time
}

// NewWebAuthnCredentialViews converte o resumo do usecase para a view.
func NewWebAuthnCredentialViews(list []entity.WebAuthnCredentialInfo) []WebAuthnCredentialView {
	views := make([]WebAuthnCredentialView, 0, len(list))

	for _, item := range list {
		views = append(views, WebAuthnCredentialView{
			Provider:   item.Provider,
			Synced:     item.Synced,
			CreatedAt:  item.CreatedAt,
			LastUsedAt: item.LastUsedAt,
		})
	}

	return views
}

// HasDeviceBoundCredential indica que ao menos uma credencial não sincroniza
// entre aparelhos; a página usa isso para orientar o cadastro em cada um.
func (v MFAView) HasDeviceBoundCredential() bool {
	for _, credential := range v.Credentials {
		if !credential.Synced {
			return true
		}
	}

	return false
}

// ActiveFactorCount devolve quantos métodos de segundo fator estão ativos.
// Os templates usam o valor para escolher a manchete, o estado da trilha e a
// ação primária da página de segurança.
func (v MFAView) ActiveFactorCount() int {
	count := 0
	if v.TOTPConfirmed {
		count++
	}
	if v.WebAuthnCount > 0 {
		count++
	}

	return count
}

// AdminUserView é a linha da listagem administrativa, sem o hash de senha.
type AdminUserView struct {
	ID                 int
	Name               string
	Email              string
	Active             bool
	ActivationPending  bool
	MustChangePassword bool
	IsAdmin            bool
	IsSelf             bool
	TOTPConfirmed      bool
	WebAuthnCount      int64
	MFAConfirmed       bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// NewAdminUserView combina a entidade com o status de MFA.
func NewAdminUserView(user entity.EntityUser, status entity.MFAStatus) AdminUserView {
	return AdminUserView{
		ID:                 user.ID,
		Name:               user.Name,
		Email:              user.Email,
		Active:             user.Active,
		ActivationPending:  user.ActivationPending,
		MustChangePassword: user.MustChangePassword,
		IsAdmin:            user.IsAdmin,
		TOTPConfirmed:      status.TOTPConfirmed,
		WebAuthnCount:      status.WebAuthnCount,
		MFAConfirmed:       status.Confirmed(),
		CreatedAt:          user.CreatedAt,
		UpdatedAt:          user.UpdatedAt,
	}
}

// AdminUserFormView abastece o formulário de criação e edição.
type AdminUserFormView struct {
	ID                int
	IsCreate          bool
	Name              string
	Email             string
	IsAdmin           bool
	Active            bool
	ActivationPending bool
	IsSelf            bool
}

// AdminUserDetailView é o console de um usuário. IsSelf desabilita as ações que
// retirariam o acesso do próprio administrador.
type AdminUserDetailView struct {
	User   AdminUserView
	IsSelf bool
}

// AdminConfirmView descreve uma ação destrutiva ou sensível antes do POST.
type AdminConfirmView struct {
	Title       string
	Description string
	Target      AdminUserView
	ActionURL   string
	SubmitLabel string
	Danger      bool
	Warnings    []string
	CancelURL   string
}

// AdminPasswordView exibe a senha temporária uma única vez.
type AdminPasswordView struct {
	Target   AdminUserView
	Password string
}

// AccountPasswordView abastece as páginas públicas de ativação e redefinição e
// a troca obrigatória no login. Invalid esconde o formulário e explica que o
// link não vale mais.
type AccountPasswordView struct {
	Mode        string
	Title       string
	Description string
	ActionURL   string
	SubmitLabel string
	Token       string
	UserName    string
	UserEmail   string
	ExpiresAt   time.Time
	Invalid     bool
	Error       string
}

// AdminUsersView reúne a busca, a paginação, o balanço da base e as linhas da
// administração. Stats sempre descreve a base inteira, nunca o recorte filtrado.
type AdminUsersView struct {
	Query      string
	Status     string
	Page       int
	PageNumber int
	Total      int64
	RangeStart int
	RangeEnd   int
	PrevPage   int
	NextPage   int
	HasPrev    bool
	HasNext    bool
	Stats      entity.EntityUserStats
	Users      []AdminUserView
}

// PageData é o conjunto de dados que todas as páginas recebem.
type PageData struct {
	Title           string
	AppName         string
	Status          int
	User            *UserView
	CSRF            string
	Next            string
	Email           string
	Error           string
	Message         string
	Flash           *Flash
	MFA             *MFAView
	Admin           *AdminUsersView
	AdminForm       *AdminUserFormView
	AdminDetail     *AdminUserDetailView
	AdminConfirm    *AdminConfirmView
	AdminPassword   *AdminPasswordView
	AccountPassword *AccountPasswordView

	// Build é preenchido pelo Render apenas em páginas com User (área logada).
	// Handlers não precisam se preocupar com ele.
	Build *BuildView

	// ActiveNav marca o item atual da navegação principal ("dashboard" ou
	// "admin"). Vazio esconde o estado ativo.
	ActiveNav string
}

// Renderer guarda um conjunto de templates por página. Cada página redefine o
// bloco `content`, por isso não podem compartilhar o mesmo *template.Template:
// parseamos o conjunto comum uma vez e clonamos por página.
type Renderer struct {
	pages map[string]*template.Template
	build *BuildView
}

// pageNames lista os arquivos de src/web/templates/pages sem a extensão.
var pageNames = []string{
	"login",
	"dashboard",
	"error",
	"mfa_setup",
	"mfa_totp",
	"mfa_verify",
	"admin_users",
	"admin_user",
	"admin_user_form",
	"admin_confirm",
	"admin_password",
	"account_password",
}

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
	"isZeroTime": time.Time.IsZero,
}

// NewRenderer parseia layouts, partials e cada página. Chamado uma vez no boot.
func NewRenderer() (*Renderer, error) {
	version, err := StaticVersion()
	if err != nil {
		return nil, fmt.Errorf("erro ao calcular a versão dos assets: %w", err)
	}

	common, err := template.New("base").
		Funcs(templateFuncs).
		Funcs(template.FuncMap{"asset": assetFunc(version)}).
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

	return &Renderer{pages: pages, build: newBuildView()}, nil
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

	// A versão/hora do build só aparece na área logada. Centralizar aqui evita
	// que cada handler esqueça (ou vaze) o dado em páginas anônimas.
	if data.User != nil {
		data.Build = r.build
	} else {
		data.Build = nil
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
