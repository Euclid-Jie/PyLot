export namespace api {
	
	export class ServiceInfo {
	    id: number;
	    name: string;
	    command: string;
	    workDir: string;
	    autoStart: boolean;
	    port: number;
	    protocol: string;
	    url: string;
	    running: boolean;
	    status: string;
	    pid: number;
	    startedAt: string;
	    stoppedAt: string;
	    exitCode: number;
	    lastError: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.workDir = source["workDir"];
	        this.autoStart = source["autoStart"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.url = source["url"];
	        this.running = source["running"];
	        this.status = source["status"];
	        this.pid = source["pid"];
	        this.startedAt = source["startedAt"];
	        this.stoppedAt = source["stoppedAt"];
	        this.exitCode = source["exitCode"];
	        this.lastError = source["lastError"];
	    }
	}
	export class ServiceLogEntry {
	    id: number;
	    line: string;
	    isError: boolean;
	    timestamp: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceLogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.line = source["line"];
	        this.isError = source["isError"];
	        this.timestamp = source["timestamp"];
	    }
	}

}

export namespace db {
	
	export class APIAuditEntry {
	    id: number;
	    method: string;
	    path: string;
	    status: number;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new APIAuditEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.method = source["method"];
	        this.path = source["path"];
	        this.status = source["status"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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
	export class GlobalConfig {
	    id: number;
	    envFilePath: string;
	    larkCliPath: string;
	    larkOpenId: string;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new GlobalConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.envFilePath = source["envFilePath"];
	        this.larkCliPath = source["larkCliPath"];
	        this.larkOpenId = source["larkOpenId"];
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	export class RecentRun {
	    recordId: number;
	    targetId: number;
	    targetType: string;
	    targetName: string;
	    status: string;
	    // Go type: time
	    startedAt: any;
	    // Go type: time
	    endedAt?: any;
	    isError: number;
	    triggerSource: string;
	    scheduleId: number;
	
	    static createFrom(source: any = {}) {
	        return new RecentRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recordId = source["recordId"];
	        this.targetId = source["targetId"];
	        this.targetType = source["targetType"];
	        this.targetName = source["targetName"];
	        this.status = source["status"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.endedAt = this.convertValues(source["endedAt"], null);
	        this.isError = source["isError"];
	        this.triggerSource = source["triggerSource"];
	        this.scheduleId = source["scheduleId"];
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
	export class RunRecord {
	    id: number;
	    scriptId: number;
	    // Go type: time
	    startedAt: any;
	    // Go type: time
	    endedAt?: any;
	    status: string;
	    logOutput: string;
	    isError: number;
	    envSnapshot: string;
	    triggerSource: string;
	    scheduleId: number;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new RunRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.scriptId = source["scriptId"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.endedAt = this.convertValues(source["endedAt"], null);
	        this.status = source["status"];
	        this.logOutput = source["logOutput"];
	        this.isError = source["isError"];
	        this.envSnapshot = source["envSnapshot"];
	        this.triggerSource = source["triggerSource"];
	        this.scheduleId = source["scheduleId"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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
	export class Schedule {
	    id: number;
	    scriptId: number;
	    cronExpr: string;
	    enabled: number;
	    // Go type: time
	    createdAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Schedule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.scriptId = source["scriptId"];
	        this.cronExpr = source["cronExpr"];
	        this.enabled = source["enabled"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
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
	export class Script {
	    id: number;
	    name: string;
	    description: string;
	    category: string;
	    listId: number;
	    interpreterPath: string;
	    workDir: string;
	    scriptPath: string;
	    launchMode: string;
	    fixedArgs: string;
	    privateEnv: string;
	    timeoutSeconds: number;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Script(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.category = source["category"];
	        this.listId = source["listId"];
	        this.interpreterPath = source["interpreterPath"];
	        this.workDir = source["workDir"];
	        this.scriptPath = source["scriptPath"];
	        this.launchMode = source["launchMode"];
	        this.fixedArgs = source["fixedArgs"];
	        this.privateEnv = source["privateEnv"];
	        this.timeoutSeconds = source["timeoutSeconds"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	export class ScriptList {
	    id: number;
	    name: string;
	    sortOrder: number;
	    scriptCount: number;
	
	    static createFrom(source: any = {}) {
	        return new ScriptList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.sortOrder = source["sortOrder"];
	        this.scriptCount = source["scriptCount"];
	    }
	}
	export class Workflow {
	    id: number;
	    name: string;
	    graph: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Workflow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.graph = source["graph"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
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
	export class WorkflowRun {
	    id: number;
	    workflowId: number;
	    status: string;
	    // Go type: time
	    startedAt: any;
	    // Go type: time
	    endedAt?: any;
	    triggerSource: string;
	    scheduleId: number;
	
	    static createFrom(source: any = {}) {
	        return new WorkflowRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.workflowId = source["workflowId"];
	        this.status = source["status"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.endedAt = this.convertValues(source["endedAt"], null);
	        this.triggerSource = source["triggerSource"];
	        this.scheduleId = source["scheduleId"];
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
	export class WorkflowRunNode {
	    id: number;
	    workflowRunId: number;
	    nodeId: string;
	    scriptId: number;
	    scriptName: string;
	    status: string;
	    // Go type: time
	    startedAt?: any;
	    // Go type: time
	    endedAt?: any;
	    runRecordId: number;
	    sortOrder: number;
	
	    static createFrom(source: any = {}) {
	        return new WorkflowRunNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.workflowRunId = source["workflowRunId"];
	        this.nodeId = source["nodeId"];
	        this.scriptId = source["scriptId"];
	        this.scriptName = source["scriptName"];
	        this.status = source["status"];
	        this.startedAt = this.convertValues(source["startedAt"], null);
	        this.endedAt = this.convertValues(source["endedAt"], null);
	        this.runRecordId = source["runRecordId"];
	        this.sortOrder = source["sortOrder"];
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
	
	export class APIConfig {
	    enabled: boolean;
	    port: number;
	    token: string;
	    admin: boolean;
	    running: boolean;
	    activePort: number;
	    tokenFile: string;
	    runtimeFile: string;
	    dataDir: string;
	
	    static createFrom(source: any = {}) {
	        return new APIConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.port = source["port"];
	        this.token = source["token"];
	        this.admin = source["admin"];
	        this.running = source["running"];
	        this.activePort = source["activePort"];
	        this.tokenFile = source["tokenFile"];
	        this.runtimeFile = source["runtimeFile"];
	        this.dataDir = source["dataDir"];
	    }
	}
	export class ScriptInferResult {
	    interpreterPath: string;
	    workDir: string;
	
	    static createFrom(source: any = {}) {
	        return new ScriptInferResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.interpreterPath = source["interpreterPath"];
	        this.workDir = source["workDir"];
	    }
	}
	export class ServiceInfo {
	    id: number;
	    name: string;
	    command: string;
	    work_dir: string;
	    auto_start: boolean;
	    port: number;
	    protocol: string;
	    url: string;
	    running: boolean;
	    status: string;
	    pid: number;
	    started_at: string;
	    stopped_at: string;
	    exit_code: number;
	    last_error: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.work_dir = source["work_dir"];
	        this.auto_start = source["auto_start"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.url = source["url"];
	        this.running = source["running"];
	        this.status = source["status"];
	        this.pid = source["pid"];
	        this.started_at = source["started_at"];
	        this.stopped_at = source["stopped_at"];
	        this.exit_code = source["exit_code"];
	        this.last_error = source["last_error"];
	    }
	}
	export class ServiceLogEntry {
	    id: number;
	    line: string;
	    isError: boolean;
	    timestamp: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceLogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.line = source["line"];
	        this.isError = source["isError"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class ServicePortStatus {
	    configured: boolean;
	    port: number;
	    protocol: string;
	    url: string;
	    listening: boolean;
	    pid: number;
	    parent_pid: number;
	    process_name: string;
	    process_path: string;
	    managed_service_id: number;
	    managed_service_pid: number;
	    managed_service_name: string;
	
	    static createFrom(source: any = {}) {
	        return new ServicePortStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.configured = source["configured"];
	        this.port = source["port"];
	        this.protocol = source["protocol"];
	        this.url = source["url"];
	        this.listening = source["listening"];
	        this.pid = source["pid"];
	        this.parent_pid = source["parent_pid"];
	        this.process_name = source["process_name"];
	        this.process_path = source["process_path"];
	        this.managed_service_id = source["managed_service_id"];
	        this.managed_service_pid = source["managed_service_pid"];
	        this.managed_service_name = source["managed_service_name"];
	    }
	}

}

export namespace scheduler {
	
	export class ScheduleInfo {
	    scheduleId: number;
	    scriptId: number;
	    scriptName: string;
	    cronExpr: string;
	    // Go type: time
	    nextRun: any;
	    upcomingRuns: string[];
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ScheduleInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scheduleId = source["scheduleId"];
	        this.scriptId = source["scriptId"];
	        this.scriptName = source["scriptName"];
	        this.cronExpr = source["cronExpr"];
	        this.nextRun = this.convertValues(source["nextRun"], null);
	        this.upcomingRuns = source["upcomingRuns"];
	        this.enabled = source["enabled"];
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

export namespace service {

	export class Candidate {
	    id: number;
	    name: string;
	    port: number;
	    pid: number;
	    listenerPid: number;
	    path: string;
	    created: string;
	    listenerCreated: string;

	    static createFrom(source: any = {}) {
	        return new Candidate(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.port = source["port"];
	        this.pid = source["pid"];
	        this.listenerPid = source["listenerPid"];
	        this.path = source["path"];
	        this.created = source["created"];
	        this.listenerCreated = source["listenerCreated"];
	    }
	}

}

