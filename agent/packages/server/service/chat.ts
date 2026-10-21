import type { AgentMessage } from "@earendil-works/pi-agent-core"

import type { SessionClosing } from "../agent/agent-session-runtime.js"
import type { StreamEvent, TurnRequest, TurnResult } from "../agent/agent-session.js"
import type { ChatRepository } from "../dao/chat.js"
import { SessionFormatError, SessionManager } from "../store/session-manager.js"
import { ApplicationError } from "./errors.js"

export type { StreamEvent } from "../agent/agent-session.js"

export interface Runtime {
  create(userId: number, chatId: string): Promise<unknown>
  submit(userId: number, chatId: string, request: TurnRequest): Promise<TurnResult>
  messages(userId: number, chatId: string): AgentMessage[]
  close(userId: number, chatId: string): Promise<SessionClosing>
}

export type ChatSummary = {
  id: string
  title: string
  createdAt: Date
  updatedAt: Date
}

export type VisibleMessage = {
  role: "user" | "assistant"
  content: string
}

export class ChatService {
  private readonly removed = new Set<string>()

  constructor(
    private readonly chats: ChatRepository,
    private readonly runtime: Runtime,
    private readonly sessionDir: string,
    private readonly logError: (message: string, error: unknown) => void = (message, error) =>
      console.error(message, error),
  ) {}

  async create(userId: number): Promise<string> {
    const chatId = await this.chats.create(userId)
    try {
      await this.runtime.create(userId, chatId)
      return chatId
    } catch (error) {
      try {
        await this.chats.delete(userId, chatId)
      } catch (cleanupError) {
        this.logError(`failed to roll back chat ${userId}/${chatId}`, cleanupError)
      }
      throw error
    }
  }

  async list(userId: number): Promise<ChatSummary[]> {
    const chats = await this.chats.list(userId)
    return chats.map(({ id, title, createdAt, updatedAt }) => ({ id, title, createdAt, updatedAt }))
  }

  async get(userId: number, chatId: string): Promise<VisibleMessage[]> {
    await this.assertOwned(userId, chatId)
    try {
      return visibleMessages(this.runtime.messages(userId, chatId))
    } catch (error) {
      if (error instanceof SessionFormatError) throw new ApplicationError("common.invalid_body")
      throw error
    }
  }

  async delete(userId: number, chatId: string): Promise<void> {
    this.assertNotRemoved(userId, chatId)
    const closing = await this.runtime.close(userId, chatId)
    try {
      if (!(await this.chats.delete(userId, chatId))) {
        throw new ApplicationError("chat.not_found")
      }
    } catch (error) {
      closing.release()
      throw error
    }
    try {
      SessionManager.delete(this.sessionDir, userId, chatId)
    } catch (error) {
      this.logError(`failed to delete session ${userId}/${chatId}`, error)
    } finally {
      this.removed.add(this.key(userId, chatId))
      closing.release()
    }
  }

  async sendMessage(
    userId: number,
    chatId: string,
    content: string,
    ready: () => void,
    emit: (event: StreamEvent) => void,
    signal: AbortSignal,
  ): Promise<void> {
    await this.assertOwned(userId, chatId)
    await this.chats.setInitialTitle(userId, chatId, content)
    this.assertNotRemoved(userId, chatId)
    const result = await this.runtime.submit(userId, chatId, { content, ready, emit, signal })
    if (result.status !== "completed") return
    try {
      await this.chats.touch(userId, chatId)
    } catch (error) {
      this.logError(`failed to touch chat ${userId}/${chatId}`, error)
    }
  }

  private async assertOwned(userId: number, chatId: string): Promise<void> {
    this.assertNotRemoved(userId, chatId)
    if (!(await this.chats.isOwned(userId, chatId))) {
      throw new ApplicationError("chat.not_found")
    }
    this.assertNotRemoved(userId, chatId)
  }

  private assertNotRemoved(userId: number, chatId: string): void {
    if (this.removed.has(this.key(userId, chatId))) {
      throw new ApplicationError("chat.not_found")
    }
  }

  private key(userId: number, chatId: string): string {
    return `${userId}:${chatId}`
  }
}

function visibleMessages(messages: AgentMessage[]): VisibleMessage[] {
  const out: VisibleMessage[] = []
  for (const message of messages) {
    if (message.role !== "user" && message.role !== "assistant") continue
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
