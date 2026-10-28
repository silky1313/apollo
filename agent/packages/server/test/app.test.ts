import assert from "node:assert/strict";
import type { AddressInfo } from "node:net";
import test from "node:test";

import type { AgentMessage } from "@apollo/agent";
import express from "express";

import type { ChatMessage, ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { Chat, ChatRepository } from "../src/dao/chat.ts";
import { createChatHandler } from "../src/handler/chat.ts";
import { errorHandler, notFoundHandler } from "../src/handler/errors.ts";
import { encodeSSE } from "../src/handler/sse.ts";
import type { StreamEvent } from "../src/harness/agent-request-queue.ts";
import { ChatService, type AgentJobs } from "../src/service/chat.ts";

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0";

class FakeChats implements ChatRepository {
	readonly calls: string[] = [];
	deleteResult = true;
	chats: Chat[] = [];

	async create(userId: number): Promise<string> {
		this.calls.push(`create:${userId}`);
		return chatId;
	}

	async list(userId: number): Promise<Chat[]> {
		this.calls.push(`list:${userId}`);
		return this.chats;
	}

	async isOwned(userId: number, id: string): Promise<boolean> {
		this.calls.push(`owned:${userId}:${id}`);
		return true;
	}

	async setInitialTitle(userId: number, id: string, title: string): Promise<void> {
		this.calls.push(`title:${userId}:${id}:${title}`);
	}

	async touch(userId: number, id: string): Promise<void> {
		this.calls.push(`touch:${userId}:${id}`);
	}

	async delete(userId: number, id: string, deletedAt: Date): Promise<boolean> {
		this.calls.push(`delete:${userId}:${id}:${deletedAt.toISOString()}`);
		return this.deleteResult;
	}
}

class FakeMessages implements ChatMessageRepository {
	readonly calls: string[] = [];
	rows: ChatMessage[] = [];

	async list(userId: number, id: string): Promise<ChatMessage[]> {
		this.calls.push(`list:${userId}:${id}`);
		return this.rows;
	}

	async append(): Promise<string> {
		throw new Error("not used");
	}
}

const sendEvents: StreamEvent[] = [
	{
		type: "message_end",
		streamId: "user-stream",
		message: {
			id: "1",
			parentId: null,
			role: "user",
			content: "推荐一部电影",
			createdAt: "2026-01-01T00:00:00.000Z",
		},
	},
	{ type: "message_start", streamId: "assistant-stream", parentId: "1", createdAt: "2026-01-01T00:00:01.000Z" },
	{ type: "content", content: "推荐内容", streamId: "assistant-stream" },
	{ type: "tool", toolCallId: "call-1", toolName: "search_videos", status: "running", streamId: "assistant-stream" },
	{
		type: "message_end",
		streamId: "assistant-stream",
		message: {
			id: "2",
			parentId: "1",
			role: "assistant",
			content: "推荐内容",
			createdAt: "2026-01-01T00:00:01.000Z",
			stopReason: "stop",
			tools: [{ id: "call-1", name: "search_videos", status: "running" }],
		},
	},
	{ type: "done", userMessageId: "1", assistantMessageId: "2" },
];

class FakeJobs implements AgentJobs {
	readonly calls: string[] = [];

	async submit(request: Parameters<AgentJobs["submit"]>[0]): Promise<{ status: "completed" }> {
		this.calls.push(`submit:${request.userId}:${request.chatId}:${request.parentId ?? "null"}:${request.content}`);
		request.ready();
		for (const event of sendEvents) request.emit(event);
		return { status: "completed" };
	}

	async close(userId: number, id: string) {
		this.calls.push(`close:${userId}:${id}`);
		return { release: () => this.calls.push(`release:${userId}:${id}`) };
	}
}

async function fixture() {
	const chats = new FakeChats();
	const messages = new FakeMessages();
	const jobs = new FakeJobs();
	const cookies: Array<string | undefined> = [];
	const auth = {
		authenticate: async (cookie: string | undefined) => {
			cookies.push(cookie);
			return 7;
		},
	};
	const service = new ChatService(chats, messages, jobs);
	const app = express();
	app.use(express.json({ limit: 1 << 20 }));
	app.use("/api/agent/chats", createChatHandler(auth, service));
	app.use(notFoundHandler);
	app.use(errorHandler);
	const server = app.listen(0, "127.0.0.1");
	await new Promise<void>((resolve) => server.once("listening", resolve));
	const { port } = server.address() as AddressInfo;
	return {
		chats,
		messages,
		jobs,
		cookies,
		request: (pathname: string, init?: RequestInit) =>
			fetch(`http://127.0.0.1:${port}${pathname}`, {
				...init,
				headers: { Cookie: "apollo_token=jwt", ...init?.headers },
			}),
		close: () =>
			new Promise<void>((resolve, reject) => server.close((error) => (error ? reject(error) : resolve()))),
	};
}

test("chat API creates, reads and sends with the authenticated user", async () => {
	const f = await fixture();
	try {
		let response = await f.request("/api/agent/chats", { method: "POST" });
		assert.deepEqual(await response.json(), { id: chatId });

		response = await f.request("/api/agent/chats");
		assert.deepEqual(await response.json(), []);

		f.messages.rows = [
			{
				id: "1",
				parentId: null,
				userId: 7,
				chatId,
				formatVersion: 1,
				payload: { role: "user", content: "你好", timestamp: Date.parse("2026-01-01T00:00:00Z") },
				createdAt: new Date("2026-01-01T00:00:00Z"),
				deletedAt: null,
			},
			{
				id: "2",
				parentId: "1",
				userId: 7,
				chatId,
				formatVersion: 1,
				payload: {
					role: "assistant",
					content: [{ type: "toolCall", id: "call-1", name: "search_videos", arguments: {} }],
					stopReason: "toolUse",
				} as unknown as AgentMessage,
				createdAt: new Date("2026-01-01T00:00:01Z"),
				deletedAt: null,
			},
			{
				id: "3",
				parentId: "2",
				userId: 7,
				chatId,
				formatVersion: 1,
				payload: {
					role: "toolResult",
					toolCallId: "call-1",
					toolName: "search_videos",
					content: [],
					isError: true,
				} as unknown as AgentMessage,
				createdAt: new Date("2026-01-01T00:00:02Z"),
				deletedAt: null,
			},
			{
				id: "4",
				parentId: "3",
				userId: 7,
				chatId,
				formatVersion: 1,
				payload: {
					role: "assistant",
					content: [{ type: "text", text: "推荐内容" }],
					stopReason: "stop",
				} as unknown as AgentMessage,
				createdAt: new Date("2026-01-01T00:00:03Z"),
				deletedAt: null,
			},
		];
		response = await f.request(`/api/agent/chats/${chatId}`);
		assert.deepEqual(await response.json(), [
			{
				id: "1",
				parentId: null,
				role: "user",
				content: "你好",
				createdAt: "2026-01-01T00:00:00.000Z",
			},
			{
				id: "2",
				parentId: "1",
				role: "assistant",
				content: "",
				createdAt: "2026-01-01T00:00:01.000Z",
				stopReason: "toolUse",
				tools: [{ id: "call-1", name: "search_videos", status: "error" }],
			},
			{
				id: "4",
				parentId: "2",
				role: "assistant",
				content: "推荐内容",
				createdAt: "2026-01-01T00:00:03.000Z",
				stopReason: "stop",
			},
		]);

		response = await f.request(`/api/agent/chats/${chatId}/messages`, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ content: " 推荐一部电影 ", parentId: "1", userId: 999 }),
		});
		assert.equal(await response.text(), sendEvents.map(encodeSSE).join(""));
		assert.ok(f.jobs.calls.includes(`submit:7:${chatId}:1:推荐一部电影`));
		assert.equal(f.cookies.length, 4);
		assert.ok(f.cookies.every((cookie) => cookie === "apollo_token=jwt"));
	} finally {
		await f.close();
	}
});

test("message API requires content and parentId", async () => {
	const f = await fixture();
	try {
		let response = await f.request(`/api/agent/chats/${chatId}/messages`, {
			method: "POST",
			headers: { "Content-Type": "application/json", "Accept-Language": "en-US" },
			body: "{}",
		});
		assert.equal(response.status, 400);
		assert.deepEqual(await response.json(), {
			code: "common.invalid_params",
			error: "Content is required",
		});

		response = await f.request(`/api/agent/chats/${chatId}/messages`, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ content: "hello" }),
		});
		assert.equal(response.status, 400);
		assert.deepEqual(await response.json(), {
			code: "common.invalid_params",
			error: "请求参数不合法",
		});
	} finally {
		await f.close();
	}
});

test("delete closes requests then soft deletes the chat", async () => {
	const f = await fixture();
	try {
		const response = await f.request(`/api/agent/chats/${chatId}`, { method: "DELETE" });
		assert.equal(response.status, 204);
		assert.equal(f.jobs.calls[0], `close:7:${chatId}`);
		assert.match(f.chats.calls.at(-1) ?? "", /^delete:7:/);
		assert.equal(f.jobs.calls.at(-1), `release:7:${chatId}`);
	} finally {
		await f.close();
	}
});

test("delete releases the closing gate when the chat is missing", async () => {
	const f = await fixture();
	f.chats.deleteResult = false;
	try {
		const response = await f.request(`/api/agent/chats/${chatId}`, { method: "DELETE" });
		assert.equal(response.status, 404);
		assert.deepEqual(await response.json(), {
			code: "chat.not_found",
			error: "对话不存在",
		});
		assert.equal(
			f.messages.calls.some((call) => call.startsWith("delete:")),
			false,
		);
		assert.equal(f.jobs.calls.at(-1), `release:7:${chatId}`);
	} finally {
		await f.close();
	}
});

test("SSE encodes every message boundary explicitly and preserves the existing delta and done shapes", () => {
	const start = {
		type: "message_start",
		streamId: "s1",
		parentId: "1",
		createdAt: "2026-01-01T00:00:00.000Z",
	} as const;
	assert.equal(encodeSSE(start), `data: ${JSON.stringify(start)}\n\n`);
	const end = {
		type: "message_end",
		streamId: "s1",
		message: {
			id: "2",
			parentId: "1",
			role: "assistant",
			content: "",
			createdAt: start.createdAt,
			stopReason: "error",
			errorMessage: "failed",
		},
	} as const;
	assert.equal(encodeSSE(end), `data: ${JSON.stringify(end)}\n\n`);
	assert.equal(
		encodeSSE({ type: "content", content: "text", streamId: "s1" }),
		'data: {"content":"text","streamId":"s1"}\n\n',
	);
	assert.equal(
		encodeSSE({ type: "tool", toolCallId: "c1", toolName: "search", status: "success", streamId: "s1" }),
		'data: {"tool":{"id":"c1","name":"search","status":"success"},"streamId":"s1"}\n\n',
	);
	assert.equal(encodeSSE({ type: "error", error: "failed" }), 'data: {"error":"failed"}\n\n');
	assert.equal(
		encodeSSE({ type: "done", userMessageId: "1", assistantMessageId: "2" }),
		'data: {"done":true,"userMessageId":"1","assistantMessageId":"2"}\n\n',
	);
	assert.throws(() => encodeSSE({ type: "future_event" } as unknown as StreamEvent), /unexpected stream event/);
});

test("history keeps empty assistant terminal states and assigns tools only to their branch owner", async () => {
	const f = await fixture();
	const createdAt = new Date("2026-01-01T00:00:00Z");
	const payloads: Array<{ parentId: string | null; payload: AgentMessage }> = [
		{ parentId: null, payload: { role: "user", content: "root", timestamp: createdAt.getTime() } },
		{
			parentId: "1",
			payload: {
				role: "assistant",
				content: [
					{ type: "text", text: "process" },
					{ type: "toolCall", id: "shared", name: "search", arguments: {} },
				],
				stopReason: "toolUse",
			} as unknown as AgentMessage,
		},
		{
			parentId: "1",
			payload: {
				role: "assistant",
				content: [{ type: "toolCall", id: "shared", name: "search", arguments: {} }],
				stopReason: "toolUse",
			} as unknown as AgentMessage,
		},
		{
			parentId: "2",
			payload: {
				role: "toolResult",
				toolCallId: "shared",
				toolName: "search",
				content: [],
				isError: false,
				timestamp: createdAt.getTime(),
			},
		},
		{
			parentId: "3",
			payload: {
				role: "toolResult",
				toolCallId: "shared",
				toolName: "search",
				content: [],
				isError: true,
				timestamp: createdAt.getTime(),
			},
		},
		{
			parentId: "4",
			payload: {
				role: "assistant",
				content: [],
				stopReason: "error",
				errorMessage: "failed",
			} as unknown as AgentMessage,
		},
		{
			parentId: "5",
			payload: {
				role: "assistant",
				content: [],
				stopReason: "aborted",
				errorMessage: "cancelled",
			} as unknown as AgentMessage,
		},
		{ parentId: "6", payload: { role: "assistant", content: [], stopReason: "length" } as unknown as AgentMessage },
		{
			parentId: "8",
			payload: {
				role: "assistant",
				content: [{ type: "text", text: "final" }],
				stopReason: "stop",
			} as unknown as AgentMessage,
		},
		{
			parentId: "1",
			payload: {
				role: "toolResult",
				toolCallId: "orphan",
				toolName: "search",
				content: [],
				isError: true,
				timestamp: createdAt.getTime(),
			},
		},
	];
	f.messages.rows = payloads.map(({ parentId, payload }, index) => ({
		id: String(index + 1),
		parentId,
		payload,
		userId: 7,
		chatId,
		formatVersion: 1,
		createdAt,
		deletedAt: null,
	}));
	try {
		const response = await f.request(`/api/agent/chats/${chatId}`);
		assert.equal(response.status, 200);
		const history = (await response.json()) as Array<{
			id: string;
			parentId: string | null;
			content: string;
			tools?: Array<{ id: string; status: string }>;
			stopReason?: string;
			errorMessage?: string;
		}>;
		assert.deepEqual(
			history.map((message) => message.id),
			["1", "2", "3", "6", "7", "8", "9"],
		);
		assert.deepEqual(
			history.map((message) => message.parentId),
			[null, "1", "1", "2", "3", "6", "8"],
		);
		assert.deepEqual(history[1].tools, [{ id: "shared", name: "search", status: "success" }]);
		assert.deepEqual(history[2].tools, [{ id: "shared", name: "search", status: "error" }]);
		assert.deepEqual(
			history.slice(3).map((message) => [message.content, message.stopReason, message.errorMessage]),
			[
				["", "error", "failed"],
				["", "aborted", "cancelled"],
				["", "length", undefined],
				["final", "stop", undefined],
			],
		);
		assert.ok(history.slice(3).every((message) => message.tools === undefined));
	} finally {
		await f.close();
	}
});
