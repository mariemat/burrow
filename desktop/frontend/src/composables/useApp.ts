// Thin wrapper over the Wails Go bindings and events (components never touch window.go).
import { EventsOn } from '@wailsjs/runtime/runtime'
import { NewTerminal, CloseTerminal } from '@wailsjs/go/main/App'

export interface TerminalInfo { id: string; wsUrl: string }

export async function newTerminal(cwd = '', argv: string[] = []): Promise<TerminalInfo> {
  return await NewTerminal(cwd, argv)
}
export const closeTerminal = (id: string) => CloseTerminal(id)
/** Returns the unsubscribe function. */
export function onMenu(event: string, cb: () => void): () => void { return EventsOn(event, cb) }
export function onPaneExit(cb: (id: string, code: number) => void): () => void { return EventsOn('pane:exit', cb) }
