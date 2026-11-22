import assert from "node:assert/strict";
import test from "node:test";

import type { AgentMessage } from "@earendil-works/pi-agent-core";

import type { ChatMessage } from "../src/dao/chat-message.ts";
import type { ChatMessagePayload } from "../src/dao/database.ts";
import { buildChatMessagePath, buildFrontendProjection, buildModelProjection } from "../src/harness/chat-context.ts";

const user = (content: string, timestamp: number): AgentMessage => ({ role: "user", content, timestamp });
const assistant = (
	content: string,
	timestamp: number,
	stopReason = "stop",
): Extract<AgentMessage, { role: "assistant" }> =>
	({
		role: "assistant",
		content: [{ type: "text", text: content }],
		api: "openai-completions",
		provider: "test",
		model: "test",
		usage: {
			input: 0,
			output: 0,
			cacheRead: 0,
			cacheWrite: 0,
			totalTokens: 0,
			cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
		},
		stopReason,
		timestamp,
	}) as Extract<AgentMessage, { role: "assistant" }>;

function chatMessage(id: string, parentId: string | null, payload: ChatMessagePayload): ChatMessage {
	return {
		id,
		parentId,
		userId: 7,
		chatId: "chat",
		formatVersion: 1,
		payload,
		createdAt: new Date(Number(id.replace(/\D/g, "") || "1") * 1_000),
		deletedAt: null,
	};
}

function normalChatMessage(id: string, parentId: string | null, message: AgentMessage): ChatMessage {
	return chatMessage(id, parentId, { type: "message", message });
}

function messageOf(chatMessage: ChatMessage): AgentMessage {
	if (chatMessage.payload.type !== "message") return assert.fail("expected normal chat message");
	return chatMessage.payload.message;
}

test("builds only the selected entry branch", () => {
	const root = normalChatMessage("1", null, user("root", 1));
	const selected = normalChatMessage("2", "1", assistant("selected", 2));
	const sibling = normalChatMessage("3", "1", assistant("sibling", 3));

	assert.deepEqual(buildChatMessagePath([root, selected, sibling], "2"), [root, selected]);
	assert.deepEqual(buildModelProjection([root, selected, sibling], "2").messages, [
		root.payload.type === "message" ? root.payload.message : assert.fail(),
		selected.payload.type === "message" ? selected.payload.message : assert.fail(),
	]);
});

test("projects the latest compaction summary with retained and later messages", () => {
	const entries = [
		normalChatMessage("1", null, user("old", 1)),
		normalChatMessage("2", "1", assistant("old answer", 2)),
		normalChatMessage("3", "2", user("kept", 3)),
		normalChatMessage("4", "3", assistant("kept answer", 4)),
		chatMessage("5", "4", {
			type: "compaction",
			summary: "old summary",
			firstKeptEntryId: "3",
			tokensBefore: 100,
		}),
		normalChatMessage("6", "5", user("new", 6)),
	];

	const projected = buildModelProjection(entries, "6").messages;
	assert.deepEqual(
		projected.map((message) => message.role),
		["user", "user", "assistant", "user"],
	);
	const summary = projected[0];
	assert.equal(summary.role, "user");
	assert.match(JSON.stringify(summary.content), /<summary>.*old summary.*<\/summary>/s);
	assert.equal(projected[1], (entries[2].payload as Extract<ChatMessagePayload, { type: "message" }>).message);
});

test("applies branch-local context edits without mutating the stored message", () => {
	const original = assistant("large result", 2);
	const root = normalChatMessage("1", null, user("root", 1));
	const target = normalChatMessage("2", "1", original);
	const omitted = chatMessage("3", "2", { type: "context_edit", targetId: "2", replacement: null });
	const sibling = normalChatMessage("4", "2", user("sibling", 4));

	assert.deepEqual(buildModelProjection([root, target, omitted, sibling], "3").messages, [messageOf(root)]);
	assert.deepEqual(buildModelProjection([root, target, omitted, sibling], "4").messages, [
		messageOf(root),
		original,
		messageOf(sibling),
	]);
	assert.equal((target.payload as Extract<ChatMessagePayload, { type: "message" }>).message, original);
});

test("replaces only editable content in the model projection", () => {
	const target = normalChatMessage("2", "1", assistant("large", 2));
	const entries = [
		normalChatMessage("1", null, user("root", 1)),
		target,
		chatMessage("3", "2", {
			type: "context_edit",
			targetId: "2",
			replacement: { content: "short" },
		}),
	];
	const projected = buildModelProjection(entries, "3").messages;
	const replaced = projected[1];
	assert.equal(replaced.role, "assistant");
	assert.deepEqual(replaced.content, [{ type: "text", text: "short" }]);
	const originalMessage = messageOf(target);
	if (originalMessage.role !== "assistant" || originalMessage.content[0]?.type !== "text") {
		return assert.fail("expected assistant text");
	}
	assert.equal(originalMessage.content[0].text, "large");
});

test("frontend projection hides internal entries and recovered failures while collapsing parents", () => {
	const entries = [
		normalChatMessage("1", null, user("question", 1)),
		normalChatMessage("2", "1", assistant("", 2, "error")),
		chatMessage("3", "2", { type: "context_edit", targetId: "2", replacement: null }),
		chatMessage("4", "3", {
			type: "compaction",
			summary: "summary",
			firstKeptEntryId: "1",
			tokensBefore: 100,
		}),
		normalChatMessage("5", "4", assistant("answer", 5)),
	];

	const visible = buildFrontendProjection(entries);
	assert.deepEqual(
		visible.map(({ id, parentId }) => [id, parentId]),
		[
			["1", null],
			["5", "1"],
		],
	);
});
