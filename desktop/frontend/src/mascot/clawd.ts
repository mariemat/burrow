// The Claude Code pixel mascot ("Clawd"), 13×11 base grid with accessory variants.
// Port of Sources/Burrow/ClaudeMascot.swift; shapes match ~/claude/html-tools/claude-mascot-generator.

export type Expression = 'normal' | 'sleeping' | 'surprised' | 'happy'
type Overlay = [row: number, col: number, art: string[]]
export interface Variant { id: string; name: string; body?: string; keepsEyes?: boolean; overlays?: Overlay[] }

export const CLAWD = '#d77757'
// Canvas spans rows -5...10 and cols -2...14 so accessories fit above/beside the body.
export const R0 = -5, C0 = -2, CW = 17, CH = 16

const PALETTE: Record<string, string> = {
  K: '#1a1a1a', W: '#ffffff', Y: '#f2c94c', R: '#e5484d', B: '#3b82f6', P: '#f472b6', N: '#5b4bc4',
  S: '#a1a1aa', G: '#8e8e93', L: '#3f3f46', F: '#22c55e',
}

export const VARIANTS: Variant[] = [
  { id: 'classic', name: 'Classic' },
  { id: 'blue', name: 'Blue Clawd', body: '#5b8def' },
  { id: 'party', name: 'Party hat', overlays: [[-4, 4, ['..Y..', '..P..', '.PBP.', 'PBPBP']]] },
  { id: 'builder', name: 'Builder', overlays: [[-2, 3, ['YYYYYYY']], [-1, 1, ['YYYYYYYYYYY']]] },
  { id: 'cool', name: 'Cool', keepsEyes: false, overlays: [[2, 3, ['KKKKKKK', 'KKK.KKK']], [2, 4, ['S...S']]] },
  { id: 'royal', name: 'Royal', overlays: [[-3, 3, ['Y..Y..Y', 'YYYYYYY', 'YRYBYRY']]] },
  { id: 'wizard', name: 'Wizard', overlays: [[-5, 4, ['..N..', '..N..', '.NYN.', '.NNN.']], [-1, 1, ['NNNNNNNNNNN']]] },
  { id: 'santa', name: 'Santa', overlays: [[-4, 6, ['RRW']], [-3, 4, ['RRRR.']], [-2, 3, ['RRRRRRR']], [-1, 2, ['WWWWWWWWW']]] },
  { id: 'dj', name: 'DJ', overlays: [[-2, 3, ['LLLLLLL']], [-1, 2, ['L.......L']], [0, 1, ['L.........L']],
    [1, 1, ['R.........R', 'R.........R', 'R.........R']]] },
  { id: 'football', name: 'World Cup', overlays: [[8, 12, ['WKW', 'KWK', 'WKW']]] },
  { id: 'barista', name: 'Coffee break', overlays: [[1, 12, ['.G']], [2, 11, ['G.']], [3, 11, ['WWW', 'WW.']]] },
  { id: 'love', name: 'Love', overlays: [[-4, 4, ['.R.R.', 'RRRRR', '.RRR.']]] },
  { id: 'angel', name: 'Angel', overlays: [[-3, 3, ['.YYYYY.', 'Y.....Y']], [-1, 4, ['YYYYY']]] },
  { id: 'flower', name: 'Flower', overlays: [[-4, 8, ['.W.', 'WYW', '.W.']], [-1, 9, ['F']]] },
  { id: 'chef', name: 'Chef', overlays: [[-5, 3, ['.WW.WW.', 'WWWWWWW', 'WWWWWWW', '.WWWWW.']], [-1, 3, ['SSSSSSS']]] },
  { id: 'pirate', name: 'Pirate', keepsEyes: false,
    overlays: [[-3, 3, ['K..K..K', 'KKKWKKK']], [-1, 1, ['KKKKKKKKKKK']], [1, 6, ['KKKKK']], [2, 3, ['KKK', 'KKK']], [2, 8, ['K', 'K']]] },
  { id: 'mint', name: 'Mint', body: '#9fd8dc' },
]

/** Stable per session: FNV-1a 64-bit over the UTF-8 bytes, same index as the Swift app. */
export function variantFor(sessionId: string): Variant {
  let h = 0xcbf29ce484222325n
  for (const b of new TextEncoder().encode(sessionId)) h = BigInt.asUintN(64, (h ^ BigInt(b)) * 0x100000001b3n)
  return VARIANTS[Number(h % BigInt(VARIANTS.length))]
}

export interface Cell { r: number; c: number; color: string }

export function cells(expression: Expression, v: Variant): Cell[] {
  const g = new Map<string, string | null>()
  const body = v.body ?? CLAWD, dark = PALETTE.K
  const set = (cs: [number, number][], color: string | null) => { for (const [r, c] of cs) g.set(`${r},${c}`, color) }
  for (let r = 0; r <= 6; r++) for (let c = 2; c <= 10; c++) g.set(`${r},${c}`, body)
  for (let r = 5; r <= 6; r++) for (let c = 0; c <= 12; c++) g.set(`${r},${c}`, body)
  for (let r = 7; r <= 10; r++) for (const c of [2, 4, 8, 10]) g.set(`${r},${c}`, body)
  if (v.keepsEyes ?? true) {
    switch (expression) {
      case 'normal': set([[2, 4], [3, 4], [2, 8], [3, 8]], dark); break
      case 'sleeping': set([[3, 3], [3, 4], [3, 5], [3, 7], [3, 8], [3, 9]], dark); break
      case 'surprised':
        set([[1, 4], [1, 5], [2, 5], [1, 8], [1, 9], [2, 9]], PALETTE.W)
        set([[2, 4], [2, 8], [4, 6]], dark); break
      case 'happy':
        set([[5, 0], [5, 1], [5, 11], [5, 12], [6, 0], [6, 1], [6, 11], [6, 12], [0, 2], [0, 5], [0, 6], [0, 7], [0, 10]], null)
        set([[2, 4], [2, 8], [3, 3], [3, 5], [3, 7], [3, 9]], dark); break
    }
  }
  for (const [r0, c0, art] of v.overlays ?? [])
    art.forEach((row, dr) => [...row].forEach((ch, dc) => { if (ch !== '.') g.set(`${r0 + dr},${c0 + dc}`, PALETTE[ch]) }))
  const out: Cell[] = []
  for (const [k, color] of g) if (color) { const [r, c] = k.split(',').map(Number); out.push({ r, c, color }) }
  return out
}
