package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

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
		SELECT u.id, u.email, u.first_name, u.last_name, u.created_at,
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
		var id, email, first, last, kycStatus string
		var createdAt time.Time
		var acctNum, bankName, vaStatus *string
		if err := rows.Scan(&id, &email, &first, &last, &createdAt, &kycStatus, &acctNum, &bankName, &vaStatus); err != nil {
			continue
		}
		eligible := kycStatus == "APPROVED" && vaStatus != nil && *vaStatus == "ACTIVE"
		users = append(users, map[string]any{
			"id":                   id,
			"email":                email,
			"first_name":           first,
			"last_name":            last,
			"kyc_status":           kycStatus,
			"account_number":       acctNum,
			"bank_name":            bankName,
			"eligible_for_pay_in":  eligible,
			"created_at":           createdAt,
		})
	}
	if users == nil {
		users = []map[string]any{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{"users": users})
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