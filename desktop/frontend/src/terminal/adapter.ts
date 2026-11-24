// Terminal adapter: the ONLY file that imports the emulator library.
// To switch to @xterm/xterm: replace the import and implement createTerminal()
// with xterm's Terminal + FitAddon (API is intentionally the same shape).
import { init, Terminal, FitAddon } from 'ghostty-web'

export interface TermAdapter {
  open(el: HTMLElement): void
  write(data: Uint8Array | string): void
  onData(cb: (data: string) => void): void
  onResize(cb: (cols: number, rows: number) => void): void
  /** Fit to container; emits onResize when the grid changed. */
  fit(): void
  focus(): void
  getSelection(): string
  paste(text: string): void
  readonly cols: number
  readonly rows: number
  dispose(): void
}

let ready: Promise<void> | null = null
/** Loads the (inlined, base64) ghostty WASM once. */
export function initTerminalEngine(): Promise<void> {
  return (ready ??= init())
}

export async function createTerminal(): Promise<TermAdapter> {
  await initTerminalEngine()
  const term = new Terminal({
    fontSize: 13,
    // macOS, then Windows, then Linux, then the generic fallback.
    fontFamily: 'Menlo, Monaco, "SF Mono", "Cascadia Mono", Consolas, "DejaVu Sans Mono", "Ubuntu Mono", monospace',
    cursorBlink: true,
    scrollback: 10000,
    theme: { background: '#1e1e1e', foreground: '#d4d4d4' },
  })
  const fitAddon = new FitAddon()
  term.loadAddon(fitAddon)

  // Cmd/Ctrl-C with a selection copies instead of sending ^C. Paste is left to
  // the native paste event (Edit -> Paste menu / Cmd-V), which ghostty handles.
  term.attachCustomKeyEventHandler((e) => {
    if ((e.metaKey || e.ctrlKey && e.shiftKey) && e.key.toLowerCase() === 'c' && term.getSelection()) {
      void navigator.clipboard.writeText(term.getSelection())
      return true // handled: do not forward to the pty
    }
    return false
  })

  // Mouse wheel. ghostty-web turns the wheel into Up/Down arrow keys on the
  // alternate screen even when the app asked for mouse reports, so a TUI like
  // Claude Code sees prompt-history navigation instead of a scroll. When mouse
  // tracking is on, send real wheel reports (SGR 1006, or legacy X10) instead.
  // Otherwise fall through to ghostty's default (scrollback / arrow keys).
  const dataCbs: ((d: string) => void)[] = []
  let host: HTMLElement | null = null
  let wheelAcc = 0
  term.attachCustomWheelEventHandler((e) => {
    if (!term.hasMouseTracking()) { wheelAcc = 0; return false }
    const rect = host?.getBoundingClientRect()
    const cellH = rect && term.rows ? rect.height / term.rows : 20
    const lines = e.deltaMode === WheelEvent.DOM_DELTA_LINE ? e.deltaY
      : e.deltaMode === WheelEvent.DOM_DELTA_PAGE ? e.deltaY * term.rows
      : e.deltaY / cellH
    wheelAcc += lines
    const n = Math.trunc(wheelAcc)
    if (n === 0) return true
    wheelAcc -= n
    const col = rect ? Math.min(term.cols, Math.max(1, Math.floor((e.clientX - rect.left) / (rect.width / term.cols)) + 1)) : 1
    const row = rect ? Math.min(term.rows, Math.max(1, Math.floor((e.clientY - rect.top) / cellH) + 1)) : 1
    const btn = n < 0 ? 64 : 65 // 64 = wheel up, 65 = wheel down
    const report = term.getMode(1006)
      ? `\x1b[<${btn};${col};${row}M`
      : `\x1b[M${String.fromCharCode(32 + btn, 32 + Math.min(col, 223), 32 + Math.min(row, 223))}`
    const seq = report.repeat(Math.min(Math.abs(n), 10))
    for (const cb of dataCbs) cb(seq)
    return true
  })

  return {
    open: (el) => { host = el; term.open(el); fitAddon.fit(); fitAddon.observeResize() },
    write: (d) => term.write(d),
    onData: (cb) => { dataCbs.push(cb); term.onData(cb) },
    onResize: (cb) => { term.onResize(({ cols, rows }) => cb(cols, rows)) },
    fit: () => fitAddon.fit(),
    focus: () => term.focus(),
    getSelection: () => term.getSelection(),
    paste: (t) => term.paste(t),
    get cols() { return term.cols },
    get rows() { return term.rows },
    dispose: () => { fitAddon.dispose(); term.dispose() },
  }
}
