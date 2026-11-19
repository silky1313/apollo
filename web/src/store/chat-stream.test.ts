import assert from "node:assert/strict";
import test from "node:test";

import type { AgentMessage, ChatEvent } from "../types";
import { applyChatEvent, chatStreamState } from "./chat-stream";

const system = { role: "system", content: "system", timestamp: 0 } satisfies AgentMessage;
const assistant = {
	role: "assistant",
	content: [{ type: "text", text: "searching" }],
	stopReason: "toolUse",
	timestamp: 1,
} as AgentMessage;
const toolResult = {
	role: "toolResult",
	toolCallId: "call-1",
	toolName: "search_videos",
	content: [],
	isError: false,
	timestamp: 2,
} satisfies AgentMessage;

test("reduces raw agent events and replaces tool execution with its persisted result", () => {
	let state = chatStreamState();
	state = applyChatEvent(state, {
		type: "message_end",
		message: system,
		id: "1",
		parentId: null,
		createdAt: "2026-01-01T00:00:00.000Z",
	});
	state = applyChatEvent(state, { type: "message_start", message: assistant });
	assert.equal(state.streamingMessage, assistant);

	const update: ChatEvent = {
		type: "tool_execution_update",
		toolCallId: "call-1",
		toolName: "search_videos",
		args: { query: "银翼杀手" },
		partialResult: {
			content: [{ type: "text", text: "找到 1 条" }],
			details: { count: 1 },
		},
	};
	state = applyChatEvent(state, {
		type: "tool_execution_start",
		toolCallId: "call-1",
		toolName: "search_videos",
		args: { query: "银翼杀手" },
	});
	state = applyChatEvent(state, update);
	assert.equal(state.toolExecutions.get("call-1"), update);

	const end: ChatEvent = {
		type: "tool_execution_end",
		toolCallId: "call-1",
		toolName: "search_videos",
		result: {
			content: [{ type: "text", text: "完成" }],
			details: { count: 1 },
		},
		isError: false,
		durationMs: 12,
	};
	state = applyChatEvent(state, end);
	assert.equal(state.toolExecutions.get("call-1"), end);

	state = applyChatEvent(state, {
		type: "message_end",
		message: toolResult,
		id: "2",
		parentId: "1",
		createdAt: "2026-01-01T00:00:01.000Z",
	});
	assert.equal(state.toolExecutions.has("call-1"), false);
	assert.deepEqual(
		state.messages.map((message) => message.message.role),
		["system", "toolResult"],
	);
});

test("accepts a recovered response whose hidden database parents were collapsed", () => {
	const previous = {
		id: "2",
		parentId: "1",
		createdAt: "2026-01-01T00:00:00.000Z",
		message: {
			role: "assistant",
			content: [{ type: "text", text: "previous" }],
			stopReason: "stop",
		} as AgentMessage,
	};
	let state = chatStreamState([previous]);
	state = applyChatEvent(state, {
		type: "message_end",
		message: { role: "user", content: "retry", timestamp: 2 },
		id: "3",
		parentId: "2",
		createdAt: "2026-01-01T00:00:01.000Z",
	});
	state = applyChatEvent(state, {
		type: "message_end",
		message: {
			role: "assistant",
			content: [{ type: "text", text: "recovered" }],
			stopReason: "stop",
			timestamp: 3,
		} as AgentMessage,
		id: "7",
		parentId: "3",
		createdAt: "2026-01-01T00:00:02.000Z",
	});

	assert.deepEqual(
		state.messages.map(({ id, parentId }) => [id, parentId]),
		[
			["2", "1"],
			["3", "2"],
			["7", "3"],
		],
	);
});
