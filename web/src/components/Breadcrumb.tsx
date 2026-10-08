interface BreadcrumbProps {
  path: string
  onNavigate: (path: string) => void
}

export function Breadcrumb({ path, onNavigate }: BreadcrumbProps) {
  if (!path) return null

  const parts = path.split('/').filter(Boolean)
  const crumbs: { label: string; path: string }[] = []

  for (let i = 0; i < parts.length; i++) {
    crumbs.push({
      label: parts[i],
      path: parts.slice(0, i + 1).join('/') + (i < parts.length - 1 ? '/' : ''),
    })
  }

  return (
    <div className="mb-4 flex items-center gap-1 text-sm">
      <button
        onClick={() => onNavigate('')}
        className="text-[var(--text-secondary)] transition-colors hover:text-[var(--text-primary)]"
      >
        根目录
      </button>
      {crumbs.map((c) => (
        <span key={c.path} className="flex items-center gap-1">
          <span className="text-[var(--text-secondary)]">/</span>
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
