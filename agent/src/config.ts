export type Config = {
  port: number
  apiKey: string
  baseURL: string
  model: string
}

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const port = Number(env.AGENT_PORT || 3001)
  return {
    port: Number.isInteger(port) && port > 0 ? port : 3001,
    apiKey: env.AI_API_KEY ?? "",
    baseURL: (env.AI_BASE_URL ?? "").replace(/\/$/, ""),
    model: env.AI_MODEL ?? "",
  }
}

export function providerReady(cfg: Config): boolean {
  return cfg.baseURL !== "" && cfg.model !== ""
}
