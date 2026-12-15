package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type AdminHandler struct {
	pool         *pgxpool.Pool
	authRepo     *postgres.AuthRepository
	kycRepo      *postgres.KycBankingRepository
	orchestrator *service.SplitOrchestrator
}

func NewAdminHandler(
	pool *pgxpool.Pool,
	authRepo *postgres.AuthRepository,
	kycRepo *postgres.KycBankingRepository,
	orchestrator *service.SplitOrchestrator,
) *AdminHandler {
	return &AdminHandler{
		pool:         pool,
		authRepo:     authRepo,
		kycRepo:      kycRepo,
		orchestrator: orchestrator,
	}
}

func (h *AdminHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var totalUsers, verifiedUsers, unverifiedUsers int64
	var totalSalaryKobo int64

	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'CUSTOMER'`).Scan(&totalUsers)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM kyc_records WHERE status = 'APPROVED'`).Scan(&verifiedUsers)
	unverifiedUsers = totalUsers - verifiedUsers

	_ = h.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(ll.amount_kobo), 0)
		FROM ledger_lines ll
		JOIN journal_entries je ON je.id = ll.journal_entry_id
		WHERE je.entry_type = 'SALARY_PAYIN' AND ll.direction = 'CREDIT'
	`).Scan(&totalSalaryKobo)

	WriteJSON(w, http.StatusOK, map[string]any{
		"total_users":       totalUsers,
		"verified_users":    verifiedUsers,
		"unverified_users":  unverifiedUsers,
		"total_salary_kobo": totalSalaryKobo,
	})
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT u.id, u.email, u.first_name, u.last_name, u.role, u.status, u.created_at,
		       COALESCE(k.status, 'NOT_STARTED') AS kyc_status,
		       va.account_number, va.bank_name, va.status AS va_status
		FROM users u
		LEFT JOIN kyc_records k ON k.user_id = u.id
		LEFT JOIN virtual_accounts va ON va.user_id = u.id
		WHERE u.role = 'CUSTOMER'
		ORDER BY u.created_at DESC
	`)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list users")
		return
	}
	defer rows.Close()

	var users []map[string]any
	for rows.Next() {
		var id, email, first, last, role, status, kycStatus string
		var createdAt time.Time
		var acctNum, bankName, vaStatus *string
		if err := rows.Scan(&id, &email, &first, &last, &role, &status, &createdAt, &kycStatus, &acctNum, &bankName, &vaStatus); err != nil {
			continue
		}
		eligible := kycStatus == "APPROVED" && vaStatus != nil && *vaStatus == "ACTIVE"
		users = append(users, map[string]any{
			"id":                  id,
			"email":               email,
			"first_name":          first,
			"last_name":           last,
			"role":                role,
			"status":              status,
			"kyc_status":          kycStatus,
			"account_number":      acctNum,
			"bank_name":           bankName,
			"eligible_for_pay_in": eligible,
			"created_at":          createdAt,
		})
	}
	if users == nil {
		users = []map[string]any{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

// GetUserDetail returns a customer's profile, KYC, salary account, wallets and
// split rules for the admin inspection page.
func (h *AdminHandler) GetUserDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := chi.URLParam(r, "userID")

	user, err := h.authRepo.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "customer not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load customer")
		return
	}

	kycStatus := "NOT_STARTED"
	if kyc, err := h.kycRepo.GetKycByUserID(ctx, userID); err == nil {
		kycStatus = kyc.Status
	}

	var vaResp any
	var salaryBalance int64
	if va, err := h.kycRepo.GetVirtualAccountByUserID(ctx, userID); err == nil {
		vaResp = map[string]any{
			"account_number": va.AccountNumber,
			"account_name":   va.AccountName,
			"bank_name":      va.BankName,
			"provider":       va.Provider,
			"status":         va.Status,
		}
		_ = h.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE -amount_kobo END), 0)
			FROM ledger_lines
			WHERE ledger_account_id = $1
		`, va.LedgerAccountID).Scan(&salaryBalance)
	}

	wallets := []map[string]any{}
	walletRows, err := h.pool.Query(ctx, `
		SELECT w.id, w.name, w.category,
		       COALESCE(SUM(CASE WHEN ll.direction = 'CREDIT' THEN ll.amount_kobo ELSE -ll.amount_kobo END), 0) AS balance_kobo
		FROM wallets w
		JOIN ledger_accounts la ON la.id = w.ledger_account_id
		LEFT JOIN ledger_lines ll ON ll.ledger_account_id = la.id
		WHERE w.user_id = $1 AND w.archived_at IS NULL
		GROUP BY w.id, w.name, w.category, w.created_at
		ORDER BY w.created_at ASC
	`, userID)
	if err == nil {
		defer walletRows.Close()
		for walletRows.Next() {
			var id, name, category string
			var balance int64
			if err := walletRows.Scan(&id, &name, &category, &balance); err == nil {
				wallets = append(wallets, map[string]any{
					"id":           id,
					"name":         name,
					"category":     category,
					"balance_kobo": balance,
				})
			}
		}
	}

	rules := []map[string]any{}
	ruleRows, err := h.pool.Query(ctx, `
		SELECT id, name, destination_type, allocation_type, allocation_value, priority, status
		FROM split_rules
		WHERE user_id = $1
		ORDER BY priority ASC, created_at ASC
	`, userID)
	if err == nil {
		defer ruleRows.Close()
		for ruleRows.Next() {
			var id, name, destinationType, allocationType, status string
			var allocationValue int64
			var priority int16
			if err := ruleRows.Scan(&id, &name, &destinationType, &allocationType, &allocationValue, &priority, &status); err == nil {
				rules = append(rules, map[string]any{
					"id":               id,
					"name":             name,
					"destination_type": destinationType,
					"allocation_type":  allocationType,
					"allocation_value": allocationValue,
					"priority":         priority,
					"status":           status,
				})
			}
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":                  user.ID,
			"email":               user.Email,
			"role":                user.Role,
			"status":              user.Status,
			"first_name":          user.FirstName,
			"last_name":           user.LastName,
			"country_code":        user.CountryCode,
			"phone_e164":          user.PhoneE164,
			"email_verified":      user.EmailVerifiedAt != nil,
			"expected_salary_day": user.ExpectedSalaryDay,
			"created_at":          user.CreatedAt,
		},
		"kyc_status":          kycStatus,
		"virtual_account":     vaResp,
		"salary_balance_kobo": salaryBalance,
		"wallets":             wallets,
		"split_rules":         rules,
	})
}

// UpdateUserStatus suspends or reactivates a customer account.
func (h *AdminHandler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	adminID, _ := r.Context().Value(middleware.CtxUserID).(string)
	userID := chi.URLParam(r, "userID")

	var req struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if status != "ACTIVE" && status != "SUSPENDED" {
		WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "status must be ACTIVE or SUSPENDED")
		return
	}

	updated, err := h.authRepo.UpdateUserStatus(r.Context(), userID, status)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "customer not found")
			return
		}
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update user status")
		return
	}

	_ = h.authRepo.WriteAuditLog(r.Context(), &adminID, "ADMIN", "ADMIN_USER_STATUS_UPDATED", "USER", userID, clientIP(r), map[string]any{
		"status": status,
		"reason": strings.TrimSpace(req.Reason),
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"user_id": updated.ID,
		"status":  updated.Status,
	})
}

// SimulateSalaryPayIn allows an admin to credit a verified user's salary account and run their split rules (FR-32).
func (h *AdminHandler) SimulateSalaryPayIn(w http.ResponseWriter, r *http.Request) {
	adminID, _ := r.Context().Value(middleware.CtxUserID).(string)
	var req struct {
		UserID     string `json:"user_id"`
		AmountKobo int64  `json:"amount_kobo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_JSON", "malformed request body")
		return
	}

	eventID := fmt.Sprintf("admin_sim_%s_%d", req.UserID, time.Now().UnixNano())
	txRef := fmt.Sprintf("SIM-%d", time.Now().UnixNano())

	execRec, err := h.orchestrator.ProcessConfirmedSalaryPayIn(
		r.Context(), req.UserID, eventID, txRef, req.AmountKobo, "ADMIN_TEST_PAYIN", &adminID,
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrPayCycleAlreadyProcessed):
			WriteError(w, http.StatusConflict, "PAY_CYCLE_ALREADY_PROCESSED", "This customer's pay cycle has already been split; the deposit was credited but left unsplit.")
		case errors.Is(err, service.ErrKycRequired), errors.Is(err, service.ErrValidation):
			WriteError(w, http.StatusUnprocessableEntity, "USER_NOT_ELIGIBLE", err.Error())
		default:
			WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		}
		return
	}

	_ = h.authRepo.WriteAuditLog(r.Context(), &adminID, "ADMIN", "ADMIN_SALARY_PAYIN_EXECUTED", "SPLIT_EXECUTION", execRec.ID, clientIP(r), map[string]any{
		"target_user_id": req.UserID,
		"amount_kobo":    req.AmountKobo,
		"status":         execRec.Status,
	})

	WriteJSON(w, http.StatusOK, execRec)
}
