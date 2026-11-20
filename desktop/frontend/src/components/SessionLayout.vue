<script setup lang="ts">
import { ref, watch } from 'vue'
import { useModel } from '@/stores/model'
import { api } from '@/composables/useApp'
import Terminal from './Terminal.vue'
import type { DividerDTO, LayoutDTO } from '@/types'

const m = useModel()
const root = ref<HTMLElement | null>(null)
const terms = new Map<string, InstanceType<typeof Terminal>>()
const pct = (v: number) => `${(v * 100).toFixed(4)}%`

function visible(l: LayoutDTO) { return l.sessionId === m.state.shownId }
function setTerm(id: string, el: unknown) { if (el) terms.set(id, el as InstanceType<typeof Terminal>); else terms.delete(id) }

function focusFocused() {
  const l = m.shownLayout
  if (l) setTimeout(() => terms.get(l.focused)?.focus(), 0)
}
watch(() => m.focusReq.n, () => { if (m.focusReq.target === 'terminal') focusFocused() })
watch(() => `${m.state.shownId}|${m.shownLayout?.focused ?? ''}`, () => focusFocused())

function dividerStyle(d: DividerDTO) {
  const t = 6
  if (d.sideBySide) return { left: `calc(${pct(d.x + d.w * d.ratio)} - ${t / 2}px)`, top: pct(d.y), height: pct(d.h), width: t + 'px', cursor: 'col-resize' }
  return { left: pct(d.x), top: `calc(${pct(d.y + d.h * d.ratio)} - ${t / 2}px)`, width: pct(d.w), height: t + 'px', cursor: 'row-resize' }
}
function drag(l: LayoutDTO, d: DividerDTO, e: MouseEvent) {
  const box = root.value!.getBoundingClientRect()
  let raf = 0
  const move = (ev: MouseEvent) => {
    cancelAnimationFrame(raf)
    raf = requestAnimationFrame(() => {
      const r = d.sideBySide ? ((ev.clientX - box.left) / box.width - d.x) / d.w : ((ev.clientY - box.top) / box.height - d.y) / d.h
      api.setRatio(l.sessionId, d.node, Math.min(0.9, Math.max(0.1, r)))
    })
  }
  const up = () => { window.removeEventListener('mousemove', move); window.removeEventListener('mouseup', up) }
  window.addEventListener('mousemove', move); window.addEventListener('mouseup', up)
  e.preventDefault()
}
</script>

<template>
  <div ref="root" class="layouts">
    <div v-for="l in Object.values(m.state.layouts)" :key="l.sessionId" class="layout" :class="{ hidden: !visible(l) }">
      <div v-for="p in l.panes" :key="p.id" class="pane" :class="{ focused: l.panes.length > 1 && p.id === l.focused }"
        :style="{ left: pct(p.x), top: pct(p.y), width: pct(p.w), height: pct(p.h) }" @mousedown="api.focusPane(l.sessionId, p.id)">
        <Terminal :ref="(el) => setTerm(p.id, el)" :ws-url="p.wsUrl" :active="visible(l) && p.id === l.focused" />
      </div>
      <div v-for="d in l.dividers" :key="d.node" class="divider" :style="dividerStyle(d)" @mousedown="drag(l, d, $event)"></div>
    </div>
  </div>
</template>

<style scoped>
.layouts, .layout { position: absolute; inset: 0; }
.layout.hidden { visibility: hidden; pointer-events: none; }
.pane { position: absolute; padding: 3px; }
.pane :deep(.term-host) { border-radius: 4px; }
.pane.focused { box-shadow: inset 0 0 0 1px var(--selected-border); }
.divider { position: absolute; z-index: 5; background: transparent; }
.divider:hover { background: var(--selected-border); opacity: .5; }
</style>
