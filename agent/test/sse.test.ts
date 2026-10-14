import assert from "node:assert/strict"
import test from "node:test"

import { contentEvent, doneEvent, errorEvent } from "../src/agent/sse.ts"

test("content event", () => {
  assert.equal(contentEvent("你好"), 'data: {"content":"你好"}\n\n')
})

test("done and error", () => {
  assert.equal(doneEvent(), "data: [DONE]\n\n")
  assert.equal(errorEvent("失败"), 'data: {"error":"失败"}\n\n')
})
