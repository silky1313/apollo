import { useI18n } from '../i18n'
import { ArrowLeftIcon } from './Icons'

interface BreadcrumbProps {
  path: string
  onNavigate: (path: string) => void
}

export function Breadcrumb({ path, onNavigate }: BreadcrumbProps) {
  const { t } = useI18n()
  const parts = path.split('/').filter(Boolean)
  if (parts.length === 0) return null

  const crumbs = parts.map((label, i) => ({
    label,
    path: parts.slice(0, i + 1).join('/'),
  }))

  const parent = parts.slice(0, -1).join('/')

  return (
    <nav aria-label={t('library.path')} className="mt-2 flex flex-wrap items-center gap-1.5 text-[13px]">
      <button
        type="button"
        onClick={() => onNavigate(parent)}
        aria-label={t('library.up')}
        className="mr-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--text-secondary)] transition-colors hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
      >
        <ArrowLeftIcon className="h-3.5 w-3.5" />
      </button>
      {crumbs.map((c, i) => {
        const isLast = i === crumbs.length - 1
        return (
          <span key={c.path} className="flex min-w-0 items-center gap-1.5">
            {i > 0 && <span className="select-none text-[var(--text-tertiary)]">/</span>}
            <button
              type="button"
              onClick={() => onNavigate(c.path)}
              aria-current={isLast ? 'page' : undefined}
              title={c.label}
              className={`max-w-52 truncate transition-colors ${
                isLast
                  ? 'font-medium text-[var(--text-primary)]'
                  : 'text-[var(--text-secondary)] hover:text-[var(--text-primary)]'
              }`}
            >
              {c.label}
            </button>
          </span>
        )
      })}
    </nav>
  )
}
