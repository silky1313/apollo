package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/dao"
	"github.com/silky/apollo/server/internal/handler"
	"github.com/silky/apollo/server/internal/http/i18n"
	"github.com/silky/apollo/server/internal/service"
	"github.com/silky/apollo/server/internal/validate"
	"github.com/sirupsen/logrus"
)

const (
	databaseTimeout = 30 * time.Second
	shutdownTimeout = 30 * time.Second
)

func Run(ctx context.Context, configPath string) error {
	setupLogging()

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := i18n.SetDefault(cfg.I18n.DefaultLang); err != nil {
		return fmt.Errorf("setup i18n: %w", err)
	}
	if err := validate.Setup(); err != nil {
		return fmt.Errorf("setup validator: %w", err)
	}

	dbCtx, cancel := context.WithTimeout(ctx, databaseTimeout)
	db, err := dao.Open(dbCtx, cfg.MySQL)
	cancel()
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer dao.Close(db)

	mediaService := service.NewMediaService(cfg.Video.Folders)
	userService := service.NewUserService(dao.NewUserRepository(db))
	historyService := service.NewHistoryService(dao.NewPlaybackRepository(db), mediaService)
	h := handler.New(cfg, userService, historyService, mediaService)

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:           NewRouter(cfg, h),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logrus.WithField("addr", httpServer.Addr).Info("Apollo server starting")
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
