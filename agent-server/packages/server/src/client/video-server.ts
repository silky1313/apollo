import type { VideoServerConfig } from "../config/config.js";
import { injectTrace } from "../server/telemetry.js";

export interface VideoServerClient {
	searchVideos(query: string, limit: number | undefined, signal?: AbortSignal): Promise<string>;
	watchHistory(userId: number, signal?: AbortSignal): Promise<string>;
	getMemories(userId: number, signal?: AbortSignal): Promise<string>;
	saveMemory(userId: number, topic: string, content: string, signal?: AbortSignal): Promise<string>;
	deleteMemory(userId: number, topic: string, signal?: AbortSignal): Promise<string>;
}

type Fetch = typeof fetch;

export class HTTPVideoServerClient implements VideoServerClient {
	constructor(
		private readonly config: VideoServerConfig,
		private readonly request: Fetch = fetch,
	) {}

	searchVideos(query: string, limit: number | undefined, signal?: AbortSignal): Promise<string> {
		const params: Record<string, string> = { query };
		if (limit !== undefined) params.limit = String(limit);
		return this.get("/internal/agent/videos/search", params, signal);
	}

	watchHistory(userId: number, signal?: AbortSignal): Promise<string> {
		return this.get("/internal/agent/video_view_history", { userId: String(userId) }, signal);
	}

	getMemories(userId: number, signal?: AbortSignal): Promise<string> {
		return this.get("/internal/agent/memories", { userId: String(userId) }, signal);
	}

	saveMemory(userId: number, topic: string, content: string, signal?: AbortSignal): Promise<string> {
		return this.post("/internal/agent/memories", { userId, topic, content }, signal);
	}

	deleteMemory(userId: number, topic: string, signal?: AbortSignal): Promise<string> {
		return this.delete("/internal/agent/memories", { userId: String(userId), topic }, signal);
	}

	private async get(path: string, query: Record<string, string>, signal?: AbortSignal): Promise<string> {
		const url = this.endpoint(path);
		for (const [key, value] of Object.entries(query)) url.searchParams.set(key, value);
		const response = await this.request(url, {
			headers: injectTrace({ Authorization: `Bearer ${this.config.token}` }),
			signal,
		});
		return this.read(path, response);
	}

	private async delete(path: string, query: Record<string, string>, signal?: AbortSignal): Promise<string> {
		const url = this.endpoint(path);
		for (const [key, value] of Object.entries(query)) url.searchParams.set(key, value);
		const response = await this.request(url, {
			method: "DELETE",
			headers: injectTrace({ Authorization: `Bearer ${this.config.token}` }),
			signal,
		});
		return this.read(path, response);
	}

	private async post(path: string, payload: unknown, signal?: AbortSignal): Promise<string> {
		const response = await this.request(this.endpoint(path), {
			method: "POST",
			headers: injectTrace({
				Authorization: `Bearer ${this.config.token}`,
				"Content-Type": "application/json",
			}),
			body: JSON.stringify(payload),
			signal,
		});
		return this.read(path, response);
	}

	private endpoint(path: string): URL {
		const base = this.config.url.endsWith("/") ? this.config.url : `${this.config.url}/`;
		return new URL(path, base);
	}

	private async read(path: string, response: Response): Promise<string> {
		const text = await response.text();
		if (!response.ok) throw new Error(`${path} failed (${response.status}): ${text.slice(0, 500)}`);
		return text;
	}
}
