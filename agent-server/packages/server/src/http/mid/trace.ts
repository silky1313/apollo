import type { RequestHandler } from "express";
import { context, SpanStatusCode, trace } from "@opentelemetry/api";

import { logger, runWithTrace } from "../../server/log.js";
import { ensureTraceContext, extractTrace, tracer } from "../../server/telemetry.js";

export function traceRequests(): RequestHandler {
	return (req, res, next) => {
		const extracted = extractTrace(req.headers);
		const parent = ensureTraceContext(extracted);
		const path = requestPath(req);
		const exportSpan = path !== "/health" && path !== "/metrics" && !path.startsWith("/debug/");
		const span = exportSpan ? tracer().startSpan(`${req.method} ${path}`, undefined, parent) : undefined;
		const active = span ? trace.setSpan(parent, span) : parent;
		const traceId = trace.getSpanContext(active)?.traceId ?? "";
		if (traceId) res.setHeader("apollo-trace-id", traceId);

		const started = Date.now();
		res.on("finish", () => {
			runWithTrace(traceId, () => {
				const fields = {
					method: req.method,
					path,
					status: res.statusCode,
					latency: `${Date.now() - started}ms`,
				};
				if (res.statusCode >= 500) logger.error(fields, "request");
				else if (res.statusCode >= 400) logger.warn(fields, "request");
				else logger.info(fields, "request");
			});
			if (!span) return;
			span.setAttribute("http.response.status_code", res.statusCode);
			if (res.statusCode >= 500) span.setStatus({ code: SpanStatusCode.ERROR });
			span.end();
		});

		context.with(active, () => {
			runWithTrace(traceId, () => next());
		});
	};
}

function requestPath(req: { originalUrl?: string; path: string }): string {
	const raw = req.originalUrl || req.path;
	const q = raw.indexOf("?");
	return q === -1 ? raw : raw.slice(0, q);
}
