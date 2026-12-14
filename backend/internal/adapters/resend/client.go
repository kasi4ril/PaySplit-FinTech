package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

type Config struct {
	APIKey      string
	FromAddress string
	FromName    string
}

type Adapter struct {
	apiKey      string
	fromAddress string
	fromName    string
	httpClient  *http.Client
}

func NewAdapter(cfg Config) *Adapter {
	fromAddr := strings.TrimSpace(cfg.FromAddress)
	if fromAddr == "" {
		fromAddr = "onboarding@resend.dev"
	}
	return &Adapter{
		apiKey:      strings.TrimSpace(cfg.APIKey),
		fromAddress: fromAddr,
		fromName:    strings.TrimSpace(cfg.FromName),
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

func (a *Adapter) formatFrom() string {
	if a.fromName != "" {
		return fmt.Sprintf("%s <%s>", a.fromName, a.fromAddress)
	}
	return a.fromAddress
}

func (a *Adapter) Send(ctx context.Context, msg ports.EmailMessage) error {
	if a.apiKey == "" {
		return nil
	}

	payload := map[string]any{
		"from":    a.formatFrom(),
		"to":      []string{strings.TrimSpace(msg.ToEmail)},
		"subject": msg.Subject,
	}
	if strings.TrimSpace(msg.HTML) != "" {
		payload["html"] = msg.HTML
	}
	if strings.TrimSpace(msg.Text) != "" {
		payload["text"] = msg.Text
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("resend request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	raw, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("resend API error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}
