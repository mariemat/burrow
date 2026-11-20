<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createTerminal, type TermAdapter } from '@/terminal/adapter'

const props = defineProps<{ wsUrl: string; active: boolean }>()
const emit = defineEmits<{ exit: [code: number] }>()

const host = ref<HTMLElement | null>(null)
let term: TermAdapter | null = null
let ws: WebSocket | null = null
const enc = new TextEncoder()
let disposed = false

function sendResize(cols: number, rows: number) {
  if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'resize', cols, rows }))
}

onMounted(async () => {
  const t = await createTerminal()
  if (disposed || !host.value) { t.dispose(); return }
  term = t
  t.open(host.value)
  t.onData((d) => { if (ws?.readyState === WebSocket.OPEN) ws.send(enc.encode(d)) })
  t.onResize(sendResize)

  ws = new WebSocket(props.wsUrl)
  ws.binaryType = 'arraybuffer'
  ws.onopen = () => { sendResize(t.cols, t.rows); if (props.active) t.focus() }
  ws.onmessage = (e) => {
    if (typeof e.data === 'string') {
      try { const m = JSON.parse(e.data); if (m.type === 'exit') emit('exit', m.code) } catch { /* ignore */ }
    } else t.write(new Uint8Array(e.data as ArrayBuffer))
  }
})

watch(() => props.active, (a) => { if (a) term?.focus() })

onBeforeUnmount(() => {
  disposed = true
  ws?.close()
  term?.dispose()
})

defineExpose({ focus: () => term?.focus() })
</script>

<template>
  <div ref="host" class="term-host" @click="term?.focus()"></div>
</template>

<style scoped>
.term-host { width: 100%; height: 100%; overflow: hidden; background: #1e1e1e; }
</style>
