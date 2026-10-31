import { useState, type FormEvent } from 'react'
import { login, register } from '../api'
import { useAuthStore } from '../store'

type Mode = 'login' | 'register'

export function LoginPage() {
  const signedIn = useAuthStore((s) => s.signedIn)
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
      const user = isLogin
        ? await login(username, password)
        : await register(username, password)
      signedIn(user)
    } catch (err) {
      setError((err as Error).message || '请求失败')
    } finally {
      setSubmitting(false)
    }
  }

  const switchMode = () => {
    setMode(isLogin ? 'register' : 'login')
    setError('')
  }

  return (
    <div className="flex h-screen w-screen items-center justify-center bg-[var(--bg-primary)]">
      <form
        onSubmit={handleSubmit}
        className="w-80 rounded-2xl border border-black/5 bg-[var(--bg-secondary)] p-6 shadow-sm"
      >
        <div className="mb-6 flex items-center gap-2">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-[#3b82f6] to-[#60a5fa] text-sm font-bold text-white">
            A
          </div>
          <span className="text-lg font-semibold tracking-wide">Apollo</span>
        </div>

        <h1 className="mb-4 text-base font-medium">
          {isLogin ? '登录' : '注册'}
        </h1>

        <label className="mb-3 block">
          <span className="mb-1 block text-xs text-[var(--text-secondary)]">
            用户名
          </span>
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            autoFocus
            required
            className="w-full rounded-lg border border-black/10 bg-[var(--bg-tertiary)] px-3 py-2 text-sm outline-none focus:border-[var(--accent)]"
          />
        </label>

        <label className="mb-4 block">
          <span className="mb-1 block text-xs text-[var(--text-secondary)]">
            密码
          </span>
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete={isLogin ? 'current-password' : 'new-password'}
            required
            className="w-full rounded-lg border border-black/10 bg-[var(--bg-tertiary)] px-3 py-2 text-sm outline-none focus:border-[var(--accent)]"
          />
        </label>

        {!isLogin && (
          <p className="mb-3 text-xs text-[var(--text-secondary)]">
            用户名 2 到 32 位字母、数字或下划线；密码至少 8 位。
          </p>
        )}

        {error && (
          <div className="mb-3 rounded-lg border border-red-500/20 bg-red-500/10 px-3 py-2 text-xs text-red-500">
            {error}
          </div>
        )}

        <button
          type="submit"
          disabled={submitting}
          className="w-full rounded-lg bg-[var(--accent)] py-2 text-sm font-medium text-white transition-colors hover:bg-[var(--accent-hover)] disabled:opacity-50"
        >
          {submitting ? '...' : isLogin ? '登录' : '注册并登录'}
        </button>

        <button
          type="button"
          onClick={switchMode}
          className="mt-3 w-full text-center text-xs text-[var(--text-secondary)] hover:text-[var(--accent)]"
        >
          {isLogin ? '没有账号？注册' : '已有账号？登录'}
        </button>
      </form>
    </div>
  )
}
