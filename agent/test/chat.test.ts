import assert from "node:assert/strict"
import test from "node:test"

import { keepMessage } from "../src/agent/chat.ts"

const usage = {
  input: 0,
  output: 0,
  cacheRead: 0,
  cacheWrite: 0,
  totalTokens: 0,
  cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
}

test("aborted assistant is not persisted", () => {
  assert.equal(keepMessage({
    role: "assistant",
    content: [{ type: "text", text: "半条" }],
    api: "openai-completions",
    provider: "apollo",
    model: "m",
    stopReason: "aborted",
    usage,
    timestamp: 1,
  }), false)
  assert.equal(keepMessage({
    role: "assistant",
    content: [{ type: "text", text: "好" }],
    api: "openai-completions",
    provider: "apollo",
    model: "m",
    stopReason: "stop",
    usage,
    timestamp: 1,
  }), true)
  assert.equal(keepMessage({
    role: "toolResult",
    toolCallId: "call_1",
    toolName: "search_videos",
    content: [{ type: "text", text: "[]" }],
    isError: false,
    timestamp: 1,
  }), true)
  assert.equal(keepMessage({ role: "user", content: "hi", timestamp: 1 }), false)
})
