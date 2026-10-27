import type { AgentMessage } from "@apollo/agent";

import type { AgentRuntimeConfig } from "../../config/config.js";
import type { AgentSession, TurnRequest, TurnResult } from "./agent-session.js";
import type { AgentSessionFactory } from "./agent-session-factory.js";
import { SessionManager } from "./session-manager.js";

type SessionFactory = Pick<AgentSessionFactory, "create">;

type IdleSession = {
	kind: "idle";
	session: AgentSession;
	lastUsedAt: number;
};

type BusySession = {
	kind: "busy";
	session: AgentSession;
	pendingSubmits: number;
	lastUsedAt: number;
};

type ClosingSession = {
	kind: "closing";
	promise: Promise<void>;
};

type SessionState = IdleSession | BusySession | ClosingSession;

export interface SessionClosing {
	release(): void;
}

export class AgentSessionRuntime {
	// 会话状态
	// key: userId/chatId
	private readonly sessions = new Map<string, SessionState>();
	// 定时清理过期会话的定时器
	private readonly maintenanceTimer: ReturnType<typeof setInterval>;
	// 是否停止
	private stopped = false;
	// 停止的 promise
	private shutdownPromise?: Promise<void>;

	constructor(
		private readonly sessionDir: string,
		private readonly factory: SessionFactory,
		private readonly config: AgentRuntimeConfig,
	) {
		this.maintenanceTimer = setInterval(() => {
			void this.sweep().catch(() => undefined);
		}, config.sweepIntervalMs);
		// 后台清理不应阻止进程退出。
		this.maintenanceTimer.unref();
	}

	async create(userId: number, chatId: string): Promise<AgentSession> {
		let fileCreated = false;
		try {
			return this.load(userId, chatId, () => {
				const manager = SessionManager.create(this.sessionDir, userId, chatId);
				fileCreated = true;
				return manager;
			});
		} catch (error) {
			if (fileCreated) SessionManager.delete(this.sessionDir, userId, chatId);
			throw error;
		}
	}

	async getOrCreate(userId: number, chatId: string): Promise<AgentSession> {
		let fileCreated = false;
		try {
			return this.load(userId, chatId, () => {
				const existing = SessionManager.open(this.sessionDir, userId, chatId);
				if (existing) return existing;

				const manager = SessionManager.create(this.sessionDir, userId, chatId);
				fileCreated = true;
				return manager;
			});
		} catch (error) {
			if (fileCreated) SessionManager.delete(this.sessionDir, userId, chatId);
			throw error;
		}
	}

	submit(userId: number, chatId: string, request: TurnRequest): Promise<TurnResult> {
		const key = this.key(userId, chatId);
		try {
			this.assertAvailable(key);
		} catch (error) {
			return Promise.reject(error);
		}
		const operation = this.runSubmit(userId, chatId, request);
		this.startSubmit(key);
		void operation
			.finally(() => {
				this.finishSubmit(key);
			})
			.catch(() => undefined);
		return operation;
	}

	messages(userId: number, chatId: string): AgentMessage[] {
		const key = this.key(userId, chatId);
		this.assertAvailable(key);
		const state = this.sessions.get(key);
		if (state?.kind === "idle" || state?.kind === "busy") {
			state.lastUsedAt = Date.now();
			return state.session.messages();
		}
		return SessionManager.open(this.sessionDir, userId, chatId)?.messages() ?? [];
	}

	async close(userId: number, chatId: string): Promise<SessionClosing> {
		const key = this.key(userId, chatId);
		this.assertAvailable(key);

		const previous = this.sessions.get(key);
		const closing: ClosingSession = { kind: "closing", promise: Promise.resolve() };
		this.sessions.set(key, closing);
		closing.promise = this.closeState(previous);
		try {
			await closing.promise;
		} catch (error) {
			if (this.sessions.get(key) === closing) this.sessions.delete(key);
			throw error;
		}

		let released = false;
		return {
			release: () => {
				if (released) return;
				released = true;
				if (this.sessions.get(key) === closing) this.sessions.delete(key);
			},
		};
	}

	async sweep(now = Date.now()): Promise<void> {
		if (this.stopped) return;

		const idle = [...this.sessions.entries()]
			.filter((entry): entry is [string, IdleSession] => entry[1].kind === "idle")
			.sort(([, left], [, right]) => left.lastUsedAt - right.lastUsedAt);

		const evict = new Set<string>();
		for (const [key, state] of idle) {
			if (now - state.lastUsedAt >= this.config.idleTtlMs) evict.add(key);
		}

		// 最多闲置maxIdle个，其他的也要塞入evict
		const retained = idle.filter(([key]) => !evict.has(key));
		for (let index = 0; index < retained.length - this.config.maxIdle; index += 1) {
			evict.add(retained[index][0]);
		}

		const operations: Promise<void>[] = [];
		for (const key of evict) {
			const state = this.sessions.get(key);
			if (state?.kind !== "idle") continue;
			operations.push(this.evict(key, state));
		}
		await Promise.all(operations);
	}

	shutdown(): Promise<void> {
		if (this.shutdownPromise) return this.shutdownPromise;
		this.stopped = true;
		clearInterval(this.maintenanceTimer);
		this.shutdownPromise = this.finishShutdown();
		return this.shutdownPromise;
	}

	private load(userId: number, chatId: string, open: () => SessionManager): AgentSession {
		const key = this.key(userId, chatId);
		this.assertAvailable(key);

		const current = this.sessions.get(key);
		if (current?.kind === "idle" || current?.kind === "busy") {
			current.lastUsedAt = Date.now();
			return current.session;
		}

		const session = this.factory.create(userId, open());
		this.sessions.set(key, { kind: "idle", session, lastUsedAt: Date.now() });
		return session;
	}

	private async runSubmit(userId: number, chatId: string, request: TurnRequest): Promise<TurnResult> {
		const session = await this.getOrCreate(userId, chatId);
		return session.submit(request);
	}

	private startSubmit(key: string): void {
		const state = this.sessions.get(key);
		if (state?.kind === "busy") {
			state.pendingSubmits += 1;
			return;
		}
		if (state?.kind === "idle") {
			this.sessions.set(key, {
				kind: "busy",
				session: state.session,
				pendingSubmits: 1,
				lastUsedAt: state.lastUsedAt,
			});
			return;
		}
		throw new Error("session submit started without an available session");
	}

	private finishSubmit(key: string): void {
		const state = this.sessions.get(key);
		if (state?.kind !== "busy") return;
		state.pendingSubmits -= 1;
		if (state.pendingSubmits === 0) {
			this.sessions.set(key, {
				kind: "idle",
				session: state.session,
				lastUsedAt: Date.now(),
			});
		}
	}

	private async closeState(state: SessionState | undefined): Promise<void> {
		if (!state) return;
		if (state.kind === "closing") {
			await state.promise;
			return;
		}
		await state.session.close();
	}

	private evict(key: string, state: IdleSession): Promise<void> {
		const closing: ClosingSession = { kind: "closing", promise: Promise.resolve() };
		this.sessions.set(key, closing);
		closing.promise = state.session.close().finally(() => {
			if (this.sessions.get(key) === closing) this.sessions.delete(key);
		});
		return closing.promise;
	}

	private async finishShutdown(): Promise<void> {
		const states = [...this.sessions.values()];
		this.sessions.clear();
		await Promise.allSettled(states.map((state) => this.closeState(state)));
	}

	private assertAvailable(key: string): void {
		if (this.stopped) throw new Error("agent session runtime is shut down");
		if (this.sessions.get(key)?.kind === "closing") throw new Error("agent session is closing");
	}

	private key(userId: number, chatId: string): string {
		return `${userId}/${chatId}`;
	}
}
