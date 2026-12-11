package zeptomail

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/smtp"
	"strings"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

type Config struct {
	Host        string
	Port        string
	Username    string
	Password    string
	FromAddress string
	FromName    string
}

type Adapter struct {
	cfg Config
}

func NewAdapter(cfg Config) *Adapter {
	return &Adapter{cfg: cfg}
}

func (a *Adapter) Send(ctx context.Context, msg ports.EmailMessage) error {
	addr := fmt.Sprintf("%s:%s", a.cfg.Host, a.cfg.Port)

	headers := []string{
		fmt.Sprintf("From: %s <%s>", a.cfg.FromName, a.cfg.FromAddress),
		fmt.Sprintf("To: %s <%s>", msg.ToName, msg.ToEmail),
		fmt.Sprintf("Subject: %s", msg.Subject),
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=\"UTF-8\"",
		"",
		msg.HTML,
	}
	body := []byte(strings.Join(headers, "\r\n"))

	auth := smtp.PlainAuth("", a.cfg.Username, a.cfg.Password, a.cfg.Host)

	client, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("zeptomail dial failed: %w", err)
	}
	defer client.Close()

	tlsCfg := &tls.Config{ServerName: a.cfg.Host, MinVersion: tls.VersionTLS12}
	if err := client.StartTLS(tlsCfg); err != nil {
		return fmt.Errorf("zeptomail starttls failed: %w", err)
	}

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("zeptomail auth failed: %w", err)
	}

	if err := client.Mail(a.cfg.FromAddress); err != nil {
		return fmt.Errorf("zeptomail mail from failed: %w", err)
	}
	if err := client.Rcpt(msg.ToEmail); err != nil {
		return fmt.Errorf("zeptomail rcpt to failed: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("zeptomail data writer failed: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("zeptomail write failed: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("zeptomail close writer failed: %w", err)
	}

	return client.Quit()
}