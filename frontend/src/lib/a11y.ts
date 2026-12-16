// 无障碍交互辅助：漫游焦点（roving tabindex）与单选组键盘导航。

/** 计算方向键 / Home / End 移动后的下一项索引；非导航键返回 null。 */
export function rovingIndex(key: string, current: number, length: number): number | null {
  if (length <= 0) return null
  const idx = current < 0 || current >= length ? 0 : current
  switch (key) {
    case 'ArrowRight':
    case 'ArrowDown':
      return (idx + 1) % length
    case 'ArrowLeft':
    case 'ArrowUp':
      return (idx - 1 + length) % length
    case 'Home':
      return 0
    case 'End':
      return length - 1
    default:
      return null
  }
}

/**
 * 处理单选组（role="radiogroup"）的方向键。
 * 返回应选中的下一个值，并已调用 preventDefault；未处理时返回 null。
 */
export function radioKeydown(
  e: KeyboardEvent,
  values: readonly string[],
  current: string,
): string | null {
  const next = rovingIndex(e.key, values.indexOf(current), values.length)
  if (next === null) return null
  e.preventDefault()
  return values[next]
}

/** 收集容器内可聚焦的交互元素，用于模态弹窗的 Tab 焦点循环。 */
export function focusableIn(root: ParentNode | null): HTMLElement[] {
  if (!root) return []
  const selector = [
    'a[href]',
    'button:not([disabled])',
    'input:not([disabled]):not([type="hidden"])',
    'select:not([disabled])',
    'textarea:not([disabled])',
    '[tabindex]:not([tabindex="-1"])',
  ].join(',')
  return Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(
    (el) => el.getAttribute('aria-hidden') !== 'true' && el.offsetParent !== null,
  )
}
