import { m } from 'motion/react'
import type { FileItem } from '../types'
import { formatDate, formatSize, isSubtitle, isVideo } from '../utils/format'
import { FileIcon, FilmIcon, FolderIcon, PlayTriangleIcon, SubtitleFileIcon } from './Icons'
import { useI18n } from '../i18n'

interface FileListProps {
  files: FileItem[]
  onClick: (file: FileItem) => void
}

export function FileList({ files, onClick }: FileListProps) {
  const { t } = useI18n()
  if (files.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center rounded-[10px] border border-[var(--border-hairline)] bg-[var(--bg-subtle)] py-16 text-center">
        <FolderIcon className="mb-3 h-6 w-6 text-[var(--text-tertiary)]" />
        <p className="text-[14px] text-[var(--text-secondary)]">{t('library.emptyFiles')}</p>
      </div>
    )
  }

  return (
    <div>
      <div className="flex items-center gap-4 border-b border-[var(--border-hairline)] px-3 pb-2.5 text-[11px] font-medium text-[var(--text-tertiary)]">
        <span className="min-w-0 flex-1">{t('library.colName')}</span>
        <span className="w-28 shrink-0 text-right">{t('library.colSize')}</span>
        <span className="hidden w-40 shrink-0 text-right sm:block">{t('library.colModified')}</span>
      </div>
      <ul>
        {files.map((file) => {
          const video = !file.isDir && isVideo(file.name)
          const actionable = Boolean(file.isDir || video)
          return (
            <li key={file.path} className="border-b border-[var(--border-hairline)] py-0.5">
              <m.button
                type="button"
                whileTap={actionable ? { scale: 0.994 } : undefined}
                onClick={() => onClick(file)}
                className={`group flex w-full items-center gap-4 rounded-lg bg-[var(--bg-primary)] px-3 py-2.5 text-left transition-colors hover:bg-[var(--bg-hover)] ${
                  actionable ? 'cursor-pointer' : 'cursor-default'
                }`}
              >
                <span className="flex min-w-0 flex-1 items-center gap-3">
                  {renderFileIcon(file)}
                  <span className="truncate text-[14px] text-[var(--text-primary)]" title={file.name}>
                    {file.name}
                  </span>
                </span>
                <span className="flex w-28 shrink-0 items-center justify-end gap-2.5">
                  {video && (
                    <PlayTriangleIcon className="h-3 w-3 shrink-0 -translate-x-1 text-[var(--accent-blue)] opacity-0 transition-all duration-150 group-hover:translate-x-0 group-hover:opacity-100" />
                  )}
                  <span className="font-mono text-[12px] tabular-nums text-[var(--text-tertiary)]">
                    {file.isDir ? '—' : formatSize(file.size)}
                  </span>
                </span>
                <span className="hidden w-40 shrink-0 text-right font-mono text-[12px] tabular-nums text-[var(--text-tertiary)] sm:block">
                  {formatDate(file.modified)}
                </span>
              </m.button>
            </li>
          )
        })}
      </ul>
    </div>
  )
}

function renderFileIcon(file: FileItem) {
  if (file.isDir) {
    return <FolderIcon className="h-[16px] w-[16px] shrink-0 text-[var(--text-secondary)]" />
  }
  if (isVideo(file.name)) {
    return (
      <FilmIcon className="h-[16px] w-[16px] shrink-0 text-[var(--text-secondary)] transition-colors group-hover:text-[var(--text-primary)]" />
    )
  }
  if (isSubtitle(file.name)) {
    return <SubtitleFileIcon className="h-[16px] w-[16px] shrink-0 text-[var(--text-tertiary)]" />
  }
  return <FileIcon className="h-[16px] w-[16px] shrink-0 text-[var(--text-tertiary)]" />
}
