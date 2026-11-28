import { Box, Chip, Stack, Tooltip, Typography } from '@mui/material';
import EventSeatRoundedIcon from '@mui/icons-material/EventSeatRounded';
import { sessionState } from '../graph';
import type { MeshEvent, MeshSession, MeshSnapshot, Partition, SemanticStatus } from '../types';
import { STATUS_META } from '../types';

const SEATS_PER_ROW = 6;
const statusPriority: SemanticStatus[] = ['running', 'approval', 'failed', 'completed', 'idle', 'offline'];

type SeatInfo = {
  partition: Partition;
  sessions: Array<{ session: MeshSession; status: SemanticStatus }>;
  status: SemanticStatus;
};

function partitionInfo(snapshot: MeshSnapshot, events: MeshEvent[], partition: Partition): SeatInfo {
  const sessions = snapshot.sessions
    .filter((session) => session.partition_id === partition.id)
    .map((session) => ({ session, status: sessionState(session, snapshot.tasks, events).status }));
  const status = statusPriority.find((candidate) => sessions.some((item) => item.status === candidate)) || 'offline';
  return { partition, sessions, status };
}

function matchesSearch(info: SeatInfo, query: string): boolean {
  if (!query) return true;
  return [info.partition.name, ...info.sessions.flatMap(({ session }) => [
    session.session_id, session.profile?.display_name, session.profile?.primary_role, session.profile?.summary,
  ])].filter(Boolean).join(' ').toLowerCase().includes(query);
}

function seatCode(index: number): string {
  return `${String.fromCharCode(65 + Math.floor(index / SEATS_PER_ROW))}${index % SEATS_PER_ROW + 1}`;
}

function SeatPopup({ info }: { info: SeatInfo }) {
  const meta = STATUS_META[info.status];
  return <Box className="seat-popup">
    <Stack direction="row" alignItems="center" justifyContent="space-between" gap={2}>
      <Box minWidth={0}>
        <Typography className="seat-popup__kicker">DDK PARTITION</Typography>
        <Typography className="seat-popup__title">{info.partition.name}</Typography>
      </Box>
      <Chip size="small" label={meta.label} sx={{ color: meta.color, borderColor: `${meta.color}66`, background: `${meta.color}14` }} variant="outlined" />
    </Stack>
    <Typography className="seat-popup__count">{info.sessions.length} SESSIONS · 点击进入分区</Typography>
    <Box className="seat-popup__sessions">
      {info.sessions.length === 0 && <Typography className="seat-popup__empty">暂无 Session</Typography>}
      {info.sessions.map(({ session, status }) => {
        const sessionMeta = STATUS_META[status];
        return <Box className="seat-popup__session" key={session.session_id}>
          <Box className="seat-popup__dot" sx={{ backgroundColor: sessionMeta.color, boxShadow: `0 0 9px ${sessionMeta.color}66` }} />
          <Box minWidth={0}>
            <Typography className="seat-popup__session-name" noWrap>{session.profile?.display_name || `Session ${session.session_id.slice(0, 8)}`}</Typography>
            <Typography className="seat-popup__session-role" noWrap>{session.profile?.primary_role || session.session_id}</Typography>
          </Box>
          <Typography className="seat-popup__session-status" sx={{ color: sessionMeta.color }}>{sessionMeta.label}</Typography>
        </Box>;
      })}
    </Box>
  </Box>;
}

function PartitionSeat({ info, code, onSelect }: { info: SeatInfo; code: string; onSelect: (partitionID: string) => void }) {
  const meta = STATUS_META[info.status];
  return <Tooltip title={<SeatPopup info={info} />} placement="top" enterDelay={180} leaveDelay={120}
    slotProps={{ tooltip: { className: 'partition-seat-tooltip' }, popper: { className: 'partition-seat-popper' } }}>
    <Box component="button" type="button" className={`partition-seat partition-seat--${info.status}`} sx={{ '--seat-color': meta.color }} onClick={() => onSelect(info.partition.id)}>
      <Box className="partition-seat__chair"><EventSeatRoundedIcon /></Box>
      <Typography className="partition-seat__code">{code}</Typography>
      <Typography className="partition-seat__name" noWrap>{info.partition.name}</Typography>
      <Typography className="partition-seat__count">{info.sessions.length}</Typography>
    </Box>
  </Tooltip>;
}

export default function PartitionSeatMap({ snapshot, events, partitions, search, onSelect }: {
  snapshot: MeshSnapshot;
  events: MeshEvent[];
  partitions: Partition[];
  search: string;
  onSelect: (partitionID: string) => void;
}) {
  const query = search.trim().toLowerCase();
  const seats = partitions.map((partition) => partitionInfo(snapshot, events, partition)).filter((info) => matchesSearch(info, query));
  const rows = Array.from({ length: Math.ceil(seats.length / SEATS_PER_ROW) }, (_, index) => seats.slice(index * SEATS_PER_ROW, (index + 1) * SEATS_PER_ROW));

  return <Box className="seat-map">
    <Box className="cinema-screen-wrap"><Box className="cinema-screen" /><Typography>DDKM SESSION MESH · 全部分区</Typography></Box>
    <Stack className="seat-legend" direction="row" gap={2.2} justifyContent="center" flexWrap="wrap">
      {(['running', 'approval', 'idle', 'offline'] as SemanticStatus[]).map((status) => <Stack key={status} direction="row" gap={0.7} alignItems="center">
        <Box className="seat-legend__dot" sx={{ backgroundColor: STATUS_META[status].color }} /><Typography>{STATUS_META[status].label}</Typography>
      </Stack>)}
    </Stack>
    {seats.length === 0 && <Box className="seat-map__empty"><EventSeatRoundedIcon /><Typography>没有符合条件的分区</Typography></Box>}
    <Box className="seat-rows">
      {rows.map((row, rowIndex) => <Box className="seat-row" key={rowIndex}>
        <Typography className="seat-row__label">{String.fromCharCode(65 + rowIndex)}</Typography>
        <Box className="seat-row__group">{row.slice(0, 3).map((info, column) => <PartitionSeat key={info.partition.id} info={info} code={seatCode(rowIndex * SEATS_PER_ROW + column)} onSelect={onSelect} />)}</Box>
        <Box className="seat-row__aisle" />
        <Box className="seat-row__group">{row.slice(3).map((info, column) => <PartitionSeat key={info.partition.id} info={info} code={seatCode(rowIndex * SEATS_PER_ROW + column + 3)} onSelect={onSelect} />)}</Box>
      </Box>)}
    </Box>
  </Box>;
}
