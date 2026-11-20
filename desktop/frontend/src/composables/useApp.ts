// Thin wrapper over the Wails Go bindings and events (components never touch window.go).
import { EventsOn, BrowserOpenURL } from '@wailsjs/runtime/runtime'
import * as G from '@wailsjs/go/main/App'
import type { AboutInfo, DestroyPlan, HooksInfo, OpenResult, UIState } from '@/types'

const cast = <T>(p: Promise<unknown>) => p as Promise<T>

export const api = {
  getState: () => cast<UIState>(G.GetState()),
  getAbout: () => cast<AboutInfo>(G.GetAbout()),
  setSearch: (s: string) => G.SetSearch(s),
  setScope: (s: string) => G.SetScope(s),
  setFilter: (s: string) => G.SetFilter(s),
  setSort: (s: string) => G.SetSort(s),
  setGroupByCwd: (b: boolean) => G.SetGroupByCwd(b),
  setNeedsMeFirst: (b: boolean) => G.SetNeedsMeFirst(b),
  select: (id: string, show: boolean) => G.Select(id, show),
  moveSelection: (d: number) => G.MoveSelection(d),
  open: (id: string) => cast<OpenResult>(G.Open(id)),
  resumeIn: (id: string, cwd: string) => G.ResumeIn(id, cwd),
  performImport: (id: string, cwd: string, dontAsk: boolean) => G.PerformImport(id, cwd, dontAsk),
  newSession: (cwd: string) => G.NewSession(cwd),
  closeSession: (id: string) => G.CloseSession(id),
  toggleStar: (id: string) => G.ToggleStar(id),
  rename: (id: string, name: string) => G.Rename(id, name),
  planDestroy: (id: string) => cast<DestroyPlan>(G.PlanDestroy(id)),
  destroy: (id: string, keep: boolean) => G.Destroy(id, keep),
  focusPane: (sid: string, pid: string) => G.FocusPane(sid, pid),
  setRatio: (sid: string, node: number, r: number) => G.SetRatio(sid, node, r),
  recentCwds: () => cast<string[]>(G.RecentCwds()),
  defaultNewCwd: () => G.DefaultNewCwd(),
  hooksInfo: () => cast<HooksInfo>(G.HooksInfo()),
  installHooks: () => G.InstallHooks(),
  uninstallHooks: () => G.UninstallHooks(),
  pickDirectory: (start: string) => G.PickDirectory(start),
  splitRight: () => G.SplitRight(),
  splitDown: () => G.SplitDown(),
  closeShell: () => G.CloseShell(),
  moveFocus: (d: string) => G.MoveFocus(d),
  openStarred: (n: number) => G.OpenStarred(n),
  setPermissionMode: (m: string) => G.SetPermissionMode(m),
}

/** Returns the unsubscribe function. */
export function on<T = unknown>(event: string, cb: (data: T) => void): () => void {
  return EventsOn(event, cb as (...a: unknown[]) => void)
}
export { BrowserOpenURL }
