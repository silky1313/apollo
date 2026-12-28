package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/dao"
	"github.com/silky1313/apollo/video-server/internal/http/i18n"
	"github.com/silky1313/apollo/video-server/internal/store"
	"github.com/silky1313/apollo/video-server/internal/telemetry"
	"github.com/silky1313/apollo/video-server/internal/validate"
	"github.com/sirupsen/logrus"
)

const (
	databaseTimeout = 30 * time.Second
	shutdownTimeout = 30 * time.Second
)

func Run(ctx context.Context, configPath string) error {
	telemetry.SetupLogging()
	shutdownTrace, err := telemetry.Start(ctx)
	if err != nil {
		return fmt.Errorf("start telemetry: %w", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), telemetry.ShutdownTimeout)
		defer cancel()
		_ = shutdownTrace(shutdownCtx)
	}()

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	dir := cfg.I18n.Dir
	if dir == "" {
		dir = "locales"
	}
	if err := i18n.Load(dir); err != nil {
		return fmt.Errorf("load i18n: %w", err)
	}
	if err := i18n.SetDefault(cfg.I18n.DefaultLang); err != nil {
		return fmt.Errorf("setup i18n: %w", err)
	}
	if err := validate.Setup(); err != nil {
		return fmt.Errorf("setup validator: %w", err)
	}

	dbCtx, cancel := context.WithTimeout(ctx, databaseTimeout)
	err = dao.Open(dbCtx, cfg.MySQL)
	cancel()
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer dao.Close()

	metadataStore, err := store.NewFileStorageBackend(cfg.Playback.Storage.MetadataDir)
	if err != nil {
		return fmt.Errorf("open playback metadata storage: %w", err)
	}
	defer func() {
		if err := metadataStore.Close(); err != nil {
			logrus.WithError(err).Error("close playback metadata storage")
		}
	}()
	h, err := newHandler(cfg, metadataStore)
	if err != nil {
		return fmt.Errorf("create handler: %w", err)
	}
	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.VideoServer.Port),
		Handler:           NewRouter(cfg, h),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logrus.WithField("addr", httpServer.Addr).Info("video-server starting")
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("run server: %w", err)
	case <-ctx.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer shutdownCancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			_ = httpServer.Close()
			return fmt.Errorf("shutdown server: %w", err)
		}
		err := <-errCh
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("run server: %w", err)
		}
		return nil
	}
}
