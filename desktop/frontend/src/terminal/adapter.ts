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
    fontFamily: 'Menlo, Monaco, "SF Mono", monospace',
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

  return {
    open: (el) => { term.open(el); fitAddon.fit(); fitAddon.observeResize() },
    write: (d) => term.write(d),
    onData: (cb) => { term.onData(cb) },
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
