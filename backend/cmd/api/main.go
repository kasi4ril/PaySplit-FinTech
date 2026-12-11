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
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/dojah"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/hepaid"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/postgres"
	"github.com/shwarjikhatang/paysplit/backend/internal/adapters/zeptomail"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
	httptransport "github.com/shwarjikhatang/paysplit/backend/internal/transport/http"
	"github.com/shwarjikhatang/paysplit/backend/internal/transport/http/handlers"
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

	var mailer *zeptomail.Adapter
	if os.Getenv("SMTP_HOST") != "" && os.Getenv("SMTP_PASS") != "" {
		mailer = zeptomail.NewAdapter(zeptomail.Config{
			Host:        os.Getenv("SMTP_HOST"),
			Port:        os.Getenv("SMTP_PORT"),
			Username:    os.Getenv("SMTP_USER"),
			Password:    os.Getenv("SMTP_PASS"),
			FromAddress: os.Getenv("SMTP_FROM_ADDRESS"),
			FromName:    os.Getenv("SMTP_FROM_NAME"),
		})
	}

	dojahAdapter := dojah.NewAdapter(dojah.Config{
		BaseURL:       os.Getenv("DOJAH_BASE_URL"),
		AppID:         os.Getenv("DOJAH_APP_ID"),
		PrivateKey:    os.Getenv("DOJAH_PRIVATE_KEY"),
		WebhookSecret: os.Getenv("DOJAH_WEBHOOK_SECRET"),
	})

	hepaidAdapter := hepaid.NewAdapter(hepaid.Config{
		BaseURL:       os.Getenv("HEPAID_BASE_URL"),
		SecretKey:     os.Getenv("HEPAID_SECRET_KEY"),
		WebhookSecret: os.Getenv("HEPAID_WEBHOOK_SECRET"),
	})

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
	kycSvc := service.NewKycService(authRepo, kycRepo, dojahAdapter, hepaidAdapter, mailer)
	destSvc := service.NewDestinationService(destRepo, kycRepo, authRepo, hepaidAdapter, encSecret)
	orchestrator := service.NewSplitOrchestrator(ledgerRepo, kycRepo, destRepo, destSvc, authRepo, hepaidAdapter, mailer)

	authHandler := handlers.NewAuthHandler(authSvc, authRepo, isProd)
	kycHandler := handlers.NewKycHandler(kycSvc, kycRepo)
	destHandler := handlers.NewDestinationHandler(destSvc, destRepo)
	splitHandler := handlers.NewSplitHandler(orchestrator, ledgerRepo, kycRepo, destRepo, hepaidAdapter)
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
		logger.Info("PaySplit API listening", "port", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}