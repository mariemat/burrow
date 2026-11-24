export namespace core {
	
	export class HistoryEntry {
	    sessionId: string;
	    path: string;
	    cwd?: string;
	    // Go type: time
	    firstTimestamp: any;
	    // Go type: time
	    lastTimestamp: any;
	    title?: string;
	    titleSource: string;
	    customTitle?: string;
	    aiTitle?: string;
	    firstPrompt?: string;
	    permissionMode?: string;
	
	    static createFrom(source: any = {}) {
	        return new HistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.path = source["path"];
	        this.cwd = source["cwd"];
	        this.firstTimestamp = this.convertValues(source["firstTimestamp"], null);
	        this.lastTimestamp = this.convertValues(source["lastTimestamp"], null);
	        this.title = source["title"];
	        this.titleSource = source["titleSource"];
	        this.customTitle = source["customTitle"];
	        this.aiTitle = source["aiTitle"];
	        this.firstPrompt = source["firstPrompt"];
	        this.permissionMode = source["permissionMode"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResumeCommand {
	    executable: string;
	    arguments: string[];
	    cwd: string;
	
	    static createFrom(source: any = {}) {
	        return new ResumeCommand(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.executable = source["executable"];
	        this.arguments = source["arguments"];
	        this.cwd = source["cwd"];
	    }
	}
	export class ImportPlan {
	    sessionId: string;
	    name: string;
	    pid: number;
	    cwd: string;
	    sigtermTimeoutSeconds: number;
	    resume: ResumeCommand;
	    risky: boolean;
	    cwdExists: boolean;
	    confirmationText: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.name = source["name"];
	        this.pid = source["pid"];
	        this.cwd = source["cwd"];
	        this.sigtermTimeoutSeconds = source["sigtermTimeoutSeconds"];
	        this.resume = this.convertValues(source["resume"], ResumeCommand);
	        this.risky = source["risky"];
	        this.cwdExists = source["cwdExists"];
	        this.confirmationText = source["confirmationText"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InstallResult {
	    changed: boolean;
	    backup?: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.changed = source["changed"];
	        this.backup = source["backup"];
	    }
	}
	export class LiveSession {
	    pid: number;
	    sessionId: string;
	    cwd?: string;
	    // Go type: time
	    startedAt: any;
	    name?: string;
	    nameSource?: string;
	    status?: string;
	    waitingFor?: string;
	    // Go type: time
	    updatedAt: any;
	    // Go type: time
	    statusUpdatedAt: any;
	    kind?: string;
	    messagingSocketPath?: string;
	
	    static createFrom(source: any = {}) {
	        return new LiveSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pid = source["pid"];
	        this.sessionId = source["sessionId"];
	        this.cwd = source["cwd"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.name = source["name"];
	        this.nameSource = source["nameSource"];
	        this.status = source["status"];
	        this.waitingFor = source["waitingFor"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	        this.statusUpdatedAt = this.convertValues(source["statusUpdatedAt"], null);
	        this.kind = source["kind"];
	        this.messagingSocketPath = source["messagingSocketPath"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class SessionQuery {
	    scope: string;
	    filter: string;
	    sort: string;
	    search: string;
	    groupByCwd: boolean;
	    needsMeFirst: boolean;
	    keepInLive: string[];
	
	    static createFrom(source: any = {}) {
	        return new SessionQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scope = source["scope"];
	        this.filter = source["filter"];
	        this.sort = source["sort"];
	        this.search = source["search"];
	        this.groupByCwd = source["groupByCwd"];
	        this.needsMeFirst = source["needsMeFirst"];
	        this.keepInLive = source["keepInLive"];
	    }
	}
	export class SessionRow {
	    sessionId: string;
	    name: string;
	    cwd?: string;
	    state: string;
	    isLive: boolean;
	    isStarred: boolean;
	    pid?: number;
	    // Go type: time
	    started: any;
	    // Go type: time
	    created: any;
	    // Go type: time
	    lastActivity: any;
	    permissionMode?: string;
	    waitingFor?: string;
	    history?: HistoryEntry;
	    live?: LiveSession;
	
	    static createFrom(source: any = {}) {
	        return new SessionRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.name = source["name"];
	        this.cwd = source["cwd"];
	        this.state = source["state"];
	        this.isLive = source["isLive"];
	        this.isStarred = source["isStarred"];
	        this.pid = source["pid"];
	        this.started = this.convertValues(source["started"], null);
	        this.created = this.convertValues(source["created"], null);
	        this.lastActivity = this.convertValues(source["lastActivity"], null);
	        this.permissionMode = source["permissionMode"];
	        this.waitingFor = source["waitingFor"];
	        this.history = this.convertValues(source["history"], HistoryEntry);
	        this.live = this.convertValues(source["live"], LiveSession);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SessionSection {
	    kind: string;
	    key: string;
	    id: string;
	    title: string;
	    rows: SessionRow[];
	
	    static createFrom(source: any = {}) {
	        return new SessionSection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.id = source["id"];
	        this.title = source["title"];
	        this.rows = this.convertValues(source["rows"], SessionRow);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class About {
	    name: string;
	    version: string;
	    author: string;
	    logFile: string;
	    claudeDir: string;
	    stateDir: string;
	    icon: string;
	
	    static createFrom(source: any = {}) {
	        return new About(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.author = source["author"];
	        this.logFile = source["logFile"];
	        this.claudeDir = source["claudeDir"];
	        this.stateDir = source["stateDir"];
	        this.icon = source["icon"];
	    }
	}

}

export namespace model {
	
	export class KeepInfo {
	    path: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new KeepInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.reason = source["reason"];
	    }
	}
	export class WorktreeInfo {
	    path: string;
	    branch: string;
	
	    static createFrom(source: any = {}) {
	        return new WorktreeInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.branch = source["branch"];
	    }
	}
	export class DestroyPlan {
	    sessionId: string;
	    name: string;
	    worktree?: WorktreeInfo;
	    keep?: KeepInfo;
	    uncommitted: number;
	    commits: number;
	    items: string[];
	    more: number;
	    hasWork: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DestroyPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.name = source["name"];
	        this.worktree = this.convertValues(source["worktree"], WorktreeInfo);
	        this.keep = this.convertValues(source["keep"], KeepInfo);
	        this.uncommitted = source["uncommitted"];
	        this.commits = source["commits"];
	        this.items = source["items"];
	        this.more = source["more"];
	        this.hasWork = source["hasWork"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DestroyResult {
	    worktreeRemoved: string;
	    worktreeKept: string;
	    errors: string[];
	
	    static createFrom(source: any = {}) {
	        return new DestroyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.worktreeRemoved = source["worktreeRemoved"];
	        this.worktreeKept = source["worktreeKept"];
	        this.errors = source["errors"];
	    }
	}
	export class DividerDTO {
	    node: number;
	    sideBySide: boolean;
	    ratio: number;
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	
	    static createFrom(source: any = {}) {
	        return new DividerDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.node = source["node"];
	        this.sideBySide = source["sideBySide"];
	        this.ratio = source["ratio"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	    }
	}
	export class HooksInfo {
	    installed: boolean;
	    settingsFile: string;
	    hookBinary: string;
	    binaryExists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HooksInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.settingsFile = source["settingsFile"];
	        this.hookBinary = source["hookBinary"];
	        this.binaryExists = source["binaryExists"];
	    }
	}
	
	export class PaneDTO {
	    id: string;
	    kind: string;
	    cwd: string;
	    wsUrl: string;
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	
	    static createFrom(source: any = {}) {
	        return new PaneDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.cwd = source["cwd"];
	        this.wsUrl = source["wsUrl"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	    }
	}
	export class LayoutDTO {
	    sessionId: string;
	    cwd: string;
	    focused: string;
	    panes: PaneDTO[];
	    dividers: DividerDTO[];
	
	    static createFrom(source: any = {}) {
	        return new LayoutDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.cwd = source["cwd"];
	        this.focused = source["focused"];
	        this.panes = this.convertValues(source["panes"], PaneDTO);
	        this.dividers = this.convertValues(source["dividers"], DividerDTO);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OpenResult {
	    action: string;
	    plan?: core.ImportPlan;
	    name?: string;
	    cwd?: string;
	
	    static createFrom(source: any = {}) {
	        return new OpenResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.plan = this.convertValues(source["plan"], core.ImportPlan);
	        this.name = source["name"];
	        this.cwd = source["cwd"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class UIState {
	    loaded: boolean;
	    query: core.SessionQuery;
	    sections: core.SessionSection[];
	    selectedId: string;
	    shownId: string;
	    owned: string[];
	    layouts: Record<string, LayoutDTO>;
	    starredCount: number;
	    status: string;
	    hooksInstalled: boolean;
	    permissionMode: string;
	    dontAskImport: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UIState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.loaded = source["loaded"];
	        this.query = this.convertValues(source["query"], core.SessionQuery);
	        this.sections = this.convertValues(source["sections"], core.SessionSection);
	        this.selectedId = source["selectedId"];
	        this.shownId = source["shownId"];
	        this.owned = source["owned"];
	        this.layouts = this.convertValues(source["layouts"], LayoutDTO, true);
	        this.starredCount = source["starredCount"];
	        this.status = source["status"];
	        this.hooksInstalled = source["hooksInstalled"];
	        this.permissionMode = source["permissionMode"];
	        this.dontAskImport = source["dontAskImport"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

