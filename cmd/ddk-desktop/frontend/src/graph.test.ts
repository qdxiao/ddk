import { describe, expect, it } from 'vitest';
import { sessionState } from './graph';
import type { DelegatedTask, MeshEvent, MeshSession } from './types';

const session: MeshSession = {
  session_id: 'session-a',
  partition_id: 'partition-a',
  status: 'active',
  last_seen_at: '2026-09-25T21:00:00+08:00',
};

function task(status: string, updatedAt: string, id = status): DelegatedTask {
  return {
    id,
    partition_id: 'partition-a',
    from_session_id: 'session-a',
    to_session_id: 'session-b',
    title: id,
    objective: '',
    status,
    created_at: updatedAt,
    updated_at: updatedAt,
  };
}

function event(sequence: number, type: string, status: string): MeshEvent {
  return { id: String(sequence), sequence, timestamp: '2026-09-25T21:00:00+08:00', session_id: 'session-a', type, status };
}

describe('sessionState', () => {
  it('does not let an old failed task poison the current session state', () => {
    const tasks = [
      task('failed', '2026-09-25T18:21:23+08:00', 'old-failure'),
      task('accepted', '2026-09-25T21:46:15+08:00', 'new-success'),
    ];
    expect(sessionState(session, tasks, [])).toEqual({ status: 'idle' });
  });

  it('uses the newest active task instead of terminal history', () => {
    const running = task('running', '2026-09-25T22:00:00+08:00', 'current');
    expect(sessionState(session, [task('failed', '2026-09-25T18:00:00+08:00'), running], [])).toEqual({ status: 'running', task: running });
  });

  it('uses session lifecycle events but ignores task events naming the session', () => {
    const taskFailure: MeshEvent = { ...event(2, 'task.failed', 'failed'), session_id: undefined, target_session_id: 'session-a' };
    expect(sessionState(session, [], [event(1, 'turn.completed', 'completed'), taskFailure])).toEqual({ status: 'completed' });
  });

  it('shows approval and offline lifecycle states', () => {
    expect(sessionState(session, [], [event(1, 'approval.required', 'waiting_approval')]).status).toBe('approval');
    expect(sessionState(session, [], [event(2, 'session.ended', 'offline')]).status).toBe('offline');
  });

  it('uses reconciled Codex runtime status when lifecycle hooks are unavailable', () => {
    const runtimeSession = { ...session, runtime_status: 'running' as const, runtime_updated_at: '2026-09-25T22:00:00+08:00' };
    expect(sessionState(runtimeSession, [], [event(1, 'turn.completed', 'completed')]).status).toBe('running');
    expect(sessionState({ ...runtimeSession, runtime_status: 'idle' }, [], [event(1, 'tool.started', 'running')]).status).toBe('idle');
  });

  it('consumes runtime transition events as session state', () => {
    expect(sessionState(session, [], [event(3, 'session.runtime_status_changed', 'running')]).status).toBe('running');
    expect(sessionState(session, [], [event(4, 'session.runtime_status_changed', 'idle')]).status).toBe('idle');
  });
});
