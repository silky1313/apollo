import { m } from 'motion/react'
import type { VideoCollection } from '../types'
import { FolderIcon } from './Icons'
import { EASE_OUT, TAP_CARD } from './Motion'
import { useI18n } from '../i18n'

interface VideoCollectionGridProps {
  items: VideoCollection[]
  onClick: (name: string) => void
}

export function VideoCollectionGrid({ items, onClick }: VideoCollectionGridProps) {
  const { t } = useI18n()
  if (items.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center rounded-[10px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] py-16 text-center">
        <FolderIcon className="mb-3 h-6 w-6 text-[var(--text-tertiary)]" />
        <p className="text-[14px] text-[var(--text-secondary)]">{t('library.emptyCollections')}</p>
      </div>
    )
  }

  return (
    <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-3">
      {items.map((item, index) => (
        <m.button
          key={item.name}
          type="button"
          initial={{ opacity: 0, y: 6 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.18, delay: Math.min(index, 8) * 0.025, ease: EASE_OUT }}
          whileHover={{ y: -1 }}
          whileTap={TAP_CARD}
          onClick={() => onClick(item.name)}
          className="group flex flex-col items-start rounded-[10px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] p-5 text-left transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)]"
        >
          <FolderIcon className="h-[18px] w-[18px] text-[var(--text-secondary)] transition-colors group-hover:text-[var(--text-primary)]" />
          <span
            className="mt-3 w-full truncate text-[15px] font-medium tracking-[-0.01em] text-[var(--text-primary)]"
            title={item.name}
          >
            {item.name}
          </span>
        </m.button>
      ))}
    </div>
  )
}
