import { parse } from "cookie"

import type { ServerConfig } from "../config/config.js"
import { ApplicationError } from "./errors.js"

export class AuthService {
  constructor(private readonly config: ServerConfig) {}

  async authenticate(cookieHeader: string | undefined): Promise<number> {
    const token = cookieHeader ? parse(cookieHeader).apollo_token : undefined
    if (!token) throw new ApplicationError("auth.unauthorized")

    let response: Response
    try {
      response = await fetch(`${this.config.url}/internal/auth/verify`, {
        method: "POST",
        headers: {
          Authorization: `Bearer ${this.config.token}`,
          Cookie: `apollo_token=${token}`,
        },
      })
    } catch {
      throw new ApplicationError("agent.unavailable")
    }
    if (response.status === 401) throw new ApplicationError("auth.unauthorized")
    if (!response.ok) throw new ApplicationError("agent.unavailable")

    let body: unknown
    try {
      body = await response.json()
    } catch {
      throw new ApplicationError("agent.unavailable")
    }
    const userId = body && typeof body === "object" ? (body as { userId?: unknown }).userId : undefined
    if (!Number.isSafeInteger(userId) || (userId as number) <= 0) {
      throw new ApplicationError("agent.unavailable")
    }
    return userId as number
  }
}
