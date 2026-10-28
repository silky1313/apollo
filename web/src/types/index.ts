export interface FileItem {
  name: string
  size: number
  modified: string
  path: string
  isDir?: boolean
  isCollection?: boolean
}

export type ToolUseStatus = 'running' | 'success' | 'error'

export interface ToolUse {
  id: string
  name: string
  status: ToolUseStatus
}

export interface ChatMessage {
  id: string | null
  parentId: string | null
  role: 'user' | 'assistant'
  content: string
  createdAt: string
  tools?: ToolUse[]
  stopReason?: 'stop' | 'length' | 'toolUse' | 'error' | 'aborted'
  errorMessage?: string
  streamId?: string
}

export type ChatStreamEvent =
  | { type: 'message_start'; streamId: string; parentId: string | null; createdAt: string }
  | { type: 'content'; content: string; streamId: string }
  | { type: 'tool'; tool: ToolUse; streamId: string }
  | { type: 'message_end'; streamId: string; message: ChatMessage }

export interface ChatTurnResult {
  userMessageId: string
  assistantMessageId: string
  error?: string
}

export interface ChatSummary {
  id: string
  title: string
  createdAt: string
  updatedAt: string
}

export type NavSection = 'video' | 'agent'

export interface User {
  id: number
  username: string
}

export interface PlaybackRecord {
  path: string
  positionSec: number
  durationSec: number
  openCount: number
  firstOpenedAt: string
  lastOpenedAt: string
  updatedAt: string
  resumeSec: number
}

export interface ProgressReport {
  path: string
  positionSec: number
  durationSec: number
  ended: boolean
}
