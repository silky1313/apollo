import assert from "node:assert/strict";
import test from "node:test";
import { sendChatMessage } from "./src/api/index.ts";
import {
  applyChatStreamEvent,
  failChatStream,
} from "./src/store/chat-stream.ts";
import type {
  AssistantMessage,
  ChatMessage,
  ChatStreamEvent,
} from "./src/types/index.ts";

const createdAt = "2026-10-28T12:00:00Z";
const user: ChatMessage = {
  id: "u1",
  parentId: null,
  role: "user",
  content: "推荐电影",
  createdAt,
};
const assistant = (
  id: string | null,
  parentId: string | null,
  content: string,
  stopReason?: AssistantMessage["stopReason"],
): ChatMessage => ({
  id,
  parentId,
  role: "assistant",
  content,
  createdAt,
  stopReason,
});

test("user end只替换乐观user", () => {
  const earlier = { ...user, id: "earlier" };
  const pending = { ...user, id: null, content: "新问题" };
  const messages = applyChatStreamEvent([earlier, pending], {
    type: "message_end",
    message: user,
  });
  assert.deepEqual(
    messages.map((message) => message.id),
    ["earlier", "u1"],
  );
  assert.deepEqual(
    applyChatStreamEvent(messages, { type: "message_end", message: user }),
    messages,
  );
});

test("assistant增量和工具调用按顺序落到同一条链", () => {
  let messages = applyChatStreamEvent([], {
    type: "message_end",
    message: user,
  });
  messages = applyChatStreamEvent(messages, {
    type: "message_start",
    message: assistant(null, "u1", ""),
  });
  messages = applyChatStreamEvent(messages, {
    type: "message_update",
    message: assistant(null, "u1", "正在查"),
  });
  messages = applyChatStreamEvent(messages, {
    type: "message_end",
    message: assistant("a1", "u1", "正在查", "toolUse"),
  });
  messages = applyChatStreamEvent(messages, {
    type: "tool_execution_start",
    toolCallId: "t1",
    toolName: "search_videos",
  });
  messages = applyChatStreamEvent(messages, {
    type: "tool_execution_end",
    toolCallId: "t1",
    toolName: "search_videos",
    isError: false,
  });
  messages = applyChatStreamEvent(messages, {
    type: "message_end",
    message: {
      id: "t",
      parentId: "a1",
      role: "toolResult",
      createdAt,
      toolCallId: "t1",
      toolName: "search_videos",
      isError: false,
    },
  });
  messages = applyChatStreamEvent(messages, {
    type: "message_end",
    message: assistant("a2", "t", "推荐", "stop"),
  });
  assert.deepEqual(
    messages.map((message) => [
      message.role,
      message.id,
      message.content,
      message.toolName,
      message.status,
    ]),
    [
      ["user", "u1", "推荐电影", undefined, undefined],
      ["assistant", "a1", "正在查", undefined, undefined],
      ["toolResult", "t", undefined, "search_videos", "success"],
      ["assistant", "a2", "推荐", undefined, undefined],
    ],
  );
});

test("未入库的assistant和进行中的工具在中断时标失败", () => {
  let messages = applyChatStreamEvent([user], {
    type: "message_start",
    message: assistant(null, "u1", ""),
  });
  messages = applyChatStreamEvent(messages, {
    type: "tool_execution_start",
    toolCallId: "t1",
    toolName: "search_videos",
  });
  const failed = failChatStream(messages, "aborted", "用户中断");
  assert.equal(failed[1].stopReason, "aborted");
  assert.equal(failed[2].status, "error");
  assert.equal(
    failChatStream(
      [assistant("a1", "u1", "已完成", "stop")],
      "error",
      "失败",
    )[0].stopReason,
    "stop",
  );
});

function streamResponse(frames: unknown[]): Response {
  const bytes = new TextEncoder().encode(
    frames.map((frame) => `data: ${JSON.stringify(frame)}`).join("\n\n") +
      "\n\n",
  );
  return new Response(
    new ReadableStream<Uint8Array>({
      start(controller) {
        for (let offset = 0; offset < bytes.length; offset += 7)
          controller.enqueue(bytes.slice(offset, offset + 7));
        controller.close();
      },
    }),
    { headers: { "Content-Type": "text/event-stream" } },
  );
}

test("SSE分片解析AgentEvent，正常结束不需要done", async (t) => {
  const final = assistant("a1", "u1", "中文推荐", "stop");
  const frames = [
    { type: "message_end", message: user },
    { type: "message_update", message: assistant(null, "u1", "中文推荐") },
    {
      type: "tool_execution_end",
      toolCallId: "t1",
      toolName: "search_videos",
      isError: false,
    },
    { type: "message_end", message: final },
  ];
  t.mock.method(globalThis, "fetch", async () => streamResponse(frames));
  const events: ChatStreamEvent[] = [];
  const result = await sendChatMessage("chat", "推荐电影", null, (event) =>
    events.push(event),
  );
  assert.deepEqual(result, {});
  assert.deepEqual(
    events.map((event) => event.type),
    ["message_end", "message_update", "tool_execution_end", "message_end"],
  );
});

test("错误帧带回结果，不合法事件被丢掉", async (t) => {
  t.mock.method(globalThis, "fetch", async () =>
    streamResponse([
      { content: "未知归属" },
      { type: "message_end", message: assistant("a1", "u1", "推荐", "error") },
      { error: "执行失败" },
    ]),
  );
  const events: ChatStreamEvent[] = [];
  const result = await sendChatMessage("chat", "推荐", null, (event) =>
    events.push(event),
  );
  assert.equal(result.error, "执行失败");
  assert.equal(events.length, 1);
});
