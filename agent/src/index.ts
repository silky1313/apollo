import { createServer, type IncomingMessage, type ServerResponse } from "node:http"

import { streamMovieChat } from "./chat.js"
import { loadConfig, providerReady } from "./config.js"
import { createRuntime, type Runtime } from "./model.js"
import type { Message } from "./types.js"

const bodyLimit = 1 << 20
const cfg = loadConfig()
let runtime: Runtime | undefined

const server = createServer((req, res) => {
  handle(req, res).catch((err) => {
    if (res.headersSent) {
      res.end()
      return
    }
    const status = httpStatus(err) ?? 500
    json(res, status, { error: err instanceof Error ? err.message : String(err) })
  })
})

server.listen(cfg.port, "0.0.0.0", () => {
  console.log(`agent listening on :${cfg.port}`)
})

async function handle(req: IncomingMessage, res: ServerResponse): Promise<void> {
  if (req.method === "GET" && req.url === "/health") {
    json(res, 200, { ok: true })
    return
  }
  if (req.method !== "POST" || req.url !== "/v1/movie/chat") {
    json(res, 404, { error: "not found" })
    return
  }
  if (!providerReady(cfg)) {
    json(res, 500, { error: "AI provider is not configured" })
    return
  }

  const { messages, userId } = await readChat(req)
  const rt = movieRuntime()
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
  await streamMovieChat(rt, cfg, messages, userId, (chunk) => {
    res.write(chunk)
  }, ac.signal)
  res.end()
}

function movieRuntime(): Runtime {
  runtime ??= createRuntime(cfg)
  return runtime
}

async function readChat(req: IncomingMessage): Promise<{ messages: Message[]; userId: number }> {
  let body: { messages?: unknown; userId?: unknown }
  try {
    body = JSON.parse(await readBody(req)) as { messages?: unknown; userId?: unknown }
  } catch (err) {
    if (httpStatus(err)) throw err
    throw httpError(400, "invalid request body")
  }
  if (!Array.isArray(body.messages) || body.messages.length === 0) {
    throw httpError(400, "messages cannot be empty")
  }
  const messages: Message[] = []
  for (const item of body.messages) {
    if (!item || typeof item !== "object") throw httpError(400, "invalid message")
    const role = (item as { role?: unknown }).role
    const content = (item as { content?: unknown }).content
    if ((role !== "user" && role !== "assistant") || typeof content !== "string") {
      throw httpError(400, "invalid message")
    }
    messages.push({ role, content })
  }
  return { messages, userId: readUserID(body.userId) }
}

// userId 由 Go 从登录态填入，用来查这个用户的观影记录。
function readUserID(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value <= 0) {
    throw httpError(400, "userId is required")
  }
  return value
}

function readBody(req: IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = []
    let size = 0
    let settled = false
    const fail = (err: Error) => {
      if (settled) return
      settled = true
      reject(err)
    }
    req.on("data", (chunk: Buffer) => {
      size += chunk.length
      if (size > bodyLimit) {
        fail(httpError(413, "body too large"))
        req.destroy()
        return
      }
      chunks.push(chunk)
    })
    req.on("end", () => {
      if (settled) return
      settled = true
      resolve(Buffer.concat(chunks).toString("utf8"))
    })
    req.on("error", fail)
  })
}

function json(res: ServerResponse, status: number, body: unknown): void {
  res.writeHead(status, { "Content-Type": "application/json" })
  res.end(JSON.stringify(body))
}

function httpError(status: number, error: string): Error {
  return Object.assign(new Error(error), { status })
}

function httpStatus(err: unknown): number | undefined {
  if (!err || typeof err !== "object" || !("status" in err)) return undefined
  const status = (err as { status?: unknown }).status
  return typeof status === "number" ? status : undefined
}
