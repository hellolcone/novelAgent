import { onBeforeUnmount, ref } from 'vue'
import { useStorage } from '@vueuse/core'

const LEFT_WIDTH_KEY = 'na-studio-left-width'
const RIGHT_WIDTH_KEY = 'na-studio-right-width'

function readStoredWidth(key: string, fallback: number, minVal: number, maxVal: number): number {
  if (typeof window === 'undefined') return fallback
  try {
    const parsed = Number(localStorage.getItem(key))
    if (Number.isFinite(parsed) && parsed >= minVal && parsed <= maxVal) {
      return parsed
    }
  } catch {
    // ignore storage errors
  }
  return fallback
}

function writeStoredWidth(key: string, val: number): void {
  if (typeof window === 'undefined') return
  try {
    localStorage.setItem(key, String(Math.round(val)))
  } catch {
    // ignore storage errors
  }
}

/**
 * Pane widths are stored in "16px-base" units and rendered as rem,
 * so they scale automatically with the fluid root font size on large screens.
 */
export function useSplitPane() {
  const leftWidth = ref<number>(readStoredWidth(LEFT_WIDTH_KEY, 290, 230, 480))
  const rightWidth = ref<number>(readStoredWidth(RIGHT_WIDTH_KEY, 400, 320, 640))
  const leftCollapsed = useStorage<boolean>('na-studio-left-collapsed', false)
  const rightCollapsed = useStorage<boolean>('na-studio-right-collapsed', false)

  const draggingSide = ref<'left' | 'right' | null>(null)
  let activeCleanup: (() => void) | null = null

  function startResize(side: 'left' | 'right', event: MouseEvent): void {
    event.preventDefault()
    activeCleanup?.()

    draggingSide.value = side
    const startX = event.clientX
    const initialLeft = leftWidth.value
    const initialRight = rightWidth.value
    const rootPx = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16
    const scale = rootPx / 16

    function onMouseMove(moveEvent: MouseEvent): void {
      const delta = (moveEvent.clientX - startX) / scale
      if (side === 'left') {
        leftWidth.value = Math.min(480, Math.max(230, initialLeft + delta))
      } else {
        rightWidth.value = Math.min(640, Math.max(320, initialRight - delta))
      }
    }

    function finishDrag(): void {
      draggingSide.value = null
      window.removeEventListener('mousemove', onMouseMove)
      window.removeEventListener('mouseup', finishDrag)
      window.removeEventListener('blur', finishDrag)
      document.body.style.cursor = ''
      document.body.style.userSelect = ''
      activeCleanup = null
      // 仅在松手结束拖拽时落盘一次，避免 mousemove 每帧同步写 localStorage
      if (side === 'left') {
        writeStoredWidth(LEFT_WIDTH_KEY, leftWidth.value)
      } else {
        writeStoredWidth(RIGHT_WIDTH_KEY, rightWidth.value)
      }
    }

    activeCleanup = finishDrag
    document.body.style.cursor = 'col-resize'
    document.body.style.userSelect = 'none'
    window.addEventListener('mousemove', onMouseMove)
    window.addEventListener('mouseup', finishDrag)
    window.addEventListener('blur', finishDrag)
  }

  onBeforeUnmount(() => {
    activeCleanup?.()
  })

  return {
    leftWidth,
    rightWidth,
    leftCollapsed,
    rightCollapsed,
    draggingSide,
    startResize,
  }
}
