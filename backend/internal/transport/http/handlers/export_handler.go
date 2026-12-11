package handlers

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type ExportHandler struct {
	ledgerRepo *postgres.LedgerSplitRepository
	authRepo   *postgres.AuthRepository
}

func NewExportHandler(ledgerRepo *postgres.LedgerSplitRepository, authRepo *postgres.AuthRepository) *ExportHandler {
	return &ExportHandler{ledgerRepo: ledgerRepo, authRepo: authRepo}
}

// ExportTransactionsCSV streams the user's ledger history as a downloadable CSV statement (FR-26).
func (h *ExportHandler) ExportTransactionsCSV(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	txs, err := h.ledgerRepo.ListUserTransactions(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to fetch transactions")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="paysplit-statement-%s.csv"`, time.Now().Format("2006-01-02")))

	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"Date (UTC)", "Reference", "Entry Type", "Account", "Direction", "Amount (NGN)", "Description"})

	for _, tx := range txs {
		ngn := fmt.Sprintf("%.2f", float64(tx.AmountKobo)/100.0)
		_ = writer.Write([]string{
			tx.CreatedAt.UTC().Format(time.RFC3339),
			tx.Reference,
			tx.EntryType,
			tx.AccountType,
			tx.Direction,
			ngn,
			tx.Description,
		})
	}
	writer.Flush()
}

// ExportSplitReceiptPDF generates a valid, downloadable PDF receipt for a specific split execution (FR-27).
func (h *ExportHandler) ExportSplitReceiptPDF(w http.ResponseWriter, r *http.Request) {
	userID, _ := r.Context().Value(middleware.CtxUserID).(string)
	executionID := chi.URLParam(r, "executionID")

	user, err := h.authRepo.GetUserByID(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "user not found")
		return
	}

	execs, err := h.ledgerRepo.ListUserSplitExecutions(r.Context(), userID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to fetch split executions")
		return
	}

	var target *postgres.SplitExecutionRecord
	for i := range execs {
		if execs[i].ID == executionID {
			target = &execs[i]
			break
		}
	}
	if target == nil {
		WriteError(w, http.StatusNotFound, "EXECUTION_NOT_FOUND", "split execution not found")
		return
	}

	lines := []string{
		"PAYSPLIT AUTOMATED SALARY DISBURSEMENT RECEIPT",
		"------------------------------------------------------------",
		fmt.Sprintf("Account Holder : %s %s (%s)", user.FirstName, user.LastName, user.Email),
		fmt.Sprintf("Execution ID   : %s", target.ID),
		fmt.Sprintf("Trigger Type   : %s", target.TriggerType),
		fmt.Sprintf("Status         : %s", target.Status),
		fmt.Sprintf("Timestamp (UTC): %s", target.CreatedAt.UTC().Format("2006-01-02 15:04:05")),
		"------------------------------------------------------------",
		fmt.Sprintf("Source Salary  : NGN %.2f", float64(target.SourceAmountKobo)/100.0),
		fmt.Sprintf("Total Allocated: NGN %.2f", float64(target.AllocatedKobo)/100.0),
		fmt.Sprintf("Unallocated    : NGN %.2f", float64(target.RemainingKobo)/100.0),
		"------------------------------------------------------------",
		"RULE ALLOCATION BREAKDOWN:",
	}

	for idx, it := range target.Items {
		lines = append(lines, fmt.Sprintf(
			"%d. [Priority %d] Requested: NGN %.2f | Actual: NGN %.2f | Status: %s",
			idx+1, it.Priority, float64(it.RequestedKobo)/100.0, float64(it.ActualKobo)/100.0, it.Status,
		))
	}
	lines = append(lines, "------------------------------------------------------------")
	lines = append(lines, "Verified by PaySplit Double-Entry Ledger Engine")

	pdfBytes := buildSimplePDF(lines)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="paysplit-receipt-%s.pdf"`, target.ID[:8]))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdfBytes)
}

// buildSimplePDF constructs a self-contained, spec-compliant PDF 1.4 document with Helvetica typography.
func buildSimplePDF(lines []string) []byte {
	var stream strings.Builder
	stream.WriteString("BT\n/F1 10 Tf\n48 760 Td\n15 TL\n")
	for _, line := range lines {
		escaped := strings.ReplaceAll(line, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, "(", `\(`)
		escaped = strings.ReplaceAll(escaped, ")", `\)`)
		stream.WriteString(fmt.Sprintf("(%s) Tj\nT*\n", escaped))
	}
	stream.WriteString("ET\n")
	content := stream.String()

	var buf bytes.Buffer
	offsets := make([]int, 6)

	buf.WriteString("%PDF-1.4\n")
	offsets[1] = buf.Len()
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	offsets[2] = buf.Len()
	buf.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")

	offsets[3] = buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")

	offsets[4] = buf.Len()
	buf.WriteString(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(content), content))

	offsets[5] = buf.Len()
	buf.WriteString("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")

	xrefPos := buf.Len()
	buf.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefPos))
	return buf.Bytes()
}