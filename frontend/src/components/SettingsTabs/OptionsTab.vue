<script setup lang="ts">
// OptionsTab - 选项标签页：分组列表风格（与时间页/关于页同构）。
// 通用 / 自动暂停 / 窗口（仅 Windows）三组；行为开关用 GToggle，
// 关闭行为用 GSegmented。行排版与 GTimeField 一致（13.5px 标签 + 11.5px 描述）。
import GlassPanel from '@/components/GlassPanel.vue'
import GToggle from '@/components/GToggle.vue'
import GSegmented from '@/components/GSegmented.vue'
import GButton from '@/components/GButton.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, X } from '@lucide/vue'
import { isWindows } from '@/lib/platform'
import type { ScheduleRange, Settings } from '@bindings/blink/internal/config/models'

const { t } = useI18n()

const props = defineProps<{ s: Settings }>()
const emit = defineEmits<{
  'update': [key: keyof Settings, value: boolean | string | ScheduleRange[]]
}>()

// 后端可能返回 null/空列表（旧配置或未初始化），回退到默认单区间显示。
const scheduleRanges = computed<ScheduleRange[]>(() => {
  const list = props.s.scheduleRanges
  return list && list.length ? list : [{ start: '09:00', end: '18:00' }]
})

function updateRange(index: number, field: 'start' | 'end', value: string) {
  const next = scheduleRanges.value.map((r) => ({ ...r }))
  next[index] = { ...next[index], [field]: value }
  emit('update', 'scheduleRanges', next)
}

function addRange() {
  const next = scheduleRanges.value.map((r) => ({ ...r }))
  // 新时段默认给出常见的下午时段，方便直接拆分上午/下午并留出午休。
  next.push({ start: '13:00', end: '18:00' })
  emit('update', 'scheduleRanges', next)
}

function removeRange(index: number) {
  if (scheduleRanges.value.length <= 1) return
  const next = scheduleRanges.value.filter((_, i) => i !== index).map((r) => ({ ...r }))
  emit('update', 'scheduleRanges', next)
}

// 仅 Windows 需要这个开关：macOS 关窗天然回到菜单栏，不存在"要不要留后台"的问题。
const showCloseAction = isWindows

// 必须是 computed —— 语言是运行时切换的（i18n.global.locale.value），
// 普通数组会把 t() 的结果固化在组件创建那一刻，切语言后标签不会更新。
const closeOptions = computed(() => [
  { value: 'ask', label: t('options.closeAsk') },
  { value: 'background', label: t('options.closeBackground') },
  { value: 'quit', label: t('options.closeQuit') },
])
</script>

<template>
  <section v-show="true" class="panel-stack">
    <!-- 通用 -->
    <GlassPanel class="grp">
      <h2 class="grp__title">{{ t('options.groupGeneral') }}</h2>
      <div class="row">
        <div class="row__text">
          <div class="row__label">{{ t('options.autoStart') }}</div>
          <div class="row__desc">{{ t('options.autoStartDesc') }}</div>
        </div>
        <GToggle :label="t('options.autoStart')" :model-value="s.autoStart" @update:model-value="(v: boolean) => emit('update', 'autoStart', v)" />
      </div>
      <div class="row">
        <div class="row__text">
          <div class="row__label">{{ t('options.launchAtLogin') }}</div>
          <div class="row__desc">{{ t('options.launchAtLoginDesc') }}</div>
        </div>
        <GToggle :label="t('options.launchAtLogin')" :model-value="s.launchAtLogin" @update:model-value="(v: boolean) => emit('update', 'launchAtLogin', v)" />
      </div>
      <div class="row">
        <div class="row__text">
          <div class="row__label">{{ t('options.sound') }}</div>
          <div class="row__desc">{{ t('options.soundDesc') }}</div>
        </div>
        <GToggle :label="t('options.sound')" :model-value="s.soundEnabled" @update:model-value="(v: boolean) => emit('update', 'soundEnabled', v)" />
      </div>
    </GlassPanel>

    <!-- 工作时间表 -->
    <GlassPanel class="grp">
      <h2 class="grp__title">{{ t('options.groupSchedule') }}</h2>
      <div class="row">
        <div class="row__text">
          <div class="row__label">{{ t('options.schedule') }}</div>
          <div class="row__desc">{{ t('options.scheduleDesc') }}</div>
        </div>
        <GToggle :label="t('options.schedule')" :model-value="s.scheduleEnabled" @update:model-value="(v: boolean) => emit('update', 'scheduleEnabled', v)" />
      </div>
      <template v-if="s.scheduleEnabled">
        <div v-for="(r, idx) in scheduleRanges" :key="idx" class="row row--wrap">
          <div class="row__text">
            <label class="row__label" :for="`schedule-start-${idx}`">{{ t('options.scheduleRange', { n: idx + 1 }) }}</label>
          </div>
          <div class="range-controls">
            <input
              :id="`schedule-start-${idx}`"
              class="time-input tabular-nums"
              type="time"
              step="60"
              :value="r.start || '09:00'"
              :aria-label="`${t('options.scheduleStart')} ${idx + 1}`"
              @change="(e: Event) => updateRange(idx, 'start', (e.target as HTMLInputElement).value)"
            >
            <span class="range-sep" aria-hidden="true">–</span>
            <input
              :id="`schedule-end-${idx}`"
              class="time-input tabular-nums"
              type="time"
              step="60"
              :value="r.end || '18:00'"
              :aria-label="`${t('options.scheduleEnd')} ${idx + 1}`"
              @change="(e: Event) => updateRange(idx, 'end', (e.target as HTMLInputElement).value)"
            >
            <button
              v-if="scheduleRanges.length > 1"
              type="button"
              class="range-remove"
              :aria-label="`${t('options.scheduleRemove')} ${idx + 1}`"
              :title="t('options.scheduleRemove')"
              @click="removeRange(idx)"
            >
              <X class="size-4" aria-hidden="true" />
            </button>
          </div>
        </div>
        <div class="row row--actions">
          <GButton variant="glass" size="sm" @click="addRange">
            <Plus class="size-3.5" aria-hidden="true" />
            {{ t('options.scheduleAdd') }}
          </GButton>
        </div>
        <div class="row row--hint">{{ t('options.scheduleHint') }}</div>
      </template>
    </GlassPanel>

    <!-- 自动暂停 -->
    <GlassPanel class="grp">
      <h2 class="grp__title">{{ t('options.groupAutoPause') }}</h2>
      <div class="row">
        <div class="row__text">
          <div class="row__label">{{ t('options.pauseOnMeeting') }}</div>
          <div class="row__desc">{{ t('options.pauseOnMeetingDesc') }}</div>
        </div>
        <GToggle :label="t('options.pauseOnMeeting')" :model-value="s.pauseOnMeeting" @update:model-value="(v: boolean) => emit('update', 'pauseOnMeeting', v)" />
      </div>
      <div class="row">
        <div class="row__text">
          <div class="row__label">{{ t('options.pauseOnMedia') }}</div>
          <div class="row__desc">{{ t('options.pauseOnMediaDesc') }}</div>
        </div>
        <GToggle :label="t('options.pauseOnMedia')" :model-value="s.pauseOnMedia" @update:model-value="(v: boolean) => emit('update', 'pauseOnMedia', v)" />
      </div>
    </GlassPanel>

    <!-- 窗口（仅 Windows） -->
    <GlassPanel v-if="showCloseAction" class="grp">
      <h2 class="grp__title">{{ t('options.groupWindow') }}</h2>
      <div class="row row--wrap">
        <div class="row__text">
          <div class="row__label">{{ t('options.closeTitle') }}</div>
          <div class="row__desc">{{ t('options.closeDesc') }}</div>
        </div>
        <GSegmented
          :aria-label="t('options.closeTitle')"
          :options="closeOptions"
          :model-value="s.closeAction || 'ask'"
          @update:model-value="(v: string) => emit('update', 'closeAction', v)"
        />
      </div>
    </GlassPanel>
  </section>
</template>

<style scoped>
.panel-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
  animation: pm-fade-up 0.4s ease both;
}
/* 分组面板与标题：与 TimingTab / AboutTab 完全一致 */
.grp { padding: 16px 0 4px; }
.grp__title {
  margin: 0;
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-faint);
  padding: 0 18px 12px;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 11px 18px;
}
.row + .row { border-top: 1px solid var(--glass-border); }
/* GSegmented 选项较宽，窄窗口时允许换行避免溢出 */
.row--wrap { flex-wrap: wrap; }
.row__text { min-width: 0; }
.row__label { font-size: 13.5px; font-weight: 600; color: var(--text); }
.row__desc { font-size: 11.5px; color: var(--text-faint); margin-top: 2px; line-height: 1.45; }
.row--hint { font-size: 11.5px; color: var(--text-faint); line-height: 1.5; }
.row--actions { justify-content: flex-start; }
.range-controls { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.range-sep { color: var(--text-faint); }
.range-remove {
  display: inline-grid;
  place-items: center;
  width: 28px;
  height: 28px;
  color: var(--text-faint);
  background: transparent;
  border: 1px solid var(--glass-border);
  border-radius: 8px;
  cursor: pointer;
  transition: color 0.15s, background 0.15s;
}
.range-remove:hover { color: var(--danger); background: var(--accent-soft); }
.range-remove:focus-visible { outline: none; border-color: var(--accent); }
.time-input {
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
  background: var(--glass-bg);
  border: 1px solid var(--glass-border);
  border-radius: 9px;
  padding: 5px 10px;
  outline: none;
  transition: border-color 0.15s, background 0.15s;
}
.time-input:focus-visible { border-color: var(--accent); background: var(--accent-soft); }
</style>
