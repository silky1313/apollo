import { randomUUID } from "node:crypto"
import { appendFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import path from "node:path"

import type { AgentMessage } from "@earendil-works/pi-agent-core"

const sessionVersion = 1

export interface Session {
  messages(): AgentMessage[]
  append(message: AgentMessage): void
}

export interface SessionStore {
  get(userId: number, chatId: string): Session | undefined
  create(userId: number, chatId: string): Session
  delete(userId: number, chatId: string): void
}

type SessionHeader = {
  type: "session"
  version: number
  id: string
  timestamp: string
}

type SessionEntry = {
  type: "message"
  id: string
  parentId: string | null
  timestamp: string
  message: AgentMessage
}

export type FileEntry = SessionHeader | SessionEntry

export class SessionFormatError extends Error {}

export class JSONLSessionStore implements SessionStore {
  constructor(private readonly dir: string) {}

  get(userId: number, chatId: string): Session | undefined {
    const file = this.file(userId, chatId)
    try {
      return FileSession.open(file, chatId)
    } catch (error) {
      if (isCode(error, "ENOENT")) return undefined
      throw error
    }
  }

  create(userId: number, chatId: string): Session {
    const file = this.file(userId, chatId)
    mkdirSync(path.dirname(file), { recursive: true })
    return FileSession.create(file, chatId)
  }

  delete(userId: number, chatId: string): void {
    rmSync(this.file(userId, chatId), { force: true })
  }

  file(userId: number, chatId: string): string {
    if (!Number.isSafeInteger(userId) || userId <= 0) throw new RangeError("invalid user id")
    if (!validChatID(chatId)) throw new RangeError("invalid chat id")
    return path.join(this.dir, String(userId), `${chatId}.jsonl`)
  }
}

// 限制为 UUID 的 8-4-4-4-12 十六进制格式，避免 chatId 造成路径穿越。
function validChatID(id: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)
}

class FileSession implements Session {
  static open(filePath: string, chatId: string): FileSession {
    return new FileSession(filePath, FileSession.parseEntries(readFileSync(filePath, "utf8"), chatId))
  }

  static create(filePath: string, chatId: string): FileSession {
    const header: SessionHeader = {
      type: "session",
      version: sessionVersion,
      id: chatId,
      timestamp: new Date().toISOString(),
    }
    writeFileSync(filePath, JSON.stringify(header) + "\n", { flag: "wx" })
    return new FileSession(filePath, [header])
  }

  private constructor(
    private readonly filePath: string,
    private readonly entries: FileEntry[],
  ) {}

  messages(): AgentMessage[] {
    return this.entries
      .filter((entry): entry is SessionEntry => entry.type === "message")
      .map((entry) => entry.message)
      .filter((message) => message.role === "user" || message.role === "assistant" || message.role === "toolResult")
  }

  append(message: AgentMessage): void {
    const parent = this.entries.at(-1)
    const entry: SessionEntry = {
      type: "message",
      id: randomUUID(),
      parentId: parent?.type === "message" ? parent.id : null,
      timestamp: new Date().toISOString(),
      message,
    }
    appendFileSync(this.filePath, JSON.stringify(entry) + "\n", "utf8")
    this.entries.push(entry)
  }

  private static parseEntries(text: string, chatId: string): FileEntry[] {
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

    const entries: FileEntry[] = [header]
    for (const line of lines.slice(1)) {
      let entry: SessionEntry
      try {
        entry = JSON.parse(line) as SessionEntry
      } catch {
        throw new SessionFormatError("invalid session entry")
      }
      if (entry.type !== "message" || typeof entry.id !== "string") {
        throw new SessionFormatError("invalid session entry")
      }
      const parent = entries.at(-1)
      if (entry.parentId !== (parent?.type === "message" ? parent.id : null)) {
        throw new SessionFormatError("invalid session chain")
      }
      entries.push(entry)
    }
    return entries
  }
}

function isCode(error: unknown, code: string): boolean {
  return !!error && typeof error === "object" && "code" in error && error.code === code
}
