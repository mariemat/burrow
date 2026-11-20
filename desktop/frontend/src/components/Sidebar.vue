<script setup lang="ts">
import { ref, watch } from 'vue'
import { useModel } from '@/stores/model'
import { api } from '@/composables/useApp'
import { tilde } from '@/composables/fmt'
import RowView from './RowView.vue'

const m = useModel()
const text = ref('')
const search = ref<HTMLInputElement | null>(null)
const list = ref<HTMLElement | null>(null)
const viewMenu = ref(false)

watch(() => m.state.query.search, (s) => { if (document.activeElement !== search.value) text.value = s }, { immediate: true })
watch(() => m.focusReq.n, () => {
  if (m.focusReq.target === 'search') { search.value?.focus(); search.value?.select() }
  else if (m.focusReq.target === 'list') list.value?.focus()
})

function nav(e: KeyboardEvent): boolean {
  if (e.key === 'ArrowDown') api.moveSelection(1)
  else if (e.key === 'ArrowUp') api.moveSelection(-1)
  else if (e.key === 'Enter') m.openSelected()
  else return false
  e.preventDefault(); return true
}
function searchKey(e: KeyboardEvent) {
  if (nav(e)) return
  if (e.key === 'Escape') {
    e.preventDefault()
    if (text.value) { text.value = ''; api.setSearch('') } else m.requestFocus('terminal')
  }
}
function listKey(e: KeyboardEvent) {
  if (nav(e)) return
  if (e.key === 'Escape') { e.preventDefault(); m.requestFocus('terminal') }
}

const scopes = [['live', 'Live'], ['history', 'History'], ['all', 'All']] as const
const sorts = [['name', 'Name A to Z'], ['createdNewest', 'Created, newest first'], ['createdOldest', 'Created, oldest first'], ['lastActivity', 'Last activity']]
const filters = [['all', 'All sessions'], ['starred', 'Starred'], ['working', 'Working'], ['needsApproval', 'Needs approval'], ['done', 'Done']]
const filterLabel = () => filters.find((f) => f[0] === m.state.query.filter)?.[1] ?? ''
</script>

<template>
  <aside class="sidebar" @click="viewMenu = false">
    <div class="head drag">
      <span class="title">Sessions</span>
      <button class="nodrag" title="New Session (Cmd-N)" @click.stop="m.dialog = { kind: 'newSession' }">+ New</button>
    </div>
    <div class="scope nodrag">
      <button v-for="s in scopes" :key="s[0]" :class="{ on: m.state.query.scope === s[0] }" @click="api.setScope(s[0])">{{ s[1] }}</button>
    </div>
    <div class="searchrow nodrag">
      <input ref="search" v-model="text" type="search" placeholder="Search sessions" class="grow" @input="api.setSearch(text)" @keydown="searchKey" />
      <div class="pop">
        <button title="View options" @click.stop="viewMenu = !viewMenu">&#8942;</button>
        <div v-if="viewMenu" class="menu" @click.stop>
          <div class="mh">Sort by</div>
          <div v-for="s in sorts" :key="s[0]" class="mi" @click="api.setSort(s[0])">{{ m.state.query.sort === s[0] ? '✓' : '' }}<span>{{ s[1] }}</span></div>
          <div class="mh">Show</div>
          <div v-for="f in filters" :key="f[0]" class="mi" @click="api.setFilter(f[0])">{{ m.state.query.filter === f[0] ? '✓' : '' }}<span>{{ f[1] }}</span></div>
          <div class="sep"></div>
          <div class="mi" @click="api.setGroupByCwd(!m.state.query.groupByCwd)">{{ m.state.query.groupByCwd ? '✓' : '' }}<span>Group by directory</span></div>
          <div class="mi" @click="api.setNeedsMeFirst(!m.state.query.needsMeFirst)">{{ m.state.query.needsMeFirst ? '✓' : '' }}<span>Needs me first</span></div>
        </div>
      </div>
    </div>
    <div v-if="m.state.query.filter !== 'all'" class="capsule nodrag">
      {{ filterLabel() }} <button class="link" title="Clear filter" @click="api.setFilter('all')">&#10005;</button>
    </div>
    <div ref="list" class="list" tabindex="0" @keydown="listKey">
      <div v-if="!m.state.loaded" class="center"><div class="spinner"></div><span class="muted">Loading sessions…</span></div>
      <div v-else-if="!m.rows.length" class="center muted">{{ m.state.query.search || m.state.query.filter !== 'all' ? 'No matches' : 'No sessions' }}</div>
      <template v-else>
        <section v-for="s in m.state.sections" :key="s.id">
          <div v-if="s.kind !== 'flat'" class="sechead">
            <span>{{ s.kind === 'starred' ? '★' : '▸' }}</span>
            <span class="st">{{ s.kind === 'cwd' ? (tilde(s.key) || '(unknown)') : s.title }}</span>
            <span class="count">{{ s.rows.length }}</span>
          </div>
          <RowView v-for="r in s.rows" :key="r.sessionId" :row="r" :show-cwd="!m.state.query.groupByCwd || s.kind === 'starred'"
            :show-created="m.state.query.sort !== 'name'" />
        </section>
      </template>
    </div>
    <div v-if="m.state.status" class="status">{{ m.state.status }}</div>
  </aside>
</template>

<style scoped>
.sidebar { width: 300px; flex: none; background: var(--sidebar); border-right: 1px solid var(--border); display: flex; flex-direction: column; min-height: 0; }
.head { display: flex; align-items: center; justify-content: space-between; padding: 10px 10px 6px 12px; min-height: 36px; }
.title { font-weight: 600; font-size: 12px; text-transform: uppercase; letter-spacing: .05em; color: var(--muted); }
.scope { display: flex; margin: 2px 10px 8px; border: 1px solid var(--border); border-radius: 6px; overflow: hidden; }
.scope button { flex: 1; border: none; border-radius: 0; background: transparent; padding: 4px 0; }
.scope button.on { background: var(--selected-bg); box-shadow: inset 0 0 0 1px var(--selected-border); }
.searchrow { display: flex; gap: 6px; margin: 0 10px 6px; }
.grow { flex: 1; min-width: 0; }
.pop { position: relative; }
.menu { position: absolute; right: 0; top: 30px; z-index: 20; background: var(--panel); border: 1px solid var(--border); border-radius: 8px; padding: 4px; width: 220px; box-shadow: 0 6px 20px #0008; }
.mh { font-size: 10px; text-transform: uppercase; color: var(--muted); padding: 6px 8px 2px; }
.mi { display: flex; gap: 6px; padding: 4px 8px; border-radius: 4px; }
.mi:hover { background: var(--selected-bg); }
.mi::before { content: ''; }
.mi > span { margin-left: 4px; }
.sep { height: 1px; background: var(--border); margin: 4px 0; }
.capsule { margin: 0 10px 6px; align-self: flex-start; background: var(--selected-bg); border: 1px solid var(--selected-border); border-radius: 12px; padding: 1px 4px 1px 10px; font-size: 11px; }
.list { flex: 1; overflow-y: auto; outline: none; padding-bottom: 8px; }
.center { display: flex; align-items: center; justify-content: center; gap: 8px; padding: 30px 10px; }
.sechead { display: flex; gap: 6px; align-items: center; padding: 8px 12px 2px; font-size: 11px; color: var(--muted); }
.st { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 600; }
.count { background: var(--hover); border-radius: 8px; padding: 0 6px; }
.status { padding: 6px 12px; border-top: 1px solid var(--border); color: var(--muted); font-size: 11px; }
</style>
