import type { AgentMessage } from "@apollo/agent";
import type { ChatEvent } from "@apollo/chat-protocol";

import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatRepository } from "../dao/chat.js";
import type { AgentJobManager } from "../harness/agent-job-manager.js";
import { ApplicationError } from "../http/apperr/apperr.js";

export type ChatSummary = {
	id: string;
	title: string;
	createdAt: Date;
	updatedAt: Date;
};

export type ChatMessageDto = {
	id: string;
	parentId: string | null;
	createdAt: string;
	message: AgentMessage;
};

export class ChatService {
	constructor(
		private readonly chats: ChatRepository,
		private readonly messages: ChatMessageRepository,
		private readonly jobManager: AgentJobManager,
	) {}

	create(userId: number): Promise<string> {
		return this.chats.create(userId);
	}

	async list(userId: number): Promise<ChatSummary[]> {
		const chats = await this.chats.list(userId);
		return chats.map(({ id, title, createdAt, updatedAt }) => ({ id, title, createdAt, updatedAt }));
	}

	async get(userId: number, chatId: string): Promise<ChatMessageDto[]> {
		if (!(await this.chats.isOwned(userId, chatId))) {
			throw new ApplicationError("chat.not_found");
		}
		return toChatMessageDtos(await this.messages.list(userId, chatId));
	}

	async delete(userId: number, chatId: string): Promise<void> {
		const closing = await this.jobManager.close(userId, chatId);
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
		emit: (event: ChatEvent) => void,
		signal: AbortSignal,
	): Promise<void> {
		await this.jobManager.submit({ userId, chatId, content, parentId, ready, emit, signal });
	}
}

function toChatMessageDtos(messages: ChatMessage[]): ChatMessageDto[] {
	const known = new Set(messages.map((message) => message.id));
	return messages.map((message) => {
		if (message.parentId !== null && !known.has(message.parentId)) {
			throw new Error(`chat message ${message.id} has an invalid parent`);
		}
		return {
			id: message.id,
			parentId: message.parentId,
			createdAt: message.createdAt.toISOString(),
			message: message.payload,
		};
	});
}
