import { useEffect, useState } from 'react'
import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { AgentMessage as AgentMessageType, ToolExecutionEvent } from '../types'
import { AlertIcon, CheckIcon, ChevronIcon } from './Icons'
import { t, useI18n } from '../i18n'

export type ToolCallView = {
  id: string
  toolName: string
  status: 'running' | 'success' | 'error'
  detail?: string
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
  const text = detail ? `${toolName}：${detail}` : toolName
  return (
    <div
      className={`flex w-full items-center gap-1.5 rounded-md border bg-[var(--bg-subtle)] px-2.5 py-1 font-mono text-[12px] ${
        status === 'error'
          ? 'border-[var(--status-danger)]/25 text-[var(--status-danger)]'
          : 'border-[var(--border-hairline)] text-[var(--text-secondary)]'
      }`}
      role="status"
    >
      {status === 'running' ? (
        <span className="h-3 w-3 shrink-0 animate-spin rounded-full border-[1.5px] border-[var(--text-tertiary)] border-t-transparent" />
      ) : status === 'success' ? (
        <CheckIcon className="h-3.5 w-3.5 shrink-0 text-[var(--status-cached)]" />
      ) : (
        <AlertIcon className="h-3.5 w-3.5 shrink-0 text-[var(--status-danger)]" />
      )}
      <span className="truncate">{text}</span>
    </div>
  )
}

export function ToolExecutionLine({ event }: { event: ToolExecutionEvent }) {
  const status = event.type === 'tool_execution_end' ? (event.isError ? 'error' : 'success') : 'running'
  const detail = event.type === 'tool_execution_update' ? resultText(event.partialResult) : ''
  return <ToolLine toolName={event.toolName} status={status} detail={detail} />
}

export function toolCallFromEvent(event: ToolExecutionEvent): ToolCallView {
  return {
    id: event.toolCallId,
    toolName: event.toolName,
    status: event.type === 'tool_execution_end' ? (event.isError ? 'error' : 'success') : 'running',
    detail: event.type === 'tool_execution_update' ? resultText(event.partialResult) : '',
  }
}

export function ToolCallList({ calls, defaultOpen }: { calls: ToolCallView[]; defaultOpen: boolean }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(defaultOpen)

  useEffect(() => {
    setOpen(defaultOpen)
  }, [defaultOpen])

  if (calls.length === 0) return null

  return (
    <div className="space-y-1">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((current) => !current)}
        className="flex w-full items-center gap-1.5 rounded-md px-1 py-0.5 text-left text-[12px] text-[var(--text-tertiary)] transition-colors hover:text-[var(--text-secondary)]"
      >
        <ChevronIcon className={`h-3.5 w-3.5 shrink-0 transition-transform ${open ? '' : 'rotate-90'}`} />
        <span>{t('agent.toolCalls', { count: calls.length })}</span>
      </button>
      {open && (
        <div className="flex flex-col gap-1">
          {calls.map((call) => (
            <ToolLine key={call.id} toolName={call.toolName} status={call.status} detail={call.detail} />
          ))}
        </div>
      )}
    </div>
  )
}

function AssistantMarkdown({ content }: { content: string }) {
  return (
    <div className="min-w-0 overflow-x-auto text-[14.5px] leading-[1.7] text-[var(--text-primary)]">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: ({ children }) => (
            <h1 className="mb-3 mt-5 text-[18px] font-semibold tracking-[-0.015em] text-[var(--text-primary)] first:mt-0">
              {children}
            </h1>
          ),
          h2: ({ children }) => (
            <h2 className="mb-2.5 mt-4 text-[16px] font-semibold tracking-[-0.015em] text-[var(--text-primary)] first:mt-0">
              {children}
            </h2>
          ),
          h3: ({ children }) => (
            <h3 className="mb-2 mt-3.5 text-[15px] font-semibold text-[var(--text-primary)] first:mt-0">{children}</h3>
          ),
          p: ({ children }) => <p className="mb-3 last:mb-0">{children}</p>,
          ul: ({ children }) => <ul className="mb-3 list-disc space-y-1.5 pl-5 last:mb-0">{children}</ul>,
          ol: ({ children }) => <ol className="mb-3 list-decimal space-y-1.5 pl-5 last:mb-0">{children}</ol>,
          li: ({ children }) => <li className="pl-0.5">{children}</li>,
          strong: ({ children }) => <strong className="font-semibold text-[var(--text-primary)]">{children}</strong>,
          blockquote: ({ children }) => (
            <blockquote className="mb-3 border-l-2 border-[var(--border-strong)] pl-3.5 text-[var(--text-secondary)] last:mb-0">
              {children}
            </blockquote>
          ),
          a: ({ children, ...props }) => (
            <a
              {...props}
              className="text-[var(--accent-blue)] underline decoration-[var(--accent-blue)]/40 underline-offset-2 transition-colors hover:text-[var(--accent-blue-hover)]"
              target="_blank"
              rel="noreferrer"
            >
              {children}
            </a>
          ),
          pre: ({ children }) => (
            <pre className="mb-3 overflow-x-auto rounded-lg bg-[#171a1c] p-3.5 font-mono text-[12.5px] leading-relaxed text-[#f2f2f5] last:mb-0 [&_code]:border-0 [&_code]:bg-transparent [&_code]:p-0 [&_code]:text-inherit">
              {children}
            </pre>
          ),
          code: ({ children, className }) => (
            <code
              className={`${className ?? ''} rounded border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-1.5 py-0.5 font-mono text-[12.5px] text-[var(--text-primary)]`}
            >
              {children}
            </code>
          ),
          table: ({ children }) => (
            <table className="mb-3 min-w-full border-collapse text-left text-[13px] last:mb-0">{children}</table>
          ),
          th: ({ children }) => (
            <th className="border border-[var(--border-hairline)] bg-[var(--bg-subtle)] px-3 py-2 font-medium text-[var(--text-secondary)]">
              {children}
            </th>
          ),
          td: ({ children }) => (
            <td className="border border-[var(--border-hairline)] px-3 py-2 text-[var(--text-primary)]">{children}</td>
          ),
          hr: () => <hr className="my-4 border-0 border-t border-[var(--border-hairline)]" />,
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

export function isVisibleAgentMessage(message: AgentMessageType, generating = false): boolean {
  if (message.role === 'system' || message.role === 'toolResult') return false
  if (message.role === 'user') return true
  if (message.role !== 'assistant') return false
  const content = messageText(message)
  return Boolean(content || assistantStatus(message, content, generating))
}

function assistantStatus(message: Extract<AgentMessageType, { role: 'assistant' }>, content: string, generating = false): string | null {
  if (message.stopReason === 'error') return message.errorMessage || t('agent.failed')
  if (message.stopReason === 'aborted') return t('agent.aborted')
  if (message.stopReason === 'length') return t('agent.length')
  if (generating && !message.stopReason && !content) return t('agent.generatingReply')
  if (!generating && !message.stopReason && !content) return t('agent.incomplete')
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
    <div className="space-y-2.5">
      {content && <AssistantMarkdown content={content} />}
      {status && (
        <p
          role="status"
          className={`text-[13px] ${
            message.stopReason === 'error' ? 'text-[var(--status-danger)]' : 'text-[var(--text-tertiary)]'
          }`}
        >
          {status}
        </p>
      )}
    </div>
  )
}
