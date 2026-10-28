import assert from "node:assert/strict";
import test from "node:test";

import type { Agent, AgentEvent, AgentMessage } from "@apollo/agent";

import type { ChatMessage, ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { ChatRepository } from "../src/dao/chat.ts";
import type { AgentFactory } from "../src/harness/agent-factory.ts";
import { AgentJob } from "../src/harness/agent-job.ts";
import { visibleMessages } from "../src/service/chat-message.ts";
import type { AgentRequest, StreamEvent } from "../src/harness/agent-request-queue.ts";

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0";

class FakeChats implements ChatRepository {
	owned = true;
	titleCalls = 0;
	touchCalls = 0;

	async create(): Promise<string> {
		return chatId;
	}

	async list(): Promise<[]> {
		return [];
	}

	async isOwned(): Promise<boolean> {
		return this.owned;
	}

	async setInitialTitle(): Promise<void> {
		this.titleCalls++;
	}

	async touch(): Promise<void> {
		this.touchCalls++;
	}

	async delete(): Promise<boolean> {
		return true;
	}
}

class FakeMessages implements ChatMessageRepository {
	readonly appended: Array<{ parentId: string | null; message: AgentMessage }> = [];
	rows: ChatMessage[] = [];
	appendError?: Error;

	async list(): Promise<ChatMessage[]> {
		return this.rows;
	}

	async append(_userId: number, _chatId: string, parentId: string | null, message: AgentMessage): Promise<string> {
		if (this.appendError) throw this.appendError;
		this.appended.push({ parentId, message });
		return String(this.rows.length + this.appended.length);
	}
}

class FakeAgent {
	readonly listeners = new Set<(event: AgentEvent, signal: AbortSignal) => Promise<void> | void>();
	readonly controller = new AbortController();
	aborted = false;

	constructor(private readonly events: AgentEvent[]) {}

	subscribe(listener: (event: AgentEvent, signal: AbortSignal) => Promise<void> | void): () => void {
		this.listeners.add(listener);
		return () => this.listeners.delete(listener);
	}

	async prompt(): Promise<void> {
		for (const event of this.events) {
			for (const listener of this.listeners) await listener(event, this.controller.signal);
		}
	}

	abort(): void {
		this.aborted = true;
		this.controller.abort();
	}
}

class FakeFactory implements AgentFactory {
	context?: AgentMessage[];

	constructor(private readonly agent: FakeAgent) {}

	create(_userId: number, messages: AgentMessage[]): Agent {
		this.context = messages;
		return this.agent as unknown as Agent;
	}
}

function stored(id: string, parentId: string | null, payload: AgentMessage): ChatMessage {
	return {
		id,
		parentId,
		userId: 7,
		chatId,
		formatVersion: 1,
		payload,
		createdAt: new Date(Number(id) * 1_000),
		deletedAt: null,
	};
}

function request(events: StreamEvent[], parentId: string | null): AgentRequest {
	return {
		userId: 7,
		chatId,
		content: "new",
		parentId,
		ready: () => undefined,
		emit: (event) => events.push(event),
		signal: new AbortController().signal,
		resolve: () => undefined,
		reject: () => undefined,
	};
}

const user = { role: "user", content: "new", timestamp: 4 } satisfies AgentMessage;
const assistant = {
	role: "assistant",
	content: [{ type: "text", text: "answer" }],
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
	stopReason: "stop",
	timestamp: 5,
} as AgentMessage;

test("loads the selected context and persists the new message chain", async () => {
	const chats = new FakeChats();
	const messages = new FakeMessages();
	const root = { role: "user", content: "root", timestamp: 1 } satisfies AgentMessage;
	const selected = { ...assistant, content: [{ type: "text", text: "selected" }] } as AgentMessage;
	const other = { role: "user", content: "other", timestamp: 3 } satisfies AgentMessage;
	messages.rows = [stored("1", null, root), stored("2", "1", selected), stored("3", "1", other)];
	const agent = new FakeAgent([
		{ type: "message_end", message: user },
		{ type: "tool_execution_start", toolCallId: "call-1", toolName: "search_videos", args: {} },
		{
			type: "tool_execution_end",
			toolCallId: "call-1",
			toolName: "search_videos",
			result: {},
			isError: false,
		},
		{ type: "message_end", message: assistant },
	]);
	const factory = new FakeFactory(agent);
	const events: StreamEvent[] = [];

	const result = await new AgentJob(request(events, "2"), chats, messages, factory).run();

	assert.deepEqual(result, { status: "completed" });
	assert.deepEqual(factory.context, [root, selected]);
	assert.deepEqual(
		messages.appended.map(({ parentId }) => parentId),
		["2", "4"],
	);
	const ends = events.filter((event) => event.type === "message_end");
	assert.deepEqual(
		ends.map((event) => [event.message.id, event.message.parentId, event.message.role]),
		[
			["4", "2", "user"],
			["5", "4", "assistant"],
		],
	);
	assert.equal(ends[1].message.stopReason, "stop");
	assert.equal(events.filter((event) => event.type === "tool").length, 0);
	assert.deepEqual(events.at(-1), { type: "done", userMessageId: "4", assistantMessageId: "5" });
	assert.equal(chats.titleCalls, 1);
	assert.equal(chats.touchCalls, 1);
});

test("a persistence failure emits error and breaks the request queue", async () => {
	const chats = new FakeChats();
	const messages = new FakeMessages();
	messages.appendError = new Error("write failed");
	const factory = new FakeFactory(new FakeAgent([{ type: "message_end", message: user }]));
	const events: StreamEvent[] = [];

	await assert.rejects(new AgentJob(request(events, null), chats, messages, factory).run(), /write failed/);
	assert.deepEqual(events, [{ type: "error", error: "write failed" }]);
	assert.equal(chats.touchCalls, 0);
});

function assistantMessage(
	changes: Partial<Extract<AgentMessage, { role: "assistant" }>> = {},
): Extract<AgentMessage, { role: "assistant" }> {
	return { ...(assistant as Extract<AgentMessage, { role: "assistant" }>), ...changes };
}

function toolResult(toolCallId: string, isError = false): AgentMessage {
	return { role: "toolResult", toolCallId, toolName: "search_videos", content: [], isError, timestamp: 6 };
}

function delta(message: Extract<AgentMessage, { role: "assistant" }>, text: string): AgentEvent {
	return {
		type: "message_update",
		message,
		assistantMessageEvent: { type: "text_delta", contentIndex: 0, delta: text, partial: message },
	};
}

test("multiple assistants keep independent boundaries, tool owners and the refreshed parent chain", async () => {
	const chats = new FakeChats();
	const messages = new FakeMessages();
	const first = assistantMessage({
		content: [
			{ type: "text", text: "searching" },
			{ type: "toolCall", id: "call-1", name: "search_videos", arguments: {} },
		],
		stopReason: "toolUse",
	});
	const empty = assistantMessage({
		content: [{ type: "toolCall", id: "call-2", name: "search_videos", arguments: {} }],
		stopReason: "toolUse",
		timestamp: 7,
	});
	const final = assistantMessage({ timestamp: 9 });
	const agent = new FakeAgent([
		{ type: "message_start", message: user },
		{ type: "message_end", message: user },
		{ type: "message_start", message: first },
		delta(first, "searching"),
		{ type: "message_end", message: first },
		{ type: "tool_execution_start", toolCallId: "call-1", toolName: "search_videos", args: {} },
		{ type: "tool_execution_end", toolCallId: "call-1", toolName: "search_videos", result: {}, isError: false },
		{ type: "message_start", message: toolResult("call-1") },
		{ type: "message_end", message: toolResult("call-1") },
		{ type: "message_start", message: empty },
		{ type: "message_end", message: empty },
		{ type: "message_end", message: toolResult("call-2", true) },
		{ type: "message_start", message: final },
		delta(final, "answer"),
		{ type: "message_end", message: final },
	]);
	const events: StreamEvent[] = [];
	await new AgentJob(request(events, null), chats, messages, new FakeFactory(agent)).run();
	const starts = events.filter((event) => event.type === "message_start");
	const ends = events.filter((event) => event.type === "message_end");
	assert.equal(starts.length, 3);
	assert.equal(new Set(starts.map((event) => event.streamId)).size, 3);
	assert.deepEqual(
		ends.map((event) => [event.message.id, event.message.parentId, event.message.role]),
		[
			["1", null, "user"],
			["2", "1", "assistant"],
			["4", "2", "assistant"],
			["6", "4", "assistant"],
		],
	);
	assert.deepEqual(
		starts.map((event) => event.streamId),
		ends.slice(1).map((event) => event.streamId),
	);
	assert.deepEqual(
		starts.map((event) => event.parentId),
		["1", "2", "4"],
	);
	assert.deepEqual(
		events.filter((event) => event.type === "content").map((event) => event.streamId),
		[starts[0].streamId, starts[2].streamId],
	);
	assert.deepEqual(
		events
			.filter((event) => event.type === "tool")
			.map((event) => [event.toolCallId, event.status, event.streamId]),
		[
			["call-1", "running", starts[0].streamId],
			["call-1", "success", starts[0].streamId],
			["call-2", "error", starts[1].streamId],
		],
	);
	assert.equal(ends[2].message.content, "");
	assert.equal(ends[2].message.stopReason, "toolUse");
	assert.equal(ends[3].message.tools, undefined);
	assert.deepEqual(
		messages.appended.map((message) => message.parentId),
		[null, "1", "2", "3", "4", "5"],
	);
	const refreshed = visibleMessages(
		messages.appended.map(({ parentId, message }, index) => stored(String(index + 1), parentId, message)),
	);
	const streamed = ends.map((event) => structuredClone(event.message));
	for (const event of events) {
		if (event.type !== "tool") continue;
		const owner = streamed[ends.findIndex((end) => end.streamId === event.streamId)];
		owner.tools!.find((tool) => tool.id === event.toolCallId)!.status = event.status;
	}
	assert.deepEqual(JSON.parse(JSON.stringify(refreshed)), streamed);
	assert.deepEqual(events.at(-1), { type: "done", userMessageId: "1", assistantMessageId: "6" });
});

for (const stopReason of ["length", "error", "aborted", "toolUse", "deferred", "pending"] as const) {
	test(`persists ${stopReason} and sends error before compatible done rather than successful completion`, async () => {
		const messages = new FakeMessages();
		const events: StreamEvent[] = [];
		const failed = assistantMessage({ content: [], stopReason, errorMessage: "not completed" });
		await new AgentJob(
			request(events, null),
			new FakeChats(),
			messages,
			new FakeFactory(
				new FakeAgent([
					{ type: "message_end", message: user },
					{ type: "message_end", message: failed },
				]),
			),
		).run();
		assert.equal(messages.appended.length, 2);
		const end = events.filter((event) => event.type === "message_end").at(-1)!;
		assert.equal(
			end.message.stopReason,
			stopReason === "deferred" || stopReason === "pending" ? "error" : stopReason,
		);
		assert.equal(end.message.errorMessage, "not completed");
		assert.deepEqual(events.at(-2), { type: "error", error: "not completed" });
		assert.deepEqual(events.at(-1), { type: "done", userMessageId: "1", assistantMessageId: "2" });
	});
}

test("signal abort persists its final empty assistant without done and filters it from the next context", async () => {
	const messages = new FakeMessages();
	const events: StreamEvent[] = [];
	const controller = new AbortController();
	const failed = assistantMessage({ content: [], stopReason: "aborted", errorMessage: "cancelled" });
	const agent = new FakeAgent([
		{ type: "message_end", message: user },
		{ type: "message_start", message: failed },
		{ type: "message_end", message: failed },
	]);
	const input = request(events, null);
	input.signal = controller.signal;
	input.emit = (event) => {
		events.push(event);
		if (event.type === "message_start") controller.abort();
	};
	assert.deepEqual(await new AgentJob(input, new FakeChats(), messages, new FakeFactory(agent)).run(), {
		status: "aborted",
	});
	assert.equal(agent.aborted, true);
	assert.equal(messages.appended.length, 2);
	assert.equal(events.filter((event) => event.type === "message_end").at(-1)!.message.stopReason, "aborted");
	assert.equal(
		events.some((event) => event.type === "done"),
		false,
	);
	messages.rows = [stored("1", null, user), stored("2", "1", failed)];
	const nextFactory = new FakeFactory(
		new FakeAgent([
			{ type: "message_end", message: user },
			{ type: "message_end", message: assistant },
		]),
	);
	await new AgentJob(request([], "2"), new FakeChats(), messages, nextFactory).run();
	assert.deepEqual(nextFactory.context, [user]);
});

test("a selected hidden tool result is skipped only in the streamed visible parent chain", async () => {
	const messages = new FakeMessages();
	const owner = assistantMessage({
		content: [{ type: "toolCall", id: "call-1", name: "search_videos", arguments: {} }],
		stopReason: "toolUse",
	});
	messages.rows = [stored("1", null, user), stored("2", "1", owner), stored("3", "2", toolResult("call-1"))];
	const factory = new FakeFactory(
		new FakeAgent([
			{ type: "message_end", message: user },
			{ type: "message_end", message: assistant },
		]),
	);
	const events: StreamEvent[] = [];
	await new AgentJob(request(events, "3"), new FakeChats(), messages, factory).run();
	assert.equal(messages.appended[0].parentId, "3");
	assert.equal(events.filter((event) => event.type === "message_end")[0].message.parentId, "2");
	assert.deepEqual(
		factory.context,
		messages.rows.map((row) => row.payload),
	);
});
