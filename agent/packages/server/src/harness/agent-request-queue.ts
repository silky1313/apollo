import type { StreamMessage } from "../service/chat-message.js";

export type ToolUseStatus = "running" | "success" | "error";

export type StreamEvent =
	| { type: "message_start"; streamId: string; parentId: string | null; createdAt: string }
	| { type: "message_end"; streamId: string; message: StreamMessage }
	| { type: "content"; content: string; streamId: string }
	| { type: "tool"; toolCallId: string; toolName: string; status: ToolUseStatus; streamId: string }
	| { type: "error"; error: string }
	| { type: "done"; userMessageId: string; assistantMessageId: string };

export type AgentRequestInput = {
	userId: number;
	chatId: string;
	content: string;
	parentId: string | null;
	ready: () => void;
	emit: (event: StreamEvent) => void;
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
	private readonly pending: AgentRequest[] = [];
	private readonly idleWaiters: Array<() => void> = [];
	private running = false;
	private accepting = true;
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
			if (error instanceof BreakAgentRequestQueueError) {
				this.broken = true;
				for (const pending of this.pending.splice(0)) pending.reject(error);
			}
			this.running = false;
			this.runNext();
			request.reject(error);
		}
	}

	private waitUntilIdle(): Promise<void> {
		if (this.isIdle()) return Promise.resolve();
		return new Promise((resolve) => this.idleWaiters.push(resolve));
	}

	private notifyIdle(): void {
		if (!this.isIdle()) return;
		for (const resolve of this.idleWaiters.splice(0)) resolve();
	}
}
