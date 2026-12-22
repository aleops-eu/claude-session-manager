export namespace main {
	
	export class UpdateInfo {
	    current: string;
	    latest: string;
	    pageUrl: string;
	    available: boolean;
	    installable: boolean;
	    skipped: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.pageUrl = source["pageUrl"];
	        this.available = source["available"];
	        this.installable = source["installable"];
	        this.skipped = source["skipped"];
	        this.error = source["error"];
	    }
	}

}

export namespace toolconfig {
	
	export class Profile {
	    name: string;
	    claudeDir: string;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.claudeDir = source["claudeDir"];
	    }
	}
	export class Config {
	    claudeDir?: string;
	    profiles?: Profile[];
	    activeProfile?: string;
	    language: string;
	    terminal: string;
	    backupDays?: number;
	    autoUpdateCheck?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.claudeDir = source["claudeDir"];
	        this.profiles = this.convertValues(source["profiles"], Profile);
	        this.activeProfile = source["activeProfile"];
	        this.language = source["language"];
	        this.terminal = source["terminal"];
	        this.backupDays = source["backupDays"];
	        this.autoUpdateCheck = source["autoUpdateCheck"];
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

export namespace uiapi {
	
	export class AffectedDTO {
	    key: string;
	    id: string;
	    short: string;
	    name: string;
	    firstPrompt: string;
	    root: string;
	    model: string;
	    created: string;
	    modified: string;
	    git: boolean;
	    rootMissing: boolean;
	    running: boolean;
	    recognized: boolean;
	    size: number;
	    messages: number;
	    remoteControl: boolean;
	    newRoot: string;
	    locked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AffectedDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.id = source["id"];
	        this.short = source["short"];
	        this.name = source["name"];
	        this.firstPrompt = source["firstPrompt"];
	        this.root = source["root"];
	        this.model = source["model"];
	        this.created = source["created"];
	        this.modified = source["modified"];
	        this.git = source["git"];
	        this.rootMissing = source["rootMissing"];
	        this.running = source["running"];
	        this.recognized = source["recognized"];
	        this.size = source["size"];
	        this.messages = source["messages"];
	        this.remoteControl = source["remoteControl"];
	        this.newRoot = source["newRoot"];
	        this.locked = source["locked"];
	    }
	}
	export class ApplyRequest {
	    planId: string;
	    consented: string[];
	    includeMemory: boolean;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new ApplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.planId = source["planId"];
	        this.consented = source["consented"];
	        this.includeMemory = source["includeMemory"];
	        this.name = source["name"];
	    }
	}
	export class ApplyResult {
	    backupId: string;
	    warnings: string[];
	    error: string;
	    blocked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backupId = source["backupId"];
	        this.warnings = source["warnings"];
	        this.error = source["error"];
	        this.blocked = source["blocked"];
	    }
	}
	export class BackupDTO {
	    id: string;
	    op: string;
	    created: string;
	    sessions: number;
	    restored: boolean;
	    trashedRoot: string;
	    size: number;
	    configDir: string;
	    foreign: boolean;
	    profileName: string;
	
	    static createFrom(source: any = {}) {
	        return new BackupDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.op = source["op"];
	        this.created = source["created"];
	        this.sessions = source["sessions"];
	        this.restored = source["restored"];
	        this.trashedRoot = source["trashedRoot"];
	        this.size = source["size"];
	        this.configDir = source["configDir"];
	        this.foreign = source["foreign"];
	        this.profileName = source["profileName"];
	    }
	}
	export class BlockerDTO {
	    sessionId: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new BlockerDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.reason = source["reason"];
	    }
	}
	export class ClaudeSettings {
	    scope: string;
	    projectRoot: string;
	    cleanupPeriodDays?: number;
	    desktopSessionCleanupPeriodDays?: number;
	    fileCheckpointingEnabled?: boolean;
	    remoteControlAtStartup?: boolean;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new ClaudeSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scope = source["scope"];
	        this.projectRoot = source["projectRoot"];
	        this.cleanupPeriodDays = source["cleanupPeriodDays"];
	        this.desktopSessionCleanupPeriodDays = source["desktopSessionCleanupPeriodDays"];
	        this.fileCheckpointingEnabled = source["fileCheckpointingEnabled"];
	        this.remoteControlAtStartup = source["remoteControlAtStartup"];
	        this.path = source["path"];
	    }
	}
	export class CleanupPreviewDTO {
	    count: number;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanupPreviewDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.bytes = source["bytes"];
	    }
	}
	export class DeleteBackupsResult {
	    deleted: string[];
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new DeleteBackupsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deleted = source["deleted"];
	        this.error = source["error"];
	    }
	}
	export class Details {
	    key: string;
	    id: string;
	    short: string;
	    name: string;
	    firstPrompt: string;
	    root: string;
	    model: string;
	    created: string;
	    modified: string;
	    git: boolean;
	    rootMissing: boolean;
	    running: boolean;
	    recognized: boolean;
	    size: number;
	    messages: number;
	    remoteControl: boolean;
	    cwds: string[];
	    models: string[];
	    gitBranch: string;
	    version: string;
	    projectDir: string;
	    remoteUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new Details(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.id = source["id"];
	        this.short = source["short"];
	        this.name = source["name"];
	        this.firstPrompt = source["firstPrompt"];
	        this.root = source["root"];
	        this.model = source["model"];
	        this.created = source["created"];
	        this.modified = source["modified"];
	        this.git = source["git"];
	        this.rootMissing = source["rootMissing"];
	        this.running = source["running"];
	        this.recognized = source["recognized"];
	        this.size = source["size"];
	        this.messages = source["messages"];
	        this.remoteControl = source["remoteControl"];
	        this.cwds = source["cwds"];
	        this.models = source["models"];
	        this.gitBranch = source["gitBranch"];
	        this.version = source["version"];
	        this.projectDir = source["projectDir"];
	        this.remoteUrl = source["remoteUrl"];
	    }
	}
	export class Row {
	    key: string;
	    id: string;
	    short: string;
	    name: string;
	    firstPrompt: string;
	    root: string;
	    model: string;
	    created: string;
	    modified: string;
	    git: boolean;
	    rootMissing: boolean;
	    running: boolean;
	    recognized: boolean;
	    size: number;
	    messages: number;
	    remoteControl: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.id = source["id"];
	        this.short = source["short"];
	        this.name = source["name"];
	        this.firstPrompt = source["firstPrompt"];
	        this.root = source["root"];
	        this.model = source["model"];
	        this.created = source["created"];
	        this.modified = source["modified"];
	        this.git = source["git"];
	        this.rootMissing = source["rootMissing"];
	        this.running = source["running"];
	        this.recognized = source["recognized"];
	        this.size = source["size"];
	        this.messages = source["messages"];
	        this.remoteControl = source["remoteControl"];
	    }
	}
	export class ListResult {
	    rows: Row[];
	    total: number;
	    missing: number;
	    running: number;
	    totalSize: number;
	    configDir: string;
	    home: string;
	    error: string;
	    toolConfigError: string;
	
	    static createFrom(source: any = {}) {
	        return new ListResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = this.convertValues(source["rows"], Row);
	        this.total = source["total"];
	        this.missing = source["missing"];
	        this.running = source["running"];
	        this.totalSize = source["totalSize"];
	        this.configDir = source["configDir"];
	        this.home = source["home"];
	        this.error = source["error"];
	        this.toolConfigError = source["toolConfigError"];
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
	export class PlanDTO {
	    id: string;
	    op: string;
	    root: string;
	    newRoot: string;
	    affected: AffectedDTO[];
	    blockers: BlockerDTO[];
	    warnings: string[];
	    memoryDeletable: boolean;
	    folderSize: number;
	    folderSizePartial: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PlanDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.op = source["op"];
	        this.root = source["root"];
	        this.newRoot = source["newRoot"];
	        this.affected = this.convertValues(source["affected"], AffectedDTO);
	        this.blockers = this.convertValues(source["blockers"], BlockerDTO);
	        this.warnings = source["warnings"];
	        this.memoryDeletable = source["memoryDeletable"];
	        this.folderSize = source["folderSize"];
	        this.folderSizePartial = source["folderSizePartial"];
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
	export class ProfileDTO {
	    name: string;
	    claudeDir: string;
	
	    static createFrom(source: any = {}) {
	        return new ProfileDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.claudeDir = source["claudeDir"];
	    }
	}
	export class ProfilesDTO {
	    active: string;
	    profiles: ProfileDTO[];
	    defaultDir: string;
	
	    static createFrom(source: any = {}) {
	        return new ProfilesDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.profiles = this.convertValues(source["profiles"], ProfileDTO);
	        this.defaultDir = source["defaultDir"];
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

