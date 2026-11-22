import assert from "node:assert/strict";
import test from "node:test";

import type { Agent, AgentEvent, AgentMessage } from "@earendil-works/pi-agent-core";
import type { ChatEvent } from "@apollo/chat-protocol";

import type { ChatMessage, ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { ChatMessagePayload } from "../src/dao/database.ts";
import type { ChatRepository } from "../src/dao/chat.ts";
import type { AgentFactory } from "../src/harness/agent-factory.ts";
import { AgentJob } from "../src/harness/agent-job.ts";
import type { AgentRequest } from "../src/harness/agent-request-queue.ts";
import type { ChatMessageDto } from "../src/service/chat.ts";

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
	readonly appended: Array<{ parentId: string | null; payload: ChatMessagePayload }> = [];
	rows: ChatMessage[] = [];
	appendError?: Error;

	async list(): Promise<ChatMessage[]> {
		return this.rows;
	}

	async append(_userId: number, _chatId: string, parentId: string | null, payload: ChatMessagePayload) {
		if (this.appendError) throw this.appendError;
		this.appended.push({ parentId, payload });
		const id = String(this.rows.length + this.appended.length);
		return { id, createdAt: new Date(Number(id) * 1_000) };
	}
}

class FakeAgent {
	readonly listeners = new Set<(event: AgentEvent, signal: AbortSignal) => Promise<void> | void>();
	readonly controller = new AbortController();
	readonly state = { messages: [] as AgentMessage[] };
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
		if (!this.events.some((event) => event.type === "agent_end")) {
			const messages = this.events.flatMap((event) => (event.type === "message_end" ? [event.message] : []));
			const event: AgentEvent = { type: "agent_end", messages };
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
		this.agent.state.messages = messages[0]?.role === "system" ? [...messages] : [system, ...messages];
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
		payload: { type: "message", message: payload },
		createdAt: new Date(Number(id) * 1_000),
		deletedAt: null,
	};
}

function request(events: ChatEvent[], parentId: string | null): AgentRequest {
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
const system = { role: "system", content: "system", timestamp: 0 } satisfies AgentMessage;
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
	const events: ChatEvent[] = [];

	const result = await new AgentJob(request(events, "2"), chats, messages, factory).run();

	assert.deepEqual(result, { status: "completed" });
	assert.deepEqual(factory.context, [root, selected]);
	assert.deepEqual(
		messages.appended.map(({ parentId }) => parentId),
		["2", "4"],
	);
	const ends = events.filter((event) => event.type === "message_end");
	assert.deepEqual(
		ends.map((event) => [event.id, event.parentId, event.message.role]),
		[
			["4", "2", "user"],
			["5", "4", "assistant"],
		],
	);
	const persistedAssistant = ends[1].message;
	if (persistedAssistant.role !== "assistant") assert.fail("expected assistant message");
	assert.equal(persistedAssistant.stopReason, "stop");
	assert.deepEqual(
		events
			.filter((event) => event.type === "tool_execution_start" || event.type === "tool_execution_end")
			.map((event) => [
				event.toolCallId,
				event.toolName,
				event.type === "tool_execution_end" ? event.isError : undefined,
			]),
		[
			["call-1", "search_videos", undefined],
			["call-1", "search_videos", false],
		],
	);
	assert.equal(events.at(-1)?.type, "agent_end");
	assert.equal(chats.titleCalls, 1);
	assert.equal(chats.touchCalls, 1);
});

test("a persistence failure ends without agent_end and breaks the request queue", async () => {
	const chats = new FakeChats();
	const messages = new FakeMessages();
	messages.appendError = new Error("write failed");
	const factory = new FakeFactory(new FakeAgent([{ type: "message_end", message: user }]));
	const events: ChatEvent[] = [];

	await assert.rejects(new AgentJob(request(events, null), chats, messages, factory).run(), /write failed/);
	assert.deepEqual(events, []);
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
		{ type: "message_start", message: system },
		{ type: "message_end", message: system },
		{ type: "message_start", message: user },
		{ type: "message_end", message: user },
		{ type: "message_start", message: first },
		delta(first, "searching"),
		{ type: "message_end", message: first },
		{ type: "tool_execution_start", toolCallId: "call-1", toolName: "search_videos", args: {} },
		{
			type: "tool_execution_update",
			toolCallId: "call-1",
			toolName: "search_videos",
			args: {},
			partialResult: { content: [{ type: "text", text: "partial" }], details: { count: 1 } },
		},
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
	const events: ChatEvent[] = [];
	await new AgentJob(request(events, null), chats, messages, new FakeFactory(agent)).run();
	const starts = events.filter((event) => event.type === "message_start");
	const ends = events.filter((event) => event.type === "message_end");
	assert.deepEqual(
		starts.map((event) => event.message.role),
		["user", "assistant", "toolResult", "assistant", "assistant"],
	);
	assert.deepEqual(
		ends.map((event) => [event.id, event.parentId, event.message.role]),
		[
			["1", null, "user"],
			["2", "1", "assistant"],
			["3", "2", "toolResult"],
			["4", "3", "assistant"],
			["5", "4", "toolResult"],
			["6", "5", "assistant"],
		],
	);
	assert.deepEqual(
		events
			.filter((event) => event.type === "message_update")
			.map((event) =>
				event.assistantMessageEvent.type === "text_delta" ? event.assistantMessageEvent.delta : undefined,
			),
		["searching", "answer"],
	);
	assert.deepEqual(
		events
			.filter((event) => event.type === "tool_execution_start" || event.type === "tool_execution_end")
			.map((event) => [
				event.toolCallId,
				event.type,
				event.type === "tool_execution_end" ? event.isError : undefined,
			]),
		[
			["call-1", "tool_execution_start", undefined],
			["call-1", "tool_execution_end", false],
		],
	);
	const update = events.find((event) => event.type === "tool_execution_update");
	assert.deepEqual(update?.partialResult, {
		content: [{ type: "text", text: "partial" }],
		details: { count: 1 },
	});
	assert.deepEqual(ends[3].message.content, empty.content);
	assert.equal(ends[2].message.role, "toolResult");
	assert.equal(ends[2].message.toolName, "search_videos");
	assert.equal(ends[2].message.isError, false);
	assert.equal(ends[4].message.role, "toolResult");
	assert.equal(ends[4].message.isError, true);
	assert.deepEqual(
		messages.appended.map((message) => message.parentId),
		[null, "1", "2", "3", "4", "5"],
	);
	const refreshed: ChatMessageDto[] = messages.appended.map(({ parentId, payload }, index) => {
		if (payload.type !== "message") assert.fail("expected message entry");
		return {
			id: String(index + 1),
			parentId,
			createdAt: new Date((index + 1) * 1_000).toISOString(),
			message: payload.message,
		};
	});
	assert.deepEqual(
		refreshed,
		ends.map(({ id, parentId, createdAt, message }) => ({ id, parentId, createdAt, message })),
	);
	assert.equal(events.at(-1)?.type, "agent_end");
});

for (const stopReason of ["length", "error", "aborted", "toolUse", "deferred", "pending"] as const) {
	test(`persists ${stopReason} and completes with the original agent events`, async () => {
		const messages = new FakeMessages();
		const events: ChatEvent[] = [];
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
		if (end.message.role !== "assistant") assert.fail("expected assistant message");
		assert.equal(end.message.stopReason, stopReason);
		assert.equal(end.message.errorMessage, "not completed");
		assert.equal(events.at(-1)?.type, "agent_end");
	});
}

test("signal abort persists its final empty assistant without done and filters it from the next context", async () => {
	const messages = new FakeMessages();
	const events: ChatEvent[] = [];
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
	const aborted = events.filter((event) => event.type === "message_end").at(-1)!.message;
	if (aborted.role !== "assistant") assert.fail("expected assistant message");
	assert.equal(aborted.stopReason, "aborted");
	assert.equal(
		events.some((event) => event.type === "agent_end"),
		false,
	);
	messages.rows = [stored("1", null, system), stored("2", "1", user), stored("3", "2", failed)];
	const nextFactory = new FakeFactory(
		new FakeAgent([
			{ type: "message_end", message: user },
			{ type: "message_end", message: assistant },
		]),
	);
	await new AgentJob(request([], "3"), new FakeChats(), messages, nextFactory).run();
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
	const events: ChatEvent[] = [];
	await new AgentJob(request(events, "3"), new FakeChats(), messages, factory).run();
	assert.equal(messages.appended[0].parentId, "3");
	assert.equal(events.filter((event) => event.type === "message_end")[0].parentId, "3");
	assert.deepEqual(
		factory.context,
		messages.rows.map((row) => (row.payload.type === "message" ? row.payload.message : assert.fail())),
	);
});
