import type { FileItem } from '../types'
import { formatSize, formatDate, isVideo, isSubtitle } from '../utils/format'

interface FileListProps {
  files: FileItem[]
  onClick: (file: FileItem) => void
}

export function FileList({ files, onClick }: FileListProps) {
  if (files.length === 0) {
    return (
      <div className="py-16 text-center text-[var(--text-secondary)]">
        <div className="mb-2 text-3xl">📭</div>
        <div>当前目录下没有电影</div>
      </div>
    )
  }

  return (
    <div className="overflow-hidden rounded-xl border border-black/5">
      <table className="w-full">
        <thead>
          <tr className="border-b border-black/5 text-left text-xs uppercase tracking-wider text-[var(--text-secondary)]">
            <th className="px-4 py-3 font-medium">名称</th>
            <th className="w-28 px-4 py-3 font-medium">大小</th>
            <th className="w-44 px-4 py-3 font-medium">修改时间</th>
          </tr>
        </thead>
        <tbody>
          {files.map((file) => (
            <tr
              key={file.path}
              onClick={() => onClick(file)}
              className="cursor-pointer border-b border-black/5 transition-colors last:border-b-0 hover:bg-[var(--bg-hover)]"
            >
              <td className="px-4 py-3">
                <div className="flex items-center gap-3">
                  <span className="text-base">{getIcon(file)}</span>
                  <span className="truncate text-sm">{file.name}</span>
                </div>
              </td>
              <td className="px-4 py-3 text-sm text-[var(--text-secondary)]">
                {file.isDir ? '-' : formatSize(file.size)}
              </td>
              <td className="px-4 py-3 text-sm text-[var(--text-secondary)]">
                {formatDate(file.modified)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function getIcon(file: FileItem): string {
  if (file.isDir) return '📁'
  if (isVideo(file.name)) return '🎬'
  if (isSubtitle(file.name)) return '📝'
  return '📄'
}
