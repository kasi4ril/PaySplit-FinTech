package hepaid

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

type Config struct {
	BaseURL       string
	SecretKey     string
	WebhookSecret string
}

type Adapter struct {
	cfg        Config
	httpClient *http.Client
}

func NewAdapter(cfg Config) *Adapter {
	return &Adapter{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (a *Adapter) Name() string { return "HEPAID" }

func (a *Adapter) WebhookSignatureHeader() string { return "X-HePaid-Signature" }

func sandboxAccountNumber(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	var num uint64
	for i := 0; i < 6; i++ {
		num = (num << 8) | uint64(sum[i])
	}
	return fmt.Sprintf("90%08d", num%100000000)
}

func (a *Adapter) ProvisionVirtualAccount(ctx context.Context, req ports.VirtualAccountRequest) (ports.VirtualAccountDetails, error) {
	if a.cfg.BaseURL == "" || a.cfg.SecretKey == "" {
		shortID := req.UserID
		if len(shortID) > 8 {
			shortID = shortID[:8]
		}
		fullName := fmt.Sprintf("PaySplit - %s %s", req.FirstName, req.LastName)
		return ports.VirtualAccountDetails{
			Provider:           "HEPAID_SANDBOX",
			ProviderAccountRef: "va_sandbox_" + shortID,
			AccountNumber:      sandboxAccountNumber(req.UserID),
			AccountName:        fullName,
			BankName:           "Wema Bank",
			BankCode:           "035",
		}, nil
	}

	payload := map[string]any{
		"customer_id": req.UserID,
		"first_name":  req.FirstName,
		"last_name":   req.LastName,
		"email":       req.Email,
		"phone":       req.Phone,
		"bvn":         req.BVN,
		"currency":    "NGN",
	}

	var respData struct {
		Status bool `json:"status"`
		Data   struct {
			AccountRef    string `json:"reference"`
			AccountNumber string `json:"account_number"`
			AccountName   string `json:"account_name"`
			BankName      string `json:"bank_name"`
			BankCode      string `json:"bank_code"`
		} `json:"data"`
	}

	if err := a.doJSON(ctx, http.MethodPost, "/v1/virtual-accounts", "", payload, &respData); err != nil {
		return ports.VirtualAccountDetails{}, err
	}

	return ports.VirtualAccountDetails{
		Provider:           "HEPAID",
		ProviderAccountRef: respData.Data.AccountRef,
		AccountNumber:      respData.Data.AccountNumber,
		AccountName:        respData.Data.AccountName,
		BankName:           respData.Data.BankName,
		BankCode:           respData.Data.BankCode,
	}, nil
}

func (a *Adapter) LookupBankAccount(ctx context.Context, bankCode, accountNumber string) (ports.AccountLookupResult, error) {
	path := fmt.Sprintf("/v1/banks/resolve?bank_code=%s&account_number=%s", bankCode, accountNumber)
	var respData struct {
		Data struct {
			AccountName   string `json:"account_name"`
			AccountNumber string `json:"account_number"`
			BankCode      string `json:"bank_code"`
		} `json:"data"`
	}

	if err := a.doJSON(ctx, http.MethodGet, path, "", nil, &respData); err != nil {
		return ports.AccountLookupResult{}, err
	}

	return ports.AccountLookupResult{
		AccountNumber: respData.Data.AccountNumber,
		AccountName:   respData.Data.AccountName,
		BankCode:      respData.Data.BankCode,
	}, nil
}

func (a *Adapter) InitiateTransfer(ctx context.Context, req ports.PayoutRequest) (ports.PayoutResult, error) {
	payload := map[string]any{
		"reference":      req.IdempotencyKey,
		"amount":         req.AmountKobo,
		"currency":       req.Currency,
		"bank_code":      req.BankCode,
		"account_number": req.AccountNumber,
		"account_name":   req.AccountName,
		"narration":      req.Narration,
	}

	var respData struct {
		Data struct {
			TransferRef string `json:"reference"`
			Status      string `json:"status"`
			Message     string `json:"message"`
		} `json:"data"`
	}

	if err := a.doJSON(ctx, http.MethodPost, "/v1/transfers", req.IdempotencyKey, payload, &respData); err != nil {
		// Network/timeout errors must return RETRYING so funds stay locked pending reconciliation
		return ports.PayoutResult{
			ProviderRef: req.IdempotencyKey,
			Status:      ports.TransferRetrying,
			FailReason:  err.Error(),
		}, nil
	}

	return ports.PayoutResult{
		ProviderRef: respData.Data.TransferRef,
		Status:      normalizeHePaidStatus(respData.Data.Status),
		FailReason:  respData.Data.Message,
	}, nil
}

func (a *Adapter) VerifyTransferStatus(ctx context.Context, idempotencyKey string) (ports.PayoutResult, error) {
	path := fmt.Sprintf("/v1/transfers/%s", idempotencyKey)
	var respData struct {
		Data struct {
			TransferRef string `json:"reference"`
			Status      string `json:"status"`
			Message     string `json:"message"`
		} `json:"data"`
	}

	if err := a.doJSON(ctx, http.MethodGet, path, "", nil, &respData); err != nil {
		return ports.PayoutResult{}, err
	}

	return ports.PayoutResult{
		ProviderRef: respData.Data.TransferRef,
		Status:      normalizeHePaidStatus(respData.Data.Status),
		FailReason:  respData.Data.Message,
	}, nil
}

func (a *Adapter) VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool {
	if a.cfg.WebhookSecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(a.cfg.WebhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signatureHeader))
}

func (a *Adapter) ParsePayInWebhook(rawBody []byte) (ports.IncomingPayInEvent, error) {
	var evt struct {
		EventID string `json:"event_id"`
		Event   string `json:"event"`
		Data    struct {
			AccountRef    string `json:"account_reference"`
			AccountNumber string `json:"account_number"`
			AmountKobo    int64  `json:"amount_kobo"`
			Currency      string `json:"currency"`
			TxRef         string `json:"reference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return ports.IncomingPayInEvent{}, err
	}

	return ports.IncomingPayInEvent{
		ProviderEventID:    evt.EventID,
		ProviderAccountRef: evt.Data.AccountRef,
		AccountNumber:      evt.Data.AccountNumber,
		AmountKobo:         evt.Data.AmountKobo,
		Currency:           evt.Data.Currency,
		ProviderTxRef:      evt.Data.TxRef,
	}, nil
}

func normalizeHePaidStatus(raw string) ports.NormalizedTransferStatus {
	switch raw {
	case "success", "successful", "completed":
		return ports.TransferSuccess
	case "failed", "reversed":
		return ports.TransferFailed
	default:
		return ports.TransferPending
	}
}

func (a *Adapter) doJSON(ctx context.Context, method, path, idempotencyKey string, body any, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, a.cfg.BaseURL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.SecretKey)
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("hepaid api returned status %d", resp.StatusCode)
	}

	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
