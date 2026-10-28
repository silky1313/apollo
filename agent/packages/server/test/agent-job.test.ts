import assert from "node:assert/strict";
import test from "node:test";

import type { Agent, AgentEvent, AgentMessage } from "@apollo/agent";

import type { ChatMessage, ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { ChatRepository } from "../src/dao/chat.ts";
import type { AgentFactory } from "../src/harness/agent-factory.ts";
import { AgentJob } from "../src/harness/agent-job.ts";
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

	async softDelete(): Promise<boolean> {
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

	async softDelete(): Promise<void> {}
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
		ready: () => events.push({ type: "content", content: "ready" }),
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
	assert.deepEqual(events, [
		{ type: "content", content: "ready" },
		{ type: "done", userMessageId: "4", assistantMessageId: "5" },
	]);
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
	assert.deepEqual(events, [
		{ type: "content", content: "ready" },
		{ type: "error", error: "write failed" },
	]);
	assert.equal(chats.touchCalls, 0);
});
