package httptransport

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/middleware"
)

type RouterDeps struct {
	AuthService        *service.AuthService
	AuthHandler        *handlers.AuthHandler
	KycHandler         *handlers.KycHandler
	DestinationHandler *handlers.DestinationHandler
	SplitHandler       *handlers.SplitHandler
	ExportHandler      *handlers.ExportHandler
	AdminHandler       *handlers.AdminHandler
	KycRepo            *postgres.KycBankingRepository
	AllowedOrigin      string
}

func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(corsMiddleware(deps.AllowedOrigin))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		handlers.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(api chi.Router) {
		if deps.SplitHandler != nil {
			// One handler serves every payment provider; the configured adapter
			// decides which signature header and payload shape apply.
			api.Post("/webhooks/monnify", deps.SplitHandler.HandlePaymentWebhook)
			api.Post("/webhooks/payments", deps.SplitHandler.HandlePaymentWebhook)
			api.Post("/webhooks/hepaid", deps.SplitHandler.HandlePaymentWebhook)
		}
		if deps.KycHandler != nil {
			api.Post("/webhooks/bytid", deps.KycHandler.HandleVerificationWebhook)
		}

		api.Group(func(pub chi.Router) {
			pub.Use(middleware.RateLimit(20, time.Minute))
			pub.Post("/auth/register", deps.AuthHandler.Register)
			pub.Post("/auth/verify-email", deps.AuthHandler.VerifyEmail)
			pub.Post("/auth/resend-verification", deps.AuthHandler.ResendVerification)
			pub.Post("/auth/login", deps.AuthHandler.Login)
		})

		api.Group(func(authed chi.Router) {
			authed.Use(middleware.Authenticate(deps.AuthService))
			authed.Get("/me", deps.AuthHandler.Me)
			authed.Put("/me/profile-setup", deps.AuthHandler.CompleteProfileSetup)

			if deps.KycHandler != nil {
				authed.Get("/kyc/status", deps.KycHandler.GetStatus)
				authed.Post("/kyc/nigeria", deps.KycHandler.SubmitNigeriaKyc)
				authed.Post("/kyc/liveness-session", deps.KycHandler.CreateLivenessSession)
				authed.Get("/kyc/liveness-session/{sessionID}", deps.KycHandler.GetLivenessSession)
				authed.Get("/salary-account", deps.KycHandler.GetSalaryAccount)
			}

			if deps.DestinationHandler != nil {
				authed.Post("/wallets", deps.DestinationHandler.CreateWallet)
				authed.Get("/wallets", deps.DestinationHandler.ListWallets)
				authed.Post("/beneficiaries", deps.DestinationHandler.CreateBeneficiary)
				authed.Get("/beneficiaries", deps.DestinationHandler.ListBeneficiaries)
				authed.Post("/split-rules", deps.DestinationHandler.CreateSplitRule)
				authed.Get("/split-rules", deps.DestinationHandler.ListSplitRules)
				authed.Patch("/split-rules/{ruleID}/status", deps.DestinationHandler.UpdateSplitRuleStatus)
			}

			if deps.SplitHandler != nil {
				authed.Get("/dashboard", deps.SplitHandler.GetDashboardSummary)
				authed.Get("/splits/executions", deps.SplitHandler.ListSplitExecutions)
				authed.Get("/transactions", deps.SplitHandler.ListTransactions)
			}

			if deps.ExportHandler != nil {
				authed.Get("/exports/transactions.csv", deps.ExportHandler.ExportTransactionsCSV)
				authed.Get("/exports/executions/{executionID}/receipt.pdf", deps.ExportHandler.ExportSplitReceiptPDF)
			}

			authed.Group(func(verified chi.Router) {
				if deps.KycRepo != nil {
					verified.Use(middleware.RequireApprovedKyc(deps.KycRepo))
				}
				if deps.SplitHandler != nil {
					verified.Post("/splits/run", deps.SplitHandler.RunManualSplit)
					verified.Post("/wallets/{walletID}/move-to-salary", deps.SplitHandler.MoveWalletToSalary)
				}
			})

			authed.Route("/admin", func(admin chi.Router) {
				admin.Use(middleware.RequireRole("ADMIN"))
				if deps.AdminHandler != nil {
					admin.Get("/overview", deps.AdminHandler.GetOverview)
					admin.Get("/users", deps.AdminHandler.ListUsers)
					admin.Get("/users/{userID}", deps.AdminHandler.GetUserDetail)
					admin.Patch("/users/{userID}/status", deps.AdminHandler.UpdateUserStatus)
					admin.Post("/pay-ins", deps.AdminHandler.SimulateSalaryPayIn)
				}
			})
		})
	})

	return r
}

func corsMiddleware(allowedOrigin string) func(http.Handler) http.Handler {
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:5173"
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
