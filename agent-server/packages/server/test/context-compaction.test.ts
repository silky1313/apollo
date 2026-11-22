import assert from "node:assert/strict";
import test from "node:test";

import type { AgentMessage } from "@earendil-works/pi-agent-core";

import type { ChatMessage } from "../src/dao/chat-message.ts";
import type { ChatMessagePayload } from "../src/dao/database.ts";
import { estimateContextTokens, prepareCompaction, shouldCompact } from "../src/harness/context-compaction.ts";

const settings = { enabled: true, reserveTokens: 20, keepRecentTokens: 20 };

function user(content: string, timestamp: number): AgentMessage {
	return { role: "user", content, timestamp };
}

function assistant(content: string, timestamp: number, totalTokens = 0): Extract<AgentMessage, { role: "assistant" }> {
	return {
		role: "assistant",
		content: [{ type: "text", text: content }],
		api: "openai-completions",
		provider: "test",
		model: "test",
		usage: {
			input: totalTokens,
			output: 0,
			cacheRead: 0,
			cacheWrite: 0,
			totalTokens,
			cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
		},
		stopReason: "stop",
		timestamp,
	};
}

function chatMessage(id: string, parentId: string | null, payload: ChatMessagePayload): ChatMessage {
	return {
		id,
		parentId,
		userId: 7,
		chatId: "chat",
		formatVersion: 1,
		payload,
		createdAt: new Date(Number(id) * 1_000),
		deletedAt: null,
	};
}

function normalChatMessage(id: string, parentId: string | null, message: AgentMessage): ChatMessage {
	return chatMessage(id, parentId, { type: "message", message });
}

function messageOf(value: ChatMessage): AgentMessage {
	if (value.payload.type !== "message") return assert.fail("expected message entry");
	return value.payload.message;
}

test("uses valid assistant usage plus messages appended after it", () => {
	const messages = [user("before", 1), assistant("answer", 2, 90), user("after", 3)];
	assert.ok(estimateContextTokens(messages) > 90);
	assert.equal(shouldCompact(messages, 100, settings), true);
	assert.equal(shouldCompact(messages, 200, settings), false);
});

test("prepares a checkpoint that retains a recent user turn", () => {
	const entries = [
		normalChatMessage("1", null, user("old request", 1)),
		normalChatMessage("2", "1", assistant("old answer", 2)),
		normalChatMessage("3", "2", user("recent request", 3)),
		normalChatMessage("4", "3", assistant("recent answer", 4)),
	];
	const preparation = prepareCompaction(entries, "4", 1, 100);
	assert.ok(preparation);
	assert.equal(preparation.firstKeptEntryId, "3");
	assert.deepEqual(preparation.messagesToSummarize, [
		(entries[0].payload as Extract<ChatMessagePayload, { type: "message" }>).message,
		(entries[1].payload as Extract<ChatMessagePayload, { type: "message" }>).message,
	]);
});

test("retains the whole user turn when the threshold lands in a tool result", () => {
	const toolOwner = {
		...assistant("", 4),
		content: [{ type: "toolCall" as const, id: "call-1", name: "search", arguments: {} }],
		stopReason: "toolUse" as const,
	};
	const toolResult = {
		role: "toolResult" as const,
		toolCallId: "call-1",
		toolName: "search",
		content: [{ type: "text" as const, text: "x".repeat(4_000) }],
		isError: false,
		timestamp: 5,
	};
	const entries = [
		normalChatMessage("1", null, user("old request", 1)),
		normalChatMessage("2", "1", assistant("old answer", 2)),
		normalChatMessage("3", "2", user("current request", 3)),
		normalChatMessage("4", "3", toolOwner),
		normalChatMessage("5", "4", toolResult),
		normalChatMessage("6", "5", assistant("final", 6)),
	];
	const preparation = prepareCompaction(entries, "6", 100, 2_000);
	assert.ok(preparation);
	assert.equal(preparation.firstKeptEntryId, "3");
	assert.deepEqual(preparation.messagesToSummarize, [messageOf(entries[0]), messageOf(entries[1])]);
});

test("does not split a single oversized user turn", () => {
	const entries = [
		normalChatMessage("1", null, user("request", 1)),
		normalChatMessage("2", "1", assistant("x".repeat(4_000), 2)),
	];

	assert.equal(prepareCompaction(entries, "2", 100, 2_000), null);
});

test("retains the whole user turn when the suffix ends in a tool result", () => {
	const toolOwner = {
		...assistant("", 4),
		content: [{ type: "toolCall" as const, id: "call-1", name: "search", arguments: {} }],
		stopReason: "toolUse" as const,
	};
	const toolResult = {
		role: "toolResult" as const,
		toolCallId: "call-1",
		toolName: "search",
		content: [{ type: "text" as const, text: "x".repeat(4_000) }],
		isError: false,
		timestamp: 5,
	};
	const entries = [
		normalChatMessage("1", null, user("old request", 1)),
		normalChatMessage("2", "1", assistant("old answer", 2)),
		normalChatMessage("3", "2", user("current request", 3)),
		normalChatMessage("4", "3", toolOwner),
		normalChatMessage("5", "4", toolResult),
	];

	const preparation = prepareCompaction(entries, "5", 100, 2_000);
	assert.ok(preparation);
	assert.equal(preparation.firstKeptEntryId, "3");
	assert.deepEqual(preparation.messagesToSummarize.at(-1), messageOf(entries[1]));
});

test("rolls the previous summary together with newly expired messages", () => {
	const entries = [
		normalChatMessage("1", null, user("old", 1)),
		normalChatMessage("2", "1", assistant("old answer", 2)),
		normalChatMessage("3", "2", user("previously kept", 3)),
		chatMessage("4", "3", {
			type: "compaction",
			summary: "previous summary",
			firstKeptEntryId: "3",
			tokensBefore: 100,
		}),
		normalChatMessage("5", "4", assistant("new answer", 5)),
		normalChatMessage("6", "5", user("new request", 6)),
		normalChatMessage("7", "6", assistant("latest", 7)),
	];
	const preparation = prepareCompaction(entries, "7", 1, 200);
	assert.ok(preparation);
	assert.equal(preparation.previousSummary, "previous summary");
	assert.equal(preparation.firstKeptEntryId, "6");
	assert.deepEqual(preparation.messagesToSummarize, [
		(entries[2].payload as Extract<ChatMessagePayload, { type: "message" }>).message,
		(entries[4].payload as Extract<ChatMessagePayload, { type: "message" }>).message,
	]);
});
