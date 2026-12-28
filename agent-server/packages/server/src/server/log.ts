import { AsyncLocalStorage } from "node:async_hooks";

import pino from "pino";

const traces = new AsyncLocalStorage<string>();

export const logger = pino({
	base: undefined,
	messageKey: "msg",
	timestamp: pino.stdTimeFunctions.isoTime,
	formatters: {
		level(label) {
			return { level: label };
		},
	},
	mixin() {
		const traceId = traces.getStore();
		if (!traceId) return {};
		return { trace_id: traceId };
	},
});

export function runWithTrace<T>(traceId: string, fn: () => T): T {
	return traces.run(traceId, fn);
}
