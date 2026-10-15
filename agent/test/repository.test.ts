import assert from "node:assert/strict"
import test from "node:test"

import type { Pool } from "mysql2/promise"

import { HttpError } from "../src/agent/http.ts"
import { MySQLChats, titleFrom } from "../src/chat/repository.ts"

type Call = { sql: string; values: unknown[] }

function fakePool(results: unknown[]): { pool: Pool; calls: Call[] } {
  const calls: Call[] = []
  const pool = {
    execute: async (sql: string, values: unknown[]) => {
      calls.push({ sql, values })
      return [results.shift(), []]
    },
  } as unknown as Pool
  return { pool, calls }
}

test("repository scopes reads and writes by user", async () => {
  const now = new Date()
  const { pool, calls } = fakePool([
    [{ id: "chat", title: "", createdAt: now, updatedAt: now }],
    [{ id: "chat" }],
    { affectedRows: 1 },
    { affectedRows: 1 },
    { affectedRows: 1 },
  ])
  const chats = new MySQLChats(pool)

  assert.equal((await chats.list(7))[0].id, "chat")
  await chats.assertOwned(7, "chat")
  await chats.setInitialTitle(7, "chat", "  标题  ")
  await chats.touch(7, "chat")
  await chats.delete(7, "chat")

  assert.deepEqual(calls.map((call) => call.values), [
    [7],
    ["chat", 7],
    ["标题", "chat", 7],
    ["chat", 7],
    ["chat", 7],
  ])
  for (const call of calls) assert.match(call.sql, /user_id/)
})

test("repository create uses a UUID and missing ownership is 404", async () => {
  const { pool, calls } = fakePool([{ affectedRows: 1 }, []])
  const chats = new MySQLChats(pool)
  const id = await chats.create(9)
  assert.match(id, /^[0-9a-f-]{36}$/)
  assert.deepEqual(calls[0].values, [id, 9])
  await assert.rejects(
    chats.assertOwned(9, id),
    (error: unknown) => error instanceof HttpError && error.status === 404 && error.code === "chat.not_found",
  )
})

test("title keeps the first 40 Unicode code points", () => {
  assert.equal(titleFrom(`  ${"影".repeat(39)}🎬额外  `), `${"影".repeat(39)}🎬`)
})
