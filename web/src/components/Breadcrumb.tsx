interface BreadcrumbProps {
  path: string
  onNavigate: (path: string) => void
}

export function Breadcrumb({ path, onNavigate }: BreadcrumbProps) {
  const parts = path.split('/').filter(Boolean)
  if (parts.length === 0) return null

  // label是value，i是index
  const crumbs = parts.map((label, i) => ({
    label,
    path: parts.slice(0, i + 1).join('/'),
  }))

  const parent = parts.slice(0, -1).join('/')

  return (
    <div className="mb-4 flex items-center gap-2 text-sm">
      <button
        type="button"
        onClick={() => onNavigate(parent)}
        aria-label="返回上一级"
        className="text-[var(--text-secondary)] transition-colors hover:text-[var(--text-primary)]"
      >
        ←
      </button>
      {crumbs.map((c, i) => (
        <span key={c.path} className="flex items-center gap-1">
          {i > 0 && <span className="text-[var(--text-secondary)]">/</span>}
          <button
            onClick={() => onNavigate(c.path)}
            className="max-w-48 truncate text-[var(--text-secondary)] transition-colors hover:text-[var(--text-primary)]"
          >
            {c.label}
          </button>
        </span>
      ))}
    </div>
  )
}
