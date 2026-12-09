package mailer

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildMessageProducesMultipartAlternative(t *testing.T) {
	from := &mail.Address{Address: "noreply@example.com"}
	to := &mail.Address{Address: "maria@example.com"}

	raw, err := buildMessage(from, to, "Cortex", Message{
		Subject: "Ativação de conta",
		Text:    "Olá, Maria.",
		HTML:    "<p>Olá, Maria.</p>",
	})
	require.NoError(t, err)

	message, err := mail.ReadMessage(bytes.NewReader(raw))
	require.NoError(t, err)

	assert.Equal(t, "maria@example.com", message.Header.Get("To"))
	assert.Equal(t, "1.0", message.Header.Get("MIME-Version"))
	assert.NotEmpty(t, message.Header.Get("Date"))
	assert.NotEmpty(t, message.Header.Get("Message-ID"))

	decodedSubject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "Ativação de conta", decodedSubject)

	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	require.NoError(t, err)
	assert.Equal(t, "multipart/alternative", mediaType)

	reader := multipart.NewReader(message.Body, params["boundary"])

	textPart, err := reader.NextPart()
	require.NoError(t, err)
	assert.Equal(t, "text/plain", mediaContentType(t, textPart.Header.Get("Content-Type")))

	textBody, err := io.ReadAll(quotedprintable.NewReader(textPart))
	require.NoError(t, err)
	assert.Equal(t, "Olá, Maria.", string(textBody))

	htmlPart, err := reader.NextPart()
	require.NoError(t, err)
	assert.Equal(t, "text/html", mediaContentType(t, htmlPart.Header.Get("Content-Type")))

	htmlBody, err := io.ReadAll(quotedprintable.NewReader(htmlPart))
	require.NoError(t, err)
	assert.Equal(t, "<p>Olá, Maria.</p>", string(htmlBody))
}

func mediaContentType(t *testing.T, raw string) string {
	t.Helper()

	mediaType, _, err := mime.ParseMediaType(raw)
	require.NoError(t, err)

	return mediaType
}

func TestSendDeliversMessageOverSMTP(t *testing.T) {
	addr, captured := startFakeSMTP(t, false)
	host, port := splitHostPort(t, addr)

	m := NewMailer(Config{
		Host:    host,
		Port:    port,
		From:    "noreply@example.com",
		AppName: "Cortex",
	})

	err := m.Send(context.Background(), Message{
		To:      "maria@example.com",
		Subject: "Convite",
		HTML:    "<p>Olá</p>",
		Text:    "Olá",
	})
	require.NoError(t, err)

	select {
	case raw := <-captured:
		assert.Contains(t, raw, "To: maria@example.com")
		assert.Contains(t, raw, "Subject: Convite")
		// O corpo viaja em quoted-printable; "Olá" vira "Ol=C3=A1".
		assert.Contains(t, raw, "Ol=C3=A1")
	case <-time.After(2 * time.Second):
		t.Fatal("o servidor de teste não recebeu a mensagem")
	}
}

func TestSendFailsWithoutConfiguration(t *testing.T) {
	err := NewMailer(Config{}).Send(context.Background(), Message{To: "maria@example.com"})

	assert.ErrorIs(t, err, ErrEmailNotConfigured)
}

func TestSendRejectsInvalidRecipientBeforeDialing(t *testing.T) {
	m := NewMailer(Config{
		Host: "127.0.0.1",
		Port: 1,
		From: "noreply@example.com",
	})

	err := m.Send(context.Background(), Message{To: "não-é-endereço", Subject: "x", Text: "x"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "destinatário inválido")
}

func TestSendRequiresStartTLSWhenConfigured(t *testing.T) {
	addr, _ := startFakeSMTP(t, false)
	host, port := splitHostPort(t, addr)

	m := NewMailer(Config{
		Host:    host,
		Port:    port,
		UseTLS:  true,
		From:    "noreply@example.com",
		AppName: "Cortex",
	})

	err := m.Send(context.Background(), Message{
		To:      "maria@example.com",
		Subject: "Convite",
		HTML:    "<p>Olá</p>",
		Text:    "Olá",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "STARTTLS")
}

func splitHostPort(t *testing.T, addr string) (host string, port int) {
	t.Helper()

	host, rawPort, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	parsedPort, err := strconv.Atoi(rawPort)
	require.NoError(t, err)

	return host, parsedPort
}

// startFakeSMTP atende exatamente um cliente e devolve o corpo recebido em
// DATA. advertiseTLS controla se o EHLO anuncia STARTTLS.
func startFakeSMTP(t *testing.T, advertiseTLS bool) (string, <-chan string) {
	t.Helper()

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() {
		//nolint:errcheck // listener de teste
		_ = listener.Close()
	})

	captured := make(chan string, 1)

	go func() {
		defer close(captured)

		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() {
			//nolint:errcheck // conexão de teste
			_ = conn.Close()
		}()

		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)

		write := func(text string) {
			//nolint:errcheck // servidor de teste
			_, _ = writer.WriteString(text)
			//nolint:errcheck // servidor de teste
			_ = writer.Flush()
		}

		write("220 localhost ESMTP\r\n")

		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}

			switch command := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
				if advertiseTLS {
					write("250-localhost\r\n250-STARTTLS\r\n250 OK\r\n")
				} else {
					write("250-localhost\r\n250 OK\r\n")
				}
			case strings.HasPrefix(command, "MAIL FROM"), strings.HasPrefix(command, "RCPT TO"):
				write("250 OK\r\n")
			case command == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>\r\n")

				var body strings.Builder

				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						return
					}

					if strings.TrimRight(dataLine, "\r\n") == "." {
						break
					}

					body.WriteString(dataLine)
				}

				write("250 OK\r\n")
				captured <- body.String()
			case command == "QUIT":
				write("221 Bye\r\n")

				return
			default:
				write("250 OK\r\n")
			}
		}
	}()

	return listener.Addr().String(), captured
}

func TestExpiresInUsesWholeUnits(t *testing.T) {
	assert.Equal(t, "1 hora", expiresIn(time.Now().Add(59*time.Minute+50*time.Second)))
	assert.Equal(t, "24 horas", expiresIn(time.Now().Add(24*time.Hour-time.Second)))
	assert.Equal(t, "30 minutos", expiresIn(time.Now().Add(30*time.Minute)))
}
