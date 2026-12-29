import { useState, type FormEvent } from 'react'
import { AnimatePresence, m } from 'motion/react'
import { login, register } from '../api'
import { useAuthStore } from '../store'
import { ApolloLogoIcon } from '../components/Icons'
import { EASE_OUT, FAST_TRANSITION, TAP_BUTTON } from '../components/Motion'
import { LanguageSwitch } from '../components/LanguageSwitch'
import { useI18n } from '../i18n'

type Mode = 'login' | 'register'

export function LoginPage() {
  const signedIn = useAuthStore((s) => s.signedIn)
  const { t } = useI18n()
  const [mode, setMode] = useState<Mode>('login')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const isLogin = mode === 'login'

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (submitting) return
    setError('')
    setSubmitting(true)
    try {
      const user = isLogin ? await login(username, password) : await register(username, password)
      signedIn(user)
    } catch (err) {
      setError((err as Error).message || t('login.failed'))
    } finally {
      setSubmitting(false)
    }
  }

  const switchMode = () => {
    setMode(isLogin ? 'register' : 'login')
    setError('')
  }

  return (
    <div className="relative flex h-screen w-screen items-center justify-center bg-[var(--bg-subtle)] px-4">
      <div className="absolute right-4 top-4">
        <LanguageSwitch />
      </div>
      <m.form
        initial={{ opacity: 0, y: 10, scale: 0.985 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.22, ease: EASE_OUT }}
        onSubmit={handleSubmit}
        className="w-full max-w-[368px] rounded-xl border border-[var(--border-hairline)] bg-[var(--bg-primary)] p-8 shadow-[0_6px_24px_rgba(0,0,0,0.04)]"
      >
        <div className="mb-6">
          <div className="flex items-center gap-2.5">
            <ApolloLogoIcon className="h-[20px] w-[20px] text-[var(--text-primary)]" />
            <span className="text-[18px] font-semibold tracking-[-0.02em] text-[var(--text-primary)]">Apollo</span>
          </div>
          <m.h1
            key={mode}
            initial={{ opacity: 0, y: 3 }}
            animate={{ opacity: 1, y: 0 }}
            transition={FAST_TRANSITION}
            className="mt-2 text-[13px] font-normal text-[var(--text-secondary)]"
          >
            {isLogin ? t('login.subtitleLogin') : t('login.subtitleRegister')}
          </m.h1>
        </div>

        <div className="space-y-4">
          <label className="block">
            <span className="mb-1.5 block text-[12px] font-medium text-[var(--text-secondary)]">{t('login.username')}</span>
            <input
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              autoFocus
              required
              placeholder={t('login.usernamePlaceholder')}
              className="h-10 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--bg-subtle)] px-3 text-[14px] text-[var(--text-primary)] outline-none transition-colors placeholder:text-[var(--text-tertiary)] focus:border-[var(--accent-blue)] focus:bg-[var(--bg-primary)]"
            />
          </label>

          <label className="block">
            <span className="mb-1.5 block text-[12px] font-medium text-[var(--text-secondary)]">{t('login.password')}</span>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete={isLogin ? 'current-password' : 'new-password'}
              required
              placeholder={t('login.passwordPlaceholder')}
              className="h-10 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--bg-subtle)] px-3 text-[14px] text-[var(--text-primary)] outline-none transition-colors placeholder:text-[var(--text-tertiary)] focus:border-[var(--accent-blue)] focus:bg-[var(--bg-primary)]"
            />
          </label>
        </div>

        <AnimatePresence initial={false}>
          {!isLogin && (
            <m.p
              key="register-hint"
              initial={{ opacity: 0, height: 0, marginTop: 0 }}
              animate={{ opacity: 1, height: 'auto', marginTop: 12 }}
              exit={{ opacity: 0, height: 0, marginTop: 0 }}
              transition={FAST_TRANSITION}
              className="overflow-hidden text-[12px] leading-relaxed text-[var(--text-tertiary)]"
            >
              {t('login.registerHint')}
            </m.p>
          )}
        </AnimatePresence>

        <AnimatePresence initial={false}>
          {error && (
            <m.div
              key="login-error"
              initial={{ opacity: 0, y: -4 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -4 }}
              transition={FAST_TRANSITION}
              className="mt-4 rounded-lg border border-[var(--status-danger)]/20 bg-[var(--status-danger)]/5 px-3 py-2 text-[12px] text-[var(--status-danger)]"
            >
              {error}
            </m.div>
          )}
        </AnimatePresence>

        <div className="mt-6 space-y-3">
          <m.button
            type="submit"
            whileTap={submitting ? undefined : TAP_BUTTON}
            disabled={submitting}
            className="h-10 w-full rounded-lg bg-[var(--accent)] text-[14px] font-medium text-[var(--accent-fg)] transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-50"
          >
            {submitting ? t('login.pending') : isLogin ? t('login.submitLogin') : t('login.submitRegister')}
          </m.button>

          <button
            type="button"
            onClick={switchMode}
            className="w-full text-center text-[12px] text-[var(--text-secondary)] transition-colors hover:text-[var(--text-primary)]"
          >
            {isLogin ? t('login.switchToRegister') : t('login.switchToLogin')}
          </button>
        </div>
      </m.form>
    </div>
  )
}
