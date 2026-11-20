<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useModel } from '@/stores/model'
import { api } from '@/composables/useApp'
import { created, MODE_LABEL, short, STATE_LABEL, tilde } from '@/composables/fmt'
import type { Row } from '@/types'

const props = defineProps<{ row: Row; showCwd: boolean; showCreated: boolean }>()
const m = useModel()
const input = ref<HTMLInputElement | null>(null)
const draft = ref('')
let lastClick = 0
let finished = false

const renaming = () => m.renamingId === props.row.sessionId
watch(() => m.renamingId, async (id) => {
  if (id === props.row.sessionId) {
    draft.value = props.row.name; finished = false
    await nextTick(); input.value?.focus(); input.value?.select()
  }
})

function click() {
  const now = Date.now()
  if (now - lastClick < 300) { m.startRename(props.row.sessionId); lastClick = 0; return }
  lastClick = now
  api.select(props.row.sessionId, true)
}
function save() { if (finished) return; finished = true; m.commitRename(props.row.sessionId, draft.value) }
function cancel() { if (finished) return; finished = true; m.renamingId = '' }
</script>

<template>
  <div class="row" :class="{ selected: m.state.selectedId === row.sessionId, past: !row.isLive }" :data-id="row.sessionId"
    @click="click" @contextmenu.prevent="api.select(row.sessionId, false); m.ctx = { x: $event.clientX, y: $event.clientY, id: row.sessionId }">
    <button class="star link nodrag" :class="{ on: row.isStarred }" :title="row.isStarred ? 'Unstar' : 'Star'" @click.stop="m.toggleStar(row.sessionId)">
      {{ row.isStarred ? '★' : '☆' }}
    </button>
    <div class="body">
      <div class="line1">
        <input v-if="renaming()" ref="input" v-model="draft" class="rename" @click.stop @keydown.enter.prevent="save"
          @keydown.esc.prevent.stop="cancel" @blur="cancel" />
        <span v-else class="name" :class="{ bold: m.state.selectedId === row.sessionId }">{{ row.name }}</span>
        <span v-if="m.owned(row.sessionId)" class="owned" title="Open in Burrow">&#9679;</span>
        <span class="age">{{ short(row.lastActivity || row.started) }}</span>
      </div>
      <div class="line2">
        <span v-if="row.isLive || row.state !== 'idle'" class="badge" :style="{ color: (STATE_LABEL[row.state] || STATE_LABEL.idle).color }">
          {{ (STATE_LABEL[row.state] || STATE_LABEL.idle).text }}</span>
        <span v-if="row.permissionMode && MODE_LABEL[row.permissionMode]" class="badge mode" :style="{ color: MODE_LABEL[row.permissionMode].color }">
          {{ MODE_LABEL[row.permissionMode].text }}</span>
        <span v-if="showCwd && row.cwd" class="cwd">{{ tilde(row.cwd) }}</span>
        <span v-if="showCreated && row.created" class="cwd">{{ created(row.created) }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.row { display: flex; gap: 4px; padding: 5px 8px 5px 4px; border-radius: 6px; border: 1px solid transparent; margin: 1px 6px; }
.row:hover { background: var(--hover); }
.row.selected { background: var(--selected-bg); border-color: var(--selected-border); }
.row.past { opacity: .62; }
/* as in the Swift app: starred yellow, unstarred dim gray */
.star { font-size: 14px; line-height: 16px; color: var(--gray); opacity: 0.5; }
.star.on { color: #ffd60a; opacity: 1; }
.body { min-width: 0; flex: 1; }
.line1 { display: flex; align-items: baseline; gap: 6px; }
.name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.name.bold { font-weight: 600; }
.rename { flex: 1; min-width: 0; padding: 1px 4px; }
.owned { color: var(--green); font-size: 7px; }
.age { color: var(--muted); font-size: 11px; }
.line2 { display: flex; gap: 6px; font-size: 11px; color: var(--muted); overflow: hidden; white-space: nowrap; }
.badge { font-weight: 500; }
.badge.mode { opacity: .85; }
.cwd { overflow: hidden; text-overflow: ellipsis; }
</style>
