import { memo } from 'react';
import { Box, Chip, Stack, Typography } from '@mui/material';
import { Handle, Position, type NodeProps } from '@xyflow/react';
import HubRoundedIcon from '@mui/icons-material/HubRounded';
import type { SessionNodeData } from '../graph';
import { STATUS_META } from '../types';

function SessionNode({ data, selected }: NodeProps) {
  const node = data as SessionNodeData;
  const { session, task, semanticStatus } = node;
  const meta = STATUS_META[semanticStatus];
  const title = session.profile?.display_name || `Session ${session.session_id.slice(0, 8)}`;
  const role = session.profile?.primary_role || '尚未发布专家档案';
  return (
    <Box className={`session-node ${selected ? 'session-node--selected' : ''}`} sx={{ '--status-color': meta.color }}>
      <Handle type="target" position={Position.Left} className="mesh-handle" />
      <Stack direction="row" alignItems="flex-start" justifyContent="space-between" spacing={1}>
        <Stack direction="row" spacing={1.1} alignItems="center" minWidth={0}>
          <Box className="session-node__icon"><HubRoundedIcon sx={{ fontSize: 17 }} /></Box>
          <Box minWidth={0}>
            <Typography className="session-node__title" noWrap>{title}</Typography>
            <Typography className="session-node__id" noWrap>{session.session_id}</Typography>
          </Box>
        </Stack>
        <Chip className="status-chip" size="small" label={meta.label} />
      </Stack>
      <Typography className="session-node__role" noWrap>{role}</Typography>
      <Box className="session-node__task">
        <Typography component="span">{task ? task.title : '等待新任务'}</Typography>
        {task && <Typography component="span" className="session-node__task-status">{task.status}</Typography>}
      </Box>
      <Handle type="source" position={Position.Right} className="mesh-handle" />
    </Box>
  );
}

export default memo(SessionNode);
