package server

import (
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

func setupLogging() {
	logrus.SetOutput(os.Stdout)
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true, TimestampFormat: time.DateTime})
}
