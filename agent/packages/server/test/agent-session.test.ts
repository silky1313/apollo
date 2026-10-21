import assert from "node:assert/strict"
import test from "node:test"

import type { Agent, AgentEvent, AgentMessage } from "@earendil-works/pi-agent-core"

import { AgentSession, type StreamEvent } from "../src/agent/agent-session.ts"
import type { SessionManager } from "../src/store/session-manager.ts"

class FakeSessionManager {
  readonly appended: AgentMessage[] = []

  messages(): AgentMessage[] {
    return this.appended.slice()
  }

  appendMessage(message: AgentMessage): void {
    this.appended.push(message)
  }
}

class FakeAgent {
  readonly state = {
    messages: [] as AgentMessage[],
  }
  readonly prompts: string[] = []
  abortCalls = 0
  subscribeCalls = 0
  unsubscribeCalls = 0
  promptImpl: (content: string) => Promise<void> = async () => {}
  private readonly listeners = new Set<(event: AgentEvent) => void>()

  subscribe(listener: (event: AgentEvent) => void): () => void {
    this.subscribeCalls++
    this.listeners.add(listener)
    return () => {
      this.unsubscribeCalls++
      this.listeners.delete(listener)
    }
  }

  async prompt(content: string): Promise<void> {
    this.prompts.push(content)
    await this.promptImpl(content)
  }

  abort(): void {
    this.abortCalls++
  }

  emit(event: AgentEvent): void {
    for (const listener of this.listeners) listener(event)
  }
}

function fixture() {
  const agent = new FakeAgent()
  const manager = new FakeSessionManager()
  const session = new AgentSession(agent as unknown as Agent, manager as unknown as SessionManager)
  return { agent, manager, session }
}

function request(content: string, events: StreamEvent[], ready: string[], controller = new AbortController()) {
  return {
    content,
    ready: () => ready.push(content),
    emit: (event: StreamEvent) => events.push(event),
    signal: controller.signal,
  }
}

function deferred() {
  let resolve!: () => void
  const promise = new Promise<void>((done) => {
    resolve = done
  })
  return { promise, resolve }
}

test("serializes turns and keeps request events isolated", async () => {
  const { agent, manager, session } = fixture()
  const firstGate = deferred()
  const ready: string[] = []
  const firstEvents: StreamEvent[] = []
  const secondEvents: StreamEvent[] = []
  const persisted = { role: "user", content: "first", timestamp: 1 } satisfies AgentMessage

  agent.promptImpl = async (content) => {
    assert.match(
      String(agent.state.messages[0]?.role === "system" ? agent.state.messages[0].content : ""),
      /Apollo 的电影推荐助手/,
    )
    agent.emit({
      type: "message_update",
      message: persisted,
      assistantMessageEvent: { type: "text_delta", delta: content },
    } as AgentEvent)
    agent.emit({ type: "message_end", message: persisted })
    if (content === "first") await firstGate.promise
  }

  const first = session.submit(request("first", firstEvents, ready))
  const second = session.submit(request("second", secondEvents, ready))
  assert.deepEqual(ready, ["first"])
  assert.deepEqual(agent.prompts, ["first"])

  firstGate.resolve()
  assert.deepEqual(await first, { status: "completed" })
  assert.deepEqual(await second, { status: "completed" })
  assert.deepEqual(ready, ["first", "second"])
  assert.deepEqual(firstEvents, [{ type: "content", content: "first" }, { type: "done" }])
  assert.deepEqual(secondEvents, [{ type: "content", content: "second" }, { type: "done" }])
  assert.deepEqual(manager.appended, [persisted, persisted])
  assert.equal(agent.subscribeCalls, 1)
})

test("skips cancelled queued turns and aborts only the current run", async () => {
  const { agent, manager, session } = fixture()
  const firstGate = deferred()
  const ready: string[] = []
  const firstController = new AbortController()
  const queuedController = new AbortController()

  agent.promptImpl = async (content) => {
    if (content === "first") await firstGate.promise
  }
  agent.abort = () => {
    agent.abortCalls++
    agent.emit({
      type: "message_end",
      message: { role: "assistant", stopReason: "aborted" } as AgentMessage,
    })
    firstGate.resolve()
  }

  const first = session.submit(request("first", [], ready, firstController))
  const queued = session.submit(request("queued", [], ready, queuedController))
  const last = session.submit(request("last", [], ready))
  queuedController.abort()
  assert.equal(agent.abortCalls, 0)

  firstController.abort()
  assert.deepEqual(await first, { status: "aborted" })
  assert.deepEqual(await queued, { status: "aborted" })
  assert.deepEqual(await last, { status: "completed" })
  assert.equal(agent.abortCalls, 1)
  assert.deepEqual(agent.prompts, ["first", "last"])
  assert.deepEqual(ready, ["first", "last"])
  assert.deepEqual(manager.appended, [])
})

test("continues draining after a turn fails", async () => {
  const { agent, manager, session } = fixture()
  const ready: string[] = []
  const firstEvents: StreamEvent[] = []
  const failedMessage = {
    role: "assistant",
    content: [{ type: "text", text: "" }],
    api: "openai-completions",
    provider: "test",
    model: "test",
    usage: {
      input: 0,
      output: 0,
      cacheRead: 0,
      cacheWrite: 0,
      totalTokens: 0,
      cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
    },
    stopReason: "error",
    errorMessage: "failed",
    timestamp: 1,
  } as AgentMessage
  agent.promptImpl = async (content) => {
    if (content === "first") agent.emit({ type: "message_end", message: failedMessage })
  }

  const first = session.submit(request("first", firstEvents, ready))
  const secondEvents: StreamEvent[] = []
  const second = session.submit(request("second", secondEvents, ready))

  assert.deepEqual(await first, { status: "completed" })
  assert.deepEqual(await second, { status: "completed" })
  assert.deepEqual(agent.prompts, ["first", "second"])
  assert.deepEqual(firstEvents, [{ type: "error", error: "failed" }, { type: "done" }])
  assert.deepEqual(secondEvents, [{ type: "done" }])
  assert.deepEqual(manager.appended, [failedMessage])
})

test("close waits for accepted turns and unsubscribes once", async () => {
  const { agent, session } = fixture()
  const gate = deferred()
  agent.promptImpl = async (content) => {
    if (content === "first") await gate.promise
  }

  const first = session.submit(request("first", [], []))
  const second = session.submit(request("second", [], []))
  let closed = false
  const close = session.close().then(() => {
    closed = true
  })

  await assert.rejects(session.submit(request("late", [], [])), /closed/)
  assert.equal(closed, false)
  gate.resolve()
  await Promise.all([first, second, close])
  await session.close()
  assert.equal(closed, true)
  assert.equal(agent.unsubscribeCalls, 1)
  assert.equal(session.isIdle(), true)
})
