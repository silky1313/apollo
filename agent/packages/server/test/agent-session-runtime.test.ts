import assert from "node:assert/strict"
import { existsSync } from "node:fs"
import { mkdtemp, rm } from "node:fs/promises"
import { tmpdir } from "node:os"
import path from "node:path"
import test from "node:test"

import type { AgentMessage } from "@earendil-works/pi-agent-core"

import { AgentSessionRuntime } from "../src/agent/agent-session-runtime.ts"
import type { TurnRequest, TurnResult } from "../src/agent/agent-session.ts"
import { loadConfig } from "../src/config/config.ts"
import { SessionManager } from "../src/store/session-manager.ts"

const chatA = "6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0"
const chatB = "7a2d1b3f-4c55-4e2b-af88-1d6b9c3e22a1"
const chatC = "8b3e2c40-5d66-4f3c-b099-2e7cad4f33b2"

type SubmitHandler = (session: FakeSession, request: TurnRequest) => Promise<TurnResult>

class FakeSession {
  active = 0
  closeCalls = 0
  readonly pending = new Set<Promise<TurnResult>>()
  private closed = false

  constructor(
    readonly manager: SessionManager,
    private readonly handler: SubmitHandler,
  ) {}

  submit(request: TurnRequest): Promise<TurnResult> {
    if (this.closed) return Promise.reject(new Error("session closed"))
    this.active += 1
    request.ready()
    this.manager.appendMessage({
      role: "user",
      content: request.content,
      timestamp: Date.now(),
    })
    const operation = this.handler(this, request).finally(() => {
      this.active -= 1
      this.pending.delete(operation)
    })
    this.pending.add(operation)
    return operation
  }

  messages(): AgentMessage[] {
    return this.manager.messages()
  }

  isIdle(): boolean {
    return this.active === 0
  }

  async close(): Promise<void> {
    if (this.closed) return
    this.closed = true
    this.closeCalls += 1
    await Promise.allSettled([...this.pending])
  }
}

class FakeFactory {
  calls = 0
  readonly sessions: FakeSession[] = []

  constructor(private readonly handler: SubmitHandler = async () => ({ status: "completed" })) {}

  create(_userId: number, manager: SessionManager): FakeSession {
    this.calls += 1
    const session = new FakeSession(manager, this.handler)
    this.sessions.push(session)
    return session
  }
}

function runtime(
  dir: string,
  factory: FakeFactory,
  idleTtlMs = 1_000_000,
  maxIdle = 100,
  sweepIntervalMs = 60_000,
): AgentSessionRuntime {
  return new AgentSessionRuntime(dir, factory as unknown as ConstructorParameters<typeof AgentSessionRuntime>[1], {
    idleTtlMs,
    maxIdle,
    sweepIntervalMs,
  })
}

function request(content = "hello"): TurnRequest {
  return {
    content,
    ready: () => undefined,
    emit: () => undefined,
    signal: new AbortController().signal,
  }
}

function deferred(): { promise: Promise<void>; resolve: () => void } {
  let resolve!: () => void
  const promise = new Promise<void>((done) => {
    resolve = done
  })
  return { promise, resolve }
}

async function fixture(
  handler?: SubmitHandler,
  idleTtlMs?: number,
  maxIdle?: number,
  sweepIntervalMs?: number,
): Promise<{ dir: string; factory: FakeFactory; runtime: AgentSessionRuntime; cleanup: () => Promise<void> }> {
  const dir = await mkdtemp(path.join(tmpdir(), "apollo-runtime-"))
  const factory = new FakeFactory(handler)
  const instance = runtime(dir, factory, idleTtlMs, maxIdle, sweepIntervalMs)
  return {
    dir,
    factory,
    runtime: instance,
    cleanup: async () => {
      await instance.shutdown()
      await rm(dir, { recursive: true, force: true })
    },
  }
}

test("loads runtime config with defaults and validates numeric overrides", () => {
  const required = {
    AI_BASE_URL: "http://ai",
    AI_MODEL: "model",
    AGENT_SERVER_URL: "http://server",
    AGENT_INTERNAL_TOKEN: "token",
    MYSQL_HOST: "mysql",
    MYSQL_DATABASE: "apollo",
    MYSQL_USER: "apollo",
  }
  assert.deepEqual(loadConfig(required).agentRuntime, {
    idleTtlMs: 1_800_000,
    maxIdle: 100,
    sweepIntervalMs: 60_000,
  })
  assert.deepEqual(
    loadConfig({
      ...required,
      AGENT_SESSION_IDLE_TTL_MS: "2500",
      AGENT_SESSION_MAX_IDLE: "0",
      AGENT_SESSION_SWEEP_INTERVAL_MS: "5000",
    }).agentRuntime,
    { idleTtlMs: 2500, maxIdle: 0, sweepIntervalMs: 5000 },
  )
  assert.deepEqual(
    loadConfig({
      ...required,
      AGENT_SESSION_IDLE_TTL_MS: "-1",
      AGENT_SESSION_MAX_IDLE: "1.5",
      AGENT_SESSION_SWEEP_INTERVAL_MS: "0",
    }).agentRuntime,
    { idleTtlMs: 1_800_000, maxIdle: 100, sweepIntervalMs: 60_000 },
  )
})

test("removes a new JSONL when AgentSession creation fails", async () => {
  const dir = await mkdtemp(path.join(tmpdir(), "apollo-runtime-create-"))
  const instance = new AgentSessionRuntime(
    dir,
    {
      create: () => {
        throw new Error("factory failed")
      },
    },
    { idleTtlMs: 1_000, maxIdle: 10, sweepIntervalMs: 60_000 },
  )
  try {
    await assert.rejects(instance.create(7, chatA), /factory failed/)
    assert.equal(existsSync(path.join(dir, "7", `${chatA}.jsonl`)), false)
  } finally {
    await instance.shutdown()
    await rm(dir, { recursive: true, force: true })
  }
})

test("coalesces same-key loads and keeps user/chat keys separate", async () => {
  const f = await fixture()
  try {
    const [first, second] = await Promise.all([f.runtime.getOrCreate(7, chatA), f.runtime.getOrCreate(7, chatA)])
    const otherUser = await f.runtime.getOrCreate(8, chatA)
    assert.equal(first, second)
    assert.notEqual(first, otherUser)
    assert.equal(f.factory.calls, 2)
  } finally {
    await f.cleanup()
  }
})

test("runs different chats concurrently", async () => {
  const gate = deferred()
  let active = 0
  let maxActive = 0
  const f = await fixture(async () => {
    active += 1
    maxActive = Math.max(maxActive, active)
    await gate.promise
    active -= 1
    return { status: "completed" }
  })
  try {
    const first = f.runtime.submit(7, chatA, request("a"))
    const second = f.runtime.submit(7, chatB, request("b"))
    await new Promise((resolve) => setTimeout(resolve, 10))
    assert.equal(maxActive, 2)
    gate.resolve()
    await Promise.all([first, second])
  } finally {
    gate.resolve()
    await f.cleanup()
  }
})

test("evicts expired sessions and restores messages from JSONL", async () => {
  const f = await fixture(undefined, 100)
  try {
    const first = await f.runtime.getOrCreate(7, chatA)
    await f.runtime.submit(7, chatA, request("remember me"))
    await f.runtime.sweep(Date.now() + 101)
    assert.equal(f.factory.sessions[0].closeCalls, 1)

    const restored = await f.runtime.getOrCreate(7, chatA)
    assert.notEqual(restored, first)
    assert.equal(f.runtime.messages(7, chatA).at(0)?.role, "user")
  } finally {
    await f.cleanup()
  }
})

test("applies the idle limit in least-recently-used order", async () => {
  const f = await fixture(undefined, 1_000_000, 2)
  try {
    await f.runtime.getOrCreate(7, chatA)
    await new Promise((resolve) => setTimeout(resolve, 2))
    await f.runtime.getOrCreate(7, chatB)
    await new Promise((resolve) => setTimeout(resolve, 2))
    await f.runtime.getOrCreate(7, chatC)
    await f.runtime.getOrCreate(7, chatA)

    await f.runtime.sweep()
    assert.equal(f.factory.sessions[0].closeCalls, 0)
    assert.equal(f.factory.sessions[1].closeCalls, 1)
    assert.equal(f.factory.sessions[2].closeCalls, 0)
  } finally {
    await f.cleanup()
  }
})

test("does not evict a busy session", async () => {
  const gate = deferred()
  const f = await fixture(
    async () => {
      await gate.promise
      return { status: "completed" }
    },
    10,
    0,
  )
  try {
    const turn = f.runtime.submit(7, chatA, request())
    await new Promise((resolve) => setTimeout(resolve, 5))
    await f.runtime.sweep(Date.now() + 100)
    assert.equal(f.factory.sessions[0].closeCalls, 0)
    gate.resolve()
    await turn
    await f.runtime.sweep(Date.now() + 100)
    assert.equal(f.factory.sessions[0].closeCalls, 1)
  } finally {
    gate.resolve()
    await f.cleanup()
  }
})

test("close blocks new work and waits for accepted turns", async () => {
  const gate = deferred()
  const f = await fixture(async () => {
    await gate.promise
    return { status: "completed" }
  })
  try {
    const turn = f.runtime.submit(7, chatA, request())
    await new Promise((resolve) => setTimeout(resolve, 5))
    const closing = f.runtime.close(7, chatA)
    await assert.rejects(f.runtime.submit(7, chatA, request()), /closing/)

    gate.resolve()
    await turn
    const handle = await closing
    assert.equal(f.factory.sessions[0].closeCalls, 1)
    assert.equal(existsSync(path.join(f.dir, "7", `${chatA}.jsonl`)), true)

    handle.release()
    const restored = await f.runtime.getOrCreate(7, chatA)
    assert.equal(restored.messages().at(0)?.role, "user")
  } finally {
    gate.resolve()
    await f.cleanup()
  }
})

test("periodic maintenance evicts idle sessions and shutdown rejects new work", async () => {
  const f = await fixture(undefined, 15, 100, 10)
  try {
    await f.runtime.getOrCreate(7, chatA)
    for (let attempt = 0; attempt < 20 && f.factory.sessions[0].closeCalls === 0; attempt += 1) {
      await new Promise((resolve) => setTimeout(resolve, 10))
    }
    assert.equal(f.factory.sessions[0].closeCalls, 1)
    await f.runtime.shutdown()
    await assert.rejects(f.runtime.getOrCreate(7, chatB), /shut down/)
  } finally {
    await f.cleanup()
  }
})
