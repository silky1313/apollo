import { useEffect, useRef, useState } from 'react'
import { createChat, deleteChat, fetchChat, fetchChats, sendChatMessage } from '../api'
import { useChatStore } from '../store'
import type { ChatSummary } from '../types'

function chatTitle(chat: ChatSummary): string {
  return chat.title || '新对话'
}

export function AgentPage() {
  const chats = useChatStore((s) => s.chats)
  const currentId = useChatStore((s) => s.currentId)
  const messages = useChatStore((s) => s.messages)
  const setChats = useChatStore((s) => s.setChats)
  const open = useChatStore((s) => s.open)
  const addMessage = useChatStore((s) => s.addMessage)
  const updateLast = useChatStore((s) => s.updateLast)
  const completeTurn = useChatStore((s) => s.completeTurn)

  const [input, setInput] = useState('')
  const [streaming, setStreaming] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const abortRef = useRef<AbortController | null>(null)
  const endRef = useRef<HTMLDivElement>(null)
  const gen = useRef(0)
  const listGen = useRef(0)

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages])

  useEffect(() => {
    const token = ++listGen.current
    let cancelled = false
    fetchChats()
      .then(async (list) => {
        if (cancelled || listGen.current !== token) return
        setChats(list)
        if (!list[0]) return
        const history = await fetchChat(list[0].id)
        if (cancelled || listGen.current !== token) return
        open(list[0].id, history)
      })
      .catch((err: Error) => {
        if (!cancelled && listGen.current === token) setError(err.message || '加载对话失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
      gen.current += 1
      abortRef.current?.abort()
    }
  }, [open, setChats])

  const openChat = async (id: string) => {
    if (id === currentId) return
    gen.current += 1
    listGen.current += 1
    abortRef.current?.abort()
    setStreaming(false)
    setError('')
    try {
      const history = await fetchChat(id)
      open(id, history)
    } catch (err) {
      setError((err as Error).message || '加载对话失败')
    }
  }

  const startNew = () => {
    gen.current += 1
    abortRef.current?.abort()
    setStreaming(false)
    setError('')
    open(null, [])
  }

  const removeChat = async (id: string) => {
    if (streaming && id === currentId) return
    const token = ++listGen.current
    setError('')
    try {
      await deleteChat(id)
      if (listGen.current !== token) return
      const list = useChatStore.getState().chats.filter((chat) => chat.id !== id)
      setChats(list)
      if (currentId !== id) return
      if (!list[0]) {
        open(null, [])
        return
      }
      const history = await fetchChat(list[0].id)
      if (listGen.current !== token) return
      open(list[0].id, history)
    } catch (err) {
      setError((err as Error).message || '删除对话失败')
    }
  }

  const handleSend = async () => {
    const msg = input.trim()
    if (!msg || streaming) return
    const my = ++gen.current
    listGen.current += 1
    setInput('')
    setError('')
    setStreaming(true)
    abortRef.current = new AbortController()
    let accumulated = ''
    let id = currentId
    try {
      if (!id) {
        const created = await createChat()
        id = created.id
        open(id, [])
        setChats([{ id, title: '', createdAt: '', updatedAt: '' }, ...useChatStore.getState().chats.filter((chat) => chat.id !== id)])
      }
      const parentId = [...messages].reverse().find((message) => message.id !== null)?.id ?? null
      const createdAt = new Date().toISOString()
      addMessage({ id: null, parentId, role: 'user', content: msg, createdAt })
      addMessage({ id: null, parentId: null, role: 'assistant', content: '', createdAt })
      const result = await sendChatMessage(id, msg, parentId, (chunk) => {
        if (gen.current !== my) return
        accumulated += chunk
        updateLast(accumulated)
      }, abortRef.current.signal)
      if (gen.current === my) {
        completeTurn(result)
        if (result.error) throw new Error(result.error)
      }
    } catch (err) {
      if (gen.current !== my) return
      if (id) {
        try {
          const history = await fetchChat(id)
          if (gen.current === my) open(id, history)
        } catch {
          // 刷新失败时保留当前消息，后续重新打开会话会再次从服务端加载。
        }
      }
      if ((err as Error).name !== 'AbortError') setError((err as Error).message || '发送失败')
    } finally {
      if (gen.current === my) {
        setStreaming(false)
        abortRef.current = null
        const token = ++listGen.current
        fetchChats()
          .then((list) => {
            if (listGen.current === token) setChats(list)
          })
          .catch(() => {})
      }
    }
  }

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
        <h1 className="mb-4 text-2xl font-bold">🎬 AI 电影推荐</h1>
        {error && <p className="mb-3 text-sm text-red-500">{error}</p>}
        <div className="flex-1 space-y-4 overflow-y-auto pb-4">
          {!loading && messages.length === 0 && (
            <div className="flex h-full items-center justify-center">
              <div className="text-center">
                <p className="mb-2 text-4xl">🎬</p>
                <p className="text-[var(--text-secondary)]">告诉我你的心情或偏好，我来推荐电影</p>
              </div>
            </div>
          )}
          {messages.map((msg, i) => (
            <div key={i} className={`flex ${msg.role === 'user' ? 'justify-end' : 'justify-start'}`}>
              <div
                className={`max-w-[70%] rounded-2xl px-4 py-2.5 text-sm leading-relaxed ${
                  msg.role === 'user'
                    ? 'bg-[var(--accent)] text-white'
                    : 'bg-[var(--bg-tertiary)] text-[var(--text-primary)]'
                }`}
              >
                <div className="whitespace-pre-wrap">{msg.content || '...'}</div>
              </div>
            </div>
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
            disabled={streaming || !input.trim()}
            className="rounded-xl bg-[var(--accent)] px-5 py-3 text-sm font-medium text-white transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-40"
          >
            {streaming ? '...' : '发送'}
          </button>
        </div>
      </div>
    </div>
  )
}
