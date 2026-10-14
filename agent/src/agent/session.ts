import { randomUUID } from "node:crypto"
import { appendFile, mkdir, open, readFile, realpath, rm } from "node:fs/promises"
import path from "node:path"

import type { AgentMessage } from "@earendil-works/pi-agent-core"

import { HttpError } from "./http.js"

const sessionVersion = 1

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

export function validChatID(id: string): boolean {
  return uuidPattern.test(id)
}

export type VisibleMessage = {
  role: "user" | "assistant"
  content: string
}

type SessionHeader = {
  type: "session"
  version: number
  id: string
  timestamp: string
}

type MessageLine = {
  type: "message"
  id: string
  parentId: string | null
  timestamp: string
  message: AgentMessage
}

const running = new Set<string>()
const tails = new Map<string, Promise<void>>()

function turnKey(userId: number, chatId: string): string {
  return `${userId}/${chatId}`
}

// 同一 chatId 同时只跑一轮；文件读写另排队，避免读到写了一半的行。
export function claimTurn(userId: number, chatId: string): () => void {
  const key = turnKey(userId, chatId)
  if (running.has(key)) throw new HttpError(409, "chat is busy")
  running.add(key)
  return () => {
    running.delete(key)
  }
}

function exclusive<T>(key: string, fn: () => Promise<T>): Promise<T> {
  const prev = tails.get(key) ?? Promise.resolve()
  let release!: () => void
  const gate = new Promise<void>((resolve) => {
    release = resolve
  })
  const tail = prev.then(() => gate)
  tails.set(key, tail)
  return prev.then(fn).finally(() => {
    release()
    void tail.then(() => {
      if (tails.get(key) === tail) tails.delete(key)
    })
  })
}

export async function loadSession(dir: string, userId: number, chatId: string): Promise<Session> {
  const file = await sessionFile(dir, userId, chatId)
  const key = turnKey(userId, chatId)
  return exclusive(key, async () => {
    await ensureHeader(file, chatId)
    return new Session(file, key, await readEntries(file, chatId))
  })
}

export async function readVisibleMessages(dir: string, userId: number, chatId: string): Promise<VisibleMessage[]> {
  const file = await sessionFile(dir, userId, chatId)
  return exclusive(turnKey(userId, chatId), async () => {
    let text: string
    try {
      text = await readFile(file, "utf8")
    } catch (err) {
      if (isCode(err, "ENOENT")) return []
      throw err
    }
    return visibleMessages(await parseEntries(text, chatId))
  })
}

export async function deleteSession(dir: string, userId: number, chatId: string): Promise<void> {
  const key = turnKey(userId, chatId)
  if (running.has(key)) throw new HttpError(409, "chat is busy")
  const file = await sessionFile(dir, userId, chatId)
  await exclusive(key, async () => {
    if (running.has(key)) throw new HttpError(409, "chat is busy")
    await rm(file, { force: true })
  })
}

class Session {
  constructor(
    private file: string,
    private key: string,
    private entries: MessageLine[],
  ) {}

  messages(): AgentMessage[] {
    return this.entries
      .map((entry) => entry.message)
      .filter((message) => message.role === "user" || message.role === "assistant" || message.role === "toolResult")
  }

  async append(message: AgentMessage): Promise<void> {
    await exclusive(this.key, async () => {
      const entry: MessageLine = {
        type: "message",
        id: randomUUID(),
        parentId: this.entries.at(-1)?.id ?? null,
        timestamp: new Date().toISOString(),
        message,
      }
      await appendFile(this.file, JSON.stringify(entry) + "\n", "utf8")
      this.entries.push(entry)
    })
  }
}

// 跟到真实路径，避免 SESSION_DIR 下的符号链接把会话写到目录外。
export async function sessionFile(dir: string, userId: number, chatId: string): Promise<string> {
  if (!Number.isSafeInteger(userId) || userId <= 0) throw new HttpError(400, "userId is required")
  if (!validChatID(chatId)) throw new HttpError(400, "invalid chat id")
  await mkdir(dir, { recursive: true })
  const root = await realpath(dir)
  const userDir = path.resolve(root, String(userId))
  await mkdir(userDir, { recursive: true })
  const realUser = await realpath(userDir)
  const rel = path.relative(root, realUser)
  if (rel === ".." || rel.startsWith(`..${path.sep}`) || path.isAbsolute(rel)) {
    throw new HttpError(400, "invalid session path")
  }
  return path.join(realUser, `${chatId}.jsonl`)
}

async function ensureHeader(file: string, chatId: string): Promise<void> {
  let fh
  try {
    fh = await open(file, "wx")
  } catch (err) {
    if (isCode(err, "EEXIST")) return
    throw err
  }
  try {
    const header: SessionHeader = {
      type: "session",
      version: sessionVersion,
      id: chatId,
      timestamp: new Date().toISOString(),
    }
    await fh.writeFile(JSON.stringify(header) + "\n")
  } finally {
    await fh.close()
  }
}

async function readEntries(file: string, chatId: string): Promise<MessageLine[]> {
  return parseEntries(await readFile(file, "utf8"), chatId)
}

async function parseEntries(text: string, chatId: string): Promise<MessageLine[]> {
  const lines = text.split("\n").filter((line) => line.length > 0)
  if (lines.length === 0) throw new HttpError(400, "invalid session")
  let header: SessionHeader
  try {
    header = JSON.parse(lines[0]) as SessionHeader
  } catch {
    throw new HttpError(400, "invalid session")
  }
  if (header.type !== "session" || header.version !== sessionVersion || header.id !== chatId) {
    throw new HttpError(400, "invalid session")
  }
  const entries: MessageLine[] = []
  for (const line of lines.slice(1)) {
    let entry: MessageLine
    try {
      entry = JSON.parse(line) as MessageLine
    } catch {
      throw new HttpError(400, "invalid session")
    }
    if (entry.type !== "message" || typeof entry.id !== "string") throw new HttpError(400, "invalid session")
    const parentId = entries.at(-1)?.id ?? null
    if (entry.parentId !== parentId) throw new HttpError(400, "invalid session")
    entries.push(entry)
  }
  return entries
}

function visibleMessages(entries: MessageLine[]): VisibleMessage[] {
  const out: VisibleMessage[] = []
  for (const entry of entries) {
    const message = entry.message
    if (!message || (message.role !== "user" && message.role !== "assistant")) continue
    const content = textOf(message.content)
    if (!content) continue
    out.push({ role: message.role, content })
  }
  return out
}

function textOf(content: unknown): string {
  if (typeof content === "string") return content
  if (!Array.isArray(content)) return ""
  return content
    .map((part) => {
      if (!part || typeof part !== "object") return ""
      const block = part as { type?: unknown; text?: unknown }
      return block.type === "text" && typeof block.text === "string" ? block.text : ""
    })
    .join("")
}

function isCode(err: unknown, code: string): boolean {
  return !!err && typeof err === "object" && "code" in err && err.code === code
}
