import type { ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatRepository } from "../dao/chat.js";
import type { AgentClosing } from "../harness/agent-job-manager.js";
import type { AgentRequestInput, AgentRequestResult, StreamEvent } from "../harness/agent-request-queue.js";
import { visibleMessages, type VisibleMessage } from "./chat-message.js";
import { ApplicationError } from "./errors.js";

export type { StreamEvent } from "../harness/agent-request-queue.js";
export type { ToolUse, VisibleMessage } from "./chat-message.js";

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

export class ChatService {
	constructor(
		private readonly chats: ChatRepository,
		private readonly messages: ChatMessageRepository,
		private readonly jobs: AgentJobs,
	) {}

	create(userId: number): Promise<string> {
		return this.chats.create(userId);
	}

	async list(userId: number): Promise<ChatSummary[]> {
		const chats = await this.chats.list(userId);
		return chats.map(({ id, title, createdAt, updatedAt }) => ({ id, title, createdAt, updatedAt }));
	}

	async get(userId: number, chatId: string): Promise<VisibleMessage[]> {
		if (!(await this.chats.isOwned(userId, chatId))) {
			throw new ApplicationError("chat.not_found");
		}
		return this.listUITree(userId, chatId);
	}

	async listUITree(userId: number, chatId: string): Promise<VisibleMessage[]> {
		return visibleMessages(await this.messages.list(userId, chatId));
	}

	async delete(userId: number, chatId: string): Promise<void> {
		const closing = await this.jobs.close(userId, chatId);
		try {
			const deletedAt = new Date();
			if (!(await this.chats.delete(userId, chatId, deletedAt))) {
				throw new ApplicationError("chat.not_found");
			}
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
}
