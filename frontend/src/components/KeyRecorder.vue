<script setup lang="ts">
// KeyRecorder - 快捷键录制组件。
// 监听真实按键并发出 Wails 加速键字符串（如 macOS "Cmd+Shift+B" / Windows "Ctrl+Shift+B"）。
// 修饰键命名按平台自适应（见 src/lib/platform.ts）：macOS 用 Cmd/Option，
// Windows/Linux 用 Ctrl/Alt（与 Wails accelerator.String() 的平台分支一致）。
import { Eraser, Keyboard } from '@lucide/vue'
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MOD_NAMES, modifierTokensFrom } from '@/lib/platform'

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
  prompt?: string
  clearTitle?: string
  disabled?: boolean
  conflict?: boolean
  /** 该快捷键对应的动作名，用于生成录制/清除按钮的可访问名称。 */
  label?: string
}>(), {
  placeholder: '-',
  prompt: '…',
  clearTitle: 'Clear',
  disabled: false,
  conflict: false,
})

const emits = defineEmits<{ 'update:modelValue': [v: string] }>()
const { t } = useI18n()

const recording = ref(false)

// 命名键集合
const NAMED_KEYS = new Set([
  'backspace', 'tab', 'return', 'enter', 'escape', 'space', 'delete',
  'home', 'end', 'page up', 'page down', 'left', 'right', 'up', 'down',
  'f1', 'f2', 'f3', 'f4', 'f5', 'f6', 'f7', 'f8', 'f9', 'f10',
  'f11', 'f12', 'f13', 'f14', 'f15', 'f16', 'f17', 'f18', 'f19', 'f20',
])

/** 将键盘事件归一化为 Wails 加速键名称，无效键返回 null */
function normalizeKey(e: KeyboardEvent): string | null {
  const raw = e.key
  // 修饰键本身不构成快捷键，等待真实按键
  if (['Meta', 'Alt', 'Shift', 'Control'].includes(raw)) return null
  const lower = raw.toLowerCase()
  // F 键（浏览器给出 "F1"、"F2"…）直接映射到 Wails 的 f1..f20
  if (/^f\d{1,2}$/.test(lower)) return lower
  if (raw === 'ArrowLeft') return 'left'
  if (raw === 'ArrowRight') return 'right'
  if (raw === 'ArrowUp') return 'up'
  if (raw === 'ArrowDown') return 'down'
  if (raw === 'PageUp') return 'page up'
  if (raw === 'PageDown') return 'page down'
  if (lower === ' ' || lower === 'spacebar') return 'space'
  if (lower === '+') return 'plus'
  if (NAMED_KEYS.has(lower)) return lower
  // 单个可打印字符（字母、数字、标点）。修饰键和控制键有多字符名称，
  // 已在上方捕获，所以这里的单字符键是真实字符键。
  if (lower.length === 1) return lower
  return null
}

/** 从键盘事件中提取修饰键列表（按平台自适应命名） */
function modsFrom(e: KeyboardEvent): string[] {
  return modifierTokensFrom(e)
}

/** 录制中的 keydown 处理器 */
function onKeydown(e: KeyboardEvent) {
  if (!recording.value) return
  e.preventDefault()
  e.stopPropagation()
  // 吞掉系统对未处理键的"按键"声（如 Delete）
  if (e.key === 'Delete') e.stopImmediatePropagation()

  if (e.key === 'Escape') {
    stop()
    return
  }
  const mods = modsFrom(e)
  const key = normalizeKey(e)
  if (key === null) return
  if (mods.length === 0) return
  // 按 Wails 序列化顺序排列修饰键
  const ordered = MOD_NAMES.filter(m => mods.includes(m))
  emits('update:modelValue', [...ordered, key].join('+'))
  stop()
}

/** 开始录制 */
function start() {
  if (props.disabled) return
  window.removeEventListener('keydown', onKeydown, true)
  recording.value = true
  window.addEventListener('keydown', onKeydown, true)
}
/** 停止录制 */
function stop() {
  recording.value = false
  window.removeEventListener('keydown', onKeydown, true)
}

function toggle() {
  if (props.disabled) return
  if (recording.value) stop()
  else start()
}

function clear() {
  stop()
  emits('update:modelValue', '')
}

// 显示值：有值则显示值，否则显示占位符
const display = computed(() => (props.modelValue && props.modelValue.length ? props.modelValue : props.placeholder))

const recordLabel = computed(() => {
  if (recording.value) return props.prompt
  if (props.label) return t('shortcuts.recordLabel', { action: props.label })
  return props.modelValue || props.placeholder
})

onUnmounted(() => {
  // 无条件清理：录制结束后 window 监听器可能仍在挂着（旧实现只靠 guard
  // 空转），组件卸载时 removeEventListener 幂等且能避免闭包泄漏。
  stop()
})
</script>

<template>
  <div
    class="kr"
    :class="{ 'kr--recording': recording, 'kr--conflict': conflict, 'kr--disabled': disabled }"
  >
    <button
      type="button"
      class="kr__record"
      :disabled="disabled"
      :aria-label="recordLabel"
      :aria-pressed="recording"
      @click="toggle"
    >
      <Keyboard class="kr__icon size-3.5" aria-hidden="true" />
      <span v-if="recording" class="kr__prompt" aria-hidden="true">{{ prompt }}</span>
      <span v-else class="kr__keys">{{ display }}</span>
    </button>
    <button
      v-if="modelValue && !recording"
      type="button"
      class="kr__clear"
      :disabled="disabled"
      :title="clearTitle"
      :aria-label="clearTitle"
      @click="clear"
    >
      <Eraser class="size-3" aria-hidden="true" />
    </button>
  </div>
</template>

<style scoped>
.kr {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: 150px;
  padding: 2px;
  font-size: 13px;
  font-family: ui-monospace, "SF Mono", Menlo, monospace;
  color: var(--text);
  background: var(--glass-bg);
  border: 1px solid var(--glass-border);
  border-radius: 8px;
  user-select: none;
  transition: border-color 0.15s, background 0.15s, color 0.15s;
}
.kr:hover { border-color: var(--accent); }
.kr--recording {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
}
.kr--conflict { border-color: var(--phase-prebreak); }
.kr--recording.kr--conflict { border-color: var(--phase-prebreak); }
.kr--disabled { opacity: 0.55; cursor: not-allowed; }
.kr--disabled:hover { border-color: var(--glass-border); }
.kr__record {
  flex: 1;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  padding: 6px 8px;
  font: inherit;
  color: inherit;
  text-align: left;
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
}
.kr__record:hover { background: var(--accent-soft); }
.kr__record:disabled { cursor: not-allowed; }
.kr--recording .kr__record:hover { background: transparent; }
.kr__icon { color: var(--text-faint); flex-shrink: 0; }
.kr--recording .kr__icon { color: var(--accent); }
.kr__keys { letter-spacing: 0.01em; white-space: nowrap; }
.kr__prompt { color: var(--accent); opacity: 0.75; font-style: italic; margin-left: 2px; }
.kr__clear {
  display: grid;
  place-items: center;
  margin-left: auto;
  padding: 5px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--text-faint);
  cursor: pointer;
  transition: background 0.15s, color 0.15s;
}
.kr__clear:hover { background: var(--accent-soft); color: var(--text); }
.kr__clear:disabled { opacity: 0.3; cursor: not-allowed; }
</style>
