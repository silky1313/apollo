export interface FileItem {
  name: string
  size: number
  modified: string
  path: string
  isDir?: boolean
  isCollection?: boolean
}

export interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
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
