import { useState, useRef, useEffect } from 'react'
import { useChatStore } from '../store'
import { sendChat } from '../api'
import type { ChatMessage } from '../types'

export function AgentPage() {
  const history = useChatStore((s) => s.movieHistory)
  const addMessage = useChatStore((s) => s.addMovieMessage)
  const updateLast = useChatStore((s) => s.updateLastMovieMessage)

  const [input, setInput] = useState('')
  const [streaming, setStreaming] = useState(false)
  const abortRef = useRef<AbortController | null>(null)
  const endRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [history])

  const handleSend = async () => {
    const msg = input.trim()
    if (!msg || streaming) return
    setInput('')

    const userMsg: ChatMessage = { role: 'user', content: msg }
    addMessage(userMsg)
    addMessage({ role: 'assistant', content: '' })

    setStreaming(true)
    abortRef.current = new AbortController()
    let accumulated = ''

    try {
      await sendChat(
        msg,
        history,
        (chunk) => {
          accumulated += chunk
          updateLast(accumulated)
        },
        abortRef.current.signal,
      )
    } catch (err) {
      if ((err as Error).name !== 'AbortError') {
        updateLast(accumulated || '抱歉，请求失败了，请稍后重试。')
      }
    } finally {
      setStreaming(false)
      abortRef.current = null
    }
  }

  return (
    <div className="flex h-full flex-col p-6">
      <h1 className="mb-4 text-2xl font-bold">🎬 AI 电影推荐</h1>

      <div className="flex-1 space-y-4 overflow-y-auto pb-4">
        {history.length === 0 && (
          <div className="flex h-full items-center justify-center">
            <div className="text-center">
              <p className="mb-2 text-4xl">🎬</p>
              <p className="text-[var(--text-secondary)]">
                告诉我你的心情或偏好，我来推荐电影
              </p>
            </div>
          </div>
        )}
        {history.map((msg, i) => (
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
  )
}
