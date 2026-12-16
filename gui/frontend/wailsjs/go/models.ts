export namespace toolconfig {
	
	export class Config {
	    claudeDir: string;
	    language: string;
	    terminal: string;
	    backupDays?: number;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.claudeDir = source["claudeDir"];
	        this.language = source["language"];
	        this.terminal = source["terminal"];
	        this.backupDays = source["backupDays"];
	    }
	}

}

export namespace uiapi {
	
	export class AffectedDTO {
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
	    newRoot: string;
	    locked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AffectedDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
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
	    cwds: string[];
	    models: string[];
	    gitBranch: string;
	    version: string;
	    projectDir: string;
	
	    static createFrom(source: any = {}) {
	        return new Details(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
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
	        this.cwds = source["cwds"];
	        this.models = source["models"];
	        this.gitBranch = source["gitBranch"];
	        this.version = source["version"];
	        this.projectDir = source["projectDir"];
	    }
	}
	export class Row {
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
	
	    static createFrom(source: any = {}) {
	        return new Row(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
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

}

