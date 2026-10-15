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

export type MySQLConfig = {
  host: string
  port: number
  database: string
  user: string
  password: string
}

export type Config = {
  port: number
  ai: AIConfig
  server: ServerConfig
  session: SessionConfig
  mysql: MySQLConfig
}

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const port = Number(env.AGENT_PORT || 3001)
  const mysqlPort = Number(env.MYSQL_PORT || 3306)
  const config: Config = {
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
    mysql: {
      host: env.MYSQL_HOST?.trim() ?? "",
      port: Number.isInteger(mysqlPort) && mysqlPort > 0 ? mysqlPort : 3306,
      database: env.MYSQL_DATABASE?.trim() ?? "",
      user: env.MYSQL_USER?.trim() ?? "",
      password: env.MYSQL_PASSWORD ?? "",
    },
  }
  if (config.ai.baseURL === "") throw new Error("AI_BASE_URL is not set")
  if (config.ai.model === "") throw new Error("AI_MODEL is not set")
  if (config.server.url === "") throw new Error("AGENT_SERVER_URL is not set")
  if (config.server.token === "") throw new Error("AGENT_INTERNAL_TOKEN is not set")
  if (config.mysql.host === "") throw new Error("MYSQL_HOST is not set")
  if (config.mysql.database === "") throw new Error("MYSQL_DATABASE is not set")
  if (config.mysql.user === "") throw new Error("MYSQL_USER is not set")
  return config
}
