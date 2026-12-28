import { encode, heap, time } from "@datadog/pprof";

const maxCPUSeconds = 30;
const heapIntervalBytes = 512 * 1024;
const heapStackDepth = 64;

heap.start(heapIntervalBytes, heapStackDepth);

export async function cpuProfile(seconds: number): Promise<Buffer> {
	const duration = Math.min(Math.max(seconds, 1), maxCPUSeconds);
	return encode(await time.profile({ durationMillis: duration * 1000 }));
}

export async function heapProfile(): Promise<Buffer> {
	return encode(heap.profile());
}
