package mid

import (
	"github.com/gin-gonic/gin"
	"github.com/silky1313/apollo/video-server/internal/telemetry"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const traceIDHeader = "apollo-trace-id"

// Trace 接上或生成 Trace，响应头回 apollo-trace-id。HLS 分片等请求只建上下文，不导出。
func Trace() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		ctx = telemetry.EnsureTrace(ctx)

		// ctx创建span，如果需要导出trace，则创建span
		export := telemetry.ExportHTTP(c.Request.URL.Path)
		var span trace.Span
		if export {
			ctx, span = telemetry.StartSpan(ctx, c.Request.Method+" "+c.Request.URL.Path)
			span.SetAttributes(
				semconv.HTTPRequestMethodKey.String(c.Request.Method),
				semconv.URLPath(c.Request.URL.Path),
			)
		}

		c.Request = c.Request.WithContext(ctx)
		if id := telemetry.TraceID(ctx); id != "" {
			c.Header(traceIDHeader, id)
		}
		c.Next()

		if span == nil {
			return
		}
		// FullPath是gin的模版path，带:id这种，类似于/api/settings/videos/collections/:id
		route := c.FullPath()
		if route == "" {
			route = c.Request.URL.Path
		}
		span.SetName(c.Request.Method + " " + route)
		span.SetAttributes(semconv.HTTPResponseStatusCode(c.Writer.Status()))
		if c.Writer.Status() >= 500 {
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}
}
