package brevo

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

const defaultBaseURL = "https://api.brevo.com/v3"

type Config struct {
	APIKey      string
	FromAddress string
	FromName    string
	BaseURL     string
}

type Adapter struct {
	apiKey      string
	fromAddress string
	fromName    string
	baseURL     string
	httpClient  *http.Client
}

func NewAdapter(cfg Config) *Adapter {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Adapter{
		apiKey:      strings.TrimSpace(cfg.APIKey),
		fromAddress: strings.TrimSpace(cfg.FromAddress),
		fromName:    strings.TrimSpace(cfg.FromName),
		baseURL:     base,
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

// Configured reports whether the adapter holds enough credentials to deliver mail.
func (a *Adapter) Configured() bool {
	return a.apiKey != "" && a.fromAddress != ""
}

type sendRequest struct {
	Sender      sendParty   `json:"sender"`
	To          []sendParty `json:"to"`
	Subject     string      `json:"subject,omitempty"`
	HTMLContent string      `json:"htmlContent,omitempty"`
	TextContent string      `json:"textContent,omitempty"`
}

type sendParty struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type sendResponse struct {
	MessageID string `json:"messageId"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

func (a *Adapter) Send(ctx context.Context, msg ports.EmailMessage) error {
	if !a.Configured() {
		return fmt.Errorf("brevo: not configured (BREVO_API_KEY or BREVO_FROM_EMAIL missing)")
	}
	toEmail := strings.TrimSpace(msg.ToEmail)
	if toEmail == "" {
		return fmt.Errorf("brevo: recipient email is required")
	}

	payload := sendRequest{
		Sender: sendParty{Email: a.fromAddress, Name: a.fromName},
		To:     []sendParty{{Email: toEmail, Name: strings.TrimSpace(msg.ToName)}},
		// Brevo derives the subject from the body when a template is used; we send
		// raw content so the subject must always be present.
		Subject:     msg.Subject,
		HTMLContent: msg.HTML,
		TextContent: msg.Text,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("brevo: encode payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/smtp/email", bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("brevo: build request: %w", err)
	}
	req.Header.Set("api-key", a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("brevo: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("brevo: read response: %w", err)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	var parsed sendResponse
	_ = json.Unmarshal(raw, &parsed)
	detail := strings.TrimSpace(parsed.Message)
	if detail == "" {
		detail = strings.TrimSpace(string(raw))
	}
	// 401/403 means a bad key; surface that distinctly so operators can spot it in logs.
	return fmt.Errorf("brevo: send failed (HTTP %d): %s", resp.StatusCode, detail)
}
