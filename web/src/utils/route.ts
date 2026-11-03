// 逐段编码，避免路径中的 / 被误编码或丢失。
export function encodePath(path: string): string {
  return path
    .split('/')
    .filter(Boolean)
    .map((part) => encodeURIComponent(part))
    .join('/')
}

export function videosPath(collection: string, path = ''): string {
  const rel = encodePath(path)
  const base = `/videos/${encodeURIComponent(collection)}`
  return rel ? `${base}/${rel}` : base
}

export function playPath(collection: string, path: string): string {
  const rel = encodePath(path)
  const base = `/play/${encodeURIComponent(collection)}`
  return rel ? `${base}/${rel}` : base
}
