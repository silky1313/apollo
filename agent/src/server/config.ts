import type { Config } from "../agent/config.js"

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const port = Number(env.AGENT_PORT || 3001)
  return {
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
}

export function providerReady(cfg: Config): boolean {
  return cfg.ai.baseURL !== "" && cfg.ai.model !== ""
}
