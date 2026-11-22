import assert from "node:assert/strict";
import test from "node:test";

import type { Agent, AgentEvent, AgentMessage } from "@earendil-works/pi-agent-core";

import type { ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { ChatRepository } from "../src/dao/chat.ts";
import type { AgentFactory } from "../src/harness/agent-factory.ts";
import { AgentJobManager } from "../src/harness/agent-job-manager.ts";
import { BreakAgentRequestQueueError } from "../src/harness/agent-request-queue.ts";

function deferred() {
	let resolve!: () => void;
	const promise = new Promise<void>((done) => {
		resolve = done;
	});
	return { promise, resolve };
}

async function waitUntil(condition: () => boolean): Promise<void> {
	for (let attempt = 0; attempt < 20; attempt++) {
		if (condition()) return;
		await Promise.resolve();
	}
	assert.fail("condition was not met");
}

function request(content: string, chatId = "chat") {
	return {
		userId: 7,
		chatId,
		content,
		parentId: null,
		ready: () => undefined,
		emit: () => undefined,
		signal: new AbortController().signal,
	};
}

class FakeChats implements ChatRepository {
	async create(): Promise<string> {
		return "chat";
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
	private nextId = 1;

	async list(): Promise<[]> {
		return [];
	}

	async append() {
		const id = String(this.nextId++);
		return { id, createdAt: new Date(Number(id) * 1_000) };
	}
}

const system = { role: "system", content: "system", timestamp: 0 } satisfies AgentMessage;

const assistant = {
	role: "assistant",
	content: [{ type: "text", text: "done" }],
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
	timestamp: 1,
} as AgentMessage;

class FakeAgent {
	private readonly listeners = new Set<(event: AgentEvent, signal: AbortSignal) => Promise<void> | void>();
	private readonly controller = new AbortController();
	readonly state = { messages: [system] as AgentMessage[] };

	constructor(private readonly runPrompt: (content: string) => Promise<void>) {}

	subscribe(listener: (event: AgentEvent, signal: AbortSignal) => Promise<void> | void): () => void {
		this.listeners.add(listener);
		return () => this.listeners.delete(listener);
	}

	async prompt(content: string): Promise<void> {
		await this.runPrompt(content);
		const user = { role: "user", content, timestamp: 1 } satisfies AgentMessage;
		await this.emit({ type: "message_end", message: user });
		await this.emit({ type: "message_end", message: assistant });
		await this.emit({ type: "agent_end", messages: [user, assistant] });
	}

	abort(): void {
		this.controller.abort();
	}

	private async emit(event: AgentEvent): Promise<void> {
		for (const listener of this.listeners) await listener(event, this.controller.signal);
	}
}

class FakeFactory implements AgentFactory {
	constructor(private readonly runPrompt: (content: string) => Promise<void>) {}

	create(): Agent {
		return new FakeAgent(this.runPrompt) as unknown as Agent;
	}
}

function manager(runPrompt: (content: string) => Promise<void>): AgentJobManager {
	return new AgentJobManager(new FakeChats(), new FakeMessages(), new FakeFactory(runPrompt));
}

test("runs different chats concurrently and the same chat in FIFO order", async () => {
	const gates = new Map<string, ReturnType<typeof deferred>>();
	const started: string[] = [];
	const jobManager = manager(async (content) => {
		started.push(content);
		await gates.get(content)?.promise;
	});
	gates.set("left", deferred());
	gates.set("left-next", deferred());
	gates.set("right", deferred());

	const left = jobManager.submit(request("left", "left-chat"));
	const leftNext = jobManager.submit(request("left-next", "left-chat"));
	const right = jobManager.submit(request("right", "right-chat"));
	await waitUntil(() => started.length === 2);
	assert.deepEqual(new Set(started), new Set(["left", "right"]));

	gates.get("left")?.resolve();
	await left;
	await waitUntil(() => started.includes("left-next"));
	gates.get("left-next")?.resolve();
	gates.get("right")?.resolve();
	await Promise.all([leftNext, right]);
	jobManager.sweep();
	await jobManager.shutdown();
});

test("close rejects new requests and waits for accepted requests", async () => {
	const gate = deferred();
	const jobManager = manager(async (content) => {
		if (content === "first") await gate.promise;
	});
	const first = jobManager.submit(request("first"));
	const second = jobManager.submit(request("second"));
	const closing = jobManager.close(7, "chat");

	await assert.rejects(jobManager.submit(request("late")), /chat.not_found/);
	gate.resolve();
	await Promise.all([first, second]);
	const release = await closing;
	release.release();
	assert.deepEqual(await jobManager.submit(request("new")), { status: "completed" });
	await jobManager.shutdown();
});

test("replaces a broken queue on the next request", async () => {
	let attempts = 0;
	const jobManager = manager(async () => {
		attempts++;
		if (attempts === 1) throw new BreakAgentRequestQueueError(new Error("write failed"));
	});

	await assert.rejects(jobManager.submit(request("first")), /write failed/);
	assert.deepEqual(await jobManager.submit(request("second")), { status: "completed" });
	assert.equal(attempts, 2);
	await jobManager.shutdown();
});
