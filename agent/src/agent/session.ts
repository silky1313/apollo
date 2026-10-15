import { randomUUID } from "node:crypto"
import { appendFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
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

function turnKey(userId: number, chatId: string): string {
  return `${userId}/${chatId}`
}

// 同一 chatId 同时只跑一轮。
export function claimTurn(userId: number, chatId: string): () => void {
  const key = turnKey(userId, chatId)
  if (running.has(key)) throw new HttpError(409, "chat.busy")
  running.add(key)
  return () => {
    running.delete(key)
  }
}

export function loadSession(dir: string, userId: number, chatId: string): Session {
  const file = sessionFile(dir, userId, chatId)
  ensureHeader(file, chatId)
  return new Session(file, readEntries(file, chatId))
}

export function readVisibleMessages(dir: string, userId: number, chatId: string): VisibleMessage[] {
  const file = sessionFile(dir, userId, chatId)
  try {
    return visibleMessages(parseEntries(readFileSync(file, "utf8"), chatId))
  } catch (err) {
    if (isCode(err, "ENOENT")) return []
    throw err
  }
}

export function deleteSession(dir: string, userId: number, chatId: string): void {
  const key = turnKey(userId, chatId)
  if (running.has(key)) throw new HttpError(409, "chat.busy")
  removeSession(dir, userId, chatId)
}

export function removeSession(dir: string, userId: number, chatId: string): void {
  rmSync(sessionFile(dir, userId, chatId), { force: true })
}

class Session {
  constructor(
    private file: string,
    private entries: MessageLine[],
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
    appendFileSync(this.file, JSON.stringify(entry) + "\n", "utf8")
    this.entries.push(entry)
  }
}

export function sessionFile(dir: string, userId: number, chatId: string): string {
  if (!Number.isSafeInteger(userId) || userId <= 0) throw new HttpError(400, "common.invalid_params")
  if (!validChatID(chatId)) throw new HttpError(400, "common.invalid_params")
  const userDir = path.join(dir, String(userId))
  mkdirSync(userDir, { recursive: true })
  return path.join(userDir, `${chatId}.jsonl`)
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
  } catch (err) {
    if (isCode(err, "EEXIST")) return
    throw err
  }
}

function readEntries(file: string, chatId: string): MessageLine[] {
  return parseEntries(readFileSync(file, "utf8"), chatId)
}

function parseEntries(text: string, chatId: string): MessageLine[] {
  const lines = text.split("\n").filter((line) => line.length > 0)
  if (lines.length === 0) throw new HttpError(400, "common.invalid_body")
  let header: SessionHeader
  try {
    header = JSON.parse(lines[0]) as SessionHeader
  } catch {
    throw new HttpError(400, "common.invalid_body")
  }
  if (header.type !== "session" || header.version !== sessionVersion || header.id !== chatId) {
    throw new HttpError(400, "common.invalid_body")
  }
  const entries: MessageLine[] = []
  for (const line of lines.slice(1)) {
    let entry: MessageLine
    try {
      entry = JSON.parse(line) as MessageLine
    } catch {
      throw new HttpError(400, "common.invalid_body")
    }
    if (entry.type !== "message" || typeof entry.id !== "string") throw new HttpError(400, "common.invalid_body")
    const parentId = entries.at(-1)?.id ?? null
    if (entry.parentId !== parentId) throw new HttpError(400, "common.invalid_body")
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
