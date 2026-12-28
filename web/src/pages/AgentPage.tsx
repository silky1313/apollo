import { useEffect, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { createChat, deleteChat, fetchChat, fetchChats, sendChatMessage } from '../api'
import { AgentMessage, ToolExecutionLine } from '../components/AgentMessage'
import { SearchHitCards } from '../components/SearchHitCards'
import { useChatStore } from '../store'
import type { AgentMessage as AgentMessageType, ChatMessage, ChatSummary } from '../types'
import { searchHitsFromMessages } from '../utils/search-hits'

function chatTitle(chat: ChatSummary): string {
  return chat.title || '新对话'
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
        <div className="max-w-[70%] rounded-2xl bg-[var(--accent)] px-4 py-2.5 text-sm leading-relaxed text-white">
          <AgentMessage message={message} />
        </div>
      </div>
    )
  }
  return <AgentMessage message={message} generating={generating} />
}

export function AgentPage() {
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
        if (!cancelled && gen.current === token) setError(err.message || '加载对话失败')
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
      if (gen.current === token) setError(errorMessage(err, '加载对话失败'))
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
      if (listGen.current === token) setError(errorMessage(err, '删除对话失败'))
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
      const message = reason === 'aborted' ? '生成已中断' : errorMessage(err, '发送失败')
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

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-60 shrink-0 flex-col border-r border-black/5 bg-[var(--bg-secondary)]">
        <div className="p-3">
          <button
            onClick={startNew}
            className="w-full rounded-lg bg-[var(--accent)] px-3 py-2 text-sm font-medium text-white hover:bg-[var(--accent-hover)]"
          >
            新对话
          </button>
        </div>
        <div className="flex-1 space-y-1 overflow-y-auto px-3 pb-3">
          {chats.map((chat) => (
            <div key={chat.id} className="flex items-center gap-1">
              <button
                onClick={() => openChat(chat.id)}
                className={`min-w-0 flex-1 truncate rounded-lg px-3 py-2 text-left text-sm ${
                  chat.id === currentId
                    ? 'bg-[var(--bg-tertiary)] text-[var(--accent)]'
                    : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                }`}
              >
                {chatTitle(chat)}
              </button>
              <button
                onClick={() => removeChat(chat.id)}
                disabled={streaming && chat.id === currentId}
                aria-label="删除对话"
                className="shrink-0 px-1 text-xs text-[var(--text-secondary)] hover:text-[var(--accent)] disabled:opacity-30"
              >
                ×
              </button>
            </div>
          ))}
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col p-6">
        <h1 className="mb-4 text-2xl font-bold">AI 电影推荐</h1>
        {error && <p className="mb-3 text-sm text-red-500">{error}</p>}
        <div className="flex-1 space-y-4 overflow-y-auto pb-4">
          {loading && <p className="text-sm text-[var(--text-secondary)]">正在加载对话…</p>}
          {!loading && visibleMessageCount === 0 && !streamingMessage && toolExecutions.size === 0 && (
            <div className="flex h-full items-center justify-center">
              <p className="text-[var(--text-secondary)]">告诉我你的心情或偏好，我来推荐电影</p>
            </div>
          )}
          {groups.map((group, index) => {
            const pending = streaming && index === groups.length - 1
            const hits = pending ? [] : searchHitsFromMessages(group.items)
            return (
              <div key={group.user?.id ?? group.items[0]?.id ?? `pending-${index}`} className="space-y-4">
                {group.user && <MessageView message={group.user.message} />}
                {group.items.map((message) => (
                  <MessageView key={message.id} message={message.message} />
                ))}
                <SearchHitCards hits={hits} />
              </div>
            )
          })}
          {streamingMessage && streamingMessage.role !== 'system' && streamingMessage.role !== 'toolResult' && (
            <MessageView message={streamingMessage} generating={streamingMessage.role === 'assistant'} />
          )}
          {[...toolExecutions.values()].map((event) => (
            <ToolExecutionLine key={event.toolCallId} event={event} />
          ))}
          <div ref={endRef} />
        </div>
        <div className="flex gap-3 border-t border-black/5 pt-4">
          <input
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault()
                handleSend()
              }
            }}
            placeholder="想看什么类型的电影？"
            className="flex-1 rounded-xl border border-black/10 bg-[var(--bg-tertiary)] px-4 py-3 text-sm outline-none transition-colors placeholder:text-[var(--text-secondary)] focus:border-[var(--accent)]"
          />
          <button
            onClick={handleSend}
            disabled={streaming || loading || !input.trim()}
            className="rounded-xl bg-[var(--accent)] px-5 py-3 text-sm font-medium text-white transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-40"
          >
            {streaming ? '生成中…' : '发送'}
          </button>
        </div>
      </div>
    </div>
  )
}
