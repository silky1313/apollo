import { useEffect, useState } from 'react'
import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import { AnimatePresence, m } from 'motion/react'
import { useAuthStore } from '../store'
import { logout } from '../api'
import {
  ApolloLogoIcon,
  ChevronIcon,
  FilmIcon,
  FolderIcon,
  MemoryIcon,
  SettingsIcon,
  SidebarCollapseIcon,
  SparkleIcon,
  StreamIcon,
  UserIcon,
} from './Icons'
import { EASE_OUT, SPRING_NAV, TAP_BUTTON } from './Motion'
import { useI18n } from '../i18n'

const NAV_ITEMS = [
  { to: '/videos', label: 'nav.movies', Icon: FilmIcon },
  { to: '/agent', label: 'nav.agent', Icon: SparkleIcon },
] as const

const SETTINGS_ITEMS = [
  { to: '/settings/general', label: 'nav.general', Icon: SettingsIcon },
  { to: '/settings/collections', label: 'nav.collections', Icon: FolderIcon },
  { to: '/settings/memories', label: 'nav.memories', Icon: MemoryIcon },
  { to: '/settings/streams', label: 'nav.streams', Icon: StreamIcon },
] as const

const SIDEBAR_COLLAPSED_KEY = 'apollo.sidebar.collapsed'

function readCollapsed(): boolean {
  return localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === '1'
}

function writeCollapsed(collapsed: boolean) {
  localStorage.setItem(SIDEBAR_COLLAPSED_KEY, collapsed ? '1' : '0')
}

export function Sidebar() {
  const user = useAuthStore((s) => s.user)
  const signedOut = useAuthStore((s) => s.signedOut)
  const location = useLocation()
  const navigate = useNavigate()
  const onSettings = location.pathname.startsWith('/settings')
  const [open, setOpen] = useState(onSettings)
  const [collapsed, setCollapsed] = useState(readCollapsed)
  const { t } = useI18n()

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
      if (!onSettings) navigate('/settings/general')
      return
    }
    if (open) {
      setOpen(false)
      return
    }
    setOpen(true)
    if (!onSettings) navigate('/settings/general')
  }

  return (
    <aside
      className={`flex shrink-0 flex-col border-r border-[var(--border-hairline)] bg-[var(--bg-secondary)] transition-[width] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] ${
        collapsed ? 'w-[60px]' : 'w-56'
      }`}
    >
      <div className={`flex items-center ${collapsed ? 'flex-col gap-2.5 px-2 py-4' : 'justify-between gap-2 px-4 py-5'}`}>
        <div className={`flex items-center ${collapsed ? 'justify-center' : 'gap-2.5 pl-1'}`}>
          <ApolloLogoIcon className="h-[20px] w-[20px] shrink-0 text-[var(--text-primary)]" />
          {!collapsed && (
            <span className="text-[16px] font-semibold tracking-[-0.015em] text-[var(--text-primary)]">Apollo</span>
          )}
        </div>
        <m.button
          type="button"
          whileTap={TAP_BUTTON}
          aria-expanded={!collapsed}
          aria-controls="app-sidebar-nav"
          aria-label={collapsed ? t('nav.expand') : t('nav.collapse')}
          onClick={toggleCollapsed}
          className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-[var(--text-tertiary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
        >
          <SidebarCollapseIcon className="h-4 w-4" />
        </m.button>
      </div>

      <nav id="app-sidebar-nav" className={`mt-1 flex flex-col gap-0.5 ${collapsed ? 'px-2' : 'px-3'}`}>
        {NAV_ITEMS.map(({ to, label, Icon }) => (
          <NavLink
            key={to}
            to={to}
            title={collapsed ? t(label) : undefined}
            aria-label={t(label)}
            className={({ isActive }) =>
              `relative flex h-9 items-center rounded-lg text-[14px] transition-colors ${
                collapsed ? 'justify-center px-0' : 'gap-2.5 px-2.5'
              } ${
                isActive
                  ? 'font-medium text-[var(--text-primary)]'
                  : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
              }`
            }
          >
            {({ isActive }) => (
              <>
                {isActive && (
                  <m.span
                    layoutId="sidebar-nav-pill"
                    transition={SPRING_NAV}
                    className="pointer-events-none absolute inset-0 rounded-lg bg-[var(--bg-active)]"
                    aria-hidden
                  />
                )}
                <Icon className="relative z-10 h-[17px] w-[17px] shrink-0" />
                {!collapsed && <span className="relative z-10 truncate">{t(label)}</span>}
              </>
            )}
          </NavLink>
        ))}

        <div>
          <m.button
            type="button"
            whileTap={TAP_BUTTON}
            title={collapsed ? t('nav.settings') : undefined}
            aria-label={t('nav.settings')}
            aria-expanded={collapsed ? false : open}
            aria-controls="settings-submenu"
            onClick={toggleSettings}
            className={`relative flex h-9 w-full items-center rounded-lg text-left text-[14px] transition-colors ${
              collapsed ? 'justify-center px-0' : 'gap-2.5 px-2.5'
            } ${
              onSettings
                ? 'font-medium text-[var(--text-primary)] hover:bg-[var(--bg-hover)]'
                : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
            }`}
          >
            {onSettings && collapsed && (
              <m.span
                layoutId="sidebar-nav-pill"
                transition={SPRING_NAV}
                className="pointer-events-none absolute inset-0 rounded-lg bg-[var(--bg-active)]"
                aria-hidden
              />
            )}
            <SettingsIcon className="relative z-10 h-[17px] w-[17px] shrink-0" />
            {!collapsed && <span className="relative z-10 flex-1 truncate">{t('nav.settings')}</span>}
            {!collapsed && (
              <ChevronIcon
                className={`relative z-10 h-3.5 w-3.5 shrink-0 text-[var(--text-tertiary)] transition-transform duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] ${
                  open ? '' : 'rotate-180'
                }`}
              />
            )}
          </m.button>

          <AnimatePresence initial={false}>
            {!collapsed && open && (
              <m.div
                id="settings-submenu"
                key="settings-submenu"
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: 'auto' }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.18, ease: EASE_OUT }}
                className="overflow-hidden"
              >
                <div className="relative ml-[18px] mt-1">
                  <span className="absolute bottom-2 left-0 top-1 w-px bg-[var(--border-strong)]" aria-hidden />
                  <div className="flex flex-col gap-0.5 pl-2.5">
                    {SETTINGS_ITEMS.map(({ to, label, Icon }) => (
                      <NavLink
                        key={to}
                        to={to}
                        className={({ isActive }) =>
                          `relative flex h-8 items-center gap-2 rounded-md px-2.5 text-[13px] transition-colors ${
                            isActive
                              ? 'font-medium text-[var(--text-primary)]'
                              : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                          }`
                        }
                      >
                        {({ isActive }) => (
                          <>
                            {isActive && (
                              <m.span
                                layoutId="sidebar-settings-pill"
                                transition={SPRING_NAV}
                                className="pointer-events-none absolute inset-0 rounded-md bg-[var(--bg-active)]"
                                aria-hidden
                              />
                            )}
                            <Icon className="relative z-10 h-[15px] w-[15px] shrink-0" />
                            <span className="relative z-10 truncate">{t(label)}</span>
                          </>
                        )}
                      </NavLink>
                    ))}
                  </div>
                </div>
              </m.div>
            )}
          </AnimatePresence>
        </div>
      </nav>

      <div className={`mt-auto border-t border-[var(--border-hairline)] ${collapsed ? 'px-2 py-3' : 'px-4 py-3.5'}`}>
        <div className={`flex items-center text-[13px] ${collapsed ? 'justify-center' : 'justify-between gap-2'}`}>
          <span
            className="flex min-w-0 items-center gap-2 text-[var(--text-primary)]"
            title={user?.username}
          >
            <UserIcon className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
            {!collapsed && <span className="truncate font-medium">{user?.username}</span>}
          </span>
          {!collapsed && (
            <m.button
              type="button"
              whileTap={TAP_BUTTON}
              onClick={handleLogout}
              className="shrink-0 text-[12px] text-[var(--text-tertiary)] transition-colors hover:text-[var(--text-primary)]"
            >
              {t('nav.logout')}
            </m.button>
          )}
        </div>
      </div>
    </aside>
  )
}
