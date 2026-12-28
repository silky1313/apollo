import { context, propagation, trace, TraceFlags, type Span, SpanStatusCode } from "@opentelemetry/api";
import { W3CTraceContextPropagator } from "@opentelemetry/core";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-grpc";
import { MySQL2Instrumentation } from "@opentelemetry/instrumentation-mysql2";
import { resourceFromAttributes } from "@opentelemetry/resources";
import { NodeSDK } from "@opentelemetry/sdk-node";

propagation.setGlobalPropagator(new W3CTraceContextPropagator());

let sdk: NodeSDK | undefined;

if (!sdkDisabled()) {
	const service = process.env.OTEL_SERVICE_NAME?.trim() || "agent-server";
	sdk = new NodeSDK({
		resource: resourceFromAttributes({ "service.name": service }),
		traceExporter: new OTLPTraceExporter({
			url: otlpURL(process.env.OTEL_EXPORTER_OTLP_ENDPOINT),
		}),
		instrumentations: [new MySQL2Instrumentation()],
	});
	await sdk.start();
}

export async function stopTelemetry(): Promise<void> {
	if (!sdk) return;
	await sdk.shutdown();
	sdk = undefined;
}

export function tracer() {
	return trace.getTracer("apollo");
}

export function currentSpan(): Span | undefined {
	return trace.getSpan(context.active());
}

export function injectTrace(headers: Record<string, string>): Record<string, string> {
	propagation.inject(context.active(), headers);
	return headers;
}

export function extractTrace(headers: Record<string, string | string[] | undefined>) {
	return propagation.extract(context.active(), headers);
}

export function ensureTraceContext(extracted: ReturnType<typeof extractTrace>) {
	const existing = trace.getSpanContext(extracted);
	if (existing?.traceId && existing.traceId !== "00000000000000000000000000000000") {
		return extracted;
	}
	const spanContext = {
		traceId: randomHex(16),
		spanId: randomHex(8),
		traceFlags: TraceFlags.SAMPLED,
		isRemote: true,
	};
	return trace.setSpanContext(extracted, spanContext);
}

export function markError(span: Span | undefined, error: unknown): void {
	if (!span) return;
	if (error instanceof Error) span.recordException(error);
	span.setStatus({ code: SpanStatusCode.ERROR });
}

function sdkDisabled(): boolean {
	const value = process.env.OTEL_SDK_DISABLED?.trim();
	if (!value) return true;
	return value === "1" || value.toLowerCase() === "true";
}

function otlpURL(endpoint: string | undefined): string | undefined {
	const value = endpoint?.trim();
	if (!value) return undefined;
	if (value.startsWith("http://") || value.startsWith("https://")) return value;
	return `http://${value}`;
}

function randomHex(bytes: number): string {
	const buffer = new Uint8Array(bytes);
	crypto.getRandomValues(buffer);
	return Array.from(buffer, (item) => item.toString(16).padStart(2, "0")).join("");
}
