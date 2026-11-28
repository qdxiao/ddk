import ELK from 'elkjs/lib/elk.bundled.js';
import type { Edge, Node } from '@xyflow/react';
import type { DelegatedTask, MeshEvent, MeshSession, MeshSnapshot, SemanticStatus } from './types';

const elk = new ELK();
const WIDTH = 276;
const HEIGHT = 126;

export type SessionNodeData = {
  session: MeshSession;
  task?: DelegatedTask;
  semanticStatus: SemanticStatus;
  compact?: boolean;
  [key: string]: unknown;
};

export type PartitionNodeData = {
  label: string;
  count: number;
  [key: string]: unknown;
};

const activeTaskStates = new Set(['queued', 'running', 'revision_requested', 'submitted']);
const failedEventStates = new Set(['failed', 'cancelled', 'interrupted', 'security_error']);
const sessionStateEventTypes = new Set([
  'session.ended', 'session.runtime_status_changed', 'turn.started', 'turn.completed', 'turn.interrupted',
  'approval.required', 'tool.started', 'tool.completed',
]);

export function sessionState(session: MeshSession, tasks: DelegatedTask[], events: MeshEvent[]): { status: SemanticStatus; task?: DelegatedTask } {
  // Terminal task history belongs to edges and the event timeline. It must not
  // permanently poison both endpoint sessions (for example, an old delivery
  // failure followed by several accepted tasks).
  const task = tasks
    .filter((task) => task.from_session_id === session.session_id || task.to_session_id === session.session_id)
    .filter((task) => activeTaskStates.has(task.status))
    .sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at))[0];
  const latestEvent = [...events]
    // Only lifecycle observations describe the session itself. Task events can
    // mention two sessions and are rendered on their own edge instead.
    .filter((event) => event.session_id === session.session_id && sessionStateEventTypes.has(event.type))
    .sort((a, b) => b.sequence - a.sequence)[0];
	const runtimeIsNewer = Boolean(session.runtime_updated_at)
		&& Date.parse(session.runtime_updated_at || '') >= Date.parse(latestEvent?.timestamp || '');

  if (session.status !== 'active' || latestEvent?.type === 'session.ended') return { status: 'offline' };
	if (latestEvent?.type === 'session.runtime_status_changed') {
		if (latestEvent.status === 'running') return { status: 'running', task };
		if (latestEvent.status === 'approval') return { status: 'approval', task };
		if (latestEvent.status === 'failed') return { status: 'failed' };
		if (latestEvent.status === 'idle') return { status: 'idle' };
	}
	if (runtimeIsNewer && session.runtime_status === 'failed') return { status: 'failed' };
	if (runtimeIsNewer && session.runtime_status === 'approval') return { status: 'approval', task };
  if (latestEvent?.type === 'approval.required' && latestEvent.status === 'waiting_approval') return { status: 'approval', task };
  if (task?.status === 'running' || task?.status === 'queued' || task?.status === 'revision_requested') return { status: 'running', task };
  if (task?.status === 'submitted') return { status: 'approval', task };
	if (runtimeIsNewer && session.runtime_status === 'running') return { status: 'running', task };
	if (runtimeIsNewer && session.runtime_status === 'idle') return { status: 'idle' };
  if (latestEvent?.status && failedEventStates.has(latestEvent.status)) return { status: 'failed' };
  if (latestEvent?.type === 'turn.started' || latestEvent?.type === 'tool.started' || latestEvent?.type === 'tool.completed') return { status: 'running' };
  if (latestEvent?.type === 'turn.completed') return { status: 'completed' };
  return { status: 'idle' };
}

function taskColor(status: string): string {
  if (status === 'failed' || status === 'cancelled') return '#fb7185';
  if (status === 'submitted' || status === 'revision_requested') return '#f59e0b';
  if (status === 'accepted' || status === 'completed') return '#a78bfa';
  return '#34d399';
}

function graphEdges(tasks: DelegatedTask[], visible: Set<string>): Edge[] {
  return tasks
    .filter((task) => visible.has(task.from_session_id) && visible.has(task.to_session_id))
    .map((task) => ({
      id: task.id,
      source: task.from_session_id,
      target: task.to_session_id,
      label: task.title,
      type: 'smoothstep',
      animated: ['queued', 'running', 'revision_requested'].includes(task.status),
      data: { task },
      markerEnd: { type: 'arrowclosed' as const, color: taskColor(task.status) },
      style: { stroke: taskColor(task.status), strokeWidth: 1.7 },
      labelStyle: { fill: '#cbd5e1', fontSize: 10, fontFamily: 'JetBrains Mono, monospace' },
      labelBgStyle: { fill: '#0f172a', fillOpacity: 0.94 },
      labelBgPadding: [6, 4] as [number, number],
      labelBgBorderRadius: 4,
    }));
}

export async function buildTopology(snapshot: MeshSnapshot, partitionID: string, events: MeshEvent[], search: string): Promise<{ nodes: Node[]; edges: Edge[] }> {
  const query = search.trim().toLowerCase();
  const sessions = snapshot.sessions.filter((session) => {
    if (partitionID !== 'all' && session.partition_id !== partitionID) return false;
    if (!query) return true;
    return [session.session_id, session.profile?.display_name, session.profile?.primary_role, session.profile?.summary]
      .filter(Boolean).join(' ').toLowerCase().includes(query);
  });
  const visible = new Set(sessions.map((session) => session.session_id));
  const tasks = snapshot.tasks.filter((task) => visible.has(task.from_session_id) && visible.has(task.to_session_id));
  const edges = graphEdges(tasks, visible);

  if (partitionID === 'all') {
    const nodes: Node[] = [];
    const partitions = snapshot.partitions.filter((partition) => sessions.some((session) => session.partition_id === partition.id));
    partitions.forEach((partition, index) => {
      const members = sessions.filter((session) => session.partition_id === partition.id);
      const columns = Math.min(2, Math.max(1, members.length));
      const rows = Math.max(1, Math.ceil(members.length / columns));
      const width = columns * (WIDTH + 28) + 44;
      const height = rows * (HEIGHT + 28) + 76;
      const x = (index % 2) * 710;
      const y = Math.floor(index / 2) * 430;
      nodes.push({ id: `partition:${partition.id}`, type: 'partition', position: { x, y }, data: { label: partition.name, count: members.length }, style: { width, height }, selectable: false, draggable: false });
      members.forEach((session, memberIndex) => {
        const state = sessionState(session, tasks, events);
        nodes.push({
          id: session.session_id,
          type: 'session',
          parentId: `partition:${partition.id}`,
          extent: 'parent',
          position: { x: 24 + (memberIndex % columns) * (WIDTH + 28), y: 56 + Math.floor(memberIndex / columns) * (HEIGHT + 28) },
          data: { session, task: state.task, semanticStatus: state.status, compact: true },
          style: { width: WIDTH, height: HEIGHT },
        });
      });
    });
    return { nodes, edges };
  }

  const layout = await elk.layout({
    id: 'root',
    layoutOptions: {
      'elk.algorithm': 'layered',
      'elk.direction': 'RIGHT',
      'elk.spacing.nodeNode': '74',
      'elk.layered.spacing.nodeNodeBetweenLayers': '128',
      'elk.padding': '[top=56,left=56,bottom=56,right=56]',
    },
    children: sessions.map((session) => ({ id: session.session_id, width: WIDTH, height: HEIGHT })),
    edges: tasks.map((task) => ({ id: task.id, sources: [task.from_session_id], targets: [task.to_session_id] })),
  });
  const positions = new Map(layout.children?.map((node) => [node.id, { x: node.x ?? 0, y: node.y ?? 0 }]));
  const nodes: Node[] = sessions.map((session) => {
    const state = sessionState(session, tasks, events);
    return {
      id: session.session_id,
      type: 'session',
      position: positions.get(session.session_id) ?? { x: 0, y: 0 },
      data: { session, task: state.task, semanticStatus: state.status },
      style: { width: WIDTH, height: HEIGHT },
    };
  });
  return { nodes, edges };
}
