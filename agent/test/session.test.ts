import assert from "node:assert/strict"
import { mkdtemp, readFile, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import path from "node:path"
import test from "node:test"

import { HttpError } from "../src/agent/http.ts"
import {
  claimTurn,
  deleteSession,
  loadSession,
  readVisibleMessages,
  sessionFile,
} from "../src/agent/session.ts"

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0"

async function tempDir(): Promise<string> {
  return mkdtemp(path.join(tmpdir(), "apollo-session-"))
}

test("append writes version, parent chain, and hides tool rows", async () => {
  const dir = await tempDir()
  const session = loadSession(dir, 42, chatId)
  session.append({ role: "user", content: "有没有诺兰的片子", timestamp: 1 })
  session.append({
    role: "assistant",
    content: [{ type: "toolCall", id: "call_1", name: "search_videos", arguments: { query: "诺兰" } }],
    api: "openai-completions",
    provider: "apollo",
    model: "deepseek-chat",
    stopReason: "toolUse",
    usage: { input: 1, output: 1, cacheRead: 0, cacheWrite: 0, totalTokens: 2, cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 } },
    timestamp: 2,
  })
  session.append({
    role: "toolResult",
    toolCallId: "call_1",
    toolName: "search_videos",
    content: [{ type: "text", text: "[]" }],
    isError: false,
    timestamp: 3,
  })
  session.append({
    role: "assistant",
    content: [{ type: "text", text: "库里有《盗梦空间》。" }],
    api: "openai-completions",
    provider: "apollo",
    model: "deepseek-chat",
    stopReason: "stop",
    usage: { input: 1, output: 1, cacheRead: 0, cacheWrite: 0, totalTokens: 2, cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 } },
    timestamp: 4,
  })

  const text = await readFile(sessionFile(dir, 42, chatId), "utf8")
  const lines = text.split("\n").filter((line) => line.length > 0)
  const header = JSON.parse(lines[0])
  assert.equal(header.type, "session")
  assert.equal(header.version, 1)
  assert.equal(header.id, chatId)
  const messages = lines.slice(1).map((line) => JSON.parse(line))
  assert.equal(messages[0].parentId, null)
  assert.equal(messages[1].parentId, messages[0].id)
  assert.equal(messages[2].parentId, messages[1].id)
  assert.equal(messages[3].message.content[0].text, "库里有《盗梦空间》。")

  assert.deepEqual(readVisibleMessages(dir, 42, chatId), [
    { role: "user", content: "有没有诺兰的片子" },
    { role: "assistant", content: "库里有《盗梦空间》。" },
  ])
})

test("missing file is an empty page", async () => {
  const dir = await tempDir()
  assert.deepEqual(readVisibleMessages(dir, 7, chatId), [])
})

test("header id and version must match this file", async () => {
  const dir = await tempDir()
  loadSession(dir, 7, chatId)
  const file = sessionFile(dir, 7, chatId)
  const header = JSON.parse((await readFile(file, "utf8")).trim())
  header.id = "7c2a9e10-0001-4000-8000-000000000001"
  await writeFile(file, JSON.stringify(header) + "\n")
  assert.throws(() => readVisibleMessages(dir, 7, chatId), (err: unknown) => err instanceof HttpError && err.status === 400)
  header.id = chatId
  header.version = 2
  await writeFile(file, JSON.stringify(header) + "\n")
  assert.throws(() => readVisibleMessages(dir, 7, chatId), (err: unknown) => err instanceof HttpError && err.status === 400)
})

test("delete missing file succeeds and busy chat is rejected", async () => {
  const dir = await tempDir()
  deleteSession(dir, 7, chatId)
  const release = claimTurn(7, chatId)
  try {
    assert.throws(() => deleteSession(dir, 7, chatId), (err: unknown) => err instanceof HttpError && err.status === 409)
    assert.throws(() => claimTurn(7, chatId), (err: unknown) => err instanceof HttpError && err.status === 409)
  } finally {
    release()
  }
  deleteSession(dir, 7, chatId)
})

test("session path validates user and chat ids", async () => {
  const dir = await tempDir()
  assert.throws(() => sessionFile(dir, 0, chatId), (err: unknown) => err instanceof HttpError && err.status === 400)
  assert.throws(() => sessionFile(dir, 42, "../secret"), (err: unknown) => err instanceof HttpError && err.status === 400)
})
