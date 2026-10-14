import express, { type ErrorRequestHandler } from "express"

import { streamMovieChat } from "../agent/chat.js"
import { HttpError } from "../agent/http.js"
import { createRuntime, type Runtime } from "../agent/model.js"
import { claimTurn, deleteSession, readVisibleMessages, validChatID } from "../agent/session.js"
import { errorEvent } from "../agent/sse.js"
import { loadConfig, providerReady } from "./config.js"

const bodyLimit = 1 << 20
const cfg = loadConfig()
let runtime: Runtime | undefined

const app = express()
app.use(express.json({ limit: bodyLimit }))

app.get("/health", (_req, res) => {
  res.json({ ok: true })
})

app.post("/v1/movie/chats/:id/messages", async (req, res) => {
  if (!providerReady(cfg)) throw new HttpError(500, "AI provider is not configured")
  const chatId = readChatID(req.params.id)
  const { userId, content } = readSend(req.body)
  const release = claimTurn(userId, chatId)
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
  try {
    await streamMovieChat(movieRuntime(), cfg, chatId, userId, content, (chunk) => {
      res.write(chunk)
    }, ac.signal)
  } catch (err) {
    if (!ac.signal.aborted && !res.writableEnded) {
      res.write(errorEvent(err instanceof Error ? err.message : String(err)))
    }
  } finally {
    release()
  }
  res.end()
})

app.get("/v1/movie/chats/:id/messages", async (req, res) => {
  const chatId = readChatID(req.params.id)
  const userId = readUserID(req.query.userId)
  res.json(await readVisibleMessages(cfg.session.dir, userId, chatId))
})

app.delete("/v1/movie/chats/:id", async (req, res) => {
  const chatId = readChatID(req.params.id)
  const userId = readUserID(req.query.userId)
  await deleteSession(cfg.session.dir, userId, chatId)
  res.status(204).end()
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

function readChatID(value: string | string[]): string {
  const id = Array.isArray(value) ? value[0] : value
  if (!validChatID(id)) throw new HttpError(400, "invalid chat id")
  return id
}

function readSend(body: unknown): { userId: number; content: string } {
  if (!body || typeof body !== "object") throw new HttpError(400, "invalid request body")
  const content = (body as { content?: unknown }).content
  if (typeof content !== "string" || content.trim() === "") throw new HttpError(400, "content is required")
  return { userId: readUserID((body as { userId?: unknown }).userId), content: content.trim() }
}

// userId 由 Go 从登录态填入，用来定位会话文件和观影记录。
function readUserID(value: unknown): number {
  const raw = Array.isArray(value) ? value[0] : value
  const userId = typeof raw === "number" ? raw : typeof raw === "string" ? Number(raw) : Number.NaN
  if (!Number.isSafeInteger(userId) || userId <= 0) throw new HttpError(400, "userId is required")
  return userId
}
