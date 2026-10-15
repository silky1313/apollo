import type { AgentMessage } from "@earendil-works/pi-agent-core"

import { SessionFormatError, type SessionStore } from "../agent/session.js"
import type { ChatRepository } from "../dao/chat.js"
import { ApplicationError } from "./errors.js"
import type { StreamEvent } from "./movie-agent.js"
import { TurnLock } from "./turn-lock.js"

export interface ChatStreamer {
  stream(
    chatId: string,
    userId: number,
    content: string,
    emit: (event: StreamEvent) => void,
    signal: AbortSignal,
  ): Promise<void>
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
  constructor(
    private readonly chats: ChatRepository,
    private readonly sessions: SessionStore,
    private readonly agent: ChatStreamer,
    private readonly turns: TurnLock,
    private readonly logError: (message: string, error: unknown) => void = (message, error) => console.error(message, error),
  ) {}

  async create(userId: number): Promise<string> {
    const chatId = await this.chats.create(userId)
    try {
      this.sessions.create(userId, chatId)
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
      const session = this.sessions.get(userId, chatId)
      return session ? visibleMessages(session.messages()) : []
    } catch (error) {
      if (error instanceof SessionFormatError) throw new ApplicationError("common.invalid_body")
      throw error
    }
  }

  async delete(userId: number, chatId: string): Promise<void> {
    const release = this.turns.claim(userId, chatId)
    try {
      if (!await this.chats.delete(userId, chatId)) {
        throw new ApplicationError("chat.not_found")
      }
      try {
        this.sessions.delete(userId, chatId)
      } catch (error) {
        this.logError(`failed to delete session ${userId}/${chatId}`, error)
      }
    } finally {
      release()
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
    const release = this.turns.claim(userId, chatId)
    try {
      await this.assertOwned(userId, chatId)
      await this.chats.setInitialTitle(userId, chatId, content)
      ready()
      await this.agent.stream(chatId, userId, content, emit, signal)
      if (signal.aborted) return
      try {
        await this.chats.touch(userId, chatId)
      } catch (error) {
        this.logError(`failed to touch chat ${userId}/${chatId}`, error)
      }
    } finally {
      release()
    }
  }

  private async assertOwned(userId: number, chatId: string): Promise<void> {
    if (!await this.chats.isOwned(userId, chatId)) {
      throw new ApplicationError("chat.not_found")
    }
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
