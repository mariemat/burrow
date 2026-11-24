// Plain-JSON shapes of the Go model snapshot (internal/model.UIState). Slices are always non-null.
export type SessionState = 'working' | 'needsApproval' | 'done' | 'idle' | string

export interface Row {
  sessionId: string
  name: string
  cwd?: string
  state: SessionState
  isLive: boolean
  isStarred: boolean
  pid?: number
  created?: string
  lastActivity?: string
  started?: string
  permissionMode?: string
  waitingFor?: string
}
export interface Section { kind: 'starred' | 'cwd' | 'flat' | string; key: string; id: string; title: string; rows: Row[] }
export interface Query {
  scope: 'live' | 'history' | 'all'
  filter: string
  sort: string
  search: string
  groupByCwd: boolean
  needsMeFirst: boolean
}
export interface PaneDTO { id: string; kind: 'claude' | 'shell'; cwd: string; wsUrl: string; x: number; y: number; w: number; h: number }
export interface DividerDTO { node: number; sideBySide: boolean; ratio: number; x: number; y: number; w: number; h: number }
export interface LayoutDTO { sessionId: string; cwd: string; focused: string; panes: PaneDTO[]; dividers: DividerDTO[] }
export interface UIState {
  loaded: boolean
  query: Query
  sections: Section[]
  selectedId: string
  shownId: string
  owned: string[]
  layouts: Record<string, LayoutDTO>
  starredCount: number
  status: string
  hooksInstalled: boolean
  permissionMode: string
  dontAskImport: boolean
}
export interface ImportPlan { sessionId: string; name: string; pid: number; cwd: string; risky: boolean; cwdExists: boolean; confirmationText: string }
export interface OpenResult { action: 'shown' | 'started' | 'importing' | 'confirmImport' | 'cwdMissing' | 'none'; plan?: ImportPlan; name?: string; cwd?: string }
export interface DestroyPlan {
  sessionId: string; name: string
  worktree?: { path: string; branch: string }
  keep?: { path: string; reason: string }
  uncommitted: number; commits: number; items: string[]; more: number; hasWork: boolean
}
export interface HooksInfo { installed: boolean; settingsFile: string; hookBinary: string; binaryExists: boolean }
export interface AboutInfo { name: string; version: string; author: string; logFile: string; claudeDir: string; stateDir: string; icon: string }

export type Dialog =
  | { kind: 'destroy'; plan: DestroyPlan }
  | { kind: 'import'; result: OpenResult }
  | { kind: 'cwdMissing'; id: string; name: string; cwd: string }
  | { kind: 'newSession' }
  | { kind: 'hooks' }
  | { kind: 'about' }
  | { kind: 'alert'; title: string; message: string }
