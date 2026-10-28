import { Router, type RequestHandler } from "express";

import type { AuthService } from "../service/auth.js";
import type { ChatService } from "../service/chat.js";
import { ApplicationError } from "../service/errors.js";
import { encodeSSE } from "./sse.js";

type Authenticator = Pick<AuthService, "authenticate">;

export function createChatHandler(auth: Authenticator, chats: ChatService): Router {
	const router = Router();
	router.use(authenticate(auth));

	// 创建一个对话
	router.post("/", async (_req, res) => {
		res.json({ id: await chats.create(userID(res.locals.userId)) });
	});

	// 获取userId所有对话
	router.get("/", async (_req, res) => {
		res.json(await chats.list(userID(res.locals.userId)));
	});

	// 获取指定对话
	router.get("/:id", async (req, res) => {
		res.json(await chats.get(userID(res.locals.userId), readChatID(req.params.id)));
	});

	// 删除指定对话
	router.delete("/:id", async (req, res) => {
		await chats.delete(userID(res.locals.userId), readChatID(req.params.id));
		res.status(204).end();
	});

	// 发送消息
	router.post("/:id/messages", async (req, res) => {
		const userId = userID(res.locals.userId);
		const chatId = readChatID(req.params.id);
		const content = readContent(req.body);
		const parentId = readParentID(req.body);
		const abort = new AbortController();

		res.on("close", () => {
			if (!res.writableEnded) abort.abort();
		});
		try {
			await chats.sendMessage(
				userId,
				chatId,
				content,
				parentId,
				() => {
					res.writeHead(200, {
						"Content-Type": "text/event-stream",
						"Cache-Control": "no-cache",
						Connection: "keep-alive",
						"X-Accel-Buffering": "no",
					});
					res.flushHeaders();
				},
				(event) => res.write(encodeSSE(event)),
				abort.signal,
			);
		} catch (error) {
			if (!res.headersSent) throw error;
		}
		res.end();
	});

	return router;
}

function authenticate(auth: Authenticator): RequestHandler {
	return async (req, res, next) => {
		try {
			// res.locals 代表当前请求的上下文，我们在这里存储userId
			res.locals.userId = await auth.authenticate(req.headers.cookie);
			next();
		} catch (error) {
			next(error);
		}
	};
}

function readChatID(value: string | string[]): string {
	const id = Array.isArray(value) ? value[0] : value;
	if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)) {
		throw new ApplicationError("chat.not_found");
	}
	return id;
}

function readContent(body: unknown): string {
	if (!body || typeof body !== "object") throw new ApplicationError("common.invalid_body");
	const content = (body as { content?: unknown }).content;
	if (content === undefined) throw new ApplicationError("common.invalid_params", "content.required");
	if (typeof content !== "string" || content.trim() === "") {
		throw new ApplicationError("common.invalid_params");
	}
	return content.trim();
}

function readParentID(body: unknown): string | null {
	if (!body || typeof body !== "object") throw new ApplicationError("common.invalid_body");
	const parentId = (body as { parentId?: unknown }).parentId;
	if (parentId === null) return null;
	if (typeof parentId !== "string" || !/^[1-9]\d*$/.test(parentId)) {
		throw new ApplicationError("common.invalid_params");
	}
	return parentId;
}

function userID(value: unknown): number {
	if (!Number.isSafeInteger(value) || (value as number) <= 0) {
		throw new ApplicationError("auth.unauthorized");
	}
	return value as number;
}
