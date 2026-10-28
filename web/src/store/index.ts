import { create } from 'zustand'
import type { ChatMessage, ChatSummary, ChatTurnResult, NavSection, User } from '../types'

interface ChatState {
  chats: ChatSummary[]
  currentId: string | null
  messages: ChatMessage[]
  setChats: (chats: ChatSummary[]) => void
  open: (id: string | null, messages: ChatMessage[]) => void
  addMessage: (msg: ChatMessage) => void
  updateLast: (content: string) => void
  completeTurn: (result: ChatTurnResult) => void
  reset: () => void
}

export const useChatStore = create<ChatState>((set, get) => ({
  chats: [],
  currentId: null,
  messages: [],
  setChats: (chats) => set({ chats }),
  open: (id, messages) => set({ currentId: id, messages }),
  addMessage: (msg) => set({ messages: [...get().messages, msg] }),
  updateLast: (content) => {
    const messages = [...get().messages]
    const last = messages[messages.length - 1]
    if (last?.role === 'assistant') {
      messages[messages.length - 1] = { ...last, content }
      set({ messages })
    }
  },
  completeTurn: ({ userMessageId, assistantMessageId }) => {
    const messages = [...get().messages]
    const assistant = messages.at(-1)
    const user = messages.at(-2)
    if (user?.role !== 'user' || assistant?.role !== 'assistant') return
    messages[messages.length - 2] = { ...user, id: userMessageId }
    messages[messages.length - 1] = {
      ...assistant,
      id: assistantMessageId,
      parentId: userMessageId,
    }
    set({ messages })
  },
  reset: () => set({ chats: [], currentId: null, messages: [] }),
}))

interface NavState {
  section: NavSection
  setSection: (s: NavSection) => void
}

export const useNavStore = create<NavState>((set) => ({
  section: 'video',
  setSection: (section) => set({ section }),
}))

type AuthStatus = 'loading' | 'guest' | 'authed'

interface AuthState {
  status: AuthStatus
  user: User | null
  signedIn: (user: User) => void
  signedOut: () => void
}

export const useAuthStore = create<AuthState>((set) => ({
  status: 'loading',
  user: null,
  signedIn: (user) => set({ status: 'authed', user }),
  signedOut: () => {
    useChatStore.getState().reset()
    useNavStore.getState().setSection('video')
    set({ status: 'guest', user: null })
  },
}))
