package telemetry

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "apollo"

// ShutdownTimeout 给进程退出时刷 Trace 留一点时间。
const ShutdownTimeout = 5 * time.Second

var tracer = otel.Tracer(tracerName)

func init() {
	otel.SetTextMapPropagator(propagation.TraceContext{})
}

// Start 按 OTEL 环境变量初始化导出。未打开 SDK 时仍传播 Trace，只是不往外送。
func Start(ctx context.Context) (func(context.Context) error, error) {
	if sdkDisabled() {
		return func(context.Context) error { return nil }, nil
	}

	opts := []otlptracegrpc.Option{otlptracegrpc.WithInsecure()}
	if endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")); endpoint != "" {
		opts = append(opts, otlptracegrpc.WithEndpoint(stripEndpoint(endpoint)))
	}
	exporter, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, err
	}

	service := strings.TrimSpace(os.Getenv("OTEL_SERVICE_NAME"))
	if service == "" {
		service = "video-server"
	}
	res, err := resource.New(ctx, resource.WithAttributes(semconv.ServiceName(service)))
	if err != nil {
		_ = exporter.Shutdown(ctx)
		return nil, err
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)
	otel.SetTracerProvider(provider)
	tracer = provider.Tracer(tracerName)
	return provider.Shutdown, nil
}

func sdkDisabled() bool {
	v := strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED"))
	if v == "" {
		return true
	}
	return strings.EqualFold(v, "true") || v == "1"
}

func stripEndpoint(endpoint string) string {
	endpoint = strings.TrimPrefix(endpoint, "http://")
	endpoint = strings.TrimPrefix(endpoint, "https://")
	return endpoint
}

// StartSpan 在当前 Trace 下建内部 span。
func StartSpan(ctx context.Context, name string) (context.Context, trace.Span) {
	return tracer.Start(ctx, name)
}

// TraceID 返回当前上下文的 trace id。没有 Trace 时为空。
func TraceID(ctx context.Context) string {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.HasTraceID() {
		return ""
	}
	return sc.TraceID().String()
}

// EnsureTrace 接上上游 traceparent；没有则生成一条。
func EnsureTrace(ctx context.Context) context.Context {
	if trace.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	return trace.ContextWithRemoteSpanContext(ctx, newSpanContext())
}

func newSpanContext() trace.SpanContext {
	var tid trace.TraceID
	var sid trace.SpanID
	_, _ = rand.Read(tid[:])
	_, _ = rand.Read(sid[:])
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})
}

// ExportHTTP 判断这条 HTTP 请求要不要写入 Tempo。
func ExportHTTP(path string) bool {
	if path == "/health" || path == "/metrics" || strings.HasPrefix(path, "/debug/pprof") {
		return false
	}
	if strings.HasPrefix(path, "/api/videos/playback/subtitle/") || strings.HasPrefix(path, "/api/videos/playback/attachment/") {
		return false
	}
	return !isPlaybackSegment(path)
}

func isPlaybackSegment(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// api/videos/playback/:video/:quality/:chunk
	if len(parts) == 6 && parts[0] == "api" && parts[1] == "videos" && parts[2] == "playback" && parts[5] != "index.m3u8" {
		return true
	}
	// api/videos/playback/audio/:audio/:quality/:chunk
	if len(parts) == 7 && parts[0] == "api" && parts[1] == "videos" && parts[2] == "playback" && parts[3] == "audio" && parts[6] != "index.m3u8" {
		return true
	}
	return false
}
