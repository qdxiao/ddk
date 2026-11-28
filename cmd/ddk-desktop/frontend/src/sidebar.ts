import { sessionState } from './graph';
import type { MeshEvent, MeshSnapshot, Partition, SemanticStatus } from './types';

type RankedPartition = {
  partition: Partition;
  statusRank: number;
  kindRank: number;
  lastActivity: number;
};

const meaningfulEventTypes = new Set([
  'session.started', 'profile.published', 'turn.started', 'turn.completed', 'turn.interrupted',
  'approval.required', 'tool.started', 'tool.completed', 'task.created', 'task.delivered',
  'task.submitted', 'task.completed', 'task.failed', 'task.cancelled', 'task.revision_requested',
]);

function timestamp(value?: string): number {
  if (!value) return 0;
  const parsed = Date.parse(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

function statusRank(status: SemanticStatus): number {
  if (status === 'running') return 0;
  if (status === 'approval') return 1;
  return 2;
}

function eventBelongsTo(event: MeshEvent, partitionID: string, members: Set<string>): boolean {
  if (event.partition_id === partitionID) return true;
  return [event.session_id, event.source_session_id, event.target_session_id]
    .some((sessionID) => Boolean(sessionID && members.has(sessionID)));
}

export function sortPartitionsByActivity(snapshot: MeshSnapshot, events: MeshEvent[]): Partition[] {
  const ranked: RankedPartition[] = snapshot.partitions.map((partition) => {
    const sessions = snapshot.sessions.filter((session) => session.partition_id === partition.id);
    const members = new Set(sessions.map((session) => session.session_id));
    const partitionEvents = events.filter((event) => eventBelongsTo(event, partition.id, members));
    const states = sessions.map((session) => sessionState(session, snapshot.tasks, partitionEvents).status);
    const rank = states.reduce((best, status) => Math.min(best, statusRank(status)), 2);
    const eventActivity = partitionEvents
      .filter((event) => meaningfulEventTypes.has(event.type))
      .reduce((latest, event) => Math.max(latest, timestamp(event.timestamp)), 0);
    const taskActivity = snapshot.tasks
      .filter((task) => task.partition_id === partition.id)
      .reduce((latest, task) => Math.max(latest, timestamp(task.updated_at)), 0);
    const profileActivity = sessions.reduce((latest, session) => Math.max(latest, timestamp(session.profile?.updated_at)), 0);
    // Reconciliation refreshes last_seen_at for every discovered session, so it
    // is only a fallback. Letting it outrank real task/event activity would make
    // every partition look equally recent after each daemon pass.
    const observedActivity = sessions.reduce((latest, session) => Math.max(latest, timestamp(session.last_seen_at)), 0);
    const meaningfulActivity = Math.max(eventActivity, taskActivity, profileActivity);
    return {
      partition,
      statusRank: rank,
      kindRank: partition.kind === 'codex-app-private' ? 1 : 0,
      lastActivity: meaningfulActivity || observedActivity,
    };
  });

  return ranked.sort((left, right) =>
    left.statusRank - right.statusRank
    || left.kindRank - right.kindRank
    || right.lastActivity - left.lastActivity
    || left.partition.name.localeCompare(right.partition.name, 'zh-CN')
    || left.partition.id.localeCompare(right.partition.id)
  ).map(({ partition }) => partition);
}
