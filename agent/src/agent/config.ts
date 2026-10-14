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
