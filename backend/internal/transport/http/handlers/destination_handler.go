package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type DestinationHandler struct {
	destSvc  *service.DestinationService
	destRepo *postgres.DestinationRepository
}

func NewDestinationHandler(destSvc *service.DestinationService, destRepo *postgres.DestinationRepository) *DestinationHandler {
	return &DestinationHandler{destSvc: destSvc, destRepo: destRepo}
}

func (h *DestinationHandler) CreateWallet(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	var req struct {
		Name        string `json:"name"`
		Category    string `json:"category"`
		TargetKobo  *int64 `json:"target_kobo"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	wallet, err := h.destSvc.CreateWallet(r.Context(), service.CreateWalletInput{
		UserID:      userID,
		Name:        req.Name,
		Category:    req.Category,
		TargetKobo:  req.TargetKobo,
		Description: req.Description,
	})
	if err != nil {
		if errors.Is(err, service.ErrValidation) {
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create wallet")
		return
	}

	WriteJSON(w, http.StatusCreated, map[string]any{
		"id":           wallet.ID,
		"name":         wallet.Name,
		"category":     wallet.Category,
		"target_kobo":  wallet.TargetKobo,
		"balance_kobo": wallet.BalanceKobo,
		"description":  wallet.Description,
		"created_at":   wallet.CreatedAt,
	})
}

func (h *DestinationHandler) ListWallets(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	wallets, err := h.destRepo.ListWallets(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list wallets")
		return
	}
	if wallets == nil {
		wallets = []postgres.WalletRecord{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"wallets": wallets})
}

func (h *DestinationHandler) CreateBeneficiary(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	var req struct {
		Name          string `json:"name"`
		Category      string `json:"category"`
		BankCode      string `json:"bank_code"`
		BankName      string `json:"bank_name"`
		AccountNumber string `json:"account_number"`
		Narration     string `json:"narration"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	b, err := h.destSvc.CreateBeneficiary(r.Context(), service.CreateBeneficiaryInput{
		UserID:        userID,
		Name:          req.Name,
		Category:      req.Category,
		BankCode:      req.BankCode,
		BankName:      req.BankName,
		AccountNumber: req.AccountNumber,
		Narration:     req.Narration,
	})
	if err != nil {
		if errors.Is(err, service.ErrValidation) {
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create beneficiary")
		return
	}

	WriteJSON(w, http.StatusCreated, map[string]any{
		"id":                    b.ID,
		"name":                  b.Name,
		"category":              b.Category,
		"bank_code":             b.BankCode,
		"bank_name":             b.BankName,
		"account_number_masked": b.AccountNumberMasked,
		"account_name":          b.AccountName,
		"narration":             b.Narration,
		"created_at":            b.CreatedAt,
	})
}

func (h *DestinationHandler) ListBeneficiaries(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	list, err := h.destRepo.ListBeneficiaries(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list beneficiaries")
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, b := range list {
		items = append(items, map[string]any{
			"id":                    b.ID,
			"name":                  b.Name,
			"category":              b.Category,
			"bank_code":             b.BankCode,
			"bank_name":             b.BankName,
			"account_number_masked": b.AccountNumberMasked,
			"account_name":          b.AccountName,
			"narration":             b.Narration,
			"created_at":            b.CreatedAt,
		})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"beneficiaries": items})
}

func (h *DestinationHandler) CreateSplitRule(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	var req struct {
		Name            string `json:"name"`
		DestinationType string `json:"destination_type"`
		DestinationID   string `json:"destination_id"`
		AllocationType  string `json:"allocation_type"`
		AllocationValue int64  `json:"allocation_value"`
		Priority        int    `json:"priority"`
		Activate        bool   `json:"activate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	rule, err := h.destSvc.CreateSplitRule(r.Context(), service.CreateSplitRuleInput{
		UserID:          userID,
		Name:            req.Name,
		DestinationType: req.DestinationType,
		DestinationID:   req.DestinationID,
		AllocationType:  req.AllocationType,
		AllocationValue: req.AllocationValue,
		Priority:        req.Priority,
		Activate:        req.Activate,
	}, clientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrKycRequired):
			WriteError(w, http.StatusForbidden, "KYC_REQUIRED", err.Error())
		case errors.Is(err, postgres.ErrDuplicateRuleForDestination):
			WriteError(w, http.StatusConflict, "DUPLICATE_DESTINATION_RULE", err.Error())
		case errors.Is(err, service.ErrValidation):
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create split rule")
		}
		return
	}

	WriteJSON(w, http.StatusCreated, rule)
}

func (h *DestinationHandler) ListSplitRules(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	rules, err := h.destRepo.ListSplitRules(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list split rules")
		return
	}
	if rules == nil {
		rules = []postgres.SplitRuleRecord{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (h *DestinationHandler) UpdateSplitRuleStatus(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	ruleID := chi.URLParam(r, "ruleID")
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	updated, err := h.destSvc.SetRuleStatus(r.Context(), userID, ruleID, req.Status, clientIP(r))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrKycRequired):
			WriteError(w, http.StatusForbidden, "KYC_REQUIRED", err.Error())
		case errors.Is(err, postgres.ErrNotFound):
			WriteError(w, http.StatusNotFound, "RULE_NOT_FOUND", "split rule not found")
		case errors.Is(err, service.ErrValidation):
			WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update rule status")
		}
		return
	}

	WriteJSON(w, http.StatusOK, updated)
}