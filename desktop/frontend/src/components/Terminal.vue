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

  connect(t)
  document.addEventListener('visibilitychange', onVisible)
})

// The pty keeps running in the Go process when the link to the webview drops (sleep/resume, a display change, a
// WebView2 reset). The server replays what was missed to the next client that attaches, so reconnect instead of
// leaving the pane dead. Not after the process exited (exit message / normal close), nor when another client
// took the pane over (1008), nor after dispose.
let exited = false
let attempts = 0
let retry: ReturnType<typeof setTimeout> | undefined
const MAX_ATTEMPTS = 30

function connect(t: TermAdapter) {
  clearTimeout(retry)
  const sock = new WebSocket(props.wsUrl)
  sock.binaryType = 'arraybuffer'
  ws = sock
  sock.onopen = () => { attempts = 0; sendResize(t.cols, t.rows); if (props.active) t.focus() }
  sock.onmessage = (e) => {
    if (typeof e.data === 'string') {
      try { const m = JSON.parse(e.data); if (m.type === 'exit') { exited = true; emit('exit', m.code) } } catch { /* ignore */ }
    } else t.write(new Uint8Array(e.data as ArrayBuffer))
  }
  sock.onclose = (e) => {
    if (ws !== sock) return
    ws = null
    if (disposed || exited || e.code === 1000 || e.code === 1008 || attempts >= MAX_ATTEMPTS) return
    retry = setTimeout(() => { if (!disposed && term) connect(term) }, Math.min(250 * 2 ** attempts++, 5000))
  }
}

// Back on screen after a sleep: do not wait for the next backoff tick.
function onVisible() {
  if (document.visibilityState !== 'visible' || disposed || exited || !term) return
  if (ws && ws.readyState <= WebSocket.OPEN) return
  attempts = 0
  connect(term)
}

watch(() => props.active, (a) => { if (a) term?.focus() })

onBeforeUnmount(() => {
  disposed = true
  host.value?.removeEventListener('paste', onPaste, true)
  document.removeEventListener('visibilitychange', onVisible)
  clearTimeout(retry)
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
