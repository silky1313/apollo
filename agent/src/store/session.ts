import { randomUUID } from "node:crypto"
import { appendFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import path from "node:path"

import type { AgentMessage } from "@earendil-works/pi-agent-core"

const sessionVersion = 1

export type VisibleMessage = {
  role: "user" | "assistant"
  content: string
}

export interface Session {
  messages(): AgentMessage[]
  append(message: AgentMessage): void
}

export interface SessionStore {
  load(userId: number, chatId: string): Session
  visibleMessages(userId: number, chatId: string): VisibleMessage[]
  remove(userId: number, chatId: string): void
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

export class SessionFormatError extends Error {}

export class JSONLSessionStore implements SessionStore {
  constructor(private readonly dir: string) {}

  load(userId: number, chatId: string): Session {
    const file = this.file(userId, chatId)
    ensureHeader(file, chatId)
    return new FileSession(file, readEntries(file, chatId))
  }

  visibleMessages(userId: number, chatId: string): VisibleMessage[] {
    const file = this.file(userId, chatId)
    try {
      return visibleMessages(parseEntries(readFileSync(file, "utf8"), chatId))
    } catch (error) {
      if (isCode(error, "ENOENT")) return []
      throw error
    }
  }

  remove(userId: number, chatId: string): void {
    rmSync(this.file(userId, chatId), { force: true })
  }

  file(userId: number, chatId: string): string {
    if (!Number.isSafeInteger(userId) || userId <= 0) throw new RangeError("invalid user id")
    if (!validChatID(chatId)) throw new RangeError("invalid chat id")
    const userDir = path.join(this.dir, String(userId))
    mkdirSync(userDir, { recursive: true })
    return path.join(userDir, `${chatId}.jsonl`)
  }
}

function validChatID(id: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)
}

class FileSession implements Session {
  constructor(
    private readonly filePath: string,
    private readonly entries: MessageLine[],
  ) {}

  messages(): AgentMessage[] {
    return this.entries
      .map((entry) => entry.message)
      .filter((message) => message.role === "user" || message.role === "assistant" || message.role === "toolResult")
  }

  append(message: AgentMessage): void {
    const entry: MessageLine = {
      type: "message",
      id: randomUUID(),
      parentId: this.entries.at(-1)?.id ?? null,
      timestamp: new Date().toISOString(),
      message,
    }
    appendFileSync(this.filePath, JSON.stringify(entry) + "\n", "utf8")
    this.entries.push(entry)
  }
}

function ensureHeader(file: string, chatId: string): void {
  const header: SessionHeader = {
    type: "session",
    version: sessionVersion,
    id: chatId,
    timestamp: new Date().toISOString(),
  }
  try {
    writeFileSync(file, JSON.stringify(header) + "\n", { flag: "wx" })
  } catch (error) {
    if (isCode(error, "EEXIST")) return
    throw error
  }
}

function readEntries(file: string, chatId: string): MessageLine[] {
  return parseEntries(readFileSync(file, "utf8"), chatId)
}

function parseEntries(text: string, chatId: string): MessageLine[] {
  const lines = text.split("\n").filter((line) => line.length > 0)
  if (lines.length === 0) throw new SessionFormatError("missing session header")

  let header: SessionHeader
  try {
    header = JSON.parse(lines[0]) as SessionHeader
  } catch {
    throw new SessionFormatError("invalid session header")
  }
  if (header.type !== "session" || header.version !== sessionVersion || header.id !== chatId) {
    throw new SessionFormatError("session header mismatch")
  }

  const entries: MessageLine[] = []
  for (const line of lines.slice(1)) {
    let entry: MessageLine
    try {
      entry = JSON.parse(line) as MessageLine
    } catch {
      throw new SessionFormatError("invalid session entry")
    }
    if (entry.type !== "message" || typeof entry.id !== "string") {
      throw new SessionFormatError("invalid session entry")
    }
    if (entry.parentId !== (entries.at(-1)?.id ?? null)) {
      throw new SessionFormatError("invalid session chain")
    }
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
    if (content) out.push({ role: message.role, content })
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

function isCode(error: unknown, code: string): boolean {
  return !!error && typeof error === "object" && "code" in error && error.code === code
}
