import { useAuthStore, useNavStore } from '../store'
import { logout } from '../api'
import type { NavSection } from '../types'

const NAV_ITEMS: { key: NavSection; label: string; icon: string }[] = [
  { key: 'video', label: '电影', icon: '🎬' },
  { key: 'agent', label: 'AI 推荐', icon: '🤖' },
]

interface SidebarProps {
  onNavigate: () => void
}

export function Sidebar({ onNavigate }: SidebarProps) {
  const { section, setSection } = useNavStore()
  const user = useAuthStore((s) => s.user)
  const signedOut = useAuthStore((s) => s.signedOut)

  const handleLogout = async () => {
    try {
      await logout()
    } finally {
      signedOut()
    }
  }

  return (
    <aside className="flex w-56 shrink-0 flex-col border-r border-black/5 bg-[var(--bg-secondary)]">
      <div className="flex items-center gap-2 px-5 py-5">
        <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-[#3b82f6] to-[#60a5fa] text-sm font-bold text-white">
          A
        </div>
        <span className="text-lg font-semibold tracking-wide">Apollo</span>
      </div>
      <nav className="mt-2 flex flex-col gap-1 px-3">
        {NAV_ITEMS.map((item) => (
          <button
            key={item.key}
            onClick={() => {
              setSection(item.key)
              onNavigate()
            }}
            className={`flex items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm transition-colors ${
              section === item.key
                ? 'bg-[var(--bg-tertiary)] text-[var(--accent)]'
                : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
            }`}
          >
            <span className="text-base">{item.icon}</span>
            {item.label}
          </button>
        ))}
      </nav>
      <div className="mt-auto border-t border-black/5 px-5 py-4">
        <div className="mb-2 flex items-center justify-between gap-2 text-sm">
          <span className="truncate" title={user?.username}>
            👤 {user?.username}
          </span>
          <button
            onClick={handleLogout}
            className="shrink-0 text-xs text-[var(--text-secondary)] hover:text-[var(--accent)]"
          >
            退出
          </button>
        </div>
        <div className="text-xs text-[var(--text-secondary)]">
          Apollo &middot; 个人电影库
        </div>
      </div>
    </aside>
  )
}
