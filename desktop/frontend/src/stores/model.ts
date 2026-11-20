import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { api } from '@/composables/useApp'
import type { Dialog, OpenResult, Row, UIState } from '@/types'

const empty = (): UIState => ({
  loaded: false, query: { scope: 'live', filter: 'all', sort: 'lastActivity', search: '', groupByCwd: false, needsMeFirst: false },
  sections: [], selectedId: '', shownId: '', owned: [], layouts: {}, starredCount: 0, status: '', hooksInstalled: false,
  permissionMode: 'auto', dontAskImport: false,
})

export const useModel = defineStore('model', () => {
  const state = ref<UIState>(empty())
  const dialog = ref<Dialog | null>(null)
  const ctx = ref<{ x: number; y: number; id: string } | null>(null)
  const renamingId = ref('')
  const sidebar = ref(true)
  /** bumped to ask a component to focus: 'terminal' | 'search' | 'list' */
  const focusReq = ref({ target: '', n: 0 })

  const rows = computed(() => state.value.sections.flatMap((s) => s.rows))
  const selected = computed(() => rows.value.find((r) => r.sessionId === state.value.selectedId))
  const shownLayout = computed(() => state.value.layouts[state.value.shownId])
  const owned = (id: string) => state.value.owned.includes(id)

  function apply(s: UIState) {
    if (!s) return
    s.sections ??= []; s.owned ??= []; s.layouts ??= {}
    for (const sec of s.sections) sec.rows ??= []
    for (const l of Object.values(s.layouts)) { l.panes ??= []; l.dividers ??= [] }
    state.value = s
  }
  const refresh = async () => apply(await api.getState())
  const requestFocus = (target: string) => { focusReq.value = { target, n: focusReq.value.n + 1 } }
  const alert = (title: string, message: string) => { dialog.value = { kind: 'alert', title, message } }
  const fail = (e: unknown) => alert('Error', String((e as Error)?.message ?? e))

  async function open(id: string) {
    try { handleOpen(id, await api.open(id)) } catch (e) { fail(e) }
  }
  function handleOpen(id: string, r: OpenResult) {
    if (r.action === 'confirmImport') dialog.value = { kind: 'import', result: r }
    else if (r.action === 'cwdMissing') dialog.value = { kind: 'cwdMissing', id, name: r.name ?? '', cwd: r.cwd ?? '' }
    else if (r.action === 'started' || r.action === 'shown' || r.action === 'importing') requestFocus('terminal')
  }
  async function openSelected() { if (state.value.selectedId) await open(state.value.selectedId) }
  async function newSessionIn(cwd: string) {
    dialog.value = null
    try { await api.newSession(cwd); requestFocus('terminal') } catch (e) { fail(e) }
  }
  async function startDestroy(id: string) {
    if (!id) return
    try { dialog.value = { kind: 'destroy', plan: await api.planDestroy(id) } } catch (e) { fail(e) }
  }
  async function confirmDestroy(id: string, keep: boolean) {
    dialog.value = null
    try { await api.destroy(id, keep) } catch (e) { fail(e) }
  }
  async function commitRename(id: string, name: string) {
    renamingId.value = ''
    const row = rows.value.find((r) => r.sessionId === id)
    if (!row || !name.trim() || name.trim() === row.name) return
    try { await api.rename(id, name.trim()) } catch (e) { fail(e) }
  }
  function startRename(id = state.value.selectedId) { if (id) { ctx.value = null; renamingId.value = id } }
  async function toggleStar(id = state.value.selectedId) { if (id) try { await api.toggleStar(id) } catch (e) { fail(e) } }
  async function closeSession(id = state.value.selectedId) { if (id) try { await api.closeSession(id) } catch (e) { fail(e) } }
  async function showHooks() { dialog.value = { kind: 'hooks' } }

  return { state, dialog, ctx, renamingId, sidebar, focusReq, rows, selected, shownLayout, owned, apply, refresh, requestFocus,
    alert, fail, open, handleOpen, openSelected, newSessionIn, startDestroy, confirmDestroy, commitRename, startRename,
    toggleStar, closeSession, showHooks }
})

export type { Row }
