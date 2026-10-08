import assert from "node:assert/strict"
import test from "node:test"

import { parseSSELine } from "../src/sse.ts"

test("extracts delta content", () => {
  const line = 'data: {"choices":[{"delta":{"content":"你好"}}]}'
  assert.deepEqual(parseSSELine(line), { kind: "data", data: JSON.stringify({ content: "你好" }) })
})

test("done and empty deltas", () => {
  assert.deepEqual(parseSSELine("data: [DONE]"), { kind: "done" })
  assert.deepEqual(parseSSELine('data: {"choices":[{"delta":{}}]}'), { kind: "skip" })
  assert.deepEqual(parseSSELine(""), { kind: "skip" })
})

test("keeps unparsed data", () => {
  assert.deepEqual(parseSSELine("data: not-json"), { kind: "data", data: "not-json" })
})
