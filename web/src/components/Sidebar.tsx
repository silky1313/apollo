import { useEffect, useState } from 'react'
import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import { useAuthStore } from '../store'
import { logout } from '../api'

const NAV_ITEMS = [
  { to: '/videos', label: '电影', icon: '🎬' },
  { to: '/agent', label: 'AI 推荐', icon: '🤖' },
]

const SETTINGS_ITEMS = [
  { to: '/settings/collections', label: '媒体目录', icon: '📁' },
  { to: '/settings/memories', label: '观影偏好', icon: '💭' },
  { to: '/settings/streams', label: '播放状态', icon: '▶️' },
]

const SIDEBAR_COLLAPSED_KEY = 'apollo.sidebar.collapsed'

function readCollapsed(): boolean {
  return localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === '1'
}

function writeCollapsed(collapsed: boolean) {
  localStorage.setItem(SIDEBAR_COLLAPSED_KEY, collapsed ? '1' : '0')
}

function Chevron({ open }: { open: boolean }) {
  return (
    <svg
      viewBox="0 0 20 20"
      aria-hidden
      className={`h-4 w-4 shrink-0 transition-transform ${open ? '' : 'rotate-180'}`}
    >
      <path fill="currentColor" d="M10 6.5 4.5 12l1.4 1.4L10 9.3l4.1 4.1L15.5 12 10 6.5z" />
    </svg>
  )
}

function CollapseIcon({ collapsed }: { collapsed: boolean }) {
  return (
    <svg viewBox="0 0 20 20" aria-hidden className="h-4 w-4">
      <path
        fill="currentColor"
        d={collapsed ? 'M7.5 4.5 13 10l-5.5 5.5-1.4-1.4L10.2 10 6.1 5.9 7.5 4.5z' : 'M12.5 4.5 7 10l5.5 5.5 1.4-1.4L9.8 10l4.1-4.1L12.5 4.5z'}
      />
    </svg>
  )
}

export function Sidebar() {
  const user = useAuthStore((s) => s.user)
  const signedOut = useAuthStore((s) => s.signedOut)
  const location = useLocation()
  const navigate = useNavigate()
  const onSettings = location.pathname.startsWith('/settings')
  const [open, setOpen] = useState(onSettings)
  const [collapsed, setCollapsed] = useState(readCollapsed)

  useEffect(() => {
    setOpen(onSettings)
  }, [onSettings])

  const handleLogout = async () => {
    try {
      await logout()
    } finally {
      signedOut()
    }
  }

  const toggleCollapsed = () => {
    setCollapsed((current) => {
      const next = !current
      writeCollapsed(next)
      return next
    })
  }

  const toggleSettings = () => {
    if (collapsed) {
      setCollapsed(false)
      writeCollapsed(false)
      setOpen(true)
      if (!onSettings) navigate('/settings/collections')
      return
    }
    if (open) {
      setOpen(false)
      return
    }
    setOpen(true)
    if (!onSettings) navigate('/settings/collections')
  }

  return (
    <aside
      className={`flex shrink-0 flex-col border-r border-black/5 bg-[var(--bg-secondary)] transition-[width] ${
        collapsed ? 'w-16' : 'w-56'
      }`}
    >
      <div className={`flex items-center ${collapsed ? 'flex-col gap-2 px-2 py-4' : 'gap-2 px-5 py-5'}`}>
        <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-[#3b82f6] to-[#60a5fa] text-sm font-bold text-white">
          A
        </div>
        {!collapsed && <span className="min-w-0 flex-1 text-lg font-semibold tracking-wide">Apollo</span>}
        <button
          type="button"
          aria-expanded={!collapsed}
          aria-controls="app-sidebar-nav"
          aria-label={collapsed ? '展开导航' : '收起导航'}
          onClick={toggleCollapsed}
          className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
        >
          <CollapseIcon collapsed={collapsed} />
        </button>
      </div>
      <nav id="app-sidebar-nav" className={`mt-2 flex flex-col gap-1 ${collapsed ? 'px-2' : 'px-3'}`}>
        {NAV_ITEMS.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            title={collapsed ? item.label : undefined}
            aria-label={item.label}
            className={({ isActive }) =>
              `flex items-center rounded-lg py-2.5 text-left text-sm transition-colors ${
                collapsed ? 'justify-center px-0' : 'gap-3 px-3'
              } ${
                isActive
                  ? 'bg-[var(--bg-tertiary)] text-[var(--accent)]'
                  : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
              }`
            }
          >
            <span className="text-base">{item.icon}</span>
            {!collapsed && item.label}
          </NavLink>
        ))}

        <div>
          <button
            type="button"
            title={collapsed ? '设置' : undefined}
            aria-label="设置"
            aria-expanded={collapsed ? false : open}
            aria-controls="settings-submenu"
            onClick={toggleSettings}
            className={`flex w-full items-center rounded-lg py-2.5 text-left text-sm transition-colors ${
              collapsed ? 'justify-center px-0' : 'gap-3 px-3'
            } ${
              onSettings
                ? 'bg-[#5c6778] text-white'
                : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
            }`}
          >
            <span className="text-base">⚙️</span>
            {!collapsed && <span className="flex-1">设置</span>}
            {!collapsed && <Chevron open={open} />}
          </button>
          {!collapsed && open && (
            <div id="settings-submenu" className="relative ml-[1.15rem] mt-1">
              <span className="absolute bottom-3 left-0 top-1 w-px bg-[#a8b3c4]" aria-hidden />
              <div className="flex flex-col gap-0.5 py-0.5 pl-3">
                {SETTINGS_ITEMS.map((item) => (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    className={({ isActive }) =>
                      `flex items-center gap-2.5 rounded-lg px-2 py-1.5 text-sm transition-colors ${
                        isActive
                          ? 'text-[var(--accent)]'
                          : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                      }`
                    }
                  >
                    <span className="text-base">{item.icon}</span>
                    {item.label}
                  </NavLink>
                ))}
              </div>
            </div>
          )}
        </div>
      </nav>
      <div className={`mt-auto border-t border-black/5 ${collapsed ? 'px-2 py-3' : 'px-5 py-4'}`}>
        <div className={`flex items-center text-sm ${collapsed ? 'justify-center' : 'mb-2 justify-between gap-2'}`}>
          <span className="truncate" title={user?.username}>
            {collapsed ? '👤' : `👤 ${user?.username}`}
          </span>
          {!collapsed && (
            <button onClick={handleLogout} className="shrink-0 text-xs text-[var(--text-secondary)] hover:text-[var(--accent)]">
              退出
            </button>
          )}
        </div>
        {!collapsed && <div className="text-xs text-[var(--text-secondary)]">Apollo &middot; 个人电影库</div>}
      </div>
    </aside>
  )
}
