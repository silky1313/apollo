import { appendFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import path from "node:path"

import type { AgentMessage } from "@earendil-works/pi-agent-core"

const sessionVersion = 2

type SessionHeader = {
  type: "session"
  version: number
  id: string
  timestamp: string
}

type MessageEntry = {
  type: "message"
  timestamp: string
  message: AgentMessage
}

type FileEntry = SessionHeader | MessageEntry

export class SessionFormatError extends Error {
  constructor(message: string) {
    super(message)
    this.name = "SessionFormatError"
  }
}

export class SessionManager {
  static create(dir: string, userId: number, chatId: string): SessionManager {
    const filePath = sessionFile(dir, userId, chatId)
    const header: SessionHeader = {
      type: "session",
      version: sessionVersion,
      id: chatId,
      timestamp: new Date().toISOString(),
    }
    mkdirSync(path.dirname(filePath), { recursive: true })
    writeFileSync(filePath, `${JSON.stringify(header)}\n`, { encoding: "utf8", flag: "wx" })
    return new SessionManager(filePath, [header])
  }

  static open(dir: string, userId: number, chatId: string): SessionManager | undefined {
    const filePath = sessionFile(dir, userId, chatId)
    let text: string
    try {
      text = readFileSync(filePath, "utf8")
    } catch (error) {
      if (isCode(error, "ENOENT")) return undefined
      throw error
    }
    return new SessionManager(filePath, parseEntries(text, chatId))
  }

  static delete(dir: string, userId: number, chatId: string): void {
    rmSync(sessionFile(dir, userId, chatId), { force: true })
  }

  private constructor(
    private readonly filePath: string,
    private readonly fileEntries: FileEntry[],
  ) {}

  messages(): AgentMessage[] {
    return this.fileEntries
      .filter((entry): entry is MessageEntry => entry.type === "message")
      .map((entry) => entry.message)
  }

  appendMessage(message: AgentMessage): void {
    const entry: MessageEntry = {
      type: "message",
      timestamp: new Date().toISOString(),
      message,
    }
    appendFileSync(this.filePath, `${JSON.stringify(entry)}\n`, "utf8")
    this.fileEntries.push(entry)
  }
}

function sessionFile(dir: string, userId: number, chatId: string): string {
  if (!Number.isSafeInteger(userId) || userId <= 0) throw new RangeError("invalid user id")
  if (!isUUID(chatId)) throw new RangeError("invalid chat id")
  return path.join(dir, String(userId), `${chatId}.jsonl`)
}

function isUUID(value: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value)
}

function parseEntries(text: string, chatId: string): FileEntry[] {
  const lines = text.split("\n")
  if (lines.at(-1) === "") lines.pop()
  if (lines.length === 0 || lines[0] === "") throw new SessionFormatError("missing session header")
  if (lines.some((line) => line === "")) throw new SessionFormatError("invalid empty session entry")

  const header = parseJSON(lines[0], "invalid session header")
  if (!isHeader(header, chatId)) throw new SessionFormatError("invalid session header")

  const entries: FileEntry[] = [header]
  for (const line of lines.slice(1)) {
    const entry = parseJSON(line, "invalid session entry")
    if (!isMessageEntry(entry)) throw new SessionFormatError("invalid session entry")
    entries.push(entry)
  }
  return entries
}

function parseJSON(line: string, message: string): unknown {
  try {
    return JSON.parse(line)
  } catch {
    throw new SessionFormatError(message)
  }
}

function isHeader(value: unknown, chatId: string): value is SessionHeader {
  return (
    isRecord(value) &&
    hasOnlyKeys(value, ["type", "version", "id", "timestamp"]) &&
    value.type === "session" &&
    value.version === sessionVersion &&
    value.id === chatId &&
    isISOTimestamp(value.timestamp)
  )
}

function isMessageEntry(value: unknown): value is MessageEntry {
  return (
    isRecord(value) &&
    hasOnlyKeys(value, ["type", "timestamp", "message"]) &&
    value.type === "message" &&
    isISOTimestamp(value.timestamp) &&
    isAgentMessage(value.message)
  )
}

function isAgentMessage(value: unknown): value is AgentMessage {
  return (
    isRecord(value) &&
    (value.role === "system" || value.role === "user" || value.role === "assistant" || value.role === "toolResult") &&
    typeof value.timestamp === "number" &&
    Number.isFinite(value.timestamp)
  )
}

function isISOTimestamp(value: unknown): value is string {
  if (typeof value !== "string") return false
  const timestamp = Date.parse(value)
  return Number.isFinite(timestamp) && new Date(timestamp).toISOString() === value
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}

function hasOnlyKeys(value: Record<string, unknown>, keys: string[]): boolean {
  const actual = Object.keys(value)
  return actual.length === keys.length && keys.every((key) => Object.hasOwn(value, key))
}

function isCode(error: unknown, code: string): boolean {
  return isRecord(error) && error.code === code
}
