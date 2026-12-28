package gorm

import (
	"github.com/silky1313/apollo/video-server/internal/telemetry"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

const spanKey = "apollo:otel-span"

func registerTrace(db *gorm.DB) {
	cb := db.Callback()
	_ = cb.Create().Before("gorm:create").Register("apollo:trace-before", beforeTrace("INSERT"))
	_ = cb.Create().After("gorm:create").Register("apollo:trace-after", afterTrace)
	_ = cb.Query().Before("gorm:query").Register("apollo:trace-before", beforeTrace("SELECT"))
	_ = cb.Query().After("gorm:query").Register("apollo:trace-after", afterTrace)
	_ = cb.Update().Before("gorm:update").Register("apollo:trace-before", beforeTrace("UPDATE"))
	_ = cb.Update().After("gorm:update").Register("apollo:trace-after", afterTrace)
	_ = cb.Delete().Before("gorm:delete").Register("apollo:trace-before", beforeTrace("DELETE"))
	_ = cb.Delete().After("gorm:delete").Register("apollo:trace-after", afterTrace)
	_ = cb.Row().Before("gorm:row").Register("apollo:trace-before", beforeTrace("ROW"))
	_ = cb.Row().After("gorm:row").Register("apollo:trace-after", afterTrace)
	_ = cb.Raw().Before("gorm:raw").Register("apollo:trace-before", beforeTrace("RAW"))
	_ = cb.Raw().After("gorm:raw").Register("apollo:trace-after", afterTrace)
}

func beforeTrace(op string) func(*gorm.DB) {
	return func(tx *gorm.DB) {
		if tx.Statement == nil || tx.Statement.Context == nil {
			return
		}
		ctx, span := telemetry.StartSpan(tx.Statement.Context, "mysql "+op)
		tx.Statement.Context = ctx
		tx.InstanceSet(spanKey, span)
	}
}

func afterTrace(tx *gorm.DB) {
	value, ok := tx.InstanceGet(spanKey)
	if !ok {
		return
	}
	span, ok := value.(trace.Span)
	if !ok {
		return
	}
	if tx.Error != nil && tx.Error != gorm.ErrRecordNotFound {
		span.RecordError(tx.Error)
		span.SetStatus(codes.Error, tx.Error.Error())
	}
	span.End()
}
