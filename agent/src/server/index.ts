import express, { type ErrorRequestHandler } from "express"

import { streamMovieChat } from "../agent/chat.js"
import { createRuntime, type Runtime } from "../agent/model.js"
import type { Message } from "../agent/types.js"
import { loadConfig, providerReady } from "./config.js"

const bodyLimit = 1 << 20
const cfg = loadConfig()
let runtime: Runtime | undefined

const app = express()
app.use(express.json({ limit: bodyLimit }))

app.get("/health", (_req, res) => {
  res.json({ ok: true })
})

app.post("/v1/movie/chat", async (req, res) => {
  if (!providerReady(cfg)) throw new HttpError(500, "AI provider is not configured")

  const { messages, userId } = readChat(req.body)
  const ac = new AbortController()
  res.on("close", () => {
    if (!res.writableEnded) ac.abort()
  })
  res.writeHead(200, {
    "Content-Type": "text/event-stream",
    "Cache-Control": "no-cache",
    Connection: "keep-alive",
    "X-Accel-Buffering": "no",
  })
  await streamMovieChat(movieRuntime(), cfg, messages, userId, (chunk) => {
    res.write(chunk)
  }, ac.signal)
  res.end()
})

app.use((_req, res) => {
  res.status(404).json({ error: "not found" })
})

// SSE 已经写出响应头时不能再改成 JSON。
const onError: ErrorRequestHandler = (err, _req, res, next) => {
  if (res.headersSent) {
    next(err)
    return
  }
  const { status, error } = errorBody(err)
  res.status(status).json({ error })
}
app.use(onError)

app.listen(cfg.port, "0.0.0.0", () => {
  console.log(`agent listening on :${cfg.port}`)
})

class HttpError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

const bodyErrorMessage: Record<string, string> = {
  "entity.parse.failed": "invalid request body",
  "entity.too.large": "body too large",
}

function errorBody(err: unknown): { status: number; error: string } {
  if (err instanceof HttpError) return { status: err.status, error: err.message }
  const type = errorType(err)
  if (type && bodyErrorMessage[type]) {
    return { status: type === "entity.too.large" ? 413 : 400, error: bodyErrorMessage[type] }
  }
  return { status: 500, error: err instanceof Error ? err.message : "internal error" }
}

function errorType(err: unknown): string | undefined {
  if (!err || typeof err !== "object" || !("type" in err) || typeof err.type !== "string") return undefined
  return err.type
}

function movieRuntime(): Runtime {
  runtime ??= createRuntime(cfg)
  return runtime
}

function readChat(body: unknown): { messages: Message[]; userId: number } {
  if (!body || typeof body !== "object") throw new HttpError(400, "invalid request body")
  const raw = body as { messages?: unknown; userId?: unknown }
  if (!Array.isArray(raw.messages) || raw.messages.length === 0) {
    throw new HttpError(400, "messages cannot be empty")
  }
  const messages: Message[] = []
  for (const item of raw.messages) {
    if (!item || typeof item !== "object") throw new HttpError(400, "invalid message")
    const role = (item as { role?: unknown }).role
    const content = (item as { content?: unknown }).content
    if ((role !== "user" && role !== "assistant") || typeof content !== "string") {
      throw new HttpError(400, "invalid message")
    }
    messages.push({ role, content })
  }
  return { messages, userId: readUserID(raw.userId) }
}

// userId 由 Go 从登录态填入，用来查这个用户的观影记录。
function readUserID(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value <= 0) {
    throw new HttpError(400, "userId is required")
  }
  return value
}
