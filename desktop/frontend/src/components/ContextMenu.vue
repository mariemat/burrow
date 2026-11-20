<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { useModel } from '@/stores/model'

const m = useModel()
const close = () => { m.ctx = null }
const act = (f: (id: string) => void) => { const id = m.ctx!.id; close(); f(id) }
const key = (e: KeyboardEvent) => { if (e.key === 'Escape') close() }
onMounted(() => { window.addEventListener('keydown', key, true); window.addEventListener('blur', close) })
onUnmounted(() => { window.removeEventListener('keydown', key, true); window.removeEventListener('blur', close) })
const row = () => m.rows.find((r) => r.sessionId === m.ctx!.id)
</script>

<template>
  <div class="scrim" @click="close" @contextmenu.prevent="close">
    <div class="cmenu" :style="{ left: Math.min(m.ctx!.x, 9999) + 'px', top: m.ctx!.y + 'px' }" @click.stop>
      <div class="ci" @click="act((id) => m.open(id))">Open</div>
      <div class="ci" @click="act((id) => m.toggleStar(id))">{{ row()?.isStarred ? 'Unstar' : 'Star' }}</div>
      <div class="ci" @click="act((id) => m.startRename(id))">Rename…</div>
      <div v-if="m.owned(m.ctx!.id)" class="ci" @click="act((id) => m.closeSession(id))">Close Session</div>
      <div class="sep"></div>
      <div class="ci destructive" @click="act((id) => m.startDestroy(id))">Destroy Session…</div>
    </div>
  </div>
</template>

<style scoped>
.scrim { position: fixed; inset: 0; z-index: 50; }
.cmenu { position: fixed; background: var(--panel); border: 1px solid var(--border); border-radius: 8px; padding: 4px; min-width: 170px; box-shadow: 0 6px 20px #000a; }
.ci { padding: 5px 10px; border-radius: 4px; }
.ci:hover { background: var(--selected-bg); }
.destructive { color: var(--red); }
.sep { height: 1px; background: var(--border); margin: 4px 0; }
</style>
