// Terminal adapter: the ONLY file that imports the emulator library.
//
// xterm.js, not ghostty-web: ghostty-web 0.4.0's WASM core never frees the styled lines it drops from the
// scrollback. A colourful TUI such as Claude Code made its memory grow by ~4 MB per 1000 redraws without
// bound until the machine froze. xterm.js keeps scrollback in a fixed-size ring buffer.
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { createImeFix } from './ime'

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

export async function createTerminal(): Promise<TermAdapter> {
  const term = new Terminal({
    fontSize: 13,
    // macOS, then Windows, then Linux, then the generic fallback.
    fontFamily: 'Menlo, Monaco, "SF Mono", "Cascadia Mono", Consolas, "DejaVu Sans Mono", "Ubuntu Mono", monospace',
    cursorBlink: true,
    scrollback: 5000, // lines, per pane
    allowProposedApi: false,
    theme: { background: '#1e1e1e', foreground: '#d4d4d4' },
  })
  const fitAddon = new FitAddon()
  term.loadAddon(fitAddon)

  const ime = createImeFix(term) // accented-input workaround, see ime.ts

  // Returning false stops xterm handling the key. Cmd/Ctrl-Shift-C with a selection copies instead of sending ^C.
  term.attachCustomKeyEventHandler((e) => {
    if (!ime.allowKey(e)) return false
    if (e.type === 'keydown' && (e.metaKey || (e.ctrlKey && e.shiftKey)) && e.key.toLowerCase() === 'c' && term.hasSelection()) {
      void navigator.clipboard.writeText(term.getSelection())
      return false
    }
    return true
  })

  let ro: ResizeObserver | null = null
  let raf = 0
  const fit = () => {
    try { fitAddon.fit() } catch { /* host not laid out yet */ }
  }

  return {
    open: (el) => {
      term.open(el)
      ime.attach(el)
      fit()
      // Hidden layouts have a 0x0 box; skip those (fit() would collapse the grid) and refit when shown again.
      ro = new ResizeObserver(() => {
        cancelAnimationFrame(raf)
        raf = requestAnimationFrame(() => { if (el.clientWidth > 0 && el.clientHeight > 0) fit() })
      })
      ro.observe(el)
    },
    write: (d) => term.write(d),
    onData: (cb) => { term.onData(cb) },
    onResize: (cb) => { term.onResize(({ cols, rows }) => cb(cols, rows)) },
    fit,
    focus: () => term.focus(),
    getSelection: () => term.getSelection(),
    paste: (t) => term.paste(t),
    get cols() { return term.cols },
    get rows() { return term.rows },
    dispose: () => { ro?.disconnect(); cancelAnimationFrame(raf); fitAddon.dispose(); term.dispose() },
  }
}
