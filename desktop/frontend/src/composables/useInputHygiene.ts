const ATTRS: Record<string, string> = { autocomplete: 'off', autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false' }
const TEXT = new Set(['text', 'search', 'email', 'url', 'tel', 'password', ''])

function stamp(el: Element) {
  if (el instanceof HTMLTextAreaElement || (el instanceof HTMLInputElement && TEXT.has(el.type))) {
    for (const [k, v] of Object.entries(ATTRS)) el.setAttribute(k, v)
  }
}

/** Stamp autocorrect/spellcheck-off attrs on every text input as it appears. */
export function installInputHygiene() {
  document.querySelectorAll('input,textarea').forEach(stamp)
  new MutationObserver((muts) => {
    for (const m of muts) m.addedNodes.forEach((n) => {
      if (n instanceof Element) { stamp(n); n.querySelectorAll('input,textarea').forEach(stamp) }
    })
  }).observe(document.body, { childList: true, subtree: true })
}
