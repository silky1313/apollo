import assert from "node:assert/strict";
import type { AddressInfo } from "node:net";
import test from "node:test";

import type { AgentMessage } from "@apollo/agent";
import express from "express";

import type { ChatMessage, ChatMessageRepository } from "../src/dao/chat-message.ts";
import type { ChatRepositories, ChatTransaction } from "../src/dao/chat-transaction.ts";
import type { Chat, ChatRepository } from "../src/dao/chat.ts";
import { createChatHandler } from "../src/handler/chat.ts";
import { errorHandler, notFoundHandler } from "../src/handler/errors.ts";
import { encodeSSE } from "../src/handler/sse.ts";
import { ChatService, type AgentJobs } from "../src/service/chat.ts";

const chatId = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0";

class FakeChats implements ChatRepository {
	readonly calls: string[] = [];
	softDeleteResult = true;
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

	async softDelete(userId: number, id: string, deletedAt: Date): Promise<boolean> {
		this.calls.push(`delete:${userId}:${id}:${deletedAt.toISOString()}`);
		return this.softDeleteResult;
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

	async softDelete(userId: number, id: string, deletedAt: Date): Promise<void> {
		this.calls.push(`delete:${userId}:${id}:${deletedAt.toISOString()}`);
	}
}

class FakeJobs implements AgentJobs {
	readonly calls: string[] = [];

	async submit(request: Parameters<AgentJobs["submit"]>[0]): Promise<{ status: "completed" }> {
		this.calls.push(`submit:${request.userId}:${request.chatId}:${request.parentId ?? "null"}:${request.content}`);
		request.ready();
		request.emit({
			type: "done",
			userMessageId: "1",
			assistantMessageId: "2",
		});
		return { status: "completed" };
	}

	async close(userId: number, id: string) {
		this.calls.push(`close:${userId}:${id}`);
		return { release: () => this.calls.push(`release:${userId}:${id}`) };
	}
}

class FakeTransaction implements ChatTransaction {
	constructor(private readonly repositories: ChatRepositories) {}

	execute<T>(callback: (repositories: ChatRepositories) => Promise<T>): Promise<T> {
		return callback(this.repositories);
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
	const service = new ChatService(chats, messages, jobs, new FakeTransaction({ chats, messages }));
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
				payload: { role: "user", content: "你好", timestamp: 1 },
				createdAt: new Date("2026-01-01T00:00:00Z"),
				deletedAt: null,
			},
			{
				id: "2",
				parentId: "1",
				userId: 7,
				chatId,
				formatVersion: 1,
				payload: { role: "toolResult", content: [] } as unknown as AgentMessage,
				createdAt: new Date("2026-01-01T00:00:01Z"),
				deletedAt: null,
			},
			{
				id: "3",
				parentId: "2",
				userId: 7,
				chatId,
				formatVersion: 1,
				payload: { role: "assistant", content: [] } as unknown as AgentMessage,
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
				id: "4",
				parentId: "1",
				role: "assistant",
				content: "推荐内容",
				createdAt: "2026-01-01T00:00:03.000Z",
			},
		]);

		response = await f.request(`/api/agent/chats/${chatId}/messages`, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ content: " 推荐一部电影 ", parentId: "1", userId: 999 }),
		});
		assert.equal(await response.text(), encodeSSE({ type: "done", userMessageId: "1", assistantMessageId: "2" }));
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

test("delete closes requests then soft deletes chat and messages", async () => {
	const f = await fixture();
	try {
		const response = await f.request(`/api/agent/chats/${chatId}`, { method: "DELETE" });
		assert.equal(response.status, 204);
		assert.equal(f.jobs.calls[0], `close:7:${chatId}`);
		assert.match(f.chats.calls.at(-1) ?? "", /^delete:7:/);
		assert.match(f.messages.calls.at(-1) ?? "", /^delete:7:/);
		assert.equal(f.jobs.calls.at(-1), `release:7:${chatId}`);
		assert.equal(
			f.chats.calls.at(-1)?.split(":").slice(3).join(":"),
			f.messages.calls.at(-1)?.split(":").slice(3).join(":"),
		);
	} finally {
		await f.close();
	}
});

test("delete releases the closing gate when the chat is missing", async () => {
	const f = await fixture();
	f.chats.softDeleteResult = false;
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
