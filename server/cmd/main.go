package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/silky/apollo/server/internal/agent"
	"github.com/silky/apollo/server/internal/config"
	"github.com/silky/apollo/server/internal/handler"
	"github.com/silky/apollo/server/internal/history"
	"github.com/silky/apollo/server/internal/http/i18n"
	"github.com/silky/apollo/server/internal/logging"
	"github.com/silky/apollo/server/internal/http/respond"
	"github.com/silky/apollo/server/internal/store"
	"github.com/silky/apollo/server/internal/user"
	"github.com/silky/apollo/server/internal/validate"
	"github.com/sirupsen/logrus"
)

func main() {
	flag.Parse()
	logging.Setup()

	cfg, err := config.Load(config.Path)
	if err != nil {
		logrus.WithError(err).Fatal("load config")
	}

	if err := i18n.SetDefault(cfg.I18n.DefaultLang); err != nil {
		logrus.WithError(err).Fatal("setup i18n")
	}

	if err := validate.Setup(); err != nil {
		logrus.WithError(err).Fatal("setup validator")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	db, err := store.Open(ctx, cfg.MySQL)
	cancel()
	if err != nil {
		logrus.WithError(err).Fatal("open database")
	}
	defer store.Close(db)

	agentClient := agent.New(cfg.Agent.URL)

	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(logging.Gin(), gin.Recovery(), respond.I18n(), respond.Errors())

	allowedOrigins := cfg.Server.CORS.AllowedOrigins
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{"http://localhost:5173"}
	}

	r.Use(cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "Accept-Language"},
		ExposeHeaders:    []string{"Content-Length", "Content-Range", "Accept-Ranges"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	h := handler.New(cfg, agentClient,
		user.NewService(user.NewRepo(db)),
		history.NewService(history.NewRepo(db), cfg.Video.Folders),
	)
	h.RegisterRoutes(r)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	logrus.WithField("addr", addr).Info("Apollo server starting")
	if err := r.Run(addr); err != nil {
		logrus.WithError(err).Fatal("run server")
	}
}
