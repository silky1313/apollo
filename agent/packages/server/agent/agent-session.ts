import type { Agent, AgentEvent, AgentMessage } from "@earendil-works/pi-agent-core"

import type { SessionManager } from "../store/session-manager.js"

export type StreamEvent = { type: "content"; content: string } | { type: "error"; error: string } | { type: "done" }

export type TurnRequest = {
  content: string
  ready: () => void
  emit: (event: StreamEvent) => void
  signal: AbortSignal
}

export type TurnResult = { status: "completed" | "aborted" }

type QueuedTurn = {
  request: TurnRequest
  resolve: (result: TurnResult) => void
  reject: (error: unknown) => void
}

type SessionAgent = Pick<Agent, "abort" | "prompt" | "state" | "subscribe">

export class AgentSession {
  private readonly queue: QueuedTurn[] = []
  private readonly idleWaiters: Array<() => void> = []
  private current?: QueuedTurn
  private draining = false
  private closed = false
  private closePromise?: Promise<void>
  private unsubscribe?: () => void

  constructor(
    private readonly agent: SessionAgent,
    private readonly sessionManager: SessionManager,
  ) {
    this.unsubscribe = agent.subscribe((event) => this.handleAgentEvent(event))
  }

  submit(request: TurnRequest): Promise<TurnResult> {
    if (this.closed) return Promise.reject(new Error("agent session is closed"))

    const result = new Promise<TurnResult>((resolve, reject) => {
      this.queue.push({ request, resolve, reject })
    })
    void this.drain()
    return result
  }

  messages(): AgentMessage[] {
    return this.sessionManager.messages()
  }

  isIdle(): boolean {
    return this.current === undefined && this.queue.length === 0
  }

  close(): Promise<void> {
    this.closed = true
    return (this.closePromise ??= this.waitUntilIdle().then(() => {
      this.unsubscribe?.()
      this.unsubscribe = undefined
    }))
  }

  private async drain(): Promise<void> {
    if (this.draining) return
    this.draining = true
    try {
      let turn: QueuedTurn | undefined
      while ((turn = this.queue.shift()) !== undefined) {
        if (turn.request.signal.aborted) {
          turn.resolve({ status: "aborted" })
          continue
        }

        this.current = turn
        try {
          turn.resolve(await this.runTurn(turn.request))
        } catch (error) {
          turn.reject(error)
        } finally {
          this.current = undefined
        }
      }
    } finally {
      this.draining = false
      if (this.isIdle()) {
        for (const resolve of this.idleWaiters.splice(0)) resolve()
      } else {
        void this.drain()
      }
    }
  }

  private async runTurn(request: TurnRequest): Promise<TurnResult> {
    request.ready()

    const onAbort = () => this.agent.abort()
    request.signal.addEventListener("abort", onAbort, { once: true })
    try {
      if (request.signal.aborted) return { status: "aborted" }

      this.refreshSystemPrompt()
      await this.agent.prompt(request.content)
      if (request.signal.aborted) return { status: "aborted" }

      request.emit({ type: "done" })
      return { status: "completed" }
    } finally {
      request.signal.removeEventListener("abort", onAbort)
    }
  }

  private refreshSystemPrompt(): void {
    const prompt = this.buildMoviePrompt()
    const [first, ...rest] = this.agent.state.messages
    const systemMessage: AgentMessage =
      first?.role === "system"
        ? { ...first, content: prompt }
        : { role: "system", content: prompt, timestamp: Date.now() }
    this.agent.state.messages =
      first?.role === "system" ? [systemMessage, ...rest] : [systemMessage, ...(first ? [first, ...rest] : [])]
  }

  private buildMoviePrompt(): string {
    return `你是 Apollo 的电影推荐助手。

- 推荐电影，或用户问看过什么时，先调用 get_watch_history
- 用户问库里有没有某部片子时，先调用 search_videos
- 正在看的可以说出上次看到的位置
- 已看完的不要主动再推荐
- 点开未看不算看过
- 查不到就直接说没有`
  }

  private handleAgentEvent(event: AgentEvent): void {
    if (event.type === "message_end") {
      if (keepMessage(event.message)) this.sessionManager.appendMessage(event.message)
      if (
        event.message.role === "assistant" &&
        event.message.stopReason === "error" &&
        event.message.errorMessage &&
        this.current &&
        !this.current.request.signal.aborted
      ) {
        this.current.request.emit({ type: "error", error: event.message.errorMessage })
      }
      return
    }

    if (
      event.type === "message_update" &&
      event.assistantMessageEvent.type === "text_delta" &&
      event.assistantMessageEvent.delta &&
      this.current &&
      !this.current.request.signal.aborted
    ) {
      this.current.request.emit({ type: "content", content: event.assistantMessageEvent.delta })
    }
  }

  private waitUntilIdle(): Promise<void> {
    if (this.isIdle()) return Promise.resolve()
    return new Promise((resolve) => this.idleWaiters.push(resolve))
  }
}

function keepMessage(message: AgentMessage): boolean {
  if (message.role === "user" || message.role === "toolResult") return true
  return message.role === "assistant" && message.stopReason !== "aborted"
}
