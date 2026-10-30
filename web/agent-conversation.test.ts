import assert from "node:assert/strict";
import test from "node:test";
import {
  assistantStatus,
  groupConversation,
} from "./src/components/agent-conversation.ts";
import { applyChatStreamEvent } from "./src/store/chat-stream.ts";
import type { AssistantMessage, ChatMessage } from "./src/types/index.ts";

const createdAt = "2026-10-28T12:00:00Z";
const user = (id: string, parentId: string | null = null): ChatMessage => ({
  id,
  parentId,
  role: "user",
  content: "推荐电影",
  createdAt,
});
const assistant = (
  id: string,
  parentId: string | null,
  stopReason?: AssistantMessage["stopReason"],
): ChatMessage => ({
  id,
  parentId,
  role: "assistant",
  content: id,
  createdAt,
  stopReason,
});
const tool = (id: string, parentId: string): ChatMessage => ({
  id,
  parentId,
  role: "toolResult",
  createdAt,
  toolCallId: id,
  toolName: "search_videos",
  isError: false,
});
const shape = (messages: ChatMessage[], generating = false) =>
  groupConversation(messages, generating).map((group) => ({
    user: group.user?.id,
    items: group.items.map((message) => message.id),
    completed: group.completed,
  }));

test("一轮里的assistant和toolResult都留下，完成后不折叠", () => {
  const messages = [
    user("u1"),
    assistant("a1", "u1", "toolUse"),
    tool("t1", "a1"),
    assistant("a2", "t1", "stop"),
  ];
  assert.deepEqual(shape(messages, true), [
    { user: "u1", items: ["a1", "t1", "a2"], completed: false },
  ]);
  assert.deepEqual(shape(messages), [
    { user: "u1", items: ["a1", "t1", "a2"], completed: true },
  ]);
});

test("流式结束和刷新历史的分组一致", () => {
  const history = [
    user("u1"),
    assistant("a1", "u1", "toolUse"),
    tool("t1", "a1"),
    assistant("a2", "t1", "stop"),
  ];
  let streamed: ChatMessage[] = [{ ...history[0], id: null }];
  streamed = applyChatStreamEvent(streamed, {
    type: "message_end",
    message: history[0],
  });
  streamed = applyChatStreamEvent(streamed, {
    type: "message_start",
    message: { ...history[1], id: null },
  });
  streamed = applyChatStreamEvent(streamed, {
    type: "message_end",
    message: history[1],
  });
  streamed = applyChatStreamEvent(streamed, {
    type: "tool_execution_start",
    toolCallId: "t1",
    toolName: "search_videos",
  });
  streamed = applyChatStreamEvent(streamed, {
    type: "message_end",
    message: history[2],
  });
  streamed = applyChatStreamEvent(streamed, {
    type: "message_end",
    message: history[3],
  });
  assert.deepEqual(shape(streamed), shape(history));
  assert.deepEqual(
    streamed.map((message) => [message.role, message.id]),
    history.map((message) => [message.role, message.id]),
  );
});

test("后一轮生成不影响上一轮", () => {
  const messages = [
    user("u1"),
    assistant("a1", "u1", "stop"),
    user("u2", "a1"),
    assistant("a2", "u2"),
  ];
  assert.deepEqual(shape(messages, true), [
    { user: "u1", items: ["a1"], completed: true },
    { user: "u2", items: ["a2"], completed: false },
  ]);
});

test("兄弟分支按父链分开", () => {
  const messages = [
    user("u1"),
    assistant("a1", "u1", "toolUse"),
    user("u2", "a1"),
    assistant("a2", "u2", "stop"),
    assistant("a3", "a1", "stop"),
  ];
  assert.deepEqual(shape(messages), [
    { user: "u1", items: ["a1", "a3"], completed: true },
    { user: "u2", items: ["a2"], completed: true },
  ]);
});

test("error/aborted/length不是成功结束", () => {
  for (const reason of ["error", "aborted", "length", "toolUse"] as const) {
    const message = { ...assistant("a1", "u1", reason), content: "" };
    assert.equal(groupConversation([user("u1"), message])[0].completed, false);
    if (reason !== "toolUse") assert.ok(assistantStatus(message));
  }
  assert.equal(
    assistantStatus({
      ...assistant("a1", "u1", "error"),
      errorMessage: "模型失败",
    }),
    "模型失败",
  );
  assert.equal(
    assistantStatus({ ...assistant("a1", "u1"), content: "" }, true),
    "正在生成…",
  );
});
