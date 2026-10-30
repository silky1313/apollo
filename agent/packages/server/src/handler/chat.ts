import type { Request, Response } from "express";

import type { ChatEvent } from "../harness/agent-request-queue.js";
import { ApplicationError } from "../http/apperr/apperr.js";
import { userID } from "../http/mid/auth.js";
import type { ChatService } from "../service/chat.js";

export class ChatHandler {
	constructor(private readonly chats: ChatService) {}

	// 创建一个聊天
	create = async (_req: Request, res: Response): Promise<void> => {
		res.json({ id: await this.chats.create(userID(res)) });
	};

	// 获取聊天列表
	list = async (_req: Request, res: Response): Promise<void> => {
		res.json(await this.chats.list(userID(res)));
	};

	// 获取一个聊天
	get = async (req: Request, res: Response): Promise<void> => {
		res.json(await this.chats.get(userID(res), readChatID(req.params.id)));
	};

	// 删除一个聊天
	delete = async (req: Request, res: Response): Promise<void> => {
		await this.chats.delete(userID(res), readChatID(req.params.id));
		res.status(204).end();
	};

	// 对某一个聊天发送消息
	sendMessage = async (req: Request, res: Response): Promise<void> => {
		const userId = userID(res);
		const chatId = readChatID(req.params.id);
		const content = readContent(req.body);
		const parentId = readParentID(req.body);
		const abort = new AbortController();

		res.on("close", () => {
			if (!res.writableEnded) abort.abort();
		});
		try {
			await this.chats.sendMessage(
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

export function encodeSSE(event: ChatEvent): string {
	return `data: ${JSON.stringify(event)}\n\n`;
}
