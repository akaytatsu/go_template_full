package web

import (
	"bytes"
	"fmt"
	"html/template"
	texttemplate "text/template"
	"time"
)

// emailNames lista os templates de e-mail disponíveis em templates/emails.
var emailNames = []string{
	"activation",
	"password_reset",
}

// EmailView é o conjunto de dados dos e-mails transacionais. A entidade nunca
// é passada adiante: senha, hash e epoch ficam de fora por construção.
type EmailView struct {
	AppName   string
	UserName  string
	UserEmail string
	ActionURL string
	ExpiresAt time.Time
	ExpiresIn string
	Year      int
	Preheader string
}

// EmailRenderer parseia o layout uma vez e clona por mensagem, como o
// Renderer das páginas. HTML e texto puro usam motores distintos: no texto,
// um & não pode virar entidade.
type EmailRenderer struct {
	html map[string]*template.Template
	text map[string]*texttemplate.Template
}

// NewEmailRenderer carrega templates/emails embutidos no binário.
func NewEmailRenderer() (*EmailRenderer, error) {
	base, err := template.New("email_base").ParseFS(Files, "templates/emails/base.html")
	if err != nil {
		return nil, err
	}

	htmlTemplates := make(map[string]*template.Template, len(emailNames))
	textTemplates := make(map[string]*texttemplate.Template, len(emailNames))

	for _, name := range emailNames {
		clone, err := base.Clone()
		if err != nil {
			return nil, err
		}

		clone, err = clone.ParseFS(Files, "templates/emails/"+name+".html")
		if err != nil {
			return nil, err
		}

		htmlTemplates[name] = clone

		txt, err := texttemplate.New(name).ParseFS(Files, "templates/emails/"+name+".txt")
		if err != nil {
			return nil, err
		}

		textTemplates[name] = txt
	}

	return &EmailRenderer{html: htmlTemplates, text: textTemplates}, nil
}

// RenderActivation devolve o HTML e o texto puro do convite de conta.
func (r *EmailRenderer) RenderActivation(view EmailView) (htmlBody, textBody string, err error) {
	return r.render("activation", view)
}

// RenderPasswordReset devolve o HTML e o texto puro da redefinição de senha.
func (r *EmailRenderer) RenderPasswordReset(view EmailView) (htmlBody, textBody string, err error) {
	return r.render("password_reset", view)
}

func (r *EmailRenderer) render(name string, view EmailView) (htmlBody, textBody string, err error) {
	tmpl, ok := r.html[name]
	if !ok {
		return "", "", fmt.Errorf("template de e-mail desconhecido: %q", name)
	}

	var htmlBuf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&htmlBuf, "email_base", view); err != nil {
		return "", "", err
	}

	txt, ok := r.text[name]
	if !ok {
		return "", "", fmt.Errorf("template de e-mail desconhecido: %q", name)
	}

	var textBuf bytes.Buffer
	if err := txt.ExecuteTemplate(&textBuf, "email_text", view); err != nil {
		return "", "", err
	}

	return htmlBuf.String(), textBuf.String(), nil
}
