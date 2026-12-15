package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/brevo"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/bytid"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/hepaid"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/monnify"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/prembly"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/resend"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/zeptomail"
	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
	"github.com/shwarjikhatang/paysplit/backend/internal/worker"
)

func main() {
	_ = godotenv.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		logger.Error("DATABASE_URL is required")
		os.Exit(1)
	}

	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		logger.Error("failed to connect to database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	authRepo := postgres.NewAuthRepository(pool)
	kycRepo := postgres.NewKycBankingRepository(pool)
	destRepo := postgres.NewDestinationRepository(pool)
	ledgerRepo := postgres.NewLedgerSplitRepository(pool)

	// Email provider order: Brevo (primary), then Resend, then ZeptoMail SMTP.
	// Every branch is explicit so a missing key is visible at boot rather than
	// silently dropping mail.
	var mailer ports.EmailSender
	switch {
	case os.Getenv("BREVO_API_KEY") != "":
		fromAddr := os.Getenv("BREVO_FROM_EMAIL")
		if fromAddr == "" {
			fromAddr = os.Getenv("SMTP_FROM_ADDRESS")
		}
		fromName := os.Getenv("BREVO_SENDER_NAME")
		if fromName == "" {
			fromName = "PaySplit"
		}
		mailer = brevo.NewAdapter(brevo.Config{
			APIKey:      os.Getenv("BREVO_API_KEY"),
			FromAddress: fromAddr,
			FromName:    fromName,
			BaseURL:     os.Getenv("BREVO_BASE_URL"),
		})
		logger.Info("email provider configured", "provider", "brevo", "from", fromAddr)
	case os.Getenv("RESEND_API_KEY") != "":
		fromAddr := os.Getenv("RESEND_FROM_EMAIL")
		if fromAddr == "" {
			fromAddr = os.Getenv("SMTP_FROM_ADDRESS")
		}
		mailer = resend.NewAdapter(resend.Config{
			APIKey:      os.Getenv("RESEND_API_KEY"),
			FromAddress: fromAddr,
			FromName:    os.Getenv("SMTP_FROM_NAME"),
		})
		logger.Info("email provider configured", "provider", "resend")
	case os.Getenv("SMTP_HOST") != "" && os.Getenv("SMTP_PASS") != "":
		mailer = zeptomail.NewAdapter(zeptomail.Config{
			Host:        os.Getenv("SMTP_HOST"),
			Port:        os.Getenv("SMTP_PORT"),
			Username:    os.Getenv("SMTP_USER"),
			Password:    os.Getenv("SMTP_PASS"),
			FromAddress: os.Getenv("SMTP_FROM_ADDRESS"),
			FromName:    os.Getenv("SMTP_FROM_NAME"),
		})
		logger.Info("email provider configured", "provider", "zeptomail")
	default:
		// In development the verification code is returned in the API response
		// (dev_otp) so the flow remains testable without an email account.
		logger.Warn("no email provider configured; transactional email is disabled")
	}

	// Identity verification provider. Bytid is the primary; Prembly remains
	// available as a fallback so the port abstraction stays real rather than
	// theoretical. Selection is explicit and logged.
	var verifier ports.VerificationProvider
	if os.Getenv("BYTID_API_KEY") != "" {
		verifier = bytid.NewAdapter(bytid.Config{
			APIKey:        os.Getenv("BYTID_API_KEY"),
			BaseURL:       os.Getenv("BYTID_BASE_URL"),
			WebhookSecret: os.Getenv("BYTID_WEBHOOK_SECRET"),
		})
		logger.Info("kyc provider configured", "provider", "bytid")
	} else {
		premblySecret := os.Getenv("PREMBLY_SECRET_KEY")
		if premblySecret == "" {
			premblySecret = os.Getenv("PREMBLY_API_KEY")
		}
		verifier = prembly.NewAdapter(prembly.Config{
			BaseURL:       os.Getenv("PREMBLY_BASE_URL"),
			SecretKey:     premblySecret,
			WebhookSecret: os.Getenv("PREMBLY_WEBHOOK_SECRET"),
		})
		if premblySecret == "" {
			logger.Warn("no KYC provider configured; identity submissions will fail until BYTID_API_KEY is set")
		} else {
			logger.Info("kyc provider configured", "provider", "prembly")
		}
	}

	// Banking provider. Monnify is the primary for reserved collection accounts
	// and disbursements; HePaid (with its local sandbox fallback) remains the
	// fallback so the app still runs without credentials.
	var paymentsAdapter ports.PaymentProvider
	if os.Getenv("MONNIFY_SECRET_KEY") != "" {
		paymentsAdapter = monnify.NewAdapter(monnify.Config{
			APIKey:        os.Getenv("MONNIFY_API_KEY"),
			SecretKey:     os.Getenv("MONNIFY_SECRET_KEY"),
			ContractCode:  os.Getenv("MONNIFY_CONTRACT_CODE"),
			BaseURL:       os.Getenv("MONNIFY_BASE_URL"),
			WalletAccount: os.Getenv("MONNIFY_WALLET_ACCOUNT"),
			WebhookSecret: os.Getenv("MONNIFY_WEBHOOK_SECRET"),
		})
		logger.Info("payments provider configured", "provider", "monnify", "sandbox", os.Getenv("MONNIFY_BASE_URL") != "https://api.monnify.com")
	} else {
		paymentsAdapter = hepaid.NewAdapter(hepaid.Config{
			BaseURL:       os.Getenv("HEPAID_BASE_URL"),
			SecretKey:     os.Getenv("HEPAID_SECRET_KEY"),
			WebhookSecret: os.Getenv("HEPAID_WEBHOOK_SECRET"),
		})
		logger.Warn("no Monnify credentials; using HePaid sandbox fallback for payments")
	}

	isProd := os.Getenv("APP_ENV") == "production"
	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}

	encSecret := os.Getenv("PII_ENCRYPTION_KEY")
	if encSecret == "" {
		encSecret = os.Getenv("JWT_SECRET")
	}

	authSvc := service.NewAuthService(authRepo, mailer, os.Getenv("JWT_SECRET"), frontendURL)
	kycSvc := service.NewKycService(authRepo, kycRepo, verifier, paymentsAdapter, mailer, encSecret)
	destSvc := service.NewDestinationService(destRepo, kycRepo, authRepo, paymentsAdapter, encSecret)
	orchestrator := service.NewSplitOrchestrator(ledgerRepo, kycRepo, destRepo, destSvc, authRepo, paymentsAdapter, mailer)

	// Reliability worker: reconciles uncertain payouts, recovers pay-ins whose
	// split never ran, and sends upcoming-salary reminders. It never splits on
	// a calendar date; automatic splitting is driven by confirmed pay-ins.
	payWorker := worker.New(logger, orchestrator, worker.DefaultConfig())
	payWorker.Start(ctx)
	defer payWorker.Wait()

	authHandler := handlers.NewAuthHandler(authSvc, authRepo, isProd)
	kycHandler := handlers.NewKycHandler(kycSvc, kycRepo)
	destHandler := handlers.NewDestinationHandler(destSvc, destRepo)
	splitHandler := handlers.NewSplitHandler(orchestrator, ledgerRepo, kycRepo, destRepo, paymentsAdapter)
	exportHandler := handlers.NewExportHandler(ledgerRepo, authRepo)
	adminHandler := handlers.NewAdminHandler(pool, authRepo, kycRepo, orchestrator)

	router := httptransport.NewRouter(httptransport.RouterDeps{
		AuthService:        authSvc,
		AuthHandler:        authHandler,
		KycHandler:         kycHandler,
		DestinationHandler: destHandler,
		SplitHandler:       splitHandler,
		ExportHandler:      exportHandler,
		AdminHandler:       adminHandler,
		KycRepo:            kycRepo,
		AllowedOrigin:      frontendURL,
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("starting paysplit api", "port", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down paysplit api")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
	}
}
