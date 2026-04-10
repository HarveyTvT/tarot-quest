// Command tarot-quest is the single binary entry point. It loads
// configuration, opens the database, runs pending migrations, builds
// the server, and listens for HTTP traffic.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/config"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/reading"
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

// Version is the build version. Override at link time:
//
//	go build -ldflags "-X main.Version=v0.1.0" ./cmd/tarot-quest
var Version = "dev"

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "configs/config.yaml", "path to config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(configPath); err != nil {
		logger.Error("fatal", slog.String("err", err.Error()))
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.LoadFromFile(configPath)
	if err != nil {
		return err
	}
	slog.Info("config loaded", slog.String("addr", cfg.Server.Addr))

	bunDB, err := db.New(cfg.DB.DSN)
	if err != nil {
		return err
	}
	defer bunDB.Close()

	// Verify connectivity early so a bad DSN surfaces with a clear
	// "connect mysql" error rather than as a migration timeout.
	pingCtx, cancelPing := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelPing()
	if err := bunDB.PingContext(pingCtx); err != nil {
		return fmt.Errorf("connect mysql: %w", err)
	}

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelMigrate()
	if err := db.RunMigrations(migrateCtx, bunDB); err != nil {
		return err
	}
	slog.Info("migrations applied")

	llmRegistry, err := buildLLMRegistry(cfg)
	if err != nil {
		return fmt.Errorf("build llm registry: %w", err)
	}
	slog.Info("llm registry built", slog.Int("providers", len(cfg.LLM.Providers)))

	ttsRegistry, err := buildTTSRegistry(cfg)
	if err != nil {
		return fmt.Errorf("build tts registry: %w", err)
	}
	slog.Info("tts registry built", slog.Int("providers", len(cfg.TTS.Providers)))

	storageBackend, err := buildStorage(cfg)
	if err != nil {
		return fmt.Errorf("build storage: %w", err)
	}
	slog.Info("storage initialized")

	jwtMgr := auth.NewJWTManager(cfg.JWT.Secret, cfg.JWT.AccessTTL)

	smsProvider := buildSMSProvider(cfg)
	wechatProvider := buildWechatProvider(cfg)

	authRepo := auth.NewRepo(bunDB)
	authSvc := auth.NewService(authRepo, jwtMgr, smsProvider, wechatProvider, cfg.JWT.RefreshTTL)
	slog.Info("auth service initialized")

	personaRepo := persona.NewRepo(bunDB)
	deckRepo := deck.NewRepo(bunDB)
	slog.Info("persona and deck repos initialized")

	readingRepo := reading.NewRepo(bunDB)
	readingSvc := reading.NewService(readingRepo, personaRepo, deckRepo, llmRegistry, ttsRegistry, storageBackend)
	slog.Info("reading service initialized")

	srv, err := server.New(server.Options{
		Version:     Version,
		LLM:         llmRegistry,
		TTS:         ttsRegistry,
		Storage:     storageBackend,
		Auth:        authSvc,
		JWTManager:  jwtMgr,
		PersonaRepo: personaRepo,
		DeckRepo:    deckRepo,
		ReadingSvc:  readingSvc,
	})
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Register the signal handler BEFORE launching the server so no
	// SIGTERM can be missed in the window between goroutine start and
	// signal.Notify registration.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	idleClosed := make(chan struct{})
	go func() {
		<-ctx.Done()
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown error", slog.String("err", err.Error()))
		}
		close(idleClosed)
	}()

	slog.Info("listening", slog.String("addr", cfg.Server.Addr))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-idleClosed
	return nil
}

func buildLLMRegistry(cfg *config.Config) (*llm.Registry, error) {
	cfgs := make([]llm.ProviderConfig, len(cfg.LLM.Providers))
	for i, p := range cfg.LLM.Providers {
		cfgs[i] = llm.ProviderConfig{
			Name:    p.Name,
			Kind:    p.Kind,
			BaseURL: p.BaseURL,
			APIKey:  p.APIKey,
		}
	}
	return llm.BuildRegistry(cfgs)
}

func buildTTSRegistry(cfg *config.Config) (*tts.Registry, error) {
	cfgs := make([]tts.ProviderConfig, len(cfg.TTS.Providers))
	for i, p := range cfg.TTS.Providers {
		cfgs[i] = tts.ProviderConfig{
			Name:    p.Name,
			Kind:    p.Kind,
			BaseURL: p.BaseURL,
			APIKey:  p.APIKey,
		}
	}
	return tts.BuildRegistry(cfgs)
}

func buildSMSProvider(cfg *config.Config) sms.Provider {
	switch cfg.SMS.Provider {
	case "mock", "":
		slog.Info("using mock SMS provider")
		return sms.NewMockProvider()
	default:
		slog.Warn("unknown sms provider, falling back to mock", slog.String("provider", cfg.SMS.Provider))
		return sms.NewMockProvider()
	}
}

func buildWechatProvider(cfg *config.Config) wechat.Provider {
	switch cfg.Wechat.Provider {
	case "mock", "":
		slog.Info("using mock WeChat provider")
		return wechat.NewMockProvider()
	default:
		slog.Warn("unknown wechat provider, falling back to mock", slog.String("provider", cfg.Wechat.Provider))
		return wechat.NewMockProvider()
	}
}

func buildStorage(cfg *config.Config) (storage.Storage, error) {
	o := cfg.Storage.OSS
	if o.Endpoint == "" {
		return nil, fmt.Errorf("storage.oss.endpoint is required")
	}
	if o.Bucket == "" {
		return nil, fmt.Errorf("storage.oss.bucket is required")
	}
	if o.AccessKeyID == "" {
		return nil, fmt.Errorf("storage.oss.access_key_id_env must resolve to a non-empty value")
	}
	if o.AccessKeySecret == "" {
		return nil, fmt.Errorf("storage.oss.access_key_secret_env must resolve to a non-empty value")
	}
	return storage.NewOSSStorage(o.Endpoint, o.Bucket, o.AccessKeyID, o.AccessKeySecret)
}
