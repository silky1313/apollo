export type AIConfig = {
  apiKey: string
  baseURL: string
  model: string
}

export type ServerConfig = {
  url: string
  token: string
}

export type SessionConfig = {
  dir: string
}

export type Config = {
  port: number
  ai: AIConfig
  server: ServerConfig
  session: SessionConfig
}

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const port = Number(env.AGENT_PORT || 3001)
  const cfg: Config = {
    port: Number.isInteger(port) && port > 0 ? port : 3001,
    ai: {
      apiKey: env.AI_API_KEY ?? "",
      baseURL: (env.AI_BASE_URL ?? "").replace(/\/$/, ""),
      model: env.AI_MODEL ?? "",
    },
    server: {
      url: (env.AGENT_SERVER_URL ?? "").replace(/\/$/, ""),
      token: env.AGENT_INTERNAL_TOKEN ?? "",
    },
    session: {
      dir: env.SESSION_DIR?.trim() || "./data/sessions",
    },
  }
  // 本地兼容接口可以不带 key。
  if (cfg.ai.baseURL === "") throw new Error("AI_BASE_URL is not set")
  if (cfg.ai.model === "") throw new Error("AI_MODEL is not set")
  return cfg
}
