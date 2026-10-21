import type { AgentMessage } from "@earendil-works/pi-agent-core"

import type { AgentRuntimeConfig } from "../config/config.js"
import { SessionManager } from "../store/session-manager.js"
import type { AgentSession, TurnRequest, TurnResult } from "./agent-session.js"
import type { AgentSessionFactory } from "./agent-session-factory.js"

type SessionFactory = Pick<AgentSessionFactory, "create">

export interface SessionClosing {
  release(): void
}

export class AgentSessionRuntime {
  private readonly sessions = new Map<string, AgentSession>()
  // 正在加载的会话
  private readonly loading = new Map<string, Promise<AgentSession>>()
  // 正在关闭的会话
  private readonly closing = new Set<string>()
  // 最后使用时间
  private readonly lastUsedAt = new Map<string, number>()
  private readonly submitting = new Map<string, Set<Promise<TurnResult>>>()
  private readonly maintenanceTimer: ReturnType<typeof setInterval>
  private stopped = false
  private shutdownPromise?: Promise<void>

  constructor(
    private readonly sessionDir: string,
    private readonly factory: SessionFactory,
    private readonly config: AgentRuntimeConfig,
  ) {
    // 定期清理过期会话
    this.maintenanceTimer = setInterval(() => {
      void this.sweep().catch(() => undefined)
    }, config.sweepIntervalMs)
    // 确保定时器不会阻止程序退出
    this.maintenanceTimer.unref()
  }

  async create(userId: number, chatId: string): Promise<AgentSession> {
    let fileCreated = false
    return this.load(userId, chatId, () => {
      const manager = SessionManager.create(this.sessionDir, userId, chatId)
      fileCreated = true
      return manager
    }).catch((error) => {
      if (fileCreated) SessionManager.delete(this.sessionDir, userId, chatId)
      throw error
    })
  }

  async getOrCreate(userId: number, chatId: string): Promise<AgentSession> {
    let fileCreated = false
    return this.load(userId, chatId, () => {
      const existing = SessionManager.open(this.sessionDir, userId, chatId)
      if (existing) return existing
      const manager = SessionManager.create(this.sessionDir, userId, chatId)
      fileCreated = true
      return manager
    }).catch((error) => {
      if (fileCreated) SessionManager.delete(this.sessionDir, userId, chatId)
      throw error
    })
  }

  submit(userId: number, chatId: string, request: TurnRequest): Promise<TurnResult> {
    const key = this.key(userId, chatId)
    try {
      this.assertAvailable(key)
    } catch (error) {
      return Promise.reject(error)
    }
    const operation = this.runSubmit(key, userId, chatId, request)
    let operations = this.submitting.get(key)
    if (!operations) {
      operations = new Set()
      this.submitting.set(key, operations)
    }
    operations.add(operation)

    // 确保在操作完成后从 submitting 中删除
    void operation
      .finally(() => {
        operations?.delete(operation)
        if (operations?.size === 0) this.submitting.delete(key)
      })
      .catch(() => undefined)
    return operation
  }

  messages(userId: number, chatId: string): AgentMessage[] {
    const key = this.key(userId, chatId)
    this.assertAvailable(key)
    const session = this.sessions.get(key)
    if (session) {
      this.lastUsedAt.set(key, Date.now())
      return session.messages()
    }
    return SessionManager.open(this.sessionDir, userId, chatId)?.messages() ?? []
  }

  async close(userId: number, chatId: string): Promise<SessionClosing> {
    const key = this.key(userId, chatId)
    this.assertAvailable(key)
    this.closing.add(key)
    try {
      await this.closeSession(key)
    } catch (error) {
      this.closing.delete(key)
      throw error
    }

    let released = false
    return {
      release: () => {
        if (released) return
        released = true
        this.closing.delete(key)
      },
    }
  }

  // 清理过期会话
  async sweep(now = Date.now()): Promise<void> {
    if (this.stopped) return

    const idle = [...this.sessions.entries()]
      .filter(([key, session]) => !this.closing.has(key) && !this.submitting.has(key) && session.isIdle())
      .sort(([left], [right]) => this.usedAt(left) - this.usedAt(right))

    // 获取闲置时间大于his.config.idleTtlMs的会话
    const evict = new Set<string>()
    for (const [key] of idle) {
      if (now - this.usedAt(key) >= this.config.idleTtlMs) evict.add(key)
    }

    // 获取闲置时间小于his.config.idleTtlMs的会话
    // 但是只能保留this.config.maxIdle个会话
    const retained = idle.filter(([key]) => !evict.has(key))
    for (let index = 0; index < retained.length - this.config.maxIdle; index += 1) {
      evict.add(retained[index][0])
    }

    const sessions: AgentSession[] = []
    for (const key of evict) {
      const session = this.sessions.get(key)
      if (!session || this.closing.has(key) || this.submitting.has(key) || !session.isIdle()) {
        continue
      }
      this.sessions.delete(key)
      this.lastUsedAt.delete(key)
      sessions.push(session)
    }
    await Promise.all(sessions.map((session) => session.close()))
  }

  shutdown(): Promise<void> {
    if (this.shutdownPromise) return this.shutdownPromise
    this.stopped = true
    clearInterval(this.maintenanceTimer)
    this.shutdownPromise = this.finishShutdown()
    return this.shutdownPromise
  }

  private load(userId: number, chatId: string, open: () => SessionManager): Promise<AgentSession> {
    const key = this.key(userId, chatId)
    this.assertAvailable(key)

    const session = this.sessions.get(key)
    if (session) {
      this.lastUsedAt.set(key, Date.now())
      return Promise.resolve(session)
    }
    const current = this.loading.get(key)
    if (current) return current

    const operation = Promise.resolve()
      .then(open)
      .then((manager) => this.factory.create(userId, manager))
      .then(async (created) => {
        if (this.stopped || this.closing.has(key)) {
          await created.close()
          throw new Error(this.stopped ? "agent session runtime is shut down" : "agent session is closing")
        }
        this.sessions.set(key, created)
        this.lastUsedAt.set(key, Date.now())
        return created
      })
      .finally(() => {
        if (this.loading.get(key) === operation) this.loading.delete(key)
      })
    this.loading.set(key, operation)
    return operation
  }

  private async runSubmit(key: string, userId: number, chatId: string, request: TurnRequest): Promise<TurnResult> {
    const session = await this.getOrCreate(userId, chatId)
    try {
      return await session.submit(request)
    } finally {
      this.lastUsedAt.set(key, Date.now())
    }
  }

  private async closeSession(key: string): Promise<void> {
    // 等待正在加载的会话完成
    await this.loading.get(key)?.catch(() => undefined)
    const submitting = this.submitting.get(key)
    // 等待正在提交的会话完成
    if (submitting) await Promise.allSettled([...submitting])

    const session = this.sessions.get(key)
    if (session) {
      try {
        await session.close()
      } finally {
        if (this.sessions.get(key) === session) this.sessions.delete(key)
        this.lastUsedAt.delete(key)
      }
    }
  }

  private async finishShutdown(): Promise<void> {
    await Promise.allSettled([...this.loading.values()])
    await Promise.allSettled([...this.submitting.values()].flatMap((operations) => [...operations]))
    const sessions = [...this.sessions.values()]
    this.sessions.clear()
    this.lastUsedAt.clear()
    await Promise.all(sessions.map((session) => session.close()))
  }

  private assertAvailable(key: string): void {
    if (this.stopped) throw new Error("agent session runtime is shut down")
    if (this.closing.has(key)) throw new Error("agent session is closing")
  }

  private usedAt(key: string): number {
    return this.lastUsedAt.get(key) ?? 0
  }

  private key(userId: number, chatId: string): string {
    return `${userId}/${chatId}`
  }
}
