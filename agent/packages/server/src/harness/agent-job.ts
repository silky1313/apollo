import type { AgentEvent, AgentMessage } from "@apollo/agent";
import type { ChatEvent } from "@apollo/chat-protocol";

import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatRepository } from "../dao/chat.js";
import { ApplicationError } from "../http/apperr/apperr.js";
import type { AgentFactory } from "./agent-factory.js";
import { BreakAgentRequestQueueError, type AgentRequest, type AgentRequestResult } from "./agent-request-queue.js";

export class AgentJob {
	private persistenceError?: unknown;
	private cursor: string | null;
	private lastAssistant?: Extract<AgentMessage, { role: "assistant" }>;
	private agentEnd?: Extract<AgentEvent, { type: "agent_end" }>;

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

		// 通知前端，任务已准备好，可以开始执行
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
			const lastAssistant = this.lastAssistant;
			if (!lastAssistant) throw new Error("agent completed without a persisted assistant message");
			const agentEnd = this.agentEnd;
			if (!agentEnd) throw new Error("agent completed without agent_end");
			try {
				// 更新chat的最后活动时间
				await this.chats.touch(this.request.userId, this.request.chatId);
			} catch (error) {
				console.error(`failed to touch chat ${this.request.userId}/${this.request.chatId}`, error);
			}
			this.request.emit(agentEnd);
			return { status: "completed" };
		} finally {
			this.request.signal.removeEventListener("abort", onAbort);
			unsubscribe();
		}
	}

	private failForPersistence(): never {
		throw new BreakAgentRequestQueueError(this.persistenceError);
	}

	private async handleAgentEvent(event: AgentEvent): Promise<void> {
		if (this.persistenceError !== undefined) return;
		if (event.type === "agent_end") {
			this.agentEnd = event;
			return;
		}
		if ((event.type === "message_start" || event.type === "message_end") && event.message.role === "system") {
			return;
		}
		if (event.type === "message_end") {
			await this.persistMessage(event.message);
			return;
		}
		if (!this.request.signal.aborted) this.request.emit(event);
	}

	private async persistMessage(message: AgentMessage): Promise<void> {
		const parentId = this.cursor;
		try {
			const stored = await this.messages.append(this.request.userId, this.request.chatId, parentId, message);
			const { id, createdAt } = stored;
			this.cursor = id;
			if (message.role === "assistant") this.lastAssistant = message;
			const event: ChatEvent = {
				type: "message_end",
				message,
				id,
				parentId,
				createdAt: createdAt.toISOString(),
			};
			this.request.emit(event);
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

		const isAbortedAssistant = message.payload.role === "assistant" && message.payload.stopReason === "aborted";
		if (message.payload.role !== "system" && !isAbortedAssistant) branch.push(message.payload);

		currentId = message.parentId;
	}
	return branch.reverse();
}
