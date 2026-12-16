<script setup lang="ts">
import { computed, ref } from 'vue'
import Settings from './views/Settings.vue'
import BreakOverlay from './views/BreakOverlay.vue'
import PreBreakNotice from './views/PreBreakNotice.vue'

type ViewName = 'settings' | 'break' | 'notice'

function viewFromHash(): ViewName {
  const h = window.location.hash
  if (h === '#break') return 'break'
  if (h === '#notice') return 'notice'
  return 'settings'
}

// 每个窗口以固定 hash 加载 SPA，hash 选择对应视图。
// hash 加载后不再变化，一次性读取即可（无需 hashchange 监听）。
// 必须在 setup 阶段同步确定视图：若放到 onMounted 再切换，遮罩/提醒窗口
// 会先挂载一次 Settings 并触发它的设置加载、ShowWindow 等副作用。
const view = ref<ViewName>(viewFromHash())

const current = computed(() => {
  switch (view.value) {
    case 'break': return BreakOverlay
    case 'notice': return PreBreakNotice
    default: return Settings
  }
})
</script>

<template>
  <component :is="current" />
</template>
