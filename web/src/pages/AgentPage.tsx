import { useEffect, useRef, useState, type ReactElement } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { m } from 'motion/react'
import { createChat, deleteChat, fetchChat, fetchChats, sendChatMessage } from '../api'
import { AgentMessage, ToolCallList, isVisibleAgentMessage, toolCallFromEvent, type ToolCallView } from '../components/AgentMessage'
import { AlertIcon, CloseIcon, PlusIcon, SendArrowIcon, SparkleIcon } from '../components/Icons'
import { FAST_TRANSITION, SPRING_NAV, TAP_BUTTON } from '../components/Motion'
import { SearchHitCards } from '../components/SearchHitCards'
import { useChatStore } from '../store'
import type { AgentMessage as AgentMessageType, ChatMessage, ChatSummary } from '../types'
import { searchHitsFromMessages } from '../utils/search-hits'
import { useI18n } from '../i18n'

function chatTitle(chat: ChatSummary, fallback: string): string {
  return chat.title || fallback
}

interface ConversationGroup {
  user?: UserChatMessage
  items: ChatMessage[]
}

type UserChatMessage = ChatMessage & {
  message: Extract<AgentMessageType, { role: 'user' }>
}

function isUserMessage(message: ChatMessage): message is UserChatMessage {
  return message.message.role === 'user'
}

function nearestUser(message: ChatMessage, byId: Map<string, ChatMessage>): UserChatMessage | undefined {
  const seen = new Set<string>()
  let current: ChatMessage | undefined = message
  while (current?.parentId) {
    if (seen.has(current.parentId)) return undefined
    seen.add(current.parentId)
    const parent = byId.get(current.parentId)
    if (!parent) return undefined
    if (isUserMessage(parent)) return parent
    current = parent
  }
  return undefined
}

function groupConversation(messages: ChatMessage[]): ConversationGroup[] {
  const byId = new Map<string, ChatMessage>()
  for (const message of messages) {
    byId.set(message.id, message)
  }

  const groups: ConversationGroup[] = []
  const owners = new Map<ConversationGroup, UserChatMessage | undefined>()

  for (const message of messages) {
    if (message.message.role === 'system') continue
    if (isUserMessage(message)) {
      const group: ConversationGroup = { user: message, items: [] }
      groups.push(group)
      owners.set(group, message)
      continue
    }

    const owner = message.parentId ? nearestUser(message, byId) : undefined
    let group: ConversationGroup | undefined
    if (owner) group = groups.findLast((candidate) => owners.get(candidate) === owner)

    if (group) {
      group.items.push(message)
      continue
    }

    const branch: ConversationGroup = { items: [message] }
    groups.push(branch)
    owners.set(branch, owner)
  }
  return groups
}

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback
}

function MessageView({ message, generating = false }: { message: AgentMessageType; generating?: boolean }) {
  if (message.role === 'user') {
    return (
      <div className="flex justify-end">
        <div className="max-w-[78%] rounded-xl bg-[var(--bg-hover)] px-4 py-2.5 text-[14px] leading-relaxed text-[var(--text-primary)]">
          <AgentMessage message={message} />
        </div>
      </div>
    )
  }
  return <AgentMessage message={message} generating={generating} />
}

function toolCallFromMessage(message: ChatMessage): ToolCallView | null {
  if (message.message.role !== 'toolResult') return null
  return {
    id: message.id,
    toolName: message.message.toolName,
    status: message.message.isError ? 'error' : 'success',
  }
}

function GroupItems({
  items,
  toolsOpen,
  liveTools = [],
}: {
  items: ChatMessage[]
  toolsOpen: boolean
  liveTools?: ToolCallView[]
}) {
  const nodes: ReactElement[] = []
  let tools: ToolCallView[] = []

  const flushTools = () => {
    if (tools.length === 0) return
    nodes.push(<ToolCallList key={tools[0]?.id ?? `tools-${nodes.length}`} calls={tools} defaultOpen={toolsOpen} />)
    tools = []
  }

  for (const item of items) {
    const tool = toolCallFromMessage(item)
    if (tool) {
      tools.push(tool)
      continue
    }
    if (!isVisibleAgentMessage(item.message)) continue
    flushTools()
    nodes.push(<MessageView key={item.id} message={item.message} />)
  }
  tools.push(...liveTools)
  flushTools()
  return <>{nodes}</>
}

export function AgentPage() {
  const { t } = useI18n()
  const { chatId } = useParams()
  const navigate = useNavigate()
  const chats = useChatStore((s) => s.chats)
  const currentId = useChatStore((s) => s.currentId)
  const messages = useChatStore((s) => s.messages)
  const streamingMessage = useChatStore((s) => s.streamingMessage)
  const toolExecutions = useChatStore((s) => s.toolExecutions)
  const setChats = useChatStore((s) => s.setChats)
  const open = useChatStore((s) => s.open)
  const applyStreamEvent = useChatStore((s) => s.applyStreamEvent)
  const clearStream = useChatStore((s) => s.clearStream)

  const [input, setInput] = useState('')
  const [streaming, setStreaming] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const abortRef = useRef<AbortController | null>(null)
  const endRef = useRef<HTMLDivElement>(null)
  const gen = useRef(0)
  const listGen = useRef(0)
  const routeSynced = useRef(false)

  // 滚动到消息底部，平滑滚动？
  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages, streamingMessage, toolExecutions])

  // 初始化加载
  useEffect(() => {
    const token = ++gen.current
    const listToken = ++listGen.current
    let cancelled = false
    fetchChats()
      .then(async (list) => {
        if (cancelled || gen.current !== token) return
        if (listGen.current === listToken) setChats(list)
        const id = chatId || useChatStore.getState().currentId || list[0]?.id
        if (!id) return
        open(id, [])
        navigate(`/agent/${id}`, { replace: true })
        const history = await fetchChat(id)
        if (!cancelled && gen.current === token && useChatStore.getState().currentId === id) open(id, history)
      })
      .catch((err: Error) => {
        if (!cancelled && gen.current === token) setError(err.message || t('agent.loadFailed'))
      })
      .finally(() => {
        if (!cancelled && gen.current === token) setLoading(false)
      })
    return () => {
      cancelled = true
      gen.current += 1
      listGen.current += 1
      abortRef.current?.abort()
    }
  }, [open, setChats])

  // 打开对话
  const openChat = async (id: string) => {
    // 如果已经是当前对话，并且没有加载中，直接返回
    if (id === useChatStore.getState().currentId && !loading) return

    const token = ++gen.current
    listGen.current += 1
    abortRef.current?.abort()
    setStreaming(false)
    setLoading(true)
    setError('')
    open(id, [])
    navigate(`/agent/${id}`)
    try {
      const history = await fetchChat(id)
      if (gen.current === token && useChatStore.getState().currentId === id) open(id, history)
    } catch (err) {
      if (gen.current === token) setError(errorMessage(err, t('agent.loadFailed')))
    } finally {
      if (gen.current === token) setLoading(false)
    }
  }

  const startNew = () => {
    gen.current += 1
    listGen.current += 1
    abortRef.current?.abort()
    setStreaming(false)
    setLoading(false)
    setError('')
    open(null, [])
    navigate('/agent')
  }

  // 浏览器前进/后退时 URL 与当前对话同步；内部 navigate 已先 open，命中的是相同 id 时自动跳过。
  useEffect(() => {
    if (!routeSynced.current) {
      routeSynced.current = true
      return
    }
    const target = chatId ?? null
    if (target === useChatStore.getState().currentId) return
    if (target) {
      void openChat(target)
    } else {
      gen.current += 1
      listGen.current += 1
      abortRef.current?.abort()
      setStreaming(false)
      setLoading(false)
      setError('')
      open(null, [])
    }
  }, [chatId])

  const removeChat = async (id: string) => {
    if (streaming && id === currentId) return
    const token = ++listGen.current
    setError('')
    try {
      await deleteChat(id)
      if (listGen.current !== token) return
      const list = useChatStore.getState().chats.filter((chat) => chat.id !== id)
      setChats(list)
      if (useChatStore.getState().currentId !== id) return
      if (list[0]) await openChat(list[0].id)
      else startNew()
    } catch (err) {
      if (listGen.current === token) setError(errorMessage(err, t('agent.deleteFailed')))
    }
  }

  const handleSend = async () => {
    const msg = input.trim()
    if (!msg || streaming || loading) return
    const my = ++gen.current
    listGen.current += 1
    setInput('')
    setError('')
    setStreaming(true)
    const controller = new AbortController()
    abortRef.current = controller
    let id = useChatStore.getState().currentId
    const isCurrent = () => gen.current === my && useChatStore.getState().currentId === id
    try {
      if (!id) {
        const created = await createChat()
        if (!isCurrent()) return
        id = created.id
        open(id, [])
        navigate(`/agent/${id}`, { replace: true })
        // 将新chat放到chats的顶部
        setChats([{ id, title: '', createdAt: '', updatedAt: '' }, ...useChatStore.getState().chats.filter((chat) => chat.id !== id)])
      }
      if (!isCurrent()) return
      const parentId = useChatStore.getState().messages.at(-1)?.id ?? null
      const result = await sendChatMessage(
        id,
        msg,
        parentId,
        (event) => {
          if (!isCurrent()) return
          applyStreamEvent(event)
        },
        controller.signal,
      )
      if (isCurrent() && result.error) throw new Error(result.error)
    } catch (err) {
      if (!isCurrent()) return
      const reason = err instanceof Error && err.name === 'AbortError' ? 'aborted' : 'error'
      const message = reason === 'aborted' ? t('agent.aborted') : errorMessage(err, t('agent.sendFailed'))
      clearStream()
      setError(message)
    } finally {
      if (isCurrent() && id) {
        try {
          const history = await fetchChat(id)
          if (isCurrent()) open(id, history)
        } catch {
          // 加载失败时保留流式消息，不用空历史覆盖当前回复。
        }
      }
      if (isCurrent()) {
        setStreaming(false)
        if (abortRef.current === controller) abortRef.current = null
        const token = ++listGen.current
        fetchChats()
          .then((list) => {
            if (gen.current === my && listGen.current === token) setChats(list)
          })
          .catch(() => {})
      }
    }
  }

  const groups = groupConversation(messages)
  const visibleMessageCount = messages.filter((message) => message.message.role !== 'system').length

  const isEmpty = !loading && visibleMessageCount === 0 && !streamingMessage && toolExecutions.size === 0

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-[248px] shrink-0 flex-col border-r border-[var(--border-hairline)] bg-[var(--bg-subtle)]">
        <div className="flex h-[54px] items-center justify-between border-b border-[var(--border-hairline)] px-4">
          <h2 className="text-[14px] font-medium text-[var(--text-primary)]">{t('agent.chats')}</h2>
          <m.button
            type="button"
            whileTap={TAP_BUTTON}
            onClick={startNew}
            className="inline-flex items-center gap-1 rounded-md border border-[var(--border-strong)] bg-[var(--bg-primary)] px-2.5 py-1 text-[12px] font-medium text-[var(--text-primary)] transition-colors hover:bg-[var(--bg-hover)]"
          >
            <PlusIcon className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
            <span>{t('agent.newChat')}</span>
          </m.button>
        </div>
        <div className="flex-1 space-y-0.5 overflow-y-auto px-2.5 py-2.5">
          {chats.map((chat) => {
            const active = chat.id === currentId
            return (
              <div
                key={chat.id}
                className={`group relative flex items-center gap-1 rounded-lg px-2.5 py-1.5 transition-colors ${
                  active
                    ? 'font-medium text-[var(--text-primary)]'
                    : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                }`}
              >
                {active && (
                  <m.span
                    layoutId="agent-chat-pill"
                    transition={SPRING_NAV}
                    className="pointer-events-none absolute inset-0 rounded-lg bg-[var(--bg-active)]"
                    aria-hidden
                  />
                )}
                <button
                  type="button"
                  onClick={() => openChat(chat.id)}
                  className="relative z-10 min-w-0 flex-1 truncate py-0.5 text-left text-[13px]"
                >
                  {chatTitle(chat, t('agent.newChat'))}
                </button>
                <button
                  type="button"
                  onClick={() => removeChat(chat.id)}
                  disabled={streaming && active}
                  aria-label={t('agent.deleteChat')}
                  className="relative z-10 flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--text-tertiary)] opacity-0 transition-opacity hover:bg-[var(--bg-primary)]/70 hover:text-[var(--text-primary)] focus:opacity-100 group-hover:opacity-100 disabled:cursor-not-allowed disabled:group-hover:opacity-30"
                >
                  <CloseIcon className="h-3.5 w-3.5" />
                </button>
              </div>
            )
          })}
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col bg-[var(--bg-primary)]">
        <div className="flex-1 overflow-y-auto px-6 pb-8 pt-8">
          <div className="mx-auto flex min-h-full w-full max-w-[700px] flex-col">
            {error && (
              <m.div
                initial={{ opacity: 0, y: -4 }}
                animate={{ opacity: 1, y: 0 }}
                transition={FAST_TRANSITION}
                className="mb-5 flex items-center gap-2 rounded-lg border border-[var(--status-danger)]/20 bg-[var(--status-danger)]/[0.06] px-3.5 py-2.5 text-[13px] text-[var(--status-danger)]"
              >
                <AlertIcon className="h-4 w-4 shrink-0" />
                <span>{error}</span>
              </m.div>
            )}
            {loading && (
              <div className="flex flex-1 items-center justify-center">
                <p className="text-[13px] text-[var(--text-tertiary)]">{t('agent.loading')}</p>
              </div>
            )}
            {isEmpty && (
              <m.div
                key="agent-empty"
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                transition={FAST_TRANSITION}
                className="flex flex-1 flex-col items-center justify-center py-16 text-center"
              >
                <div className="mb-4 flex h-11 w-11 items-center justify-center rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-subtle)] text-[var(--text-primary)]">
                  <SparkleIcon className="h-5 w-5" />
                </div>
                <h1 className="text-[16px] font-medium tracking-[-0.01em] text-[var(--text-primary)]">{t('agent.emptyTitle')}</h1>
                <p className="mt-1.5 max-w-[360px] text-[13.5px] leading-relaxed text-[var(--text-secondary)]">
                  {t('agent.emptyHint')}
                </p>
              </m.div>
            )}
            {!loading && !isEmpty && (
              <m.div
                key={currentId ?? 'draft'}
                initial={{ opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={FAST_TRANSITION}
                className="space-y-6"
              >
                {groups.map((group, index) => {
                  const pending = streaming && index === groups.length - 1
                  const hits = pending ? [] : searchHitsFromMessages(group.items)
                  return (
                    <div key={group.user?.id ?? group.items[0]?.id ?? `pending-${index}`} className="space-y-4">
                      {group.user && <MessageView message={group.user.message} />}
                      <GroupItems
                        items={group.items}
                        toolsOpen={pending}
                        liveTools={pending ? [...toolExecutions.values()].map(toolCallFromEvent) : []}
                      />
                      <SearchHitCards hits={hits} />
                    </div>
                  )
                })}
                {streamingMessage && streamingMessage.role !== 'system' && streamingMessage.role !== 'toolResult' && (
                  <MessageView message={streamingMessage} generating={streamingMessage.role === 'assistant'} />
                )}
                {streaming && toolExecutions.size > 0 && groups.length === 0 && (
                  <ToolCallList calls={[...toolExecutions.values()].map(toolCallFromEvent)} defaultOpen />
                )}
              </m.div>
            )}
            <div ref={endRef} />
          </div>
        </div>

        <div className="shrink-0 px-6 pb-6 pt-2">
          <div className="mx-auto w-full max-w-[700px]">
            <div className="flex items-center gap-2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-primary)] p-1.5 pl-4 shadow-[0_4px_16px_rgba(0,0,0,0.05)] transition-colors focus-within:border-[var(--accent-blue)]">
              <input
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey) {
                    e.preventDefault()
                    handleSend()
                  }
                }}
                placeholder={t('agent.placeholder')}
                className="min-w-0 flex-1 bg-transparent py-2 text-[14px] text-[var(--text-primary)] outline-none placeholder:text-[var(--text-tertiary)]"
              />
              <m.button
                type="button"
                whileTap={streaming || loading || !input.trim() ? undefined : TAP_BUTTON}
                onClick={handleSend}
                disabled={streaming || loading || !input.trim()}
                aria-label={streaming ? t('agent.generating') : t('agent.send')}
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--accent)] text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-35"
              >
                {streaming ? (
                  <span className="h-4 w-4 animate-spin rounded-full border-[1.5px] border-current border-t-transparent" />
                ) : (
                  <SendArrowIcon className="h-4 w-4" />
                )}
              </m.button>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
