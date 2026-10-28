import type { ChatMessage } from '../types'

export interface ConversationGroup {
  user?: ChatMessage
  assistants: ChatMessage[]
  completed: boolean
  generating: boolean
}

function messageKey(message: ChatMessage): string | null {
  return message.id ?? message.streamId ?? null
}

export function groupConversation(messages: ChatMessage[], generating = false): ConversationGroup[] {
  const byId = new Map<string, ChatMessage>()
  for (const message of messages) {
    const key = messageKey(message)
    if (key) byId.set(key, message)
    if (message.streamId) byId.set(message.streamId, message)
  }
  const groups: ConversationGroup[] = []
  const owners = new Map<ConversationGroup, ChatMessage | undefined>()
  const activeUser = messages.findLast((message) => message.role === 'user')

  for (const message of messages) {
    if (message.role === 'user') {
      const group: ConversationGroup = { user: message, assistants: [], completed: false, generating: false }
      groups.push(group)
      owners.set(group, message)
      continue
    }
    let ancestor = message.parentId ? byId.get(message.parentId) : undefined
    const seen = new Set<ChatMessage>([message])
    while (ancestor?.role === 'assistant' && !seen.has(ancestor)) {
      seen.add(ancestor)
      ancestor = ancestor.parentId ? byId.get(ancestor.parentId) : undefined
    }
    const owner = ancestor?.role === 'user' ? ancestor : undefined
    const group = groups.findLast((candidate) => {
      if (owners.get(candidate) !== owner) return false
      const parent = candidate.assistants.at(-1) ?? candidate.user
      return parent !== undefined && message.parentId !== null && (parent.id === message.parentId || parent.streamId === message.parentId)
    })
    if (group) group.assistants.push(message)
    else {
      const branch: ConversationGroup = { assistants: [message], completed: false, generating: false }
      groups.push(branch)
      owners.set(branch, owner)
    }
  }

  for (const group of groups) {
    group.generating = generating && owners.get(group) === activeUser
    group.completed = group.assistants.at(-1)?.stopReason === 'stop' && !group.generating
  }
  return groups
}

export function assistantStatus(message: ChatMessage, generating = false): string | null {
  if (message.stopReason === 'error') return message.errorMessage || '生成失败'
  if (message.stopReason === 'aborted') return '生成已中断'
  if (message.stopReason === 'length') return '达到生成长度限制，回答未完成'
  if (generating && !message.stopReason && !message.content && !message.tools?.length) return '正在生成…'
  if (!generating && !message.stopReason && !message.content && !message.tools?.length) return '未完成的回复'
  return null
}
