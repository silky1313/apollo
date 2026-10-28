import { randomUUID } from "node:crypto";

import type { AgentEvent, AgentMessage } from "@apollo/agent";

import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatRepository } from "../dao/chat.js";
import { projectMessage, toolsOf } from "../service/chat-message.js";
import { ApplicationError } from "../service/errors.js";
import type { AgentFactory } from "./agent-factory.js";
import { BreakAgentRequestQueueError, type AgentRequest, type AgentRequestResult } from "./agent-request-queue.js";

export class AgentJob {
	private persistenceError?: unknown;
	private cursor: string | null;
	private userMessageId?: string;
	private assistantMessageId?: string;
	private lastAssistant?: Extract<AgentMessage, { role: "assistant" }>;
	private visibleCursor: string | null;
	private activeMessage?: { streamId: string; parentId: string | null; createdAt: string };
	private readonly toolOwners = new Map<string, string>();
	private readonly toolStatuses = new Map<string, "running" | "success" | "error">();

	constructor(
		private readonly request: AgentRequest,
		private readonly chats: ChatRepository,
		private readonly messages: ChatMessageRepository,
		private readonly agents: AgentFactory,
	) {
		this.cursor = request.parentId;
		this.visibleCursor = request.parentId;
	}

	async run(): Promise<AgentRequestResult> {
		if (this.request.signal.aborted) return { status: "aborted" };
		if (!(await this.chats.isOwned(this.request.userId, this.request.chatId))) {
			throw new ApplicationError("chat.not_found");
		}

		await this.chats.setInitialTitle(this.request.userId, this.request.chatId, this.request.content);
		const stored = await this.messages.list(this.request.userId, this.request.chatId);
		const context = buildContext(stored, this.request.parentId);
		while (this.visibleCursor !== null) {
			const current = stored.find((message) => message.id === this.visibleCursor)!;
			if (current.payload.role === "user" || current.payload.role === "assistant") break;
			this.visibleCursor = current.parentId;
		}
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
		if (event.type === "message_start" && event.message.role === "assistant") {
			this.startAssistant(event.message);
			return;
		}
		if (event.type === "tool_execution_start" || event.type === "tool_execution_end") {
			this.emitTool(
				event.toolCallId,
				event.toolName,
				event.type === "tool_execution_start" ? "running" : event.isError ? "error" : "success",
			);
			return;
		}
		if (event.type === "message_update") {
			const active = this.activeMessage ?? this.startAssistant(event.message);
			this.registerTools(event.message, active.streamId);
			if (
				event.assistantMessageEvent.type === "text_delta" &&
				event.assistantMessageEvent.delta &&
				!this.request.signal.aborted
			) {
				this.request.emit({
					type: "content",
					content: event.assistantMessageEvent.delta,
					streamId: active.streamId,
				});
			}
			return;
		}
		if (event.type !== "message_end" || !keepMessage(event.message)) return;

		const active =
			event.message.role === "assistant"
				? (this.activeMessage ?? this.startAssistant(event.message))
				: {
						streamId: randomUUID(),
						parentId: this.visibleCursor,
						createdAt: new Date(event.message.timestamp).toISOString(),
					};
		if (event.message.role === "assistant") this.registerTools(event.message, active.streamId);
		try {
			const id = await this.messages.append(this.request.userId, this.request.chatId, this.cursor, event.message);
			this.cursor = id;
			const visible = projectMessage(id, active.parentId, event.message, new Date(active.createdAt));
			if (visible) {
				this.visibleCursor = id;
				if (event.message.role === "user" && this.userMessageId === undefined) this.userMessageId = id;
				if (event.message.role === "assistant") {
					this.assistantMessageId = id;
					this.lastAssistant = event.message;
					this.activeMessage = undefined;
					for (const tool of visible.tools ?? []) tool.status = this.toolStatuses.get(tool.id) ?? tool.status;
				}
				this.request.emit({
					type: "message_end",
					streamId: active.streamId,
					message: { ...visible, createdAt: visible.createdAt.toISOString() },
				});
			} else if (event.message.role === "toolResult") {
				this.emitTool(
					event.message.toolCallId,
					event.message.toolName,
					event.message.isError ? "error" : "success",
				);
			}
		} catch (error) {
			this.persistenceError = error;
			throw error;
		}
	}

	private startAssistant(message: AgentMessage): NonNullable<AgentJob["activeMessage"]> {
		const active = {
			streamId: randomUUID(),
			parentId: this.visibleCursor,
			createdAt: new Date(message.timestamp).toISOString(),
		};
		this.activeMessage = active;
		this.registerTools(message, active.streamId);
		if (!this.request.signal.aborted) this.request.emit({ type: "message_start", ...active });
		return active;
	}

	private registerTools(message: AgentMessage, streamId: string): void {
		for (const tool of toolsOf(message)) this.toolOwners.set(tool.id, streamId);
	}

	private emitTool(toolCallId: string, toolName: string, status: "running" | "success" | "error"): void {
		const streamId = this.toolOwners.get(toolCallId);
		if (!streamId || this.toolStatuses.get(toolCallId) === status) return;
		this.toolStatuses.set(toolCallId, status);
		if (!this.request.signal.aborted) this.request.emit({ type: "tool", toolCallId, toolName, status, streamId });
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
