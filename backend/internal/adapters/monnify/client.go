package monnify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
)

const defaultBaseURL = "https://sandbox.monnify.com"

type Config struct {
	APIKey        string
	SecretKey     string
	ContractCode  string
	BaseURL       string
	WalletAccount string // Monnify wallet debited for disbursements
	WebhookSecret string
}

type Adapter struct {
	cfg        Config
	httpClient *http.Client

	tokenMu  sync.Mutex
	token    string
	tokenExp time.Time
}

func NewAdapter(cfg Config) *Adapter {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	cfg.BaseURL = base
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.SecretKey = strings.TrimSpace(cfg.SecretKey)
	cfg.ContractCode = strings.TrimSpace(cfg.ContractCode)
	cfg.WalletAccount = strings.TrimSpace(cfg.WalletAccount)
	cfg.WebhookSecret = strings.TrimSpace(cfg.WebhookSecret)
	// Monnify signs webhooks with the client secret key; there is no separate
	// webhook secret, so fall back to it when one is not supplied explicitly.
	if cfg.WebhookSecret == "" {
		cfg.WebhookSecret = cfg.SecretKey
	}
	return &Adapter{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (a *Adapter) Name() string { return "MONNIFY" }

func (a *Adapter) WebhookSignatureHeader() string { return "monnify-signature" }

func (a *Adapter) Configured() bool {
	return a.cfg.APIKey != "" && a.cfg.SecretKey != "" && a.cfg.ContractCode != ""
}

// accessToken returns a cached bearer token, refreshing it when it is within a
// minute of expiry. Monnify tokens are short-lived, so every call path shares
// this cache rather than logging in per request.
func (a *Adapter) accessToken(ctx context.Context) (string, error) {
	a.tokenMu.Lock()
	defer a.tokenMu.Unlock()

	if a.token != "" && time.Now().Before(a.tokenExp.Add(-time.Minute)) {
		return a.token, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.cfg.BaseURL+"/api/v1/auth/login", strings.NewReader("{}"))
	if err != nil {
		return "", err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(a.cfg.APIKey + ":" + a.cfg.SecretKey))
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("monnify: auth request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var env struct {
		RequestSuccessful bool   `json:"requestSuccessful"`
		ResponseMessage   string `json:"responseMessage"`
		ResponseBody      struct {
			AccessToken string `json:"accessToken"`
			ExpiresIn   int64  `json:"expiresIn"`
		} `json:"responseBody"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("monnify: auth response not JSON (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !env.RequestSuccessful || env.ResponseBody.AccessToken == "" {
		return "", fmt.Errorf("monnify: authentication failed (HTTP %d): %s", resp.StatusCode, env.ResponseMessage)
	}

	ttl := env.ResponseBody.ExpiresIn
	if ttl <= 0 {
		ttl = 1800
	}
	a.token = env.ResponseBody.AccessToken
	a.tokenExp = time.Now().Add(time.Duration(ttl) * time.Second)
	return a.token, nil
}

func (a *Adapter) ProvisionVirtualAccount(ctx context.Context, req ports.VirtualAccountRequest) (ports.VirtualAccountDetails, error) {
	if !a.Configured() {
		return ports.VirtualAccountDetails{}, errors.New("monnify: API key, secret key and contract code are required")
	}
	if strings.TrimSpace(req.BVN) == "" {
		return ports.VirtualAccountDetails{}, errors.New("monnify: BVN is required to provision a reserved account")
	}

	fullName := strings.TrimSpace(req.FirstName + " " + req.LastName)
	payload := map[string]any{
		"accountReference":     "PS-" + req.UserID,
		"accountName":          fullName,
		"currencyCode":         "NGN",
		"contractCode":         a.cfg.ContractCode,
		"customerEmail":        req.Email,
		"customerName":         fullName,
		"customerBvn":          req.BVN,
		"getAllAvailableBanks": true,
	}

	var env struct {
		RequestSuccessful bool   `json:"requestSuccessful"`
		ResponseMessage   string `json:"responseMessage"`
		ResponseBody      struct {
			AccountReference string `json:"accountReference"`
			AccountName      string `json:"accountName"`
			Accounts         []struct {
				BankCode      string `json:"bankCode"`
				BankName      string `json:"bankName"`
				AccountNumber string `json:"accountNumber"`
				AccountName   string `json:"accountName"`
			} `json:"accounts"`
		} `json:"responseBody"`
	}
	if err := a.doJSON(ctx, http.MethodPost, "/api/v2/bank-transfer/reserved-accounts", payload, &env); err != nil {
		return ports.VirtualAccountDetails{}, err
	}
	if !env.RequestSuccessful || len(env.ResponseBody.Accounts) == 0 {
		return ports.VirtualAccountDetails{}, fmt.Errorf("monnify: reserved account failed: %s", env.ResponseMessage)
	}

	// Prefer a Wema account when present; otherwise take the first one offered.
	acct := env.ResponseBody.Accounts[0]
	for _, candidate := range env.ResponseBody.Accounts {
		if candidate.BankCode == "035" {
			acct = candidate
			break
		}
	}

	providerRef := env.ResponseBody.AccountReference
	if providerRef == "" {
		providerRef = "PS-" + req.UserID
	}
	accountName := acct.AccountName
	if accountName == "" {
		accountName = env.ResponseBody.AccountName
	}
	if accountName == "" {
		accountName = fullName
	}

	return ports.VirtualAccountDetails{
		Provider:           "MONNIFY",
		ProviderAccountRef: providerRef,
		AccountNumber:      acct.AccountNumber,
		AccountName:        accountName,
		BankName:           acct.BankName,
		BankCode:           acct.BankCode,
	}, nil
}

func (a *Adapter) LookupBankAccount(ctx context.Context, bankCode, accountNumber string) (ports.AccountLookupResult, error) {
	if !a.Configured() {
		return ports.AccountLookupResult{}, errors.New("monnify: not configured")
	}

	var env struct {
		RequestSuccessful bool   `json:"requestSuccessful"`
		ResponseMessage   string `json:"responseMessage"`
		ResponseBody      struct {
			AccountNumber string `json:"accountNumber"`
			AccountName   string `json:"accountName"`
			BankCode      string `json:"bankCode"`
		} `json:"responseBody"`
	}
	payload := map[string]any{"accountNumber": accountNumber, "bankCode": bankCode}
	if err := a.doJSON(ctx, http.MethodPost, "/api/v2/disbursements/single/validate-account", payload, &env); err != nil {
		return ports.AccountLookupResult{}, err
	}
	if !env.RequestSuccessful || env.ResponseBody.AccountName == "" {
		return ports.AccountLookupResult{}, fmt.Errorf("monnify: account lookup failed: %s", env.ResponseMessage)
	}

	return ports.AccountLookupResult{
		AccountNumber: env.ResponseBody.AccountNumber,
		AccountName:   env.ResponseBody.AccountName,
		BankCode:      env.ResponseBody.BankCode,
	}, nil
}

func (a *Adapter) InitiateTransfer(ctx context.Context, req ports.PayoutRequest) (ports.PayoutResult, error) {
	if !a.Configured() {
		return ports.PayoutResult{}, errors.New("monnify: not configured")
	}

	payload := map[string]any{
		"amount":                   nairaAmount(req.AmountKobo),
		"reference":                req.IdempotencyKey,
		"narration":                req.Narration,
		"destinationBankCode":      req.BankCode,
		"destinationAccountNumber": req.AccountNumber,
		"currency":                 currencyOrNGN(req.Currency),
		"sourceAccountNumber":      a.cfg.WalletAccount,
	}
	if req.AccountName != "" {
		payload["destinationAccountName"] = req.AccountName
	}

	var env struct {
		RequestSuccessful bool   `json:"requestSuccessful"`
		ResponseMessage   string `json:"responseMessage"`
		ResponseBody      struct {
			Reference string `json:"reference"`
			Status    string `json:"status"`
			Amount    any    `json:"amount"`
		} `json:"responseBody"`
	}

	if err := a.doJSON(ctx, http.MethodPost, "/api/v2/disbursements/single", payload, &env); err != nil {
		// The outcome is unknown (network/timeout). Report RETRYING so the
		// funds stay reserved pending reconciliation instead of being lost.
		return ports.PayoutResult{
			ProviderRef: req.IdempotencyKey,
			Status:      ports.TransferRetrying,
			FailReason:  err.Error(),
		}, nil
	}

	ref := env.ResponseBody.Reference
	if ref == "" {
		ref = req.IdempotencyKey
	}
	failReason := ""
	if !env.RequestSuccessful {
		failReason = env.ResponseMessage
	}

	return ports.PayoutResult{
		ProviderRef: ref,
		Status:      normalizeTransferStatus(env.RequestSuccessful, env.ResponseBody.Status),
		FailReason:  failReason,
	}, nil
}

func (a *Adapter) VerifyTransferStatus(ctx context.Context, idempotencyKey string) (ports.PayoutResult, error) {
	if !a.Configured() {
		return ports.PayoutResult{}, errors.New("monnify: not configured")
	}

	var env struct {
		RequestSuccessful bool   `json:"requestSuccessful"`
		ResponseMessage   string `json:"responseMessage"`
		ResponseBody      struct {
			Reference string `json:"reference"`
			Status    string `json:"status"`
		} `json:"responseBody"`
	}
	path := "/api/v2/disbursements/single/summary?reference=" + idempotencyKey
	if err := a.doJSON(ctx, http.MethodGet, path, nil, &env); err != nil {
		return ports.PayoutResult{}, err
	}

	return ports.PayoutResult{
		ProviderRef: env.ResponseBody.Reference,
		Status:      normalizeTransferStatus(env.RequestSuccessful, env.ResponseBody.Status),
		FailReason:  ternary(env.RequestSuccessful, "", env.ResponseMessage),
	}, nil
}

// VerifyWebhookSignature checks the monnify-signature header: hex(HMAC-SHA512).
func (a *Adapter) VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool {
	if a.cfg.WebhookSecret == "" || signatureHeader == "" {
		return false
	}
	mac := hmac.New(sha512.New, []byte(a.cfg.WebhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(signatureHeader))), []byte(expected))
}

func (a *Adapter) ParsePayInWebhook(rawBody []byte) (ports.IncomingPayInEvent, error) {
	var evt struct {
		EventType string `json:"eventType"`
		EventData struct {
			TransactionReference string `json:"transactionReference"`
			PaymentReference     string `json:"paymentReference"`
			AmountPaid           string `json:"amountPaid"`
			Currency             string `json:"currency"`
			PaymentStatus        string `json:"paymentStatus"`
			Product              struct {
				Reference string `json:"reference"`
				Type      string `json:"type"`
			} `json:"product"`
			AccountDetails struct {
				AccountNumber string `json:"accountNumber"`
			} `json:"accountDetails"`
		} `json:"eventData"`
	}
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return ports.IncomingPayInEvent{}, err
	}

	// Monnify posts every event type to the same URL. Anything that is not a
	// completed collection is acknowledged and ignored rather than retried.
	if evt.EventType != "SUCCESSFUL_TRANSACTION" ||
		(evt.EventData.PaymentStatus != "" && evt.EventData.PaymentStatus != "PAID") {
		return ports.IncomingPayInEvent{}, ports.ErrIgnoredWebhook
	}

	amountKobo, err := nairaToKobo(evt.EventData.AmountPaid)
	if err != nil {
		return ports.IncomingPayInEvent{}, fmt.Errorf("monnify: invalid amount %q: %w", evt.EventData.AmountPaid, err)
	}
	eventID := evt.EventData.TransactionReference
	if eventID == "" {
		eventID = evt.EventData.PaymentReference
	}
	if eventID == "" {
		return ports.IncomingPayInEvent{}, errors.New("monnify: webhook has no transaction reference")
	}

	return ports.IncomingPayInEvent{
		ProviderEventID:    eventID,
		ProviderAccountRef: evt.EventData.Product.Reference,
		AccountNumber:      evt.EventData.AccountDetails.AccountNumber,
		AmountKobo:         amountKobo,
		Currency:           currencyOrNGN(evt.EventData.Currency),
		ProviderTxRef:      evt.EventData.PaymentReference,
	}, nil
}

// doJSON performs an authenticated call and decodes the Monnify envelope.
func (a *Adapter) doJSON(ctx context.Context, method, path string, body any, out any) error {
	token, err := a.accessToken(ctx)
	if err != nil {
		return err
	}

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
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("monnify: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("monnify: read response: %w", err)
	}

	if out != nil {
		_ = json.Unmarshal(raw, out)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var env struct {
			ResponseMessage string `json:"responseMessage"`
		}
		if json.Unmarshal(raw, &env) == nil && env.ResponseMessage != "" {
			return fmt.Errorf("monnify: HTTP %d: %s", resp.StatusCode, env.ResponseMessage)
		}
		return fmt.Errorf("monnify: HTTP %d", resp.StatusCode)
	}
	return nil
}

func normalizeTransferStatus(success bool, raw string) ports.NormalizedTransferStatus {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "SUCCESS", "SUCCESSFUL", "COMPLETED":
		return ports.TransferSuccess
	case "FAILED", "REVERSED", "REJECTED", "CANCELLED":
		return ports.TransferFailed
	case "PENDING", "IN_PROGRESS", "AWAITING_AUTHORIZATION", "QUEUED":
		return ports.TransferPending
	}
	if !success {
		return ports.TransferFailed
	}
	return ports.TransferPending
}

func nairaAmount(kobo int64) float64 {
	return float64(kobo) / 100
}

func nairaToKobo(raw string) (int64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(v * 100)), nil
}

func currencyOrNGN(currency string) string {
	if strings.TrimSpace(currency) == "" {
		return "NGN"
	}
	return strings.ToUpper(strings.TrimSpace(currency))
}

func ternary(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
