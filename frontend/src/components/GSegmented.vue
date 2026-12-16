<script setup lang="ts">
// GSegmented - 分段选择器组件（radiogroup 语义，支持方向键漫游）。
import { computed, nextTick, ref } from 'vue'
import { cn } from '@/lib/utils'
import { rovingIndex } from '@/lib/a11y'

interface Option {
  value: string
  label: string
  icon?: any
}

const props = defineProps<{
  options: Option[]
  modelValue: string
  class?: string
  ariaLabel?: string
}>()
const emits = defineEmits<{ 'update:modelValue': [value: string] }>()

const buttons = ref<(HTMLButtonElement | null)[]>([])

const selectedIndex = computed(() => {
  const i = props.options.findIndex((o) => o.value === props.modelValue)
  return i < 0 ? 0 : i
})

function select(v: string) {
  emits('update:modelValue', v)
}

function setButtonRef(el: unknown, index: number) {
  buttons.value[index] = (el as HTMLButtonElement | null) ?? null
}

async function onKeydown(e: KeyboardEvent, index: number) {
  const next = rovingIndex(e.key, index, props.options.length)
  if (next === null) return
  e.preventDefault()
  select(props.options[next].value)
  await nextTick()
  buttons.value[next]?.focus()
}

const classes = computed(() =>
  cn('glass inline-flex items-center gap-1 rounded-xl p-1', props.class),
)
</script>

<template>
  <div :class="classes" role="radiogroup" :aria-label="ariaLabel">
    <button
      v-for="(opt, idx) in options"
      :key="opt.value"
      :ref="(el) => setButtonRef(el, idx)"
      type="button"
      role="radio"
      :aria-checked="modelValue === opt.value"
      :tabindex="idx === selectedIndex ? 0 : -1"
      @click="select(opt.value)"
      @keydown="onKeydown($event, idx)"
      :class="
        cn(
          'relative inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[13px] font-medium transition-all duration-200',
          modelValue === opt.value
            ? 'text-[var(--on-accent)] bg-[var(--accent)]'
            : 'text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--accent-soft)]',
        )
      "
    >
      <component v-if="opt.icon" :is="opt.icon" class="size-3.5" aria-hidden="true" />
      <span>{{ opt.label }}</span>
    </button>
  </div>
</template>
