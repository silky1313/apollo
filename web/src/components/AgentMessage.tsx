import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { AgentMessage as AgentMessageType, ToolExecutionEvent } from '../types'

const toolLabels: Record<string, string> = {
  get_watch_history: '观影记录',
  search_videos: '搜索片库',
}

function resultText(value: unknown): string {
  if (!value || typeof value !== 'object') return ''
  const content = (value as { content?: unknown }).content
  if (!Array.isArray(content)) return ''
  return content
    .map((part) =>
      part && typeof part === 'object' && (part as { type?: unknown }).type === 'text'
        ? String((part as { text?: unknown }).text ?? '')
        : '',
    )
    .join('')
}

function ToolLine({ toolName, status, detail = '' }: { toolName: string; status: 'running' | 'success' | 'error'; detail?: string }) {
  const label = toolLabels[toolName] ?? toolName
  const summary = status === 'running' ? `正在使用${label}` : status === 'success' ? `已使用${label}` : `${label}调用失败`
  const text = detail ? `${summary}：${detail}` : summary
  return (
    <div
      className={`flex w-fit items-center gap-1.5 rounded-md border px-2 py-1 text-xs ${
        status === 'error' ? 'border-red-500/20 text-red-500' : 'border-black/10 text-[var(--text-secondary)]'
      }`}
      role="status"
    >
      {status === 'running' ? (
        <span className="h-3 w-3 animate-spin rounded-full border border-current border-t-transparent" />
      ) : (
        <span aria-hidden="true">{status === 'success' ? '✓' : '!'}</span>
      )}
      <span>{text}</span>
    </div>
  )
}

export function ToolExecutionLine({ event }: { event: ToolExecutionEvent }) {
  const status = event.type === 'tool_execution_end' ? (event.isError ? 'error' : 'success') : 'running'
  const detail = event.type === 'tool_execution_update' ? resultText(event.partialResult) : ''
  return <ToolLine toolName={event.toolName} status={status} detail={detail} />
}

function AssistantMarkdown({ content }: { content: string }) {
  return (
    <div className="min-w-0 overflow-x-auto">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: ({ children }) => <h1 className="mb-2 mt-4 text-xl font-bold first:mt-0">{children}</h1>,
          h2: ({ children }) => <h2 className="mb-2 mt-4 text-lg font-bold first:mt-0">{children}</h2>,
          h3: ({ children }) => <h3 className="mb-1.5 mt-3 font-semibold first:mt-0">{children}</h3>,
          p: ({ children }) => <p className="mb-2 last:mb-0">{children}</p>,
          ul: ({ children }) => <ul className="mb-2 list-disc space-y-1 pl-5 last:mb-0">{children}</ul>,
          ol: ({ children }) => <ol className="mb-2 list-decimal space-y-1 pl-5 last:mb-0">{children}</ol>,
          blockquote: ({ children }) => (
            <blockquote className="mb-2 border-l-2 border-[var(--accent)] pl-3 text-[var(--text-secondary)] last:mb-0">
              {children}
            </blockquote>
          ),
          a: ({ children, ...props }) => (
            <a {...props} className="text-[var(--accent)] underline underline-offset-2" target="_blank" rel="noreferrer">
              {children}
            </a>
          ),
          pre: ({ children }) => (
            <pre className="mb-2 overflow-x-auto rounded-lg bg-black/80 p-3 text-xs text-white last:mb-0">{children}</pre>
          ),
          code: ({ children, className }) => (
            <code className={`${className ?? ''} rounded bg-black/10 px-1 py-0.5 font-mono text-xs`}>{children}</code>
          ),
          table: ({ children }) => <table className="mb-2 min-w-full border-collapse text-left text-xs last:mb-0">{children}</table>,
          th: ({ children }) => <th className="border border-black/10 bg-black/5 px-2 py-1.5">{children}</th>,
          td: ({ children }) => <td className="border border-black/10 px-2 py-1.5">{children}</td>,
          hr: () => <hr className="my-3 border-black/10" />,
        }}
      >
        {content}
      </ReactMarkdown>
    </div>
  )
}

function messageText(message: AgentMessageType): string {
  if (!('content' in message)) return ''
  if (typeof message.content === 'string') return message.content
  return message.content.map((part) => (part.type === 'text' ? part.text : '')).join('')
}

function assistantStatus(message: Extract<AgentMessageType, { role: 'assistant' }>, content: string, generating = false): string | null {
  if (message.stopReason === 'error') return message.errorMessage || '生成失败'
  if (message.stopReason === 'aborted') return '生成已中断'
  if (message.stopReason === 'length') return '达到生成长度限制，回答未完成'
  if (generating && !message.stopReason && !content) return '正在生成…'
  if (!generating && !message.stopReason && !content) return '未完成的回复'
  return null
}

export function AgentMessage({ message, generating = false }: { message: AgentMessageType; generating?: boolean }) {
  if (message.role === 'system') return null
  const content = messageText(message)
  if (message.role === 'user') return <div className="whitespace-pre-wrap">{content}</div>
  if (message.role === 'toolResult') {
    return <ToolLine toolName={message.toolName} status={message.isError ? 'error' : 'success'} />
  }
  if (message.role !== 'assistant') return null

  const status = assistantStatus(message, content, generating)
  if (!content && !status) return null
  return (
    <div className="space-y-2 text-sm leading-relaxed">
      {content && <AssistantMarkdown content={content} />}
      {status && (
        <p role="status" className="text-[var(--text-secondary)]">
          {status}
        </p>
      )}
    </div>
  )
}
