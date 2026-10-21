import assert from "node:assert/strict"
import { existsSync } from "node:fs"
import { mkdtemp, rm } from "node:fs/promises"
import type { AddressInfo } from "node:net"
import { tmpdir } from "node:os"
import path from "node:path"
import test from "node:test"

import express from "express"

import type { Chat, ChatRepository } from "../src/dao/chat.ts"
import { createChatHandler } from "../src/handler/chat.ts"
import { errorHandler, notFoundHandler } from "../src/handler/errors.ts"
import { encodeSSE } from "../src/handler/sse.ts"
import { ChatService, type Runtime } from "../src/service/chat.ts"
import { SessionManager } from "../src/store/session-manager.ts"

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0"
const otherChatId = "90709c22-f24f-40c0-8e5b-a50cab0ad7dc"

class FakeChats implements ChatRepository {
  calls: string[] = []
  chats: Chat[] = []
  onDelete?: () => void
  deleteResult = true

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
    return this.deleteResult
  }
}

class FakeRuntime implements Runtime {
  calls: string[] = []
  started: string[] = []
  private readonly blocked = new Map<string, () => void>()
  private readonly gates = new Map<string, Promise<void>>()
  private readonly tails = new Map<string, Promise<unknown>>()

  async create(userId: number, id: string): Promise<void> {
    this.calls.push(`create:${userId}:${id}`)
  }

  async submit(
    userId: number,
    id: string,
    request: Parameters<Runtime["submit"]>[2],
  ): Promise<{ status: "completed" | "aborted" }> {
    this.calls.push(`submit:${userId}:${id}:${request.content}`)
    const key = `${userId}/${id}`
    const previous = this.tails.get(key) ?? Promise.resolve()
    const current = previous
      .catch(() => undefined)
      .then(async () => {
        if (request.signal.aborted) return { status: "aborted" as const }
        this.started.push(request.content)
        request.ready()
        await this.gates.get(request.content)
        if (request.signal.aborted) return { status: "aborted" as const }
        request.emit({ type: "done" })
        return { status: "completed" as const }
      })
    this.tails.set(key, current)
    return current
  }

  messages(): [] {
    return []
  }

  async close(userId: number, id: string) {
    this.calls.push(`close:${userId}:${id}`)
    return {
      release: () => this.calls.push(`release:${userId}:${id}`),
    }
  }

  block(content: string): void {
    this.gates.set(content, new Promise<void>((resolve) => this.blocked.set(content, resolve)))
  }

  release(content: string): void {
    this.blocked.get(content)?.()
  }

  async waitStarted(content: string): Promise<void> {
    await waitUntil(() => this.started.includes(content))
  }

  async waitSubmitted(content: string): Promise<void> {
    await waitUntil(() => this.calls.some((call) => call.endsWith(`:${content}`)))
  }
}

async function fixture() {
  const sessionDir = await mkdtemp(path.join(tmpdir(), "apollo-app-"))
  const chats = new FakeChats()
  const runtime = new FakeRuntime()
  const cookies: Array<string | undefined> = []
  const auth = {
    authenticate: async (cookie: string | undefined) => {
      cookies.push(cookie)
      return 7
    },
  }
  const chatService = new ChatService(chats, runtime, sessionDir)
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
    runtime,
    sessionDir,
    request: (pathname: string, init?: RequestInit) =>
      fetch(`http://127.0.0.1:${port}${pathname}`, {
        ...init,
        headers: { Cookie: "apollo_token=jwt", ...init?.headers },
      }),
    close: async () => {
      await new Promise<void>((resolve, reject) => server.close((error) => (error ? reject(error) : resolve())))
      await rm(sessionDir, { recursive: true, force: true })
    },
  }
}

async function waitUntil(predicate: () => boolean): Promise<void> {
  const deadline = Date.now() + 1_000
  while (!predicate()) {
    if (Date.now() >= deadline) throw new Error("timed out waiting for test condition")
    await new Promise((resolve) => setTimeout(resolve, 5))
  }
}

test("public chat API uses the authenticated user once per request", async () => {
  const f = await fixture()
  try {
    let response = await f.request("/api/agent/chats", { method: "POST" })
    assert.deepEqual(await response.json(), { id: chatId })
    assert.ok(f.runtime.calls.includes(`create:7:${chatId}`))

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
    assert.ok(f.runtime.calls.includes(`submit:7:${chatId}:推荐一部电影`))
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

    response = await f.request(`/v1/movie/chats/${chatId}/messages`)
    assert.equal(response.status, 404)
    assert.deepEqual(await response.json(), { code: "common.route_not_found", error: "接口不存在" })
  } finally {
    await f.close()
  }
})

test("a second request for the same chat waits and then succeeds", async () => {
  const f = await fixture()
  f.runtime.block("first")
  try {
    const firstRequest = f.request(`/api/agent/chats/${chatId}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "first" }),
    })
    await f.runtime.waitStarted("first")
    const firstResponse = await firstRequest

    let secondReady = false
    const secondRequest = f
      .request(`/api/agent/chats/${chatId}/messages`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ content: "second" }),
      })
      .then((response) => {
        secondReady = true
        return response
      })
    await f.runtime.waitSubmitted("second")
    await new Promise((resolve) => setTimeout(resolve, 20))
    assert.equal(secondReady, false)

    f.runtime.release("first")
    assert.equal(await firstResponse.text(), encodeSSE({ type: "done" }))
    const secondResponse = await secondRequest
    assert.equal(await secondResponse.text(), encodeSSE({ type: "done" }))
    assert.deepEqual(f.runtime.started, ["first", "second"])
  } finally {
    f.runtime.release("first")
    await f.close()
  }
})

test("requests for different chats run in parallel", async () => {
  const f = await fixture()
  f.runtime.block("left")
  f.runtime.block("right")
  try {
    const leftRequest = f.request(`/api/agent/chats/${chatId}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "left" }),
    })
    const rightRequest = f.request(`/api/agent/chats/${otherChatId}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "right" }),
    })
    await Promise.all([f.runtime.waitStarted("left"), f.runtime.waitStarted("right")])
    const [leftResponse, rightResponse] = await Promise.all([leftRequest, rightRequest])
    assert.deepEqual(new Set(f.runtime.started), new Set(["left", "right"]))

    f.runtime.release("left")
    f.runtime.release("right")
    assert.equal(await leftResponse.text(), encodeSSE({ type: "done" }))
    assert.equal(await rightResponse.text(), encodeSSE({ type: "done" }))
  } finally {
    f.runtime.release("left")
    f.runtime.release("right")
    await f.close()
  }
})

test("delete closes the runtime before removing database metadata and JSONL", async () => {
  const f = await fixture()
  try {
    SessionManager.create(f.sessionDir, 7, chatId)
    f.chats.onDelete = () => {
      assert.equal(existsSync(path.join(f.sessionDir, "7", `${chatId}.jsonl`)), true)
      f.runtime.calls.push("delete:metadata")
    }
    const response = await f.request(`/api/agent/chats/${chatId}`, { method: "DELETE" })
    assert.equal(response.status, 204)
    assert.equal(f.chats.calls.at(-1), `delete:7:${chatId}`)
    assert.equal(existsSync(path.join(f.sessionDir, "7", `${chatId}.jsonl`)), false)
    assert.deepEqual(f.runtime.calls, [`close:7:${chatId}`, "delete:metadata", `release:7:${chatId}`])
    const send = await f.request(`/api/agent/chats/${chatId}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "after delete" }),
    })
    assert.equal(send.status, 404)
    assert.equal(
      f.runtime.calls.some((call) => call.startsWith("submit:")),
      false,
    )
  } finally {
    await f.close()
  }
})

test("delete rolls back the runtime close when metadata deletion fails", async () => {
  const f = await fixture()
  try {
    SessionManager.create(f.sessionDir, 7, chatId)
    f.chats.deleteResult = false
    const response = await f.request(`/api/agent/chats/${chatId}`, { method: "DELETE" })
    assert.equal(response.status, 404)
    assert.equal(existsSync(path.join(f.sessionDir, "7", `${chatId}.jsonl`)), true)
    assert.deepEqual(f.runtime.calls, [`close:7:${chatId}`, `release:7:${chatId}`])
  } finally {
    await f.close()
  }
})
