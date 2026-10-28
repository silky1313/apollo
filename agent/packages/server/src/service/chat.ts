import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatTransaction } from "../dao/chat-transaction.js";
import type { ChatRepository } from "../dao/chat.js";
import type { AgentClosing } from "../harness/agent-job-manager.js";
import type { AgentRequestInput, AgentRequestResult, StreamEvent } from "../harness/agent-request-queue.js";
import { ApplicationError } from "./errors.js";

export type { StreamEvent } from "../harness/agent-request-queue.js";

export interface AgentJobs {
	submit(request: AgentRequestInput): Promise<AgentRequestResult>;
	close(userId: number, chatId: string): Promise<AgentClosing>;
}

export type ChatSummary = {
	id: string;
	title: string;
	createdAt: Date;
	updatedAt: Date;
};

export type VisibleMessage = {
	id: string;
	parentId: string | null;
	role: "user" | "assistant";
	content: string;
	createdAt: Date;
};

export class ChatService {
	constructor(
		private readonly chats: ChatRepository,
		private readonly messages: ChatMessageRepository,
		private readonly jobs: AgentJobs,
		private readonly transaction: ChatTransaction,
	) {}

	create(userId: number): Promise<string> {
		return this.chats.create(userId);
	}

	async list(userId: number): Promise<ChatSummary[]> {
		const chats = await this.chats.list(userId);
		return chats.map(({ id, title, createdAt, updatedAt }) => ({ id, title, createdAt, updatedAt }));
	}

	async get(userId: number, chatId: string): Promise<VisibleMessage[]> {
		await this.assertOwned(userId, chatId);
		return this.listUITree(userId, chatId);
	}

	async listUITree(userId: number, chatId: string): Promise<VisibleMessage[]> {
		return visibleMessages(await this.messages.list(userId, chatId));
	}

	async delete(userId: number, chatId: string): Promise<void> {
		const closing = await this.jobs.close(userId, chatId);
		try {
			const deletedAt = new Date();
			await this.transaction.execute(async ({ chats, messages }) => {
				if (!(await chats.softDelete(userId, chatId, deletedAt))) {
					throw new ApplicationError("chat.not_found");
				}
				await messages.softDelete(userId, chatId, deletedAt);
			});
		} finally {
			closing.release();
		}
	}

	async sendMessage(
		userId: number,
		chatId: string,
		content: string,
		parentId: string | null,
		ready: () => void,
		emit: (event: StreamEvent) => void,
		signal: AbortSignal,
	): Promise<void> {
		await this.jobs.submit({ userId, chatId, content, parentId, ready, emit, signal });
	}

	private async assertOwned(userId: number, chatId: string): Promise<void> {
		if (!(await this.chats.isOwned(userId, chatId))) {
			throw new ApplicationError("chat.not_found");
		}
	}
}

function visibleMessages(messages: ChatMessage[]): VisibleMessage[] {
	const out: VisibleMessage[] = [];
	const nearestVisible = new Map<string, string | null>();
	for (const message of messages) {
		const parentId = message.parentId === null ? null : nearestVisible.get(message.parentId);
		if (parentId === undefined) throw new Error(`chat message ${message.id} has an invalid parent`);

		const payload = message.payload;
		const content = textOf(payload.content);
		const visible = payload.role === "user" || (payload.role === "assistant" && content !== "");
		if (!visible) {
			nearestVisible.set(message.id, parentId);
			continue;
		}
		out.push({
			id: message.id,
			parentId,
			role: payload.role,
			content,
			createdAt: message.createdAt,
		});
		nearestVisible.set(message.id, message.id);
	}
	return out;
}

function textOf(content: unknown): string {
	if (typeof content === "string") return content;
	if (!Array.isArray(content)) return "";
	return content
		.map((part) => {
			if (!part || typeof part !== "object") return "";
			const block = part as { type?: unknown; text?: unknown };
			return block.type === "text" && typeof block.text === "string" ? block.text : "";
		})
		.join("");
}
