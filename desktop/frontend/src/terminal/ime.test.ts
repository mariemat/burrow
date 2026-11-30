// @vitest-environment jsdom
//
// Accented input on WebKitGTK + ibus, French AZERTY. Runs the REAL xterm.js in jsdom and replays the DOM event
// sequences captured from Burrow on Ubuntu 24.04 (webkit2gtk 2.52.6, ibus 1.5.29, Wayland):
//
//   single key é è à ù ç : keydown(229) → beforeinput(insertFromComposition) → input → compositionend   (no compositionstart)
//   dead key ^ or ¨ + x   : keydown(229) → compositionstart → compositionupdate(mark) → beforeinput(insertCompositionText) → input
//                           keydown(229, composing) → beforeinput(deleteCompositionText) → beforeinput(insertFromComposition)
//                           → input → compositionend
//   plain key             : keydown (xterm sends the char and cancels it; capitals go through keypress instead);
//                           space and Shift+letter also fire beforeinput/input(insertText)
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { Terminal } from '@xterm/xterm'
import { createImeFix } from './ime'

// jsdom has no matchMedia; xterm uses it to watch the device pixel ratio.
window.matchMedia ??= ((query: string) => ({
  matches: false, media: query, onchange: null,
  addListener() {}, removeListener() {}, addEventListener() {}, removeEventListener() {}, dispatchEvent: () => false,
})) as unknown as typeof window.matchMedia

const tick = () =>new Promise<void>((r) => setTimeout(r, 5))

const MARK = { '^': '̂', '¨': '̈' } as const
type Mark = keyof typeof MARK
const compose = (mark: Mark, base: string) => (base + MARK[mark]).normalize('NFC')

const DIRECT = ['é', 'è', 'à', 'ù', 'ç', 'É', 'È', 'À', 'Ù', 'Ç']
const VOWELS = 'aeiouyAEIOUY'

/** Every character that can be typed with one dead key, mapped back to (mark, base). */
const DEAD_COMBOS = new Map<string, [Mark, string]>()
for (const mark of Object.keys(MARK) as Mark[]) {
  for (const base of VOWELS) {
    const c = compose(mark, base)
    if (c.length === 1) DEAD_COMBOS.set(c, [mark, base])
  }
}

interface Rig { term: Terminal; host: HTMLElement; ta: HTMLTextAreaElement; out: string[]; press(s: string): Promise<void> }

function makeRig(withFix: boolean): Rig {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const term = new Terminal()
  const ime = createImeFix(term)
  if (withFix) term.attachCustomKeyEventHandler((e) => ime.allowKey(e))
  term.open(host)
  if (withFix) ime.attach(host)
  const ta = term.textarea!
  const out: string[] = []
  term.onData((d) => out.push(d))

  const fire = (type: string, init: KeyboardEventInit | InputEventInit | CompositionEventInit, ctor: new (type: string, init?: EventInit) => Event = KeyboardEvent) =>
    ta.dispatchEvent(new ctor(type, { bubbles: true, cancelable: true, ...init }))
  const key = (type: string, k: string, keyCode: number, extra: KeyboardEventInit = {}) =>
    fire(type, { key: k, keyCode, ...extra }, KeyboardEvent)
  const input = (type: 'beforeinput' | 'input', inputType: string, data: string | null, isComposing: boolean) =>
    fire(type, { inputType, data, isComposing, composed: true } as InputEventInit, InputEvent)
  const comp = (type: string, data: string) => fire(type, { data }, CompositionEvent)

  /** What the browser does to the textarea between beforeinput and input. */
  const insert = (inputType: string, data: string, isComposing: boolean) => {
    input('beforeinput', inputType, data, isComposing)
    ta.value += data
    input('input', inputType, data, isComposing)
  }

  /** é è à ù ç: composition with no compositionstart. */
  const direct = async (ch: string) => {
    key('keydown', 'Unidentified', 229)
    insert('insertFromComposition', ch, true)
    comp('compositionend', ch)
    key('keyup', ch, 0)
    await tick()
  }

  /** ^ or ¨ then a vowel: a real composition. */
  const dead = async (mark: Mark, base: string) => {
    key('keydown', 'Unidentified', 229)
    comp('compositionstart', '')
    comp('compositionupdate', mark)
    insert('insertCompositionText', mark, true)
    key('keyup', 'Dead', 0)
    await tick()
    key('keydown', 'Unidentified', 229, { isComposing: true } as KeyboardEventInit)
    input('beforeinput', 'deleteCompositionText', null, true)
    ta.value = ta.value.slice(0, -mark.length)
    input('input', 'deleteCompositionText', null, true)
    insert('insertFromComposition', compose(mark, base), true)
    comp('compositionend', compose(mark, base))
    key('keyup', base, base.toUpperCase().charCodeAt(0))
    await tick()
  }

  const plain = async (ch: string) => {
    if (ch === '\n') {
      key('keydown', 'Enter', 13)
      key('keyup', 'Enter', 13)
    } else {
      const upper = ch !== ch.toLowerCase()
      // Punctuation keys are 'OEM' keys (222 for the apostrophe in the capture), never their ASCII code: 39 would be ArrowRight.
      const code = /[a-z0-9]/i.test(ch) ? ch.toUpperCase().charCodeAt(0) : ch === ' ' ? 32 : 222
      // A browser fires keypress only if keydown was not cancelled; xterm cancels it when it already sent the key.
      const sendKeypress = key('keydown', ch, ch === ' ' ? 32 : code, { shiftKey: upper })
      if (sendKeypress) fire('keypress', { key: ch, keyCode: ch.charCodeAt(0), charCode: ch.charCodeAt(0) }, KeyboardEvent)
      if (ch === ' ' || upper) insert('insertText', ch, false) // seen in the capture for space and Shift+letter
      key('keyup', ch, code)
    }
    await tick()
  }

  return {
    term, host, ta, out,
    async press(s) {
      for (const ch of s) {
        if (DIRECT.includes(ch)) await direct(ch)
        else if (DEAD_COMBOS.has(ch)) await dead(...DEAD_COMBOS.get(ch)!)
        else await plain(ch)
      }
    },
  }
}

let rig: Rig
afterEach(() => { rig?.term.dispose(); rig?.host.remove() })

describe('with the fix', () => {
  beforeEach(() => { rig = makeRig(true) })

  describe('single accented keys (no compositionstart)', () => {
    it.each(DIRECT)('%s is sent exactly once', async (ch) => {
      await rig.press(ch)
      expect(rig.out).toEqual([ch])
    })

    it('the same key repeated gives no extra characters', async () => {
      await rig.press('éééé')
      expect(rig.out.join('')).toBe('éééé')
    })

    it('é then è then à then ù then ç, in a row', async () => {
      await rig.press('éèàùç')
      expect(rig.out.join('')).toBe('éèàùç')
    })

    it('typed back to back in one burst, without waiting between keys', async () => {
      const keys: Promise<void>[] = []
      for (const ch of 'éàéààé') keys.push(rig.press(ch))
      await Promise.all(keys)
      expect(rig.out.join('')).toBe('éàéààé')
    })
  })

  describe('dead keys: ^ and ¨ followed by a vowel', () => {
    it.each([...DEAD_COMBOS.keys()])('%s is sent exactly once', async (ch) => {
      await rig.press(ch)
      expect(rig.out).toEqual([ch])
    })

    it('covers every circumflex and diaeresis letter on the keyboard', () => {
      expect([...DEAD_COMBOS.keys()].sort().join('')).toBe('ÄËÏÖÜŸÂÊÎÔÛŶäëïöüÿâêîôûŷ'.split('').sort().join(''))
    })

    it('two dead-key letters in a row', async () => {
      await rig.press('êëâä')
      expect(rig.out.join('')).toBe('êëâä')
    })
  })

  describe('mixed with ordinary typing', () => {
    it.each([
      'problèmes',
      "j'ai été comblé à Noël",
      'même forêt où ça',
      'Noël même',
      'À bientôt, ça va très bien',
      'é à è ù ç',
      'à à à à àà à à ààà',
      'été\n',
      'Français: ÉÈÀÙÇ ÂÊÎÔÛ ÄËÏÖÜ',
    ])('%j', async (text) => {
      await rig.press(text)
      expect(rig.out.join('')).toBe(text.replace(/\n/g, '\r'))
    })

    it('every accented letter of the French alphabet, one by one, between letters', async () => {
      const all = [...DIRECT, ...DEAD_COMBOS.keys()]
      const text = all.map((c) => `a${c}b`).join(' ')
      await rig.press(text)
      expect(rig.out.join('')).toBe(text)
    })
  })

  describe('hidden textarea', () => {
    it('does not keep stale text after single accented keys', async () => {
      await rig.press('éàèùç')
      expect(rig.ta.value).toBe('')
    })

    it('does not keep stale text after plain text and spaces', async () => {
      await rig.press('a b Z')
      expect(rig.ta.value).toBe('')
    })
  })
})

describe('without the fix (documents the bug the fix is for)', () => {
  beforeEach(() => { rig = makeRig(false) })

  it('stock xterm.js mangles single accented keys', async () => {
    await rig.press('éée')
    expect(rig.out.join('')).not.toBe('éée')
  })
})
