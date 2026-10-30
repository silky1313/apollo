import type { AgentEvent, AgentMessage } from "@apollo/agent";

import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatRepository } from "../dao/chat.js";
import { ApplicationError } from "../http/apperr/apperr.js";
import type { AgentFactory } from "./agent-factory.js";
import { BreakAgentRequestQueueError, type AgentRequest, type AgentRequestResult } from "./agent-request-queue.js";
import { textOf, toDisplayMessage, type DisplayAssistantMessage } from "./chat-message.js";

export class AgentJob {
	private persistenceError?: unknown;
	private cursor: string | null;
	private userMessageId?: string;
	private assistantMessageId?: string;
	private lastAssistant?: Extract<AgentMessage, { role: "assistant" }>;
	private assistantDraft?: DisplayAssistantMessage;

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

			if (this.lastAssistant?.stopReason !== "stop") {
				this.request.emit({
					type: "error",
					error: this.lastAssistant?.errorMessage ?? `agent stopped with ${this.lastAssistant?.stopReason}`,
				});
			}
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
		if (event.type === "message_start" && event.message.role === "assistant") {
			this.startAssistant(event.message);
			return;
		}
		if (event.type === "message_update" && event.message.role === "assistant") {
			const draft = this.assistantDraft ?? this.startAssistant(event.message);
			draft.content = textOf(event.message);
			if (!this.request.signal.aborted) this.request.emit({ type: "message_update", message: { ...draft } });
			return;
		}
		if (event.type === "tool_execution_start") {
			if (!this.request.signal.aborted) {
				this.request.emit({
					type: "tool_execution_start",
					toolCallId: event.toolCallId,
					toolName: event.toolName,
				});
			}
			return;
		}
		if (event.type === "tool_execution_end") {
			if (!this.request.signal.aborted) {
				this.request.emit({
					type: "tool_execution_end",
					toolCallId: event.toolCallId,
					toolName: event.toolName,
					isError: event.isError,
				});
			}
			return;
		}
		if (event.type !== "message_end" || !keepMessage(event.message)) return;

		const parentId = this.cursor;
		try {
			const id = await this.messages.append(this.request.userId, this.request.chatId, parentId, event.message);
			this.cursor = id;
			if (event.message.role === "user" && this.userMessageId === undefined) this.userMessageId = id;
			if (event.message.role === "assistant") {
				this.assistantMessageId = id;
				this.lastAssistant = event.message;
				this.assistantDraft = undefined;
			}
			const visible = toDisplayMessage(id, parentId, event.message, new Date());
			if (visible) this.request.emit({ type: "message_end", message: visible });
		} catch (error) {
			this.persistenceError = error;
			throw error;
		}
	}

	private startAssistant(message: Extract<AgentMessage, { role: "assistant" }>): DisplayAssistantMessage {
		const draft: DisplayAssistantMessage = {
			id: null,
			parentId: this.cursor,
			role: "assistant",
			content: textOf(message),
			createdAt:
				typeof message.timestamp === "number"
					? new Date(message.timestamp).toISOString()
					: new Date().toISOString(),
		};
		this.assistantDraft = draft;
		if (!this.request.signal.aborted) this.request.emit({ type: "message_start", message: { ...draft } });
		return draft;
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
		if (message.payload.role !== "assistant" || message.payload.stopReason !== "aborted") {
			branch.push(message.payload);
		}
		currentId = message.parentId;
	}
	return branch.reverse();
}

function keepMessage(message: AgentMessage): boolean {
	if (message.role === "user" || message.role === "toolResult") return true;
	return message.role === "assistant";
}

function errorMessage(error: unknown): string {
	return error instanceof Error ? error.message : String(error);
}
