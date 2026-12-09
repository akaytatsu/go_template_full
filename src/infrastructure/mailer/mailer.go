package mailer

import (
	"app/config"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// ErrEmailNotConfigured permite criar o serviço em desenvolvimento e em testes
// sem servidor SMTP; o envio falha de forma explícita.
var ErrEmailNotConfigured = errors.New("email is not configured")

const smtpTimeout = 10 * time.Second

// Config reúne os parâmetros SMTP. Port zero usa 587 com STARTTLS e 25 sem.
type Config struct {
	Host     string
	User     string
	Password string
	Port     int
	UseTLS   bool
	From     string
	AppName  string
}

// Message é o conteúdo já renderizado. O remetente vem da configuração, não
// do chamador, para que o usuário não consiga escolher o envelope.
type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
}

// Sender permite testar o notifier sem abrir uma conexão SMTP.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

type Mailer struct {
	config Config
}

func NewMailer(cfg Config) *Mailer {
	return &Mailer{config: cfg}
}

// ConfigFromEnvironment lê as variáveis carregadas no boot.
func ConfigFromEnvironment() Config {
	return Config{
		Host:     config.EnvironmentVariables.EMAIL_HOST,
		User:     config.EnvironmentVariables.EMAIL_HOST_USER,
		Password: config.EnvironmentVariables.EMAIL_HOST_PASSWORD,
		Port:     config.EnvironmentVariables.EMAIL_PORT,
		UseTLS:   config.EnvironmentVariables.EMAIL_USE_TLS,
		From:     config.EnvironmentVariables.EMAIL_FROM,
		AppName:  config.EnvironmentVariables.AppName,
	}
}

// Send abre uma conexão por mensagem, negocia STARTTLS quando configurado e
// envia um multipart/alternative (texto + HTML). O deadline cobre toda a
// conversa SMTP.
func (m *Mailer) Send(ctx context.Context, msg Message) error {
	host := strings.TrimSpace(m.config.Host)
	if host == "" {
		return ErrEmailNotConfigured
	}

	from, err := mail.ParseAddress(strings.TrimSpace(m.config.From))
	if err != nil {
		return fmt.Errorf("remetente inválido: %w", err)
	}

	to, err := mail.ParseAddress(strings.TrimSpace(msg.To))
	if err != nil {
		return fmt.Errorf("destinatário inválido: %w", err)
	}

	body, err := buildMessage(from, to, m.displayName(from), msg)
	if err != nil {
		return err
	}

	port := m.config.Port
	if port == 0 {
		port = 25
		if m.config.UseTLS {
			port = 587
		}
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: smtpTimeout}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("conectar ao SMTP: %w", err)
	}
	defer func() {
		//nolint:errcheck // o fechamento da conexão não altera o resultado do envio
		_ = conn.Close()
	}()

	if err := conn.SetDeadline(time.Now().Add(smtpTimeout)); err != nil {
		return fmt.Errorf("configurar deadline do SMTP: %w", err)
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("abrir sessão SMTP: %w", err)
	}
	defer func() {
		//nolint:errcheck // Quit/Close já foram tratados no caminho feliz
		_ = client.Close()
	}()

	helo := heloName(from.Address)
	if err := client.Hello(helo); err != nil {
		return fmt.Errorf("saudação SMTP: %w", err)
	}

	if m.config.UseTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("servidor SMTP não oferece STARTTLS")
		}

		if err := client.StartTLS(&tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return fmt.Errorf("iniciar STARTTLS: %w", err)
		}
	}

	if m.config.User != "" {
		auth := smtp.PlainAuth("", m.config.User, m.config.Password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("autenticar no SMTP: %w", err)
		}
	}

	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("definir remetente SMTP: %w", err)
	}

	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("definir destinatário SMTP: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("abrir corpo SMTP: %w", err)
	}

	if _, err := writer.Write(body); err != nil {
		_ = writer.Close() //nolint:errcheck // o erro relevante é o da escrita

		return fmt.Errorf("escrever corpo SMTP: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("fechar corpo SMTP: %w", err)
	}

	//nolint:errcheck // o QUIT é cortesia; a mensagem já foi aceita no Close acima
	_ = client.Quit()

	return nil
}

func (m *Mailer) displayName(from *mail.Address) string {
	if from.Name != "" {
		return from.Name
	}

	name := strings.TrimSpace(m.config.AppName)
	if name == "" {
		return "Go Template"
	}

	return name
}

func heloName(address string) string {
	if at := strings.LastIndex(address, "@"); at >= 0 && at < len(address)-1 {
		return address[at+1:]
	}

	return "localhost"
}

// buildMessage monta o cabeçalho de nível superior e o multipart/alternative.
func buildMessage(from, to *mail.Address, displayName string, msg Message) ([]byte, error) {
	subject := strings.TrimSpace(msg.Subject)
	if strings.ContainsAny(subject, "\r\n") {
		return nil, errors.New("assunto inválido")
	}

	boundary, err := randomHex(16)
	if err != nil {
		return nil, err
	}

	messageID, err := randomHex(16)
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	if err := writer.SetBoundary(boundary); err != nil {
		return nil, err
	}

	if err := writePart(writer, "text/plain; charset=\"utf-8\"", msg.Text); err != nil {
		return nil, err
	}

	if err := writePart(writer, "text/html; charset=\"utf-8\"", msg.HTML); err != nil {
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	domain := heloName(from.Address)

	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\n", (&mail.Address{Name: displayName, Address: from.Address}).String())
	fmt.Fprintf(&message, "To: %s\r\n", addressHeader(to))
	fmt.Fprintf(&message, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&message, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&message, "Message-ID: <%s@%s>\r\n", messageID, domain)
	message.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&message, "Content-Type: multipart/alternative; boundary=%q\r\n", boundary)
	message.WriteString("\r\n")
	message.Write(body.Bytes())

	return message.Bytes(), nil
}

// addressHeader evita os ângulos vazios de mail.Address quando não há nome de
// exibição (To: maria@example.com em vez de To: <maria@example.com>).
func addressHeader(addr *mail.Address) string {
	if addr.Name == "" {
		return addr.Address
	}

	return addr.String()
}

func writePart(writer *multipart.Writer, contentType, content string) error {
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}

	qp := quotedprintable.NewWriter(part)
	if _, err := qp.Write([]byte(content)); err != nil {
		_ = qp.Close() //nolint:errcheck // o erro relevante é o da escrita

		return err
	}

	return qp.Close()
}

func randomHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}
