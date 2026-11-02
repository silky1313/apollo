import type { ChatEvent } from "@apollo/chat-protocol";

export type AgentRequestInput = {
	userId: number;
	chatId: string;
	content: string;
	parentId: string | null;
	ready: () => void;
	emit: (event: ChatEvent) => void;
	signal: AbortSignal;
};

export type AgentRequestResult = { status: "completed" | "aborted" };

export type AgentRequest = AgentRequestInput & {
	resolve: (result: AgentRequestResult) => void;
	reject: (error: unknown) => void;
};

export class BreakAgentRequestQueueError extends Error {
	constructor(readonly cause: unknown) {
		super(cause instanceof Error ? cause.message : String(cause));
	}
}

export class AgentRequestQueue {
	// 等待执行的任务
	private readonly pending: AgentRequest[] = [];
	// 等待队列空闲的回调
	private readonly idleWaiters: Array<() => void> = [];
	// 是否正在执行任务
	private running = false;
	// 是否接受新任务
	private accepting = true;
	// 是否已损坏
	private broken = false;

	constructor(private readonly run: (request: AgentRequest) => Promise<AgentRequestResult>) {}

	submit(input: AgentRequestInput): Promise<AgentRequestResult> {
		if (!this.accepting) return Promise.reject(new Error("agent request queue is closed"));
		if (this.broken) return Promise.reject(new Error("agent request queue is broken"));

		const result = new Promise<AgentRequestResult>((resolve, reject) => {
			this.pending.push({ ...input, resolve, reject });
		});
		this.runNext();
		return result;
	}

	close(): Promise<void> {
		this.accepting = false;
		return this.waitUntilIdle();
	}

	isIdle(): boolean {
		return !this.running && this.pending.length === 0;
	}

	isBroken(): boolean {
		return this.broken;
	}

	private runNext(): void {
		if (this.running) return;

		let request: AgentRequest | undefined;
		while ((request = this.pending.shift()) !== undefined && request.signal.aborted) {
			request.resolve({ status: "aborted" });
		}
		if (!request || this.broken) {
			this.notifyIdle();
			return;
		}

		this.running = true;
		void this.execute(request);
	}

	private async execute(request: AgentRequest): Promise<void> {
		try {
			const result = await this.run(request);
			this.running = false;
			this.runNext();
			request.resolve(result);
		} catch (error) {
			// 如果错误是 BreakAgentRequestQueueError，则将队列标记为损坏，并拒绝所有等待的任务
			if (error instanceof BreakAgentRequestQueueError) {
				this.broken = true;
				for (const pending of this.pending.splice(0)) pending.reject(error);
			}
			this.running = false;
			this.runNext();
			request.reject(error);
		}
	}

	// 等待队列空闲
	private waitUntilIdle(): Promise<void> {
		if (this.isIdle()) return Promise.resolve();
		return new Promise((resolve) => this.idleWaiters.push(resolve));
	}

	// 通知队列空闲
	private notifyIdle(): void {
		if (!this.isIdle()) return;
		for (const resolve of this.idleWaiters.splice(0)) resolve();
	}
}
