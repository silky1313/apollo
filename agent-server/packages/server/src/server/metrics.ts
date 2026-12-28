import { collectDefaultMetrics, Registry } from "@prometheus-io/client";

const register = new Registry();
collectDefaultMetrics({ register });

export async function runtimeMetrics(): Promise<string> {
	return register.metrics();
}

export function runtimeMetricsType(): string {
	return register.contentType;
}
