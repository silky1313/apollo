import assert from "node:assert/strict";
import test from "node:test";

import { AgentJobManager } from "../src/harness/agent-job-manager.ts";
import { BreakAgentRequestQueueError } from "../src/harness/agent-request-queue.ts";

function deferred() {
	let resolve!: () => void;
	const promise = new Promise<void>((done) => {
		resolve = done;
	});
	return { promise, resolve };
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

test("runs different chats concurrently and the same chat in FIFO order", async () => {
	const gates = new Map<string, ReturnType<typeof deferred>>();
	const started: string[] = [];
	const manager = new AgentJobManager((agentRequest) => ({
		run: async () => {
			started.push(agentRequest.content);
			await gates.get(agentRequest.content)?.promise;
			return { status: "completed" };
		},
	}));
	gates.set("left", deferred());
	gates.set("left-next", deferred());
	gates.set("right", deferred());

	const left = manager.submit(request("left", "left-chat"));
	const leftNext = manager.submit(request("left-next", "left-chat"));
	const right = manager.submit(request("right", "right-chat"));
	await Promise.resolve();
	assert.deepEqual(new Set(started), new Set(["left", "right"]));

	gates.get("left")?.resolve();
	await left;
	await Promise.resolve();
	assert.ok(started.includes("left-next"));
	gates.get("left-next")?.resolve();
	gates.get("right")?.resolve();
	await Promise.all([leftNext, right]);
	manager.sweep();
	await manager.shutdown();
});

test("close rejects new requests and waits for accepted requests", async () => {
	const gate = deferred();
	const manager = new AgentJobManager((agentRequest) => ({
		run: async () => {
			if (agentRequest.content === "first") await gate.promise;
			return { status: "completed" };
		},
	}));
	const first = manager.submit(request("first"));
	const second = manager.submit(request("second"));
	const closing = manager.close(7, "chat");

	await assert.rejects(manager.submit(request("late")), /chat.not_found/);
	gate.resolve();
	await Promise.all([first, second]);
	const release = await closing;
	release.release();
	assert.deepEqual(await manager.submit(request("new")), { status: "completed" });
	await manager.shutdown();
});

test("replaces a broken queue on the next request", async () => {
	let attempts = 0;
	const manager = new AgentJobManager(() => ({
		run: async () => {
			attempts++;
			if (attempts === 1) throw new BreakAgentRequestQueueError(new Error("write failed"));
			return { status: "completed" };
		},
	}));

	await assert.rejects(manager.submit(request("first")), /write failed/);
	assert.deepEqual(await manager.submit(request("second")), { status: "completed" });
	assert.equal(attempts, 2);
	await manager.shutdown();
});
