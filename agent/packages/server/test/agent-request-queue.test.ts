import assert from "node:assert/strict";
import test from "node:test";

import {
	AgentRequestQueue,
	BreakAgentRequestQueueError,
	type AgentRequestInput,
} from "../src/harness/agent-request-queue.ts";

function deferred() {
	let resolve!: () => void;
	const promise = new Promise<void>((done) => {
		resolve = done;
	});
	return { promise, resolve };
}

function input(content: string, controller = new AbortController()): AgentRequestInput {
	return {
		userId: 7,
		chatId: "chat",
		content,
		parentId: null,
		ready: () => undefined,
		emit: () => undefined,
		signal: controller.signal,
	};
}

test("serializes requests and skips a cancelled pending request", async () => {
	const gate = deferred();
	const started: string[] = [];
	const cancelled = new AbortController();
	const queue = new AgentRequestQueue(async (request) => {
		started.push(request.content);
		if (request.content === "first") await gate.promise;
		return { status: "completed" };
	});

	const first = queue.submit(input("first"));
	const skipped = queue.submit(input("skipped", cancelled));
	const last = queue.submit(input("last"));
	cancelled.abort();
	assert.deepEqual(started, ["first"]);

	gate.resolve();
	assert.deepEqual(await first, { status: "completed" });
	assert.deepEqual(await skipped, { status: "aborted" });
	assert.deepEqual(await last, { status: "completed" });
	assert.deepEqual(started, ["first", "last"]);
	assert.equal(queue.isIdle(), true);
});

test("a breaking error rejects pending requests and closes the queue", async () => {
	const failure = new BreakAgentRequestQueueError(new Error("write failed"));
	const queue = new AgentRequestQueue(async () => {
		throw failure;
	});

	const current = queue.submit(input("current"));
	const pending = queue.submit(input("pending"));
	await assert.rejects(current, /write failed/);
	await assert.rejects(pending, /write failed/);
	await assert.rejects(queue.submit(input("late")), /broken/);
});

test("close waits for accepted requests and rejects new requests", async () => {
	const gate = deferred();
	const queue = new AgentRequestQueue(async () => {
		await gate.promise;
		return { status: "completed" };
	});
	const current = queue.submit(input("current"));
	const closing = queue.close();

	await assert.rejects(queue.submit(input("late")), /closed/);
	gate.resolve();
	await current;
	await closing;
});
