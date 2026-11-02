import type { AssistantMessage, ChatMessage, ChatStreamEvent, ToolResultMessage, UserMessage } from '../types'

export function failChatStream(messages: ChatMessage[], reason: 'error' | 'aborted', errorMessage: string): ChatMessage[] {
  return messages.map((message) => {
    if (message.id !== null) return message
    if (message.role === 'assistant') return { ...message, stopReason: reason, errorMessage }
    if (message.role === 'toolResult' && message.status === 'running') {
      return { ...message, status: 'error', isError: true }
    }
    return message
  })
}

export function applyChatStreamEvent(messages: ChatMessage[], event: ChatStreamEvent): ChatMessage[] {
  switch (event.type) {
    case 'message_start':
      return startMessage(messages, event.message)
    case 'message_update':
      return updateMessage(messages, event.message)
    case 'message_end':
      return endMessage(messages, event.message)
    case 'tool_execution_start':
      return startToolExecution(messages, event.toolCallId, event.toolName)
    case 'tool_execution_end':
      return endToolExecution(messages, event.toolCallId, event.isError)
  }
}

function startMessage(messages: ChatMessage[], incoming: ChatMessage): ChatMessage[] {
  // 仅仅处理assistant角色，其他角色不处理
  if (incoming.role !== 'assistant') return messages
  const index = findPendingMessage(messages, incoming.role)
  return index === -1 ? [...messages, incoming] : messages
}

function updateMessage(messages: ChatMessage[], incoming: ChatMessage): ChatMessage[] {
  if (incoming.role !== 'assistant') return messages
  const index = findPendingMessage(messages, incoming.role)
  if (index === -1) return [...messages, incoming]
  return messages.map((message, currentIndex) => {
    if (currentIndex !== index || message.role !== 'assistant') return message
    return { ...message, content: incoming.content }
  })
}

function endMessage(messages: ChatMessage[], incoming: ChatMessage): ChatMessage[] {
  switch (incoming.role) {
    case 'user':
    case 'assistant': {
      const index = findPendingMessage(messages, incoming.role)
      if (index === -1) return messages.some((message) => message.id === incoming.id) ? messages : [...messages, incoming]
      return replaceMessage(messages, index, incoming)
    }
    case 'toolResult': {
      const index = messages.findLastIndex((message) => message.role === 'toolResult' && message.toolCallId === incoming.toolCallId)
      const status: 'error' | 'success' = incoming.isError ? 'error' : 'success'
      const settled: ToolResultMessage = { ...incoming, status }
      if (index === -1) return [...messages, settled]
      return replaceMessage(messages, index, settled)
    }
  }
}

function startToolExecution(messages: ChatMessage[], toolCallId: string, toolName: string): ChatMessage[] {
  if (messages.some((message) => message.role === 'toolResult' && message.toolCallId === toolCallId)) return messages
  const pending: ToolResultMessage = {
    id: null,
    parentId: null,
    role: 'toolResult',
    createdAt: new Date().toISOString(),
    toolCallId,
    toolName,
    isError: false,
    status: 'running',
  }
  return [...messages, pending]
}

function endToolExecution(messages: ChatMessage[], toolCallId: string, isError: boolean): ChatMessage[] {
  const status: 'error' | 'success' = isError ? 'error' : 'success'
  return messages.map((message) => {
    if (message.role !== 'toolResult' || message.toolCallId !== toolCallId) return message
    return { ...message, status, isError }
  })
}

function findPendingMessage(messages: ChatMessage[], role: UserMessage['role'] | AssistantMessage['role']): number {
  return messages.findLastIndex((message) => message.role === role && message.id === null)
}

function replaceMessage(messages: ChatMessage[], index: number, incoming: ChatMessage): ChatMessage[] {
  return messages.map((message, currentIndex) => (currentIndex === index ? incoming : message))
}
