import type {
	Agent,
	AgentContext,
	AgentEvent,
	AgentLoopTurnUpdate,
	AgentMessage,
	PrepareNextTurnContext,
} from "@earendil-works/pi-agent-core";
import type { ChatEvent } from "@apollo/chat-protocol";
import { isContextOverflow } from "@earendil-works/pi-ai/utils/overflow";

import { DEFAULT_COMPACTION_CONFIG, type CompactionConfig } from "../config/config.js";
import type { ChatMessage, ChatMessageRepository } from "../dao/chat-message.js";
import type { ChatMessagePayload } from "../dao/database.js";
import type { ChatRepository } from "../dao/chat.js";
import { ApplicationError } from "../http/apperr/apperr.js";
import { logger } from "../server/log.js";
import type { AgentFactory } from "./agent-factory.js";
import { buildModelProjection } from "./chat-context.js";
import {
	estimateContextTokens,
	generateCompaction,
	getLatestCompactionCreatedAt,
	prepareCompaction,
	shouldCompact,
} from "./context-compaction.js";
import { BreakAgentRequestQueueError, type AgentRequest, type AgentRequestResult } from "./agent-request-queue.js";

export class AgentJob {
	private persistenceError?: unknown;
	private chatMessages: ChatMessage[] = [];
	private rawCursor: string | null; // 原始cursor，用于记录消息
	private visibleCursor: string | null; // 可见cursor，返回给前端的消息链条
	private lastAssistant?: Extract<AgentMessage, { role: "assistant" }>;
	private lastAssistantEntryId?: string;
	private agentEnd?: Extract<AgentEvent, { type: "agent_end" }>; // 保存下来，是为了等整个任务完成再返回给前端
	private pendingOverflowEvent?: Extract<ChatEvent, { type: "message_end" }>; // 上下文溢出错误时，需要hold住的消息
	private contextWindow = 0;
	private overflowRecoveryAttempted = false;

	constructor(
		private readonly request: AgentRequest,
		private readonly chats: ChatRepository,
		private readonly messages: ChatMessageRepository,
		private readonly agents: AgentFactory,
		private readonly compaction: CompactionConfig = DEFAULT_COMPACTION_CONFIG,
	) {
		this.rawCursor = request.parentId;
		this.visibleCursor = request.parentId;
	}

	async run(): Promise<AgentRequestResult> {
		const request = this.request;

		// 1.check是否停止，chat是否属于当前user
		if (request.signal.aborted) return { status: "aborted" };
		if (!(await this.chats.isOwned(request.userId, request.chatId))) {
			throw new ApplicationError("chat.not_found");
		}

		await this.chats.setInitialTitle(request.userId, request.chatId, request.content);

		// 2.准备对话。新 run 开始前检查一次compact；后续 turn 由 prepareNextTurnWithContext 检查 compact。
		this.chatMessages = [...(await this.messages.list(request.userId, request.chatId))];
		const context = buildModelProjection(this.chatMessages, request.parentId).messages;
		const agent = this.agents.create(request.userId, context);
		agent.prepareNextTurnWithContext = (turn, signal) => this.prepareNextTurn(agent, turn, signal);
		const unsubscribe = agent.subscribe((event) => this.handleAgentEvent(event));
		this.contextWindow = agent.state.model?.contextWindow ?? 0;

		// 3.对话开始前压缩
		const compacted = await this.compactIfNeeded(agent, { messages: agent.state.messages }, request.signal);
		if (compacted) agent.state.messages = compacted.messages;

		// 当abort信号触发时，调用agent.abort()
		const onAbort = () => agent.abort();
		request.signal.addEventListener("abort", onAbort, { once: true });

		// 通知前端，任务已准备好，可以开始执行
		request.ready();
		try {
			// 请求llm
			if (request.signal.aborted) return { status: "aborted" };
			try {
				await agent.prompt(request.content);
			} catch (error) {
				if (this.persistenceError !== undefined) throw new BreakAgentRequestQueueError(this.persistenceError);
				throw error;
			}

			await this.recoverOverflow(agent);
			await this.compactAfterRun(agent, request.signal);
			if (this.persistenceError !== undefined) {
				throw new BreakAgentRequestQueueError(this.persistenceError);
			}
			if (request.signal.aborted) return { status: "aborted" };
			// 重试如果失败了，前端应该知道，所以需要flush
			this.flushPendingOverflow();

			const lastAssistant = this.lastAssistant;
			if (!lastAssistant) throw new Error("agent completed without a persisted assistant message");
			const agentEnd = this.agentEnd;
			if (!agentEnd) throw new Error("agent completed without agent_end");
			try {
				await this.chats.touch(request.userId, request.chatId);
			} catch (error) {
				logger.error({ error: String(error) }, `failed to touch chat ${request.userId}/${request.chatId}`);
			}
			request.emit(agentEnd);
			return { status: "completed" };
		} finally {
			request.signal.removeEventListener("abort", onAbort);
			unsubscribe();
		}
	}

	private async prepareNextTurn(
		agent: Agent,
		turn: PrepareNextTurnContext,
		signal?: AbortSignal,
	): Promise<AgentLoopTurnUpdate | undefined> {
		const context = await this.compactIfNeeded(agent, turn.context, signal);
		return context ? { context } : undefined;
	}

	private async compactAfterRun(agent: Agent, signal: AbortSignal): Promise<void> {
		if (signal.aborted || this.lastAssistant?.stopReason === "aborted") return;
		const systemMessages = agent.state.messages.filter((message) => message.role === "system");
		await this.compactIfNeeded(
			agent,
			{
				messages: [...systemMessages, ...buildModelProjection(this.chatMessages, this.rawCursor).messages],
			},
			signal,
		);
	}

	private async compactIfNeeded(
		agent: Agent,
		context: AgentContext,
		signal?: AbortSignal,
	): Promise<AgentContext | undefined> {
		const compactionCreatedAt = getLatestCompactionCreatedAt(this.chatMessages, this.rawCursor);
		if (!shouldCompact(context.messages, this.contextWindow, this.compaction, compactionCreatedAt))
			return undefined;
		return this.compact(agent, context, signal);
	}

	// 从上下文溢出中恢复
	private async recoverOverflow(agent: Agent): Promise<void> {
		// check重试条件，是否重试？
		const request = this.request;
		const failed = this.lastAssistant;
		const failedEntryId = this.lastAssistantEntryId;
		if (
			!failed ||
			!failedEntryId ||
			failed.stopReason !== "error" ||
			!isContextOverflow(failed, this.contextWindow) ||
			this.overflowRecoveryAttempted ||
			request.signal.aborted
		) {
			return;
		}

		// 消息格式为user -> assistant -> edit ->  compact -> assistant
		const virtualEdit: ChatMessage = {
			id: `pending-context-edit-${failedEntryId}`,
			parentId: this.rawCursor,
			userId: request.userId,
			chatId: request.chatId,
			formatVersion: 1,
			payload: { type: "context_edit", targetId: failedEntryId, replacement: null },
			createdAt: new Date(),
			deletedAt: null,
		};
		const virtualMessages = [...this.chatMessages, virtualEdit];
		const tokensBefore = estimateContextTokens(agent.state.messages);
		const preparation = prepareCompaction(
			virtualMessages,
			virtualEdit.id,
			this.compaction.keepRecentTokens,
			tokensBefore,
		);
		if (!preparation) return;

		let checkpoint;
		try {
			checkpoint = await generateCompaction(agent, preparation, this.compaction, request.signal);
		} catch (error) {
			if (request.signal.aborted) return;
			logger.warn({ error: String(error) }, "failed to compact context after overflow");
			return;
		}

		await this.appendHidden({ type: "context_edit", targetId: failedEntryId, replacement: null });
		await this.appendHidden(checkpoint);
		const systemMessages = agent.state.messages.filter((message) => message.role === "system");
		agent.state.messages = [...systemMessages, ...buildModelProjection(this.chatMessages, this.rawCursor).messages];
		this.overflowRecoveryAttempted = true;
		this.pendingOverflowEvent = undefined;
		this.lastAssistant = undefined;
		this.lastAssistantEntryId = undefined;
		this.agentEnd = undefined;
		await agent.continue();
	}

	private async compact(
		agent: Agent,
		context: AgentContext,
		signal?: AbortSignal,
	): Promise<AgentContext | undefined> {
		const compactionCreatedAt = getLatestCompactionCreatedAt(this.chatMessages, this.rawCursor);
		const tokensBefore = estimateContextTokens(context.messages, compactionCreatedAt);
		const preparation = prepareCompaction(
			this.chatMessages,
			this.rawCursor,
			this.compaction.keepRecentTokens,
			tokensBefore,
		);
		if (!preparation) return undefined;

		let checkpoint;
		try {
			checkpoint = await generateCompaction(agent, preparation, this.compaction, signal);
		} catch (error) {
			if (signal?.aborted) throw error;
			logger.warn({ error: String(error) }, "failed to compact context");
			return undefined;
		}
		signal?.throwIfAborted();
		await this.appendHidden(checkpoint);
		const systemMessages = context.messages.filter((message) => message.role === "system");
		return {
			...context,
			messages: [...systemMessages, ...buildModelProjection(this.chatMessages, this.rawCursor).messages],
		};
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
		const rawParentId = this.rawCursor;
		const visibleParentId = this.visibleCursor;
		try {
			const stored = await this.messages.append(this.request.userId, this.request.chatId, rawParentId, {
				type: "message",
				message,
			});
			const chatMessage = this.recordMessage(stored.id, rawParentId, stored.createdAt, {
				type: "message",
				message,
			});
			this.rawCursor = chatMessage.id;
			if (message.role === "assistant") {
				this.lastAssistant = message;
				this.lastAssistantEntryId = chatMessage.id;
			}
			const event: ChatEvent = {
				type: "message_end",
				message,
				id: chatMessage.id,
				parentId: visibleParentId,
				createdAt: chatMessage.createdAt.toISOString(),
			};
			// overflow的消息不往外传递，需要处理一波
			if (this.shouldHoldOverflow(message)) {
				this.pendingOverflowEvent = event;
				return;
			}
			this.visibleCursor = chatMessage.id;
			this.request.emit(event);
		} catch (error) {
			this.persistenceError = error;
			throw error;
		}
	}

	private async appendHidden(payload: ChatMessagePayload): Promise<ChatMessage> {
		const parentId = this.rawCursor;
		try {
			const stored = await this.messages.append(this.request.userId, this.request.chatId, parentId, payload);
			const chatMessage = this.recordMessage(stored.id, parentId, stored.createdAt, payload);
			this.rawCursor = chatMessage.id;
			return chatMessage;
		} catch (error) {
			this.persistenceError = error;
			throw error;
		}
	}

	private recordMessage(
		id: string,
		parentId: string | null,
		createdAt: Date,
		payload: ChatMessagePayload,
	): ChatMessage {
		const chatMessage: ChatMessage = {
			id,
			parentId,
			userId: this.request.userId,
			chatId: this.request.chatId,
			formatVersion: 1,
			payload,
			createdAt,
			deletedAt: null,
		};
		this.chatMessages.push(chatMessage);
		return chatMessage;
	}

	private shouldHoldOverflow(message: AgentMessage): boolean {
		return (
			!this.overflowRecoveryAttempted &&
			message.role === "assistant" &&
			message.stopReason === "error" &&
			isContextOverflow(message, this.contextWindow)
		);
	}

	private flushPendingOverflow(): void {
		if (!this.pendingOverflowEvent) return;
		this.visibleCursor = this.pendingOverflowEvent.id;
		this.request.emit(this.pendingOverflowEvent);
		this.pendingOverflowEvent = undefined;
	}
}
