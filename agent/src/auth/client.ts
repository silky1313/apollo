import type { ServerConfig } from "../config/config.js"
import { HttpError } from "../agent/http.js"

export interface AuthVerifier {
  verify(cookieHeader: string | undefined): Promise<number>
}

type Fetch = typeof fetch

export class ServerAuthVerifier implements AuthVerifier {
  constructor(
    private readonly config: ServerConfig,
    private readonly request: Fetch = fetch,
  ) {}

  async verify(cookieHeader: string | undefined): Promise<number> {
    const token = cookieValue(cookieHeader, "apollo_token")
    if (!token) throw new HttpError(401, "auth.unauthorized")

    let response: Response
    try {
      response = await this.request(`${this.config.url}/internal/auth/verify`, {
        method: "POST",
        headers: {
          Authorization: `Bearer ${this.config.token}`,
          Cookie: `apollo_token=${token}`,
        },
      })
    } catch {
      throw new HttpError(503, "agent.unavailable")
    }
    if (response.status === 401) throw new HttpError(401, "auth.unauthorized")
    if (!response.ok) throw new HttpError(503, "agent.unavailable")

    let body: unknown
    try {
      body = await response.json()
    } catch {
      throw new HttpError(503, "agent.unavailable")
    }
    const userId = body && typeof body === "object" ? (body as { userId?: unknown }).userId : undefined
    if (!Number.isSafeInteger(userId) || (userId as number) <= 0) {
      throw new HttpError(503, "agent.unavailable")
    }
    return userId as number
  }
}

function cookieValue(header: string | undefined, name: string): string | undefined {
  if (!header) return undefined
  for (const part of header.split(";")) {
    const separator = part.indexOf("=")
    if (separator < 0 || part.slice(0, separator).trim() !== name) continue
    return part.slice(separator + 1).trim() || undefined
  }
  return undefined
}
