import type { Collection } from '../types'

interface CollectionGridProps {
  items: Collection[]
  onClick: (name: string) => void
}

const COLORS = [
  'from-blue-500 to-indigo-500',
  'from-sky-500 to-blue-500',
  'from-indigo-500 to-purple-500',
  'from-cyan-500 to-blue-500',
  'from-blue-400 to-sky-500',
]

export function CollectionGrid({ items, onClick }: CollectionGridProps) {

  if (items.length === 0) {
    return (
      <div className="py-16 text-center text-[var(--text-secondary)]">
        暂无集合
      </div>
    )
  }

  return (
    <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
      {items.map((item, idx) => (
        <button
          key={item.name}
          onClick={() => onClick(item.name)}
          className="group flex flex-col overflow-hidden rounded-2xl border border-black/5 bg-[var(--bg-secondary)] transition-all hover:shadow-lg hover:-translate-y-0.5"
        >
          <div
            className={`flex h-28 items-center justify-center bg-gradient-to-br ${COLORS[idx % COLORS.length]}`}
          >
            <span className="text-4xl opacity-90 transition-transform group-hover:scale-110">
              🎬
            </span>
          </div>
          <div className="px-4 py-3">
            <span className="text-sm font-medium text-[var(--text-primary)]">
              {item.name}
            </span>
          </div>
        </button>
      ))}
    </div>
  )
}
