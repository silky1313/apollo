package main

import (
	"context"
	"flag"
	"os/signal"
	"syscall"

	"github.com/silky1313/apollo/video-server/internal/config"
	"github.com/silky1313/apollo/video-server/internal/server"
	"github.com/sirupsen/logrus"
)

func main() {
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, config.Path); err != nil {
		logrus.WithError(err).Fatal("video-server stopped")
	}
}
