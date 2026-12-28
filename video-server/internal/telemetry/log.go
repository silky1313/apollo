package telemetry

import (
	"os"

	"github.com/sirupsen/logrus"
)

type traceHook struct{}

func (traceHook) Levels() []logrus.Level { return logrus.AllLevels }

func (traceHook) Fire(entry *logrus.Entry) error {
	if entry.Context == nil {
		return nil
	}
	if id := TraceID(entry.Context); id != "" {
		entry.Data["trace_id"] = id
	}
	return nil
}

// SetupLogging 把 stdout 改成 JSON，有请求上下文时带上 trace_id。
func SetupLogging() {
	logrus.SetOutput(os.Stdout)
	logrus.SetFormatter(&logrus.JSONFormatter{
		FieldMap: logrus.FieldMap{
			logrus.FieldKeyMsg: "msg",
		},
	})
	logrus.AddHook(traceHook{})
}
