import assert from "node:assert/strict";
import test from "node:test";

import type { VideoServerClient } from "../src/client/video-server.ts";
import { createMovieTools } from "../src/harness/tool/index.ts";

const userId = 42;

class FakeVideoServer implements VideoServerClient {
	readonly memoryReads: number[] = [];
	readonly memoryWrites: Array<{ userId: number; topic: string; content: string }> = [];
	readonly memoryDeletes: Array<{ userId: number; topic: string }> = [];
	readonly memoryBody = '[{"topic":"avoid_horror","content":"Does not watch horror."}]';

	searchVideos(): Promise<string> {
		return Promise.resolve("[]");
	}

	watchHistory(): Promise<string> {
		return Promise.resolve("{}");
	}

	getMemories(id: number): Promise<string> {
		this.memoryReads.push(id);
		return Promise.resolve(this.memoryBody);
	}

	saveMemory(id: number, topic: string, content: string): Promise<string> {
		this.memoryWrites.push({ userId: id, topic, content });
		return Promise.resolve(JSON.stringify([{ topic, content }]));
	}

	deleteMemory(id: number, topic: string): Promise<string> {
		this.memoryDeletes.push({ userId: id, topic });
		return Promise.resolve("[]");
	}
}

function toolByName(name: string) {
	const videoServer = new FakeVideoServer();
	const tool = createMovieTools(userId, videoServer).find((item) => item.name === name);
	assert.ok(tool, name);
	return { tool, videoServer };
}

function parameterNames(parameters: object): string[] {
	const schema = parameters as { properties?: Record<string, unknown>; required?: string[] };
	return [...Object.keys(schema.properties ?? {}), ...(schema.required ?? [])];
}

test("get_memories takes no parameters and reads the closed-over userId", async () => {
	const { tool, videoServer } = toolByName("get_memories");
	assert.deepEqual(parameterNames(tool.parameters), []);

	const result = await tool.execute("call-1", { userId: userId + 1 } as Record<string, never>, undefined);
	assert.deepEqual(videoServer.memoryReads, [userId]);
	assert.equal(result.content[0]?.type, "text");
	if (result.content[0]?.type === "text") assert.equal(result.content[0].text, videoServer.memoryBody);
});

test("save_memory sends topic and content with the closed-over userId", async () => {
	const { tool, videoServer } = toolByName("save_memory");
	assert.deepEqual(
		parameterNames(tool.parameters).filter((name) => name === "userId"),
		[],
	);
	assert.deepEqual(
		Object.keys((tool.parameters as { properties?: Record<string, unknown> }).properties ?? {}).sort(),
		["content", "topic"],
	);

	const topic = "avoid_horror";
	const content = "Does not watch horror.";
	const result = await tool.execute(
		"call-2",
		{ topic, content, userId: userId + 1 } as { topic: string; content: string },
		undefined,
	);
	assert.deepEqual(videoServer.memoryWrites, [{ userId, topic, content }]);
	assert.equal(result.content[0]?.type, "text");
	if (result.content[0]?.type === "text") {
		assert.equal(result.content[0].text, JSON.stringify([{ topic, content }]));
	}
});

test("delete_memory sends the topic with the closed-over userId", async () => {
	const { tool, videoServer } = toolByName("delete_memory");
	assert.deepEqual(
		Object.keys((tool.parameters as { properties?: Record<string, unknown> }).properties ?? {}),
		["topic"],
	);

	const topic = "avoid_horror";
	const result = await tool.execute("call-3", { topic, userId: userId + 1 } as { topic: string }, undefined);
	assert.deepEqual(videoServer.memoryDeletes, [{ userId, topic }]);
	assert.equal(result.content[0]?.type, "text");
	if (result.content[0]?.type === "text") assert.equal(result.content[0].text, "[]");
});
