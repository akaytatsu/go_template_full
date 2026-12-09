package mailer

import (
	"app/entity"
	"app/web"
	"context"
	"fmt"
	"strings"
	"time"

	usecase_account "app/usecase/account"
)

var _ usecase_account.EmailNotifier = (*Notifier)(nil)

// Notifier compõe o template e o transporte. Não registra URL, token nem
// corpo: o chamador recebe o erro e decide o que exibir, sem segredos no log.
type Notifier struct {
	renderer *web.EmailRenderer
	sender   Sender
	appName  string
}

func NewNotifier(renderer *web.EmailRenderer, sender Sender, appName string) *Notifier {
	name := strings.TrimSpace(appName)
	if name == "" {
		name = "Go Template"
	}

	return &Notifier{renderer: renderer, sender: sender, appName: name}
}

func (n *Notifier) SendActivation(ctx context.Context, user entity.EntityUser, actionURL string, expiresAt time.Time) error {
	expiresIn := expiresIn(expiresAt)
	view := web.EmailView{
		AppName:   n.appName,
		UserName:  user.Name,
		UserEmail: user.Email,
		ActionURL: actionURL,
		ExpiresAt: expiresAt,
		ExpiresIn: expiresIn,
		Year:      time.Now().Year(),
		Preheader: "Defina sua senha e configure o MFA. O link expira em " + expiresIn + ".",
	}

	htmlBody, textBody, err := n.renderer.RenderActivation(view)
	if err != nil {
		return err
	}

	return n.sender.Send(ctx, Message{
		To:      user.Email,
		Subject: "Ative sua conta em " + n.appName,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

func (n *Notifier) SendPasswordReset(ctx context.Context, user entity.EntityUser, actionURL string, expiresAt time.Time) error {
	expiresIn := expiresIn(expiresAt)
	view := web.EmailView{
		AppName:   n.appName,
		UserName:  user.Name,
		UserEmail: user.Email,
		ActionURL: actionURL,
		ExpiresAt: expiresAt,
		ExpiresIn: expiresIn,
		Year:      time.Now().Year(),
		Preheader: "Redefina a senha da sua conta. O link expira em " + expiresIn + ".",
	}

	htmlBody, textBody, err := n.renderer.RenderPasswordReset(view)
	if err != nil {
		return err
	}

	return n.sender.Send(ctx, Message{
		To:      user.Email,
		Subject: "Redefinição de senha em " + n.appName,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

func expiresIn(expiresAt time.Time) string {
	remaining := time.Until(expiresAt)
	if remaining <= 0 {
		return "0 minutos"
	}

	// Arredonda para o minuto antes de escolher a unidade: o TTL de 1 h é
	// calculado alguns milissegundos antes do envio e não deve virar
	// "60 minutos".
	rounded := remaining.Round(time.Minute)

	if rounded >= time.Hour {
		hours := int(rounded.Round(time.Hour) / time.Hour)
		if hours == 1 {
			return "1 hora"
		}

		return fmt.Sprintf("%d horas", hours)
	}

	minutes := int(rounded / time.Minute)
	if minutes <= 1 {
		return "1 minuto"
	}

	return fmt.Sprintf("%d minutos", minutes)
}
