import type { ServerConfig } from "../config/config.js"

export interface MainServerClient {
  searchVideos(query: string, limit: number | undefined, signal?: AbortSignal): Promise<string>
  watchHistory(userId: number, signal?: AbortSignal): Promise<string>
}

type Fetch = typeof fetch

export class HTTPMainServerClient implements MainServerClient {
  constructor(
    private readonly config: ServerConfig,
    private readonly request: Fetch = fetch,
  ) {}

  searchVideos(query: string, limit: number | undefined, signal?: AbortSignal): Promise<string> {
    const params: Record<string, string> = { query }
    if (limit !== undefined) params.limit = String(limit)
    return this.get("/internal/agent/videos/search", params, signal)
  }

  watchHistory(userId: number, signal?: AbortSignal): Promise<string> {
    return this.get("/internal/agent/history", { userId: String(userId) }, signal)
  }

  private async get(
    path: string,
    query: Record<string, string>,
    signal?: AbortSignal,
  ): Promise<string> {
    const url = new URL(path, this.config.url.endsWith("/") ? this.config.url : `${this.config.url}/`)
    for (const [key, value] of Object.entries(query)) url.searchParams.set(key, value)
    const response = await this.request(url, {
      headers: { Authorization: `Bearer ${this.config.token}` },
      signal,
    })
    const text = await response.text()
    if (!response.ok) throw new Error(`${path} failed (${response.status}): ${text.slice(0, 500)}`)
    return text
  }
}
