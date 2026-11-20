<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { useModel } from '@/stores/model'
import { api, on } from '@/composables/useApp'
import type { UIState } from '@/types'
import Sidebar from '@/components/Sidebar.vue'
import SessionLayout from '@/components/SessionLayout.vue'
import Placeholder from '@/components/Placeholder.vue'
import ContextMenu from '@/components/ContextMenu.vue'
import Dialogs from '@/components/Dialogs.vue'

const m = useModel()
const unsubs: Array<() => void> = []

onMounted(async () => {
  // Subscribe first, then pull: events fired before mount are lost, GetState covers them.
  unsubs.push(on<UIState>('state', (s) => m.apply(s)))
  unsubs.push(on<string>('ui:focus', (t) => m.requestFocus(t)))
  unsubs.push(on('ui:new-session', () => (m.dialog = { kind: 'newSession' })))
  unsubs.push(on('ui:rename', () => m.startRename()))
  unsubs.push(on('ui:destroy', () => m.startDestroy(m.state.selectedId)))
  unsubs.push(on('ui:close-session', () => m.closeSession()))
  unsubs.push(on('ui:open-selected', () => m.openSelected()))
  unsubs.push(on('ui:hooks', () => m.showHooks()))
  unsubs.push(on('ui:about', () => (m.dialog = { kind: 'about' })))
  unsubs.push(on('ui:toggle-sidebar', () => (m.sidebar = !m.sidebar)))
  unsubs.push(on<{ title: string; message: string }>('ui:alert', (a) => m.alert(a.title, a.message)))
  await m.refresh()
})
onUnmounted(() => unsubs.forEach((u) => u()))

// Browser-dev fallback for the shortcuts the native menu provides inside the Wails window.
void api
</script>

<template>
  <div class="app">
    <Sidebar v-show="m.sidebar" />
    <main class="main">
      <SessionLayout />
      <Placeholder v-if="!m.state.shownId || !m.shownLayout" class="ph" />
    </main>
    <ContextMenu v-if="m.ctx" />
    <Dialogs />
  </div>
</template>

<style>
.ph { position: absolute; inset: 0; background: var(--bg); z-index: 2; }
</style>
