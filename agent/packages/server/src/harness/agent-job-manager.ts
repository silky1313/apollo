import { ApplicationError } from "../http/apperr/apperr.js";
import {
	AgentRequestQueue,
	type AgentRequest,
	type AgentRequestInput,
	type AgentRequestResult,
} from "./agent-request-queue.js";

type AgentJobRunner = {
	run(): Promise<AgentRequestResult>;
};

type ActiveQueue = {
	kind: "active";
	queue: AgentRequestQueue;
};

type ClosingGate = {
	kind: "closing";
	promise: Promise<void>;
};

type QueueState = ActiveQueue | ClosingGate;
const queueCleanupIntervalMs = 5 * 60 * 1_000;

export interface AgentClosing {
	release(): void;
}

export class AgentJobManager {
	private readonly chatStates = new Map<string, QueueState>();
	private readonly cleanupTimer: ReturnType<typeof setInterval>;
	private stopped = false;
	private shutdownPromise?: Promise<void>;

	constructor(private readonly createJob: (request: AgentRequest) => AgentJobRunner) {
		this.cleanupTimer = setInterval(() => this.sweep(), queueCleanupIntervalMs);
		this.cleanupTimer.unref();
	}

	submit(request: AgentRequestInput): Promise<AgentRequestResult> {
		if (this.stopped) return Promise.reject(new ApplicationError("agent.unavailable"));
		const key = this.key(request.userId, request.chatId);
		const current = this.chatStates.get(key);
		if (current?.kind === "closing") return Promise.reject(new ApplicationError("chat.not_found"));
		if (current?.kind === "active" && !current.queue.isBroken()) {
			return current.queue.submit(request);
		}

		const queue = new AgentRequestQueue((agentRequest) => this.createJob(agentRequest).run());
		const state: ActiveQueue = { kind: "active", queue };
		this.chatStates.set(key, state);
		return queue.submit(request);
	}

	sweep(): void {
		for (const [key, state] of this.chatStates) {
			if (state.kind === "active" && state.queue.isIdle()) this.chatStates.delete(key);
		}
	}

	async close(userId: number, chatId: string): Promise<AgentClosing> {
		const key = this.key(userId, chatId);
		const current = this.chatStates.get(key);
		if (current?.kind === "closing") throw new ApplicationError("chat.not_found");

		const gate: ClosingGate = {
			kind: "closing",
			promise: current?.kind === "active" ? current.queue.close() : Promise.resolve(),
		};
		this.chatStates.set(key, gate);
		try {
			await gate.promise;
		} catch (error) {
			if (this.chatStates.get(key) === gate) this.chatStates.delete(key);
			throw error;
		}

		let released = false;
		return {
			release: () => {
				if (released) return;
				released = true;
				if (this.chatStates.get(key) === gate) this.chatStates.delete(key);
			},
		};
	}

	shutdown(): Promise<void> {
		if (this.shutdownPromise) return this.shutdownPromise;
		this.stopped = true;
		clearInterval(this.cleanupTimer);
		this.shutdownPromise = Promise.all(
			[...this.chatStates.values()]
				.filter((state): state is ActiveQueue => state.kind === "active")
				.map((state) => state.queue.close()),
		).then(() => {
			this.chatStates.clear();
		});
		return this.shutdownPromise;
	}

	private key(userId: number, chatId: string): string {
		return `${userId}/${chatId}`;
	}
}
