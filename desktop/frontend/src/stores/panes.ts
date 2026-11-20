import { defineStore } from 'pinia'
import { ref } from 'vue'
import { newTerminal, closeTerminal } from '@/composables/useApp'

export interface Pane { id: string; wsUrl: string; title: string }

export const usePanes = defineStore('panes', () => {
  const panes = ref<Pane[]>([])
  const activeId = ref<string | null>(null)
  const error = ref('')

  async function add() {
    try {
      const t = await newTerminal()
      panes.value.push({ id: t.id, wsUrl: t.wsUrl, title: 'shell ' + t.id.replace('pane-', '') })
      activeId.value = t.id
    } catch (e) { error.value = String(e) }
  }
  function remove(id: string) {
    panes.value = panes.value.filter((p) => p.id !== id)
    if (activeId.value === id) activeId.value = panes.value.at(-1)?.id ?? null
  }
  async function closeActive() {
    if (activeId.value) { const id = activeId.value; await closeTerminal(id).catch(() => {}); remove(id) }
  }
  return { panes, activeId, error, add, remove, closeActive }
})
