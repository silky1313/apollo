import assert from "node:assert/strict"
import { existsSync, readFileSync } from "node:fs"
import { mkdtemp } from "node:fs/promises"
import type { AddressInfo } from "node:net"
import { tmpdir } from "node:os"
import path from "node:path"
import test from "node:test"

import express from "express"

import { JSONLSessionStore } from "../src/agent/session.ts"
import type { Chat, ChatRepository } from "../src/dao/chat.ts"
import { createChatHandler } from "../src/handler/chat.ts"
import { errorHandler, notFoundHandler } from "../src/handler/errors.ts"
import { encodeSSE } from "../src/handler/sse.ts"
import { ChatService, type ChatStreamer } from "../src/service/chat.ts"
import { TurnLock } from "../src/service/turn-lock.ts"

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0"

class FakeChats implements ChatRepository {
  calls: string[] = []
  chats: Chat[] = []
  onDelete?: () => void

  async create(userId: number): Promise<string> {
    this.calls.push(`create:${userId}`)
    return chatId
  }

  async list(userId: number): Promise<Chat[]> {
    this.calls.push(`list:${userId}`)
    return this.chats
  }

  async isOwned(userId: number, id: string): Promise<boolean> {
    this.calls.push(`owned:${userId}:${id}`)
    return true
  }

  async setInitialTitle(userId: number, id: string, title: string): Promise<void> {
    this.calls.push(`title:${userId}:${id}:${title}`)
  }

  async touch(userId: number, id: string): Promise<void> {
    this.calls.push(`touch:${userId}:${id}`)
  }

  async delete(userId: number, id: string): Promise<boolean> {
    this.onDelete?.()
    this.calls.push(`delete:${userId}:${id}`)
    return true
  }
}

async function fixture() {
  const dir = await mkdtemp(path.join(tmpdir(), "apollo-app-"))
  const chats = new FakeChats()
  const sessions = new JSONLSessionStore(dir)
  const turns = new TurnLock()
  const cookies: Array<string | undefined> = []
  const streamed: unknown[][] = []
  const streamer: ChatStreamer = {
    stream: async (id, userId, content, emit) => {
      streamed.push([id, userId, content])
      emit({ type: "done" })
    },
  }
  const auth = {
    authenticate: async (cookie: string | undefined) => {
      cookies.push(cookie)
      return 7
    },
  }
  const chatService = new ChatService(chats, sessions, streamer, turns)
  const app = express()
  app.use(express.json({ limit: 1 << 20 }))
  app.use("/api/agent/chats", createChatHandler(auth, chatService))
  app.use(notFoundHandler)
  app.use(errorHandler)
  const server = app.listen(0, "127.0.0.1")
  await new Promise<void>((resolve) => server.once("listening", resolve))
  const { port } = server.address() as AddressInfo
  return {
    chats,
    cookies,
    streamed,
    sessions,
    turns,
    request: (pathname: string, init?: RequestInit) => fetch(`http://127.0.0.1:${port}${pathname}`, {
      ...init,
      headers: { Cookie: "apollo_token=jwt", ...init?.headers },
    }),
    close: () => new Promise<void>((resolve, reject) => server.close((error) => error ? reject(error) : resolve())),
  }
}

test("public chat API uses the authenticated user once per request", async () => {
  const f = await fixture()
  try {
    let response = await f.request("/api/agent/chats", { method: "POST" })
    assert.deepEqual(await response.json(), { id: chatId })
    const header = JSON.parse(readFileSync(f.sessions.file(7, chatId), "utf8"))
    assert.equal(header.type, "session")
    assert.equal(header.version, 1)
    assert.equal(header.id, chatId)

    response = await f.request("/api/agent/chats")
    assert.deepEqual(await response.json(), [])

    response = await f.request(`/api/agent/chats/${chatId}`)
    assert.deepEqual(await response.json(), [])

    response = await f.request(`/api/agent/chats/${chatId}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "  推荐一部电影  ", userId: 999 }),
    })
    assert.equal(await response.text(), encodeSSE({ type: "done" }))
    assert.deepEqual(f.streamed, [[chatId, 7, "推荐一部电影"]])
    assert.equal(f.cookies.length, 4)
    assert.ok(f.cookies.every((cookie) => cookie === "apollo_token=jwt"))
    assert.ok(f.chats.calls.includes(`title:7:${chatId}:推荐一部电影`))
    assert.ok(f.chats.calls.includes(`touch:7:${chatId}`))
  } finally {
    await f.close()
  }
})

test("validation and chat errors keep codes and localized messages", async () => {
  const f = await fixture()
  try {
    let response = await f.request(`/api/agent/chats/${chatId}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "Accept-Language": "en-US" },
      body: "{}",
    })
    assert.equal(response.status, 400)
    assert.deepEqual(await response.json(), { code: "common.invalid_params", error: "Content is required" })

    response = await f.request("/api/agent/chats/not-a-uuid")
    assert.equal(response.status, 404)
    assert.deepEqual(await response.json(), { code: "chat.not_found", error: "对话不存在" })

    const release = f.turns.claim(7, chatId)
    try {
      response = await f.request(`/api/agent/chats/${chatId}/messages`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ content: "hi" }),
      })
      assert.equal(response.status, 409)
      assert.deepEqual(await response.json(), { code: "chat.busy", error: "这条对话正在回复" })
    } finally {
      release()
    }

    response = await f.request(`/v1/movie/chats/${chatId}/messages`)
    assert.equal(response.status, 404)
    assert.deepEqual(await response.json(), { code: "common.route_not_found", error: "接口不存在" })
  } finally {
    await f.close()
  }
})

test("delete removes the database row before the JSONL file", async () => {
  const f = await fixture()
  try {
    f.sessions.create(7, chatId)
    assert.equal(existsSync(f.sessions.file(7, chatId)), true)
    f.chats.onDelete = () => assert.equal(existsSync(f.sessions.file(7, chatId)), true)
    const response = await f.request(`/api/agent/chats/${chatId}`, { method: "DELETE" })
    assert.equal(response.status, 204)
    assert.equal(f.chats.calls.at(-1), `delete:7:${chatId}`)
    assert.equal(existsSync(f.sessions.file(7, chatId)), false)
  } finally {
    await f.close()
  }
})
