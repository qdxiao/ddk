export type Expertise = {
  name: string;
  level?: string;
  evidence?: string[];
};

export type Project = {
  project?: string;
  role?: string;
  verification?: string[];
};

export type Profile = {
  display_name: string;
  summary: string;
  primary_role: string;
  secondary_roles?: string[];
  responsibilities?: string[];
  out_of_scope?: string[];
  expertise?: Expertise[];
  projects?: Project[];
  collaboration_style?: string;
  limitations?: string[];
  revision: number;
  updated_at: string;
};

export type Partition = {
  id: string;
  name: string;
  kind: string;
  key: string;
  created_at: string;
  updated_at: string;
};

export type MeshSession = {
  session_id: string;
  partition_id: string;
  cwd?: string;
  model?: string;
  permission_mode?: string;
  status: string;
  runtime_status?: 'idle' | 'running' | 'approval' | 'failed';
  runtime_updated_at?: string;
  last_seen_at: string;
  profile?: Profile;
};

export type DelegatedTask = {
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
  status: string;
  result?: string;
  error?: string;
  review_feedback?: string;
  optional?: boolean;
  attempt?: number;
  revision_count?: number;
  created_at: string;
  updated_at: string;
};

export type EventDetails = {
  title?: string;
  objective?: string;
  context?: string[];
  expected_output?: string;
  acceptance_criteria?: string[];
  result?: string;
  review_feedback?: string;
  error?: string;
};

export type MeshEvent = {
  id: string;
  sequence: number;
  timestamp: string;
  partition_id?: string;
  session_id?: string;
  task_id?: string;
  source_session_id?: string;
  target_session_id?: string;
  type: string;
  phase?: string;
  status?: string;
  duration_ms?: number;
  safe_metadata?: Record<string, unknown>;
  details?: EventDetails;
};

export type MeshSnapshot = {
  partitions: Partition[];
  sessions: MeshSession[];
  tasks: DelegatedTask[];
  sequence: number;
};

export type SemanticStatus = 'offline' | 'idle' | 'running' | 'approval' | 'completed' | 'failed';

export const STATUS_META: Record<SemanticStatus, { label: string; color: string }> = {
  offline: { label: '离线', color: '#64748b' },
  idle: { label: '空闲', color: '#22d3ee' },
  running: { label: '运行中', color: '#34d399' },
  approval: { label: '等待审批', color: '#f59e0b' },
  completed: { label: '已完成', color: '#a78bfa' },
  failed: { label: '异常', color: '#fb7185' },
};
