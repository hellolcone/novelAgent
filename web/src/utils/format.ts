/**
 * Formats a backend Unix timestamp (seconds) into a localized Chinese datetime string.
 */
export function formatUnixTime(unixSec?: number, style: 'full' | 'short' = 'short'): string {
  if (!unixSec) return style === 'full' ? '—' : '刚刚'
  const date = new Date(unixSec * 1000)
  if (style === 'full') {
    return date.toLocaleString('zh-CN', { hour12: false })
  }
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}
