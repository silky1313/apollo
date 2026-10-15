import express, {
  type ErrorRequestHandler,
  type Request,
  type RequestHandler,
} from "express"

import { streamMovieChat } from "../agent/chat.js"
import { HttpError } from "../agent/http.js"
import { createRuntime, type Runtime } from "../agent/model.js"
import { claimTurn, readVisibleMessages, removeSession, validChatID } from "../agent/session.js"
import { errorEvent } from "../agent/sse.js"
import type { AuthVerifier } from "../auth/client.js"
import type { Chats } from "../chat/repository.js"
import type { Config } from "../config/config.js"

const bodyLimit = 1 << 20

export type ChatStream = (
  chatId: string,
  userId: number,
  content: string,
  write: (chunk: string) => void,
  signal: AbortSignal,
) => Promise<void>

type AppDependencies = {
  config: Config
  auth: AuthVerifier
  chats: Chats
  stream?: ChatStream
  logError?: (message: string, error: unknown) => void
}

export function createApp(deps: AppDependencies): express.Express {
  const app = express()
  const stream = deps.stream ?? defaultStream(deps.config)
  const logError = deps.logError ?? ((message, error) => console.error(message, error))

  app.use(express.json({ limit: bodyLimit }))
  app.get("/health", (_req, res) => {
    res.json({ ok: true })
  })

  const chats = express.Router()
  chats.use(authenticate(deps.auth))

  chats.post("/", async (_req, res) => {
    const id = await deps.chats.create(userID(res.locals.userId))
    res.json({ id })
  })

  chats.get("/", async (_req, res) => {
    res.json(await deps.chats.list(userID(res.locals.userId)))
  })

  chats.get("/:id", async (req, res) => {
    const chatId = readChatID(req.params.id)
    const userId = userID(res.locals.userId)
    await deps.chats.assertOwned(userId, chatId)
    res.json(readVisibleMessages(deps.config.session.dir, userId, chatId))
  })

  chats.delete("/:id", async (req, res) => {
    const chatId = readChatID(req.params.id)
    const userId = userID(res.locals.userId)
    const release = claimTurn(userId, chatId)
    try {
      await deps.chats.delete(userId, chatId)
      try {
        removeSession(deps.config.session.dir, userId, chatId)
      } catch (error) {
        logError(`failed to delete session ${userId}/${chatId}`, error)
      }
    } finally {
      release()
    }
    res.status(204).end()
  })

  chats.post("/:id/messages", async (req, res) => {
    const chatId = readChatID(req.params.id)
    const content = readContent(req.body)
    const userId = userID(res.locals.userId)
    const release = claimTurn(userId, chatId)
    const abort = new AbortController()
    try {
      await deps.chats.assertOwned(userId, chatId)
      await deps.chats.setInitialTitle(userId, chatId, content)
      res.on("close", () => {
        if (!res.writableEnded) abort.abort()
      })
      res.writeHead(200, {
        "Content-Type": "text/event-stream",
        "Cache-Control": "no-cache",
        Connection: "keep-alive",
        "X-Accel-Buffering": "no",
      })
      try {
        await stream(chatId, userId, content, (chunk) => res.write(chunk), abort.signal)
        if (!abort.signal.aborted) {
          try {
            await deps.chats.touch(userId, chatId)
          } catch (error) {
            logError(`failed to touch chat ${userId}/${chatId}`, error)
          }
        }
      } catch (error) {
        if (!abort.signal.aborted && !res.writableEnded) {
          res.write(errorEvent(error instanceof Error ? error.message : String(error)))
        }
      }
      res.end()
    } finally {
      release()
    }
  })

  app.use("/api/agent/chats", chats)
  app.use((_req, res) => {
    const payload = localizedError("common.route_not_found", languageOf(_req))
    res.status(404).json({ code: "common.route_not_found", error: payload })
  })

  const onError: ErrorRequestHandler = (error, req, res, next) => {
    if (res.headersSent) {
      next(error)
      return
    }
    const normalized = normalizeError(error)
    res.status(normalized.status).json({
      code: normalized.code,
      error: localizedError(normalized.message, languageOf(req)),
    })
  }
  app.use(onError)
  return app
}

function authenticate(auth: AuthVerifier): RequestHandler {
  return async (req, res, next) => {
    try {
      res.locals.userId = await auth.verify(req.headers.cookie)
      next()
    } catch (error) {
      next(error)
    }
  }
}

function defaultStream(config: Config): ChatStream {
  let runtime: Runtime | undefined
  return (chatId, userId, content, write, signal) => {
    runtime ??= createRuntime(config)
    return streamMovieChat(runtime, config, chatId, userId, content, write, signal)
  }
}

function readChatID(value: string | string[]): string {
  const id = Array.isArray(value) ? value[0] : value
  if (!validChatID(id)) throw new HttpError(404, "chat.not_found")
  return id
}

function readContent(body: unknown): string {
  if (!body || typeof body !== "object") throw new HttpError(400, "common.invalid_body")
  const content = (body as { content?: unknown }).content
  if (content === undefined) throw new HttpError(400, "common.invalid_params", "content.required")
  if (typeof content !== "string" || content.trim() === "") {
    throw new HttpError(400, "common.invalid_params")
  }
  return content.trim()
}

function userID(value: unknown): number {
  if (!Number.isSafeInteger(value) || (value as number) <= 0) throw new HttpError(401, "auth.unauthorized")
  return value as number
}

function normalizeError(error: unknown): { status: number; code: string; message: string } {
  if (error instanceof HttpError) {
    return { status: error.status, code: error.code, message: error.message }
  }
  const type = errorType(error)
  if (type === "entity.parse.failed" || type === "entity.too.large") {
    return { status: 400, code: "common.invalid_body", message: "common.invalid_body" }
  }
  return { status: 500, code: "common.internal", message: "common.internal" }
}

function errorType(error: unknown): string | undefined {
  if (!error || typeof error !== "object" || !("type" in error) || typeof error.type !== "string") return undefined
  return error.type
}

type Language = "en" | "zh"

function languageOf(req: Request): Language {
  const values = [req.query.lang, req.headers["accept-language"]]
  for (const value of values) {
    const raw = Array.isArray(value) ? value[0] : value
    if (typeof raw !== "string" || raw.trim() === "") continue
    return raw.trim().toLowerCase().startsWith("en") ? "en" : "zh"
  }
  return "zh"
}

const messages: Record<Language, Record<string, string>> = {
  zh: {
    "common.internal": "服务器内部错误，请稍后重试",
    "common.invalid_body": "请求格式错误",
    "common.invalid_params": "请求参数不合法",
    "common.route_not_found": "接口不存在",
    "content.required": "内容为必填字段",
    "auth.unauthorized": "请先登录",
    "agent.unavailable": "AI 服务暂时不可用，请稍后重试",
    "chat.not_found": "对话不存在",
    "chat.busy": "这条对话正在回复",
  },
  en: {
    "common.internal": "Internal server error, please try again later",
    "common.invalid_body": "Malformed request",
    "common.invalid_params": "Invalid request parameters",
    "common.route_not_found": "Route not found",
    "content.required": "Content is required",
    "auth.unauthorized": "Please sign in first",
    "agent.unavailable": "AI service is temporarily unavailable, please try again later",
    "chat.not_found": "Chat not found",
    "chat.busy": "This chat is still replying",
  },
}

function localizedError(key: string, language: Language): string {
  return messages[language][key] ?? messages[language]["common.internal"]
}
