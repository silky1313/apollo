import type { AgentEvent, AgentMessage } from "@apollo/agent";

import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatRepository } from "../dao/chat.js";
import { ApplicationError } from "../service/errors.js";
import type { AgentFactory } from "./agent-factory.js";
import { BreakAgentRequestQueueError, type AgentRequest, type AgentRequestResult } from "./agent-request-queue.js";

export class AgentJob {
	private persistenceError?: unknown;
	private cursor: string | null;
	private userMessageId?: string;
	private assistantMessageId?: string;

	constructor(
		private readonly request: AgentRequest,
		private readonly chats: ChatRepository,
		private readonly messages: ChatMessageRepository,
		private readonly agents: AgentFactory,
	) {
		this.cursor = request.parentId;
	}

	async run(): Promise<AgentRequestResult> {
		if (this.request.signal.aborted) return { status: "aborted" };
		if (!(await this.chats.isOwned(this.request.userId, this.request.chatId))) {
			throw new ApplicationError("chat.not_found");
		}

		await this.chats.setInitialTitle(this.request.userId, this.request.chatId, this.request.content);
		const stored = await this.messages.list(this.request.userId, this.request.chatId);
		const context = buildContext(stored, this.request.parentId);
		const agent = this.agents.create(this.request.userId, context);
		const unsubscribe = agent.subscribe((event) => this.handleAgentEvent(event));
		// 当abort信号触发时，调用agent.abort()
		const onAbort = () => agent.abort();
		this.request.signal.addEventListener("abort", onAbort, { once: true });
		this.request.ready();

		try {
			if (this.request.signal.aborted) return { status: "aborted" };
			try {
				await agent.prompt(this.request.content);
			} catch (error) {
				if (this.persistenceError !== undefined) this.failForPersistence();
				throw error;
			}
			if (this.persistenceError !== undefined) {
				this.failForPersistence();
			}
			if (this.request.signal.aborted) return { status: "aborted" };
			if (!this.userMessageId || !this.assistantMessageId) {
				throw new Error("agent completed without persisted user and assistant messages");
			}

			this.request.emit({
				type: "done",
				userMessageId: this.userMessageId,
				assistantMessageId: this.assistantMessageId,
			});
			try {
				await this.chats.touch(this.request.userId, this.request.chatId);
			} catch (error) {
				console.error(`failed to touch chat ${this.request.userId}/${this.request.chatId}`, error);
			}
			return { status: "completed" };
		} finally {
			this.request.signal.removeEventListener("abort", onAbort);
			unsubscribe();
		}
	}

	private failForPersistence(): never {
		this.request.emit({ type: "error", error: errorMessage(this.persistenceError) });
		throw new BreakAgentRequestQueueError(this.persistenceError);
	}

	private async handleAgentEvent(event: AgentEvent): Promise<void> {
		if (this.persistenceError !== undefined) return;
		// update类型的消息流式返回
		if (event.type === "message_update") {
			if (
				event.assistantMessageEvent.type === "text_delta" &&
				event.assistantMessageEvent.delta &&
				!this.request.signal.aborted
			) {
				this.request.emit({ type: "content", content: event.assistantMessageEvent.delta });
			}
			return;
		}
		// 非message_end的消息都可以拜拜了，仅处理message_end
		if (event.type !== "message_end") return;

		if (
			event.message.role === "assistant" &&
			event.message.stopReason === "error" &&
			event.message.errorMessage &&
			!this.request.signal.aborted
		) {
			this.request.emit({ type: "error", error: event.message.errorMessage });
		}

		// 不需要保存的消息直接return
		if (!keepMessage(event.message)) return;

		try {
			const id = await this.messages.append(this.request.userId, this.request.chatId, this.cursor, event.message);
			this.cursor = id;
			if (event.message.role === "user" && this.userMessageId === undefined) this.userMessageId = id;
			if (event.message.role === "assistant") this.assistantMessageId = id;
		} catch (error) {
			this.persistenceError = error;
			throw error;
		}
	}
}

function buildContext(messages: ChatMessage[], parentId: string | null): AgentMessage[] {
	if (parentId === null) return [];
	const byId = new Map(messages.map((message) => [message.id, message]));
	const seen = new Set<string>();
	const branch: AgentMessage[] = [];
	let currentId: string | null = parentId;
	while (currentId !== null) {
		if (seen.has(currentId)) throw new ApplicationError("common.invalid_params");
		seen.add(currentId);
		const message = byId.get(currentId);
		if (!message) throw new ApplicationError("common.invalid_params");
		branch.push(message.payload);
		currentId = message.parentId;
	}
	return branch.reverse();
}

function keepMessage(message: AgentMessage): boolean {
	if (message.role === "user" || message.role === "toolResult") return true;
	return message.role === "assistant" && message.stopReason !== "aborted";
}

function errorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}
