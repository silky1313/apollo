import assert from "node:assert/strict";
import test from "node:test";

import { Agent, type AgentMessage, type StreamFn } from "@earendil-works/pi-agent-core";
import type { ChatEvent } from "@apollo/chat-protocol";
import {
	createAssistantMessageEventStream,
	type AssistantMessage,
	type Model,
	type TranscriptContext,
} from "@earendil-works/pi-ai";

import type { CompactionConfig } from "../src/config/config.ts";
import type { ChatMessage, ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { ChatMessagePayload } from "../src/dao/database.ts";
import type { ChatRepository } from "../src/dao/chat.ts";
import type { AgentFactory } from "../src/harness/agent-factory.ts";
import { AgentJob } from "../src/harness/agent-job.ts";
import { buildFrontendProjection } from "../src/harness/chat-context.ts";
import type { AgentRequest } from "../src/harness/agent-request-queue.ts";

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0";
const compaction: CompactionConfig = { enabled: true, reserveTokens: 20, keepRecentTokens: 1 };
const model = {
	id: "test",
	name: "test",
	api: "openai-completions",
	provider: "test",
	baseUrl: "http://test",
	reasoning: false,
	input: ["text"],
	cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
	contextWindow: 100,
	maxTokens: 50,
} as Model<"openai-completions">;

class FakeChats implements ChatRepository {
	async create(): Promise<string> {
		return chatId;
	}
	async list(): Promise<[]> {
		return [];
	}
	async isOwned(): Promise<boolean> {
		return true;
	}
	async setInitialTitle(): Promise<void> {}
	async touch(): Promise<void> {}
	async delete(): Promise<boolean> {
		return true;
	}
}

class FakeMessages implements ChatMessageRepository {
	readonly appended: Array<{ id: string; parentId: string | null; payload: ChatMessagePayload; createdAt: Date }> =
		[];
	rows: ChatMessage[] = [];

	async list(): Promise<ChatMessage[]> {
		return this.rows;
	}

	async append(_userId: number, _chatId: string, parentId: string | null, payload: ChatMessagePayload) {
		const id = String(this.rows.length + this.appended.length + 1);
		const createdAt = new Date(Number(id) * 1_000);
		this.appended.push({ id, parentId, payload, createdAt });
		return { id, createdAt };
	}

	allMessages(): ChatMessage[] {
		return [
			...this.rows,
			...this.appended.map(({ id, parentId, payload, createdAt }) => ({
				id,
				parentId,
				payload,
				createdAt,
				userId: 7,
				chatId,
				formatVersion: 1,
				deletedAt: null,
			})),
		];
	}
}

class StreamingFactory implements AgentFactory {
	readonly primaryContexts: TranscriptContext[] = [];
	summaryCalls = 0;

	constructor(
		private readonly primaryResponses: AssistantMessage[],
		private readonly summaryResponse: AssistantMessage = assistant("checkpoint", "stop", 10),
	) {}

	create(_userId: number, messages: AgentMessage[]): Agent {
		const streamFn: StreamFn = (_model, context) => {
			const isSummary = context.messages.some(
				(message) =>
					message.role === "system" &&
					typeof message.content === "string" &&
					message.content.includes("context summarization assistant"),
			);
			if (isSummary) {
				this.summaryCalls++;
				return completedStream(this.summaryResponse);
			}
			this.primaryContexts.push(context);
			const response = this.primaryResponses.shift();
			if (!response) throw new Error("missing primary response");
			return completedStream(response);
		};
		return new Agent({
			initialState: { systemPrompt: "system", model, messages },
			streamFn,
			getApiKey: () => "key",
		});
	}
}

function completedStream(message: AssistantMessage) {
	const stream = createAssistantMessageEventStream();
	queueMicrotask(() => stream.end(message));
	return stream;
}

function assistant(
	text: string,
	stopReason: AssistantMessage["stopReason"],
	totalTokens: number,
	errorMessage?: string,
): AssistantMessage {
	return {
		role: "assistant",
		content: text === "" ? [] : [{ type: "text", text }],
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
		stopReason,
		errorMessage,
		timestamp: Date.now(),
	};
}

function stored(id: string, parentId: string | null, message: AgentMessage): ChatMessage {
	return {
		id,
		parentId,
		userId: 7,
		chatId,
		formatVersion: 1,
		payload: { type: "message", message },
		createdAt: new Date(Number(id) * 1_000),
		deletedAt: null,
	};
}

function request(events: ChatEvent[], parentId: string): AgentRequest {
	return {
		userId: 7,
		chatId,
		content: "new request",
		parentId,
		ready: () => undefined,
		emit: (event) => events.push(event),
		signal: new AbortController().signal,
		resolve: () => undefined,
		reject: () => undefined,
	};
}

test("compacts before a new run and keeps the SSE parent chain visible", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 10)),
		stored("3", "2", { role: "user", content: "recent request", timestamp: 3 }),
		stored("4", "3", assistant("recent answer", "stop", 90)),
	];
	const factory = new StreamingFactory([assistant("new answer", "stop", 20)]);
	const events: ChatEvent[] = [];

	await new AgentJob(request(events, "4"), new FakeChats(), messages, factory, compaction).run();

	assert.equal(factory.summaryCalls, 1);
	assert.deepEqual(
		messages.appended.map((entry) => entry.payload.type),
		["compaction", "message", "message"],
	);
	const ends = events.filter((event) => event.type === "message_end");
	assert.deepEqual(
		ends.map((event) => [event.id, event.parentId, event.message.role]),
		[
			["6", "4", "user"],
			["7", "6", "assistant"],
		],
	);
	assert.match(JSON.stringify(factory.primaryContexts[0]), /<summary>.*checkpoint.*<\/summary>/s);
});

test("keeps the original provider context when it remains below the threshold", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 10)),
	];
	const factory = new StreamingFactory([assistant("new answer", "stop", 20)]);

	await new AgentJob(request([], "2"), new FakeChats(), messages, factory, compaction).run();

	assert.equal(factory.summaryCalls, 0);
	assert.equal(
		messages.appended.some((entry) => entry.payload.type === "compaction"),
		false,
	);
	assert.doesNotMatch(JSON.stringify(factory.primaryContexts[0]), /<summary>/);
});

test("compacts before the next turn when the completed turn exceeds the threshold", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 10)),
	];
	const toolOwner = assistant("", "toolUse", 90);
	toolOwner.content = [{ type: "toolCall", id: "call-1", name: "search", arguments: {} }];
	const factory = new StreamingFactory([toolOwner, assistant("final", "stop", 20)]);

	await new AgentJob(request([], "2"), new FakeChats(), messages, factory, compaction).run();

	assert.equal(factory.primaryContexts.length, 2);
	assert.doesNotMatch(JSON.stringify(factory.primaryContexts[0]), /<summary>/);
	assert.match(JSON.stringify(factory.primaryContexts[1]), /<summary>.*checkpoint.*<\/summary>/s);
});

test("compacts after the run when the final response exceeds the threshold", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 10)),
	];
	const factory = new StreamingFactory([assistant("large answer", "stop", 90)]);

	await new AgentJob(request([], "2"), new FakeChats(), messages, factory, compaction).run();

	assert.equal(factory.summaryCalls, 1);
	assert.equal(factory.primaryContexts.length, 1);
	assert.doesNotMatch(JSON.stringify(factory.primaryContexts[0]), /<summary>/);
	assert.equal(messages.appended.at(-1)?.payload.type, "compaction");
});

test("continues with the original context when automatic summarization fails", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 10)),
		stored("3", "2", { role: "user", content: "recent request", timestamp: 3 }),
		stored("4", "3", assistant("recent answer", "stop", 90)),
	];
	const factory = new StreamingFactory(
		[assistant("new answer", "stop", 20)],
		assistant("", "error", 0, "summary unavailable"),
	);
	const originalWarn = console.warn;
	console.warn = () => undefined;
	try {
		await new AgentJob(request([], "4"), new FakeChats(), messages, factory, compaction).run();
	} finally {
		console.warn = originalWarn;
	}

	assert.equal(factory.summaryCalls, 1);
	assert.equal(
		messages.appended.some((entry) => entry.payload.type === "compaction"),
		false,
	);
	assert.doesNotMatch(JSON.stringify(factory.primaryContexts[0]), /<summary>/);
});

test("omits the first overflow attempt, compacts, and continues once without another user message", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 0)),
	];
	const overflow = assistant("", "error", 0, "Your input exceeds the context window of this model");
	const factory = new StreamingFactory([overflow, assistant("recovered", "stop", 20)]);
	const events: ChatEvent[] = [];
	const wideWindow = { ...compaction, reserveTokens: 20 };
	const originalWindow = model.contextWindow;
	model.contextWindow = 10_000;
	try {
		await new AgentJob(request(events, "2"), new FakeChats(), messages, factory, wideWindow).run();
	} finally {
		model.contextWindow = originalWindow;
	}

	assert.equal(factory.summaryCalls, 1);
	assert.deepEqual(
		messages.appended.map((entry) => entry.payload.type),
		["message", "message", "context_edit", "compaction", "message"],
	);
	const failed = messages.appended[1];
	const edit = messages.appended[2].payload;
	assert.equal(edit.type, "context_edit");
	if (edit.type !== "context_edit") assert.fail("expected context edit");
	assert.equal(edit.targetId, failed.id);
	assert.equal(edit.replacement, null);

	const ends = events.filter((event) => event.type === "message_end");
	assert.deepEqual(
		ends.map((event) => [event.id, event.parentId, event.message.role]),
		[
			["3", "2", "user"],
			["7", "3", "assistant"],
		],
	);
	assert.equal(factory.primaryContexts.length, 2);
	assert.doesNotMatch(JSON.stringify(factory.primaryContexts[1]), /context window/i);
	assert.equal(factory.primaryContexts[1].messages.filter((message) => message.role === "user").length, 2);
	assert.deepEqual(
		buildFrontendProjection(messages.allMessages()).map(({ id, parentId }) => [id, parentId]),
		[
			["1", null],
			["2", "1"],
			["3", "2"],
			["7", "3"],
		],
	);
});

test("stops after one overflow recovery and emits only the final failed attempt", async () => {
	const messages = new FakeMessages();
	messages.rows = [
		stored("1", null, { role: "user", content: "old request", timestamp: 1 }),
		stored("2", "1", assistant("old answer", "stop", 0)),
	];
	const overflow = () => assistant("", "error", 0, "Your input exceeds the context window of this model");
	const factory = new StreamingFactory([overflow(), overflow()]);
	const events: ChatEvent[] = [];
	const originalWindow = model.contextWindow;
	model.contextWindow = 10_000;
	try {
		await new AgentJob(request(events, "2"), new FakeChats(), messages, factory, compaction).run();
	} finally {
		model.contextWindow = originalWindow;
	}

	assert.equal(factory.summaryCalls, 1);
	assert.equal(factory.primaryContexts.length, 2);
	assert.equal(messages.appended.filter((entry) => entry.payload.type === "compaction").length, 1);
	assert.equal(messages.appended.filter((entry) => entry.payload.type === "context_edit").length, 1);
	const ends = events.filter((event) => event.type === "message_end");
	assert.deepEqual(
		ends.map((event) => [
			event.id,
			event.parentId,
			event.message.role,
			event.message.role === "assistant" ? event.message.stopReason : undefined,
		]),
		[
			["3", "2", "user", undefined],
			["7", "3", "assistant", "error"],
		],
	);
});
