package ports

import (
	"context"
	"errors"
)

// ErrIgnoredWebhook signals that a provider event was well-formed but is not a
// pay-in we act on (e.g. an unrelated event type delivered to the same URL).
var ErrIgnoredWebhook = errors.New("webhook event ignored")

type NormalizedTransferStatus string

const (
	TransferPending  NormalizedTransferStatus = "PENDING"
	TransferSuccess  NormalizedTransferStatus = "SUCCESS"
	TransferFailed   NormalizedTransferStatus = "FAILED"
	TransferRetrying NormalizedTransferStatus = "RETRYING"
)

type VirtualAccountRequest struct {
	UserID    string
	FirstName string
	LastName  string
	Email     string
	Phone     string
	BVN       string // Required by Nigerian virtual account partners
}

type VirtualAccountDetails struct {
	Provider           string
	ProviderAccountRef string
	AccountNumber      string
	AccountName        string
	BankName           string
	BankCode           string
}

type AccountLookupResult struct {
	AccountNumber string
	AccountName   string
	BankCode      string
}

type PayoutRequest struct {
	IdempotencyKey string
	AmountKobo     int64
	Currency       string
	BankCode       string
	AccountNumber  string
	AccountName    string
	Narration      string
}

type PayoutResult struct {
	ProviderRef string
	Status      NormalizedTransferStatus
	FailReason  string
}

type IncomingPayInEvent struct {
	ProviderEventID    string
	ProviderAccountRef string
	AccountNumber      string
	AmountKobo         int64
	Currency           string
	ProviderTxRef      string
}

// PaymentProvider isolates banking/gateway sandboxes (Monnify, HePaid, Paystack).
type PaymentProvider interface {
	ProvisionVirtualAccount(ctx context.Context, req VirtualAccountRequest) (VirtualAccountDetails, error)
	LookupBankAccount(ctx context.Context, bankCode, accountNumber string) (AccountLookupResult, error)
	InitiateTransfer(ctx context.Context, req PayoutRequest) (PayoutResult, error)
	VerifyTransferStatus(ctx context.Context, idempotencyKey string) (PayoutResult, error)
	VerifyWebhookSignature(signatureHeader string, rawBody []byte) bool
	ParsePayInWebhook(rawBody []byte) (IncomingPayInEvent, error)
	// Name identifies the provider in webhook/audit records.
	Name() string
	// WebhookSignatureHeader is the HTTP header carrying the webhook signature.
	WebhookSignatureHeader() string
}
