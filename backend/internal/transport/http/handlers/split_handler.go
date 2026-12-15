package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type SplitHandler struct {
	orchestrator *service.SplitOrchestrator
	ledgerRepo   *postgres.LedgerSplitRepository
	kycRepo      *postgres.KycBankingRepository
	destRepo     *postgres.DestinationRepository
	payments     ports.PaymentProvider
}

func NewSplitHandler(
	orchestrator *service.SplitOrchestrator,
	ledgerRepo *postgres.LedgerSplitRepository,
	kycRepo *postgres.KycBankingRepository,
	destRepo *postgres.DestinationRepository,
	payments ports.PaymentProvider,
) *SplitHandler {
	return &SplitHandler{
		orchestrator: orchestrator,
		ledgerRepo:   ledgerRepo,
		kycRepo:      kycRepo,
		destRepo:     destRepo,
		payments:     payments,
	}
}

func (h *SplitHandler) RunManualSplit(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	execRec, err := h.orchestrator.RunManualSplit(r.Context(), userID, clientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrKycRequired):
			WriteError(w, http.StatusForbidden, "KYC_REQUIRED", err.Error())
		case errors.Is(err, postgres.ErrNoAvailableFunds):
			WriteError(w, http.StatusUnprocessableEntity, "NO_AVAILABLE_FUNDS", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		}
		return
	}
	WriteJSON(w, http.StatusOK, execRec)
}

func (h *SplitHandler) MoveWalletToSalary(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	walletID := chi.URLParam(r, "walletID")

	var req struct {
		AmountKobo     int64  `json:"amount_kobo"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = fmt.Sprintf("w2s_%s_%d", walletID, time.Now().UnixNano())
	}

	jID, err := h.orchestrator.MoveWalletToSalary(r.Context(), userID, walletID, req.IdempotencyKey, req.AmountKobo, clientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrKycRequired):
			WriteError(w, http.StatusForbidden, "KYC_REQUIRED", err.Error())
		case errors.Is(err, postgres.ErrInsufficientWalletBal):
			WriteError(w, http.StatusUnprocessableEntity, "INSUFFICIENT_WALLET_BALANCE", err.Error())
		case errors.Is(err, postgres.ErrNotFound):
			WriteError(w, http.StatusNotFound, "WALLET_NOT_FOUND", "wallet not found")
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		}
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"journal_id":  jID,
		"amount_kobo": req.AmountKobo,
		"message":     "Funds moved back to salary collection account.",
	})
}

func (h *SplitHandler) GetDashboardSummary(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)

	var salaryBalance int64
	var vaResp any
	if va, err := h.kycRepo.GetVirtualAccountByUserID(r.Context(), userID); err == nil {
		salaryBalance, _ = h.ledgerRepo.GetLedgerAccountBalance(r.Context(), va.LedgerAccountID)
		vaResp = map[string]any{
			"account_number": va.AccountNumber,
			"account_name":   va.AccountName,
			"bank_name":      va.BankName,
			"status":         va.Status,
		}
	}

	wallets, _ := h.destRepo.ListWallets(r.Context(), userID)
	var totalWalletBal int64
	for _, wl := range wallets {
		totalWalletBal += wl.BalanceKobo
	}

	execs, _ := h.ledgerRepo.ListUserSplitExecutions(r.Context(), userID)
	var totalAllocated int64
	for _, ex := range execs {
		totalAllocated += ex.AllocatedKobo
	}

	txs, _ := h.ledgerRepo.ListUserTransactions(r.Context(), userID)
	if len(txs) > 10 {
		txs = txs[:10]
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"virtual_account":           vaResp,
		"salary_balance_kobo":       salaryBalance,
		"total_wallet_balance_kobo": totalWalletBal,
		"total_allocated_kobo":      totalAllocated,
		"wallets":                   wallets,
		"recent_executions":         execs,
		"recent_transactions":       txs,
	})
}

func (h *SplitHandler) ListSplitExecutions(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	execs, err := h.ledgerRepo.ListUserSplitExecutions(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load split history")
		return
	}
	if execs == nil {
		execs = []postgres.SplitExecutionRecord{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"executions": execs})
}

func (h *SplitHandler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	txs, err := h.ledgerRepo.ListUserTransactions(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load transactions")
		return
	}
	if txs == nil {
		txs = []postgres.LedgerTransactionView{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"transactions": txs})
}

// HandlePaymentWebhook receives incoming salary pay-in notifications and runs
// the user's split rules. Idempotent: the provider event is recorded before
// processing, and a failed processing attempt removes that row so a provider
// retry can try again.
func (h *SplitHandler) HandlePaymentWebhook(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_BODY", "failed to read webhook body")
		return
	}

	sig := r.Header.Get(h.payments.WebhookSignatureHeader())
	if !h.payments.VerifyWebhookSignature(sig, rawBody) {
		WriteError(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "webhook signature mismatch")
		return
	}

	evt, err := h.payments.ParsePayInWebhook(rawBody)
	if errors.Is(err, ports.ErrIgnoredWebhook) {
		// Not a collection event (or not paid yet): acknowledge so the provider
		// stops retrying, but do not touch the ledger.
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}
	if err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "malformed webhook event")
		return
	}
	if evt.ProviderEventID == "" {
		WriteError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "webhook event is missing a reference")
		return
	}

	provider := h.payments.Name()
	// Deduplicate the event before touching the ledger.
	if err := h.ledgerRepo.RecordWebhookEvent(r.Context(), provider, evt.ProviderEventID, "virtual_account.credit", rawBody); err != nil {
		if errors.Is(err, postgres.ErrDuplicateWebhook) {
			WriteJSON(w, http.StatusOK, map[string]string{"status": "already_processed"})
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to record webhook")
		return
	}

	// Attribute the credit to the user who owns the collection account.
	va, err := h.kycRepo.GetVirtualAccountByProviderRef(r.Context(), evt.ProviderAccountRef)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			// A transfer to an account we do not manage. Acknowledge and keep
			// the event for reconciliation.
			WriteJSON(w, http.StatusOK, map[string]string{"status": "ignored", "reason": "unknown account"})
			return
		}
		_ = h.ledgerRepo.DeleteWebhookEvent(r.Context(), provider, evt.ProviderEventID)
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to resolve collection account")
		return
	}

	execRec, err := h.orchestrator.ProcessConfirmedSalaryPayIn(
		r.Context(), va.UserID, evt.ProviderEventID, evt.ProviderTxRef, evt.AmountKobo, "PROVIDER_WEBHOOK", nil,
	)
	if err != nil {
		// The salary was credited but this month's cycle already ran. Keep the
		// event and acknowledge: retrying would never change that.
		if errors.Is(err, service.ErrPayCycleAlreadyProcessed) {
			WriteJSON(w, http.StatusOK, map[string]string{
				"status": "already_processed",
				"reason": "this pay cycle has already been split; funds remain in the salary account",
			})
			return
		}
		// The account exists but cannot accept a split (e.g. KYC no longer
		// approved). Retrying will not help, so record and acknowledge.
		if errors.Is(err, service.ErrKycRequired) || errors.Is(err, service.ErrValidation) {
			WriteJSON(w, http.StatusOK, map[string]string{"status": "accepted", "processed": "false", "reason": err.Error()})
			return
		}
		// Transient failure: remove the dedupe row so the provider retry is
		// actually reprocessed.
		_ = h.ledgerRepo.DeleteWebhookEvent(r.Context(), provider, evt.ProviderEventID)
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to process salary pay-in")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"status":       "accepted",
		"execution_id": execRec.ID,
	})
}
