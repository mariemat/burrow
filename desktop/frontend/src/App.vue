<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { usePanes } from '@/stores/panes'
import { onMenu, onPaneExit } from '@/composables/useApp'
import Terminal from '@/components/Terminal.vue'

const panes = usePanes()
const unsubs: Array<() => void> = []

onMounted(() => {
  unsubs.push(onMenu('menu:new-pane', () => panes.add()))
  unsubs.push(onMenu('menu:close-pane', () => panes.closeActive()))
  unsubs.push(onPaneExit((id) => panes.remove(id)))
  panes.add()
})
onUnmounted(() => unsubs.forEach((u) => u()))
</script>

<template>
  <div class="layout">
    <aside class="sidebar">
      <h3>Sessions</h3>
      <div v-for="p in panes.panes" :key="p.id" class="item" :class="{ selected: p.id === panes.activeId }"
        @click="panes.activeId = p.id">{{ p.title }}</div>
      <div v-if="panes.error" class="err">{{ panes.error }}</div>
    </aside>
    <main class="main">
      <div v-for="p in panes.panes" v-show="p.id === panes.activeId" :key="p.id" class="pane">
        <Terminal :ws-url="p.wsUrl" :active="p.id === panes.activeId" />
      </div>
    </main>
  </div>
</template>

<style>
.err { color: #f87171; margin-top: 8px; }
</style>
