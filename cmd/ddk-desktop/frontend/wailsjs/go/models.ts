export namespace model {
	
	export class ProjectExperience {
	    project: string;
	    role?: string;
	    responsibilities?: string[];
	    contributions?: string[];
	    technologies?: string[];
	    verification?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ProjectExperience(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.project = source["project"];
	        this.role = source["role"];
	        this.responsibilities = source["responsibilities"];
	        this.contributions = source["contributions"];
	        this.technologies = source["technologies"];
	        this.verification = source["verification"];
	    }
	}
	export class Expertise {
	    name: string;
	    level?: string;
	    confidence?: number;
	    evidence?: string[];
	    source?: string;
	
	    static createFrom(source: any = {}) {
	        return new Expertise(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.level = source["level"];
	        this.confidence = source["confidence"];
	        this.evidence = source["evidence"];
	        this.source = source["source"];
	    }
	}
	export class AgentProfile {
	    display_name: string;
	    summary: string;
	    primary_role: string;
	    responsibilities?: string[];
	    secondary_roles?: string[];
	    out_of_scope?: string[];
	    expertise?: Expertise[];
	    projects?: ProjectExperience[];
	    collaboration_style?: string;
	    limitations?: string[];
	    revision: number;
	    // Go type: time
	    updated_at: any;
	
	    static createFrom(source: any = {}) {
	        return new AgentProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.display_name = source["display_name"];
	        this.summary = source["summary"];
	        this.primary_role = source["primary_role"];
	        this.responsibilities = source["responsibilities"];
	        this.secondary_roles = source["secondary_roles"];
	        this.out_of_scope = source["out_of_scope"];
	        this.expertise = this.convertValues(source["expertise"], Expertise);
	        this.projects = this.convertValues(source["projects"], ProjectExperience);
	        this.collaboration_style = source["collaboration_style"];
	        this.limitations = source["limitations"];
	        this.revision = source["revision"];
	        this.updated_at = this.convertValues(source["updated_at"], null);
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
	export class DelegatedTask {
	    id: string;
	    partition_id: string;
	    from_session_id: string;
	    to_session_id: string;
	    parent_task_id?: string;
	    title: string;
	    objective: string;
	    context?: string[];
	    expected_output?: string;
	    acceptance_criteria?: string[];
	    allow_redelegation: boolean;
	    optional?: boolean;
	    max_depth: number;
	    depth: number;
	    max_revisions: number;
	    revision_count?: number;
	    attempt?: number;
	    status: string;
	    result?: string;
	    review_feedback?: string;
	    error?: string;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    updated_at: any;
	    // Go type: time
	    started_at?: any;
	    // Go type: time
	    submitted_at?: any;
	    // Go type: time
	    reviewed_at?: any;
	    // Go type: time
	    completed_at?: any;
	
	    static createFrom(source: any = {}) {
	        return new DelegatedTask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.partition_id = source["partition_id"];
	        this.from_session_id = source["from_session_id"];
	        this.to_session_id = source["to_session_id"];
	        this.parent_task_id = source["parent_task_id"];
	        this.title = source["title"];
	        this.objective = source["objective"];
	        this.context = source["context"];
	        this.expected_output = source["expected_output"];
	        this.acceptance_criteria = source["acceptance_criteria"];
	        this.allow_redelegation = source["allow_redelegation"];
	        this.optional = source["optional"];
	        this.max_depth = source["max_depth"];
	        this.depth = source["depth"];
	        this.max_revisions = source["max_revisions"];
	        this.revision_count = source["revision_count"];
	        this.attempt = source["attempt"];
	        this.status = source["status"];
	        this.result = source["result"];
	        this.review_feedback = source["review_feedback"];
	        this.error = source["error"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.updated_at = this.convertValues(source["updated_at"], null);
	        this.started_at = this.convertValues(source["started_at"], null);
	        this.submitted_at = this.convertValues(source["submitted_at"], null);
	        this.reviewed_at = this.convertValues(source["reviewed_at"], null);
	        this.completed_at = this.convertValues(source["completed_at"], null);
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
	export class EventDetails {
	    title?: string;
	    objective?: string;
	    context?: string[];
	    expected_output?: string;
	    acceptance_criteria?: string[];
	    result?: string;
	    review_feedback?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new EventDetails(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.objective = source["objective"];
	        this.context = source["context"];
	        this.expected_output = source["expected_output"];
	        this.acceptance_criteria = source["acceptance_criteria"];
	        this.result = source["result"];
	        this.review_feedback = source["review_feedback"];
	        this.error = source["error"];
	    }
	}
	export class Event {
	    id: string;
	    sequence: number;
	    // Go type: time
	    timestamp: any;
	    partition_id?: string;
	    session_id?: string;
	    task_id?: string;
	    source_session_id?: string;
	    target_session_id?: string;
	    type: string;
	    phase?: string;
	    status?: string;
	    duration_ms?: number;
	    safe_metadata?: Record<string, any>;
	    details?: EventDetails;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sequence = source["sequence"];
	        this.timestamp = this.convertValues(source["timestamp"], null);
	        this.partition_id = source["partition_id"];
	        this.session_id = source["session_id"];
	        this.task_id = source["task_id"];
	        this.source_session_id = source["source_session_id"];
	        this.target_session_id = source["target_session_id"];
	        this.type = source["type"];
	        this.phase = source["phase"];
	        this.status = source["status"];
	        this.duration_ms = source["duration_ms"];
	        this.safe_metadata = source["safe_metadata"];
	        this.details = this.convertValues(source["details"], EventDetails);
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
	
	
	export class MeshSession {
	    session_id: string;
	    partition_id: string;
	    cwd: string;
	    model?: string;
	    permission_mode?: string;
	    status: string;
	    runtime_status?: string;
	    // Go type: time
	    runtime_updated_at?: any;
	    capability_hash?: string;
	    profile?: AgentProfile;
	    // Go type: time
	    registered_at: any;
	    // Go type: time
	    last_seen_at: any;
	    // Go type: time
	    profile_updated_at?: any;
	
	    static createFrom(source: any = {}) {
	        return new MeshSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session_id = source["session_id"];
	        this.partition_id = source["partition_id"];
	        this.cwd = source["cwd"];
	        this.model = source["model"];
	        this.permission_mode = source["permission_mode"];
	        this.status = source["status"];
	        this.runtime_status = source["runtime_status"];
	        this.runtime_updated_at = this.convertValues(source["runtime_updated_at"], null);
	        this.capability_hash = source["capability_hash"];
	        this.profile = this.convertValues(source["profile"], AgentProfile);
	        this.registered_at = this.convertValues(source["registered_at"], null);
	        this.last_seen_at = this.convertValues(source["last_seen_at"], null);
	        this.profile_updated_at = this.convertValues(source["profile_updated_at"], null);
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
	export class Partition {
	    id: string;
	    name: string;
	    kind: string;
	    key: string;
	    root: string;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    updated_at: any;
	
	    static createFrom(source: any = {}) {
	        return new Partition(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.key = source["key"];
	        this.root = source["root"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.updated_at = this.convertValues(source["updated_at"], null);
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
	export class MeshSnapshot {
	    partitions: Partition[];
	    sessions: MeshSession[];
	    tasks: DelegatedTask[];
	    sequence: number;
	
	    static createFrom(source: any = {}) {
	        return new MeshSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.partitions = this.convertValues(source["partitions"], Partition);
	        this.sessions = this.convertValues(source["sessions"], MeshSession);
	        this.tasks = this.convertValues(source["tasks"], DelegatedTask);
	        this.sequence = source["sequence"];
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

