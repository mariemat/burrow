// Accented-input workaround for xterm.js on WebKitGTK + ibus (French AZERTY é è à ù ç, and dead keys ^ ¨ + vowel).
//
// For the single keys é è à ù ç, WebKitGTK sends keydown(keyCode 229) + beforeinput(insertFromComposition) + input +
// compositionend, with NO compositionstart. xterm's CompositionHelper then reads the hidden textarea from a stale
// start offset and sends accumulated text again ("é", "éé", " éé é"...). We forward such a character ourselves and
// keep xterm from seeing the orphan compositionend / keyCode 229.
//
// Real compositions (dead key + vowel) do send compositionstart, and are left entirely to xterm.
import type { Terminal } from '@xterm/xterm'

export interface ImeFix {
  /** Install the DOM listeners on the terminal host element (call after term.open). */
  attach(host: HTMLElement): void
  /** For term.attachCustomKeyEventHandler: false means xterm must ignore this key event. */
  allowKey(e: KeyboardEvent): boolean
}

export function createImeFix(term: Pick<Terminal, 'input' | 'textarea'>): ImeFix {
  let composing = false

  return {
    allowKey: (e) => !(e.type === 'keydown' && e.keyCode === 229 && !composing),

    attach(host) {
      const ta = term.textarea
      // Capture phase on the host: runs before xterm's own listeners on the textarea.
      host.addEventListener('compositionstart', () => { composing = true }, true)
      host.addEventListener('compositionend', (e) => {
        if (!composing) {
          // Orphan composition (single accented key): hide it from xterm, and drop the text it left in the textarea.
          e.stopPropagation()
          if (ta) setTimeout(() => { if (!composing) ta.value = '' }, 0)
        }
        composing = false
      }, true)
      host.addEventListener('beforeinput', (e) => {
        const ie = e as InputEvent
        if (!composing && ie.inputType === 'insertFromComposition' && ie.data) term.input(ie.data, true)
      }, true)
      // Keep the hidden textarea from accumulating stale text. Only after plain text input: after a composition
      // xterm reads the result from the textarea in a setTimeout queued after this event, so clearing here
      // would erase it (dead key + e => ë was lost).
      host.addEventListener('input', (e) => {
        if (ta && !composing && (e as InputEvent).inputType === 'insertText') setTimeout(() => { if (!composing) ta.value = '' }, 0)
      }, true)
    },
  }
}
