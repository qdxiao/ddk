import { Box, Typography } from '@mui/material';
import LayersRoundedIcon from '@mui/icons-material/LayersRounded';
import type { NodeProps } from '@xyflow/react';
import type { PartitionNodeData } from '../graph';

export default function PartitionNode({ data }: NodeProps) {
  const group = data as PartitionNodeData;
  return (
    <Box className="partition-node">
      <LayersRoundedIcon sx={{ fontSize: 15, color: '#22d3ee' }} />
      <Typography>{group.label}</Typography>
      <span>{group.count} SESSIONS</span>
    </Box>
  );
}
