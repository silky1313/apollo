import assert from "node:assert/strict"
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { mkdtemp } from "node:fs/promises"
import { tmpdir } from "node:os"
import path from "node:path"
import test from "node:test"

import type { AgentMessage } from "@earendil-works/pi-agent-core"

import { SessionFormatError, SessionManager } from "../src/store/session-manager.ts"

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0"

async function fixture() {
  const dir = await mkdtemp(path.join(tmpdir(), "apollo-session-manager-"))
  const file = path.join(dir, "7", `${chatId}.jsonl`)
  return { dir, file }
}

test("create writes an exclusive header and validates the file key", async () => {
  const { dir, file } = await fixture()
  const manager = SessionManager.create(dir, 7, chatId)

  assert.deepEqual(manager.messages(), [])
  const lines = readFileSync(file, "utf8").trimEnd().split("\n")
  assert.equal(lines.length, 1)
  const header = JSON.parse(lines[0])
  assert.deepEqual(Object.keys(header), ["type", "version", "id", "timestamp"])
  assert.equal(header.type, "session")
  assert.equal(header.version, 2)
  assert.equal(header.id, chatId)
  assert.equal(new Date(header.timestamp).toISOString(), header.timestamp)

  assert.throws(() => SessionManager.create(dir, 7, chatId), { code: "EEXIST" })
  assert.throws(() => SessionManager.open(dir, 0, chatId), RangeError)
  assert.throws(() => SessionManager.delete(dir, 7, "../../outside"), RangeError)
})

test("append persists before updating memory and open restores entries once", async () => {
  const { dir, file } = await fixture()
  const manager = SessionManager.create(dir, 7, chatId)
  const first: AgentMessage = { role: "user", content: "推荐一部电影", timestamp: 1 }
  manager.appendMessage(first)

  assert.deepEqual(manager.messages(), [first])
  const entry = JSON.parse(readFileSync(file, "utf8").trimEnd().split("\n")[1])
  assert.deepEqual(Object.keys(entry), ["type", "timestamp", "message"])
  assert.equal(entry.type, "message")
  assert.deepEqual(entry.message, first)
  assert.equal("id" in entry, false)
  assert.equal("parentId" in entry, false)

  const opened = SessionManager.open(dir, 7, chatId)
  assert.ok(opened)
  assert.deepEqual(opened.messages(), [first])

  const second: AgentMessage = { role: "user", content: "喜剧", timestamp: 2 }
  writeFileSync(
    file,
    `${JSON.stringify({
      type: "message",
      timestamp: new Date().toISOString(),
      message: second,
    })}\n`,
    { flag: "a" },
  )
  assert.deepEqual(opened.messages(), [first])

  rmSync(file)
  mkdirSync(file)
  assert.throws(() => opened.appendMessage(second))
  assert.deepEqual(opened.messages(), [first])
})

test("open returns undefined for missing files and delete is idempotent", async () => {
  const { dir, file } = await fixture()
  assert.equal(SessionManager.open(dir, 7, chatId), undefined)

  SessionManager.create(dir, 7, chatId)
  SessionManager.delete(dir, 7, chatId)
  assert.equal(SessionManager.open(dir, 7, chatId), undefined)
  SessionManager.delete(dir, 7, chatId)
  assert.equal(readFileIfPresent(file), undefined)
})

test("open rejects damaged headers and message entries", async () => {
  const validHeader = {
    type: "session",
    version: 2,
    id: chatId,
    timestamp: "2026-10-19T09:00:00.000Z",
  }
  const validEntry = {
    type: "message",
    timestamp: "2026-10-19T09:00:01.000Z",
    message: { role: "user", content: "hello", timestamp: 1 },
  }
  const cases: Array<[string, string]> = [
    ["empty file", ""],
    ["invalid header JSON", "{"],
    ["non-object header", "null"],
    ["extra header field", JSON.stringify({ ...validHeader, extra: true })],
    ["mismatched header", JSON.stringify({ ...validHeader, id: "455f6d6c-7801-4fa7-bf46-a78025cc1609" })],
    ["legacy version", JSON.stringify({ ...validHeader, version: 1 })],
    ["invalid header timestamp", JSON.stringify({ ...validHeader, timestamp: "today" })],
    ["invalid entry JSON", `${JSON.stringify(validHeader)}\n{`],
    ["empty entry", `${JSON.stringify(validHeader)}\n\n${JSON.stringify(validEntry)}`],
    ["legacy entry fields", `${JSON.stringify(validHeader)}\n${JSON.stringify({ ...validEntry, id: "legacy" })}`],
    [
      "missing message",
      `${JSON.stringify(validHeader)}\n${JSON.stringify({ type: "message", timestamp: validEntry.timestamp })}`,
    ],
    ["invalid message", `${JSON.stringify(validHeader)}\n${JSON.stringify({ ...validEntry, message: null })}`],
    [
      "invalid message role",
      `${JSON.stringify(validHeader)}\n${JSON.stringify({
        ...validEntry,
        message: { role: "unknown", timestamp: 1 },
      })}`,
    ],
  ]

  for (const [name, contents] of cases) {
    await test(name, async () => {
      const { dir, file } = await fixture()
      mkdirSync(path.dirname(file), { recursive: true })
      writeFileSync(file, contents)
      assert.throws(() => SessionManager.open(dir, 7, chatId), SessionFormatError)
    })
  }
})

function readFileIfPresent(file: string): string | undefined {
  try {
    return readFileSync(file, "utf8")
  } catch (error) {
    if (error && typeof error === "object" && "code" in error && error.code === "ENOENT") return undefined
    throw error
  }
}
