<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { createTerminal, type TermAdapter } from '@/terminal/adapter'
import { SavePastedImage } from '@wailsjs/go/main/App'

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

const IMAGE_EXT: Record<string, string> = { 'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp' }

// Pasting an image: the terminal emulator only understands text, so an image on the clipboard would be
// dropped. Save it to a temp file and paste its path instead; Claude Code attaches image paths as images.
async function onPaste(e: ClipboardEvent) {
  const cd = e.clipboardData
  if (!cd || cd.getData('text/plain')) return // text (or text + image): normal paste
  const file = Array.from(cd.items).find((i) => i.kind === 'file' && i.type.startsWith('image/'))?.getAsFile()
  if (!file) return
  e.preventDefault()
  e.stopPropagation()
  try {
    const dataUrl = await new Promise<string>((resolve, reject) => {
      const r = new FileReader()
      r.onload = () => resolve(r.result as string)
      r.onerror = () => reject(r.error)
      r.readAsDataURL(file)
    })
    const path = await SavePastedImage(dataUrl.slice(dataUrl.indexOf(',') + 1), IMAGE_EXT[file.type] ?? 'png')
    term?.paste(path + ' ')
  } catch (err) {
    console.error('image paste failed', err)
  }
}

onMounted(async () => {
  const t = await createTerminal()
  if (disposed || !host.value) { t.dispose(); return }
  term = t
  t.open(host.value)
  host.value.addEventListener('paste', onPaste, true)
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
  host.value?.removeEventListener('paste', onPaste, true)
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
