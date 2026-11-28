import { describe, expect, it } from 'vitest';
import { sortPartitionsByActivity } from './sidebar';
import type { MeshSnapshot } from './types';

const snapshot: MeshSnapshot = {
  sequence: 4,
  partitions: [
    { id: 'old', name: '旧分区', kind: 'codex-app-section', key: 'old', created_at: '', updated_at: '' },
    { id: 'running', name: '运行分区', kind: 'codex-app-section', key: 'running', created_at: '', updated_at: '' },
    { id: 'recent', name: '最近分区', kind: 'codex-app-section', key: 'recent', created_at: '', updated_at: '' },
  ],
  sessions: [
    { session_id: 's-old', partition_id: 'old', status: 'active', last_seen_at: '2026-09-26T06:00:00Z' },
    { session_id: 's-running', partition_id: 'running', status: 'active', last_seen_at: '2026-09-26T01:00:00Z' },
    { session_id: 's-recent', partition_id: 'recent', status: 'active', last_seen_at: '2026-09-26T01:00:00Z' },
  ],
  tasks: [{
    id: 'task', partition_id: 'running', from_session_id: 's-running', to_session_id: 's-running',
    title: '正在执行', objective: 'test', status: 'running', created_at: '2026-09-26T01:00:00Z', updated_at: '2026-09-26T01:01:00Z',
  }],
};

describe('sortPartitionsByActivity', () => {
  it('puts running partitions first, then sorts the rest by recent activity', () => {
    const events = [
      { id: 'old-event', sequence: 1, timestamp: '2026-09-26T02:00:00Z', partition_id: 'old', session_id: 's-old', type: 'turn.completed' },
      { id: 'recent-event', sequence: 2, timestamp: '2026-09-26T03:00:00Z', partition_id: 'recent', session_id: 's-recent', type: 'turn.completed' },
    ];
    expect(sortPartitionsByActivity(snapshot, events).map((partition) => partition.id))
      .toEqual(['running', 'recent', 'old']);
  });

  it('keeps idle custom sections ahead of private sessions and ignores sync-only events', () => {
    const withPrivate: MeshSnapshot = {
      ...snapshot,
      partitions: [
        snapshot.partitions[0],
        { id: 'private', name: 'Private session', kind: 'codex-app-private', key: 'private', created_at: '', updated_at: '' },
      ],
      sessions: [
        snapshot.sessions[0],
        { session_id: 's-private', partition_id: 'private', status: 'active', runtime_status: 'idle', last_seen_at: '2026-09-26T08:00:00Z' },
      ],
      tasks: [],
    };
    const events = [{
      id: 'sync', sequence: 10, timestamp: '2026-09-26T08:00:00Z', partition_id: 'private',
      session_id: 's-private', type: 'session.runtime_status_changed', status: 'idle',
    }];
    expect(sortPartitionsByActivity(withPrivate, events).map((partition) => partition.id))
      .toEqual(['old', 'private']);
  });
});
