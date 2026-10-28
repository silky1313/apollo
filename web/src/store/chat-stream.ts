import type { ChatMessage, ChatStreamEvent } from '../types'

export function failChatStream(messages: ChatMessage[], streamIds: Set<string>, reason: 'error' | 'aborted', errorMessage: string): ChatMessage[] {
  return messages.map((message) => {
    if (message.id !== null || !message.streamId || !streamIds.has(message.streamId) || message.role !== 'assistant') return message
    return {
      ...message,
      stopReason: reason,
      errorMessage,
      tools: message.tools?.map((tool) => tool.status === 'running' ? { ...tool, status: 'error' } : tool),
    }
  })
}

export function applyChatStreamEvent(messages: ChatMessage[], event: ChatStreamEvent): ChatMessage[] {
  if (event.type === 'message_start') {
    if (messages.some((message) => message.streamId === event.streamId || message.id === event.streamId)) return messages
    return [...messages, {
      id: null,
      streamId: event.streamId,
      parentId: event.parentId,
      role: 'assistant',
      content: '',
      createdAt: event.createdAt,
    }]
  }

  const index = event.type === 'message_end' && event.message.role === 'user'
    ? messages.findIndex((message) => message.id === event.message.id || (message.role === 'user' && message.id === null))
    : messages.findIndex((message) => message.role === 'assistant' && (message.streamId === event.streamId || message.id === event.streamId || (event.type === 'message_end' && message.id === event.message.id)))

  if (event.type === 'message_end') {
    if (index === -1) return [...messages, { ...event.message, streamId: event.streamId }]
    return messages.map((message, i) => i === index ? { ...event.message, streamId: event.streamId } : message)
  }
  if (index === -1) return messages

  return messages.map((message, i) => {
    if (i !== index) return message
    if (event.type === 'content') return { ...message, content: message.content + event.content }
    const tools = [...(message.tools ?? [])]
    const toolIndex = tools.findIndex((tool) => tool.id === event.tool.id)
    if (toolIndex === -1) tools.push(event.tool)
    else tools[toolIndex] = event.tool
    return { ...message, tools }
  })
}
