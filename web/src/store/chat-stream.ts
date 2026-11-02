import type { AgentMessage, ChatEvent, ChatMessage, ToolExecutionEvent } from '../types'

export interface ChatStreamState {
  messages: ChatMessage[]
  streamingMessage?: AgentMessage
  // toolCallId -> ToolExecutionEvent， 存储正在运行的工具，获取到toolResult后delete掉
  toolExecutions: Map<string, ToolExecutionEvent> 
}

export function chatStreamState(messages: ChatMessage[] = []): ChatStreamState {
  return { messages, toolExecutions: new Map() }
}

export function clearChatStream(state: ChatStreamState): ChatStreamState {
  return {
    messages: state.messages,
    streamingMessage: undefined,
    toolExecutions: new Map(),
  }
}

export function applyChatEvent(state: ChatStreamState, event: ChatEvent): ChatStreamState {
  switch (event.type) {
    case 'message_start':
    case 'message_update':
      return { ...state, streamingMessage: event.message }
    case 'message_end':
      return endMessage(state, event)
    case 'tool_execution_start':
    case 'tool_execution_update':
    case 'tool_execution_end': {
      const toolExecutions = new Map(state.toolExecutions)
      toolExecutions.set(event.toolCallId, event)
      return { ...state, toolExecutions }
    }
    case 'agent_end':
      return { ...state, streamingMessage: undefined }
    default:
      return state
  }
}

function endMessage(state: ChatStreamState, event: Extract<ChatEvent, { type: 'message_end' }>): ChatStreamState {
  const incoming: ChatMessage = {
    id: event.id,
    parentId: event.parentId,
    createdAt: event.createdAt,
    message: event.message,
  }
  const index = state.messages.findIndex((message) => message.id === incoming.id)
  const messages =
    index === -1
      ? [...state.messages, incoming]
      : state.messages.map((message, currentIndex) => (currentIndex === index ? incoming : message))
  if (incoming.message.role !== 'toolResult') {
    return { ...state, messages, streamingMessage: undefined }
  }
  const toolExecutions = new Map(state.toolExecutions)
  toolExecutions.delete(incoming.message.toolCallId)
  return { messages, streamingMessage: undefined, toolExecutions }
}
