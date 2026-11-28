import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AppBar, Badge, Box, Button, Chip, CssBaseline, Divider, Drawer, IconButton, InputAdornment,
  List, ListItemButton, ListItemIcon, ListItemText, Paper, Stack, TextField,
  Tab, Tabs, ThemeProvider, Toolbar, Tooltip, Typography, createTheme,
} from '@mui/material';
import AccountTreeRoundedIcon from '@mui/icons-material/AccountTreeRounded';
import AllInclusiveRoundedIcon from '@mui/icons-material/AllInclusiveRounded';
import ChevronLeftRoundedIcon from '@mui/icons-material/ChevronLeftRounded';
import ChevronRightRoundedIcon from '@mui/icons-material/ChevronRightRounded';
import CloseRoundedIcon from '@mui/icons-material/CloseRounded';
import LayersRoundedIcon from '@mui/icons-material/LayersRounded';
import SearchRoundedIcon from '@mui/icons-material/SearchRounded';
import SensorsRoundedIcon from '@mui/icons-material/SensorsRounded';
import TimelineRoundedIcon from '@mui/icons-material/TimelineRounded';
import {
  Background, BackgroundVariant, Controls, MiniMap, ReactFlow, ReactFlowProvider,
  type Edge, type Node, type ReactFlowInstance,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { GetHistory, GetSnapshot } from '../wailsjs/go/main/App';
import { buildTopology } from './graph';
import { sortPartitionsByActivity } from './sidebar';
import PartitionNode from './components/PartitionNode';
import PartitionSeatMap from './components/PartitionSeatMap';
import SessionNode from './components/SessionNode';
import ddkmIcon from './assets/images/ddkm-icon.png';
import type { DelegatedTask, MeshEvent, MeshSession, MeshSnapshot } from './types';
import './App.css';

const DRAWER_OPEN = 264;
const DRAWER_CLOSED = 72;
const EMPTY_SNAPSHOT: MeshSnapshot = { partitions: [], sessions: [], tasks: [], sequence: 0 };
const nodeTypes = { session: SessionNode, partition: PartitionNode };

const theme = createTheme({
  palette: {
    mode: 'dark', primary: { main: '#22d3ee' }, secondary: { main: '#a78bfa' },
    background: { default: '#070b12', paper: '#101722' }, error: { main: '#fb7185' },
    warning: { main: '#f59e0b' }, success: { main: '#34d399' },
  },
  shape: { borderRadius: 12 },
  typography: { fontFamily: 'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif', button: { textTransform: 'none', fontWeight: 650 } },
  components: { MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' } } }, MuiTooltip: { defaultProps: { arrow: true } } },
});

type Detail = { kind: 'session'; value: MeshSession } | { kind: 'task'; value: DelegatedTask } | null;

function eventTitle(event: MeshEvent): string {
  const labels: Record<string, string> = {
    'partition.created': '创建分区', 'partition.renamed': '重命名分区', 'partition.deleted': '删除分区',
    'session.joined': 'Session 加入', 'session.moved': 'Session 移动', 'session.started': 'Session 上线',
    'session.ended': 'Session 离线', 'profile.published': '发布专家档案', 'task.created': '创建任务',
    'session.runtime_status_changed': '运行状态变化',
    'task.delivered': '任务送达', 'task.submitted': '提交任务', 'task.completed': '任务完成',
    'task.failed': '任务失败', 'task.cancelled': '任务取消', 'task.revision_requested': '请求返工',
    'turn.started': '开始处理用户任务', 'turn.completed': '本轮结束', 'turn.interrupted': '本轮中断',
    'approval.required': '等待权限审批', 'tool.started': '工具开始', 'tool.completed': '工具完成',
  };
  return labels[event.type] || event.type;
}

function eventTone(event: MeshEvent): string {
  if (/failed|cancelled|interrupted/.test(event.type)) return '#fb7185';
  if (event.type === 'approval.required' || event.type.includes('revision')) return '#f59e0b';
  if (/completed|published/.test(event.type)) return '#a78bfa';
  if (/started|created|delivered/.test(event.type)) return '#34d399';
  return '#22d3ee';
}

function shortID(value?: string): string { return value ? `${value.slice(0, 8)}…` : ''; }

function sessionName(snapshot: MeshSnapshot, id?: string): string {
  if (!id) return '—';
  const session = snapshot.sessions.find((item) => item.session_id === id);
  return session?.profile?.display_name || shortID(id);
}

function AppContent() {
  const [snapshot, setSnapshot] = useState<MeshSnapshot>(EMPTY_SNAPSHOT);
  const [events, setEvents] = useState<MeshEvent[]>([]);
  const [liveEvents, setLiveEvents] = useState<MeshEvent[]>([]);
  const [eventView, setEventView] = useState<'live' | 'history'>('live');
  const [eventSearch, setEventSearch] = useState('');
  const [historyExhausted, setHistoryExhausted] = useState(false);
  const [partitionID, setPartitionID] = useState(() => localStorage.getItem('ddk.partition') || 'all');
  const [drawerOpen, setDrawerOpen] = useState(() => localStorage.getItem('ddk.sidebar') !== 'closed');
  const [search, setSearch] = useState('');
  const [nodes, setNodes] = useState<Node[]>([]);
  const [edges, setEdges] = useState<Edge[]>([]);
  const [detail, setDetail] = useState<Detail>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const flow = useRef<ReactFlowInstance<Node, Edge> | null>(null);

  const refresh = useCallback(async () => {
    try {
      const [nextSnapshot, history] = await Promise.all([GetSnapshot(), GetHistory(0, '', 250)]);
      setSnapshot((nextSnapshot || EMPTY_SNAPSHOT) as MeshSnapshot);
      setEvents(((history || []) as MeshEvent[]).sort((a, b) => b.sequence - a.sequence));
      setHistoryExhausted((history || []).length < 250);
      setError('');
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally { setLoading(false); }
  }, []);

  useEffect(() => {
    void refresh();
    const cancel = EventsOn('mesh:event', (incoming: MeshEvent) => {
      setLiveEvents((current) => [incoming, ...current.filter((item) => item.id !== incoming.id)].slice(0, 250));
      setEvents((current) => [incoming, ...current.filter((item) => item.id !== incoming.id)]);
      void GetSnapshot().then((value) => setSnapshot((value || EMPTY_SNAPSHOT) as MeshSnapshot));
    });
    return cancel;
  }, [refresh]);

  useEffect(() => {
    if (partitionID !== 'all' && !snapshot.partitions.some((partition) => partition.id === partitionID)) setPartitionID('all');
  }, [partitionID, snapshot.partitions]);

  useEffect(() => {
    localStorage.setItem('ddk.partition', partitionID);
    localStorage.setItem('ddk.sidebar', drawerOpen ? 'open' : 'closed');
  }, [drawerOpen, partitionID]);

  const visibleEvents = useMemo(() => events.filter((event) => partitionID === 'all' || event.partition_id === partitionID), [events, partitionID]);
  const sortedPartitions = useMemo(() => sortPartitionsByActivity(snapshot, events), [events, snapshot]);
  const panelEvents = useMemo(() => {
    const source = eventView === 'live' ? liveEvents : events;
    const query = eventSearch.trim().toLowerCase();
    return source.filter((event) => {
      if (partitionID !== 'all' && event.partition_id !== partitionID) return false;
      if (!query) return true;
      return [event.type, event.status, event.task_id, event.session_id, event.source_session_id, event.target_session_id,
        event.details?.title, event.details?.objective, event.details?.result, event.details?.error, event.details?.review_feedback]
        .filter(Boolean).join(' ').toLowerCase().includes(query);
    });
  }, [eventSearch, eventView, events, liveEvents, partitionID]);

  const loadOlder = async () => {
    const before = events.reduce((oldest, event) => Math.min(oldest, event.sequence), Number.MAX_SAFE_INTEGER);
    if (!Number.isFinite(before) || before === Number.MAX_SAFE_INTEGER) return;
    const older = (await GetHistory(before, '', 250)) as MeshEvent[];
    setEvents((current) => [...current, ...older.filter((item) => !current.some((existing) => existing.id === item.id))].sort((a, b) => b.sequence - a.sequence));
    setHistoryExhausted(older.length < 250);
  };

  useEffect(() => {
    let active = true;
    void buildTopology(snapshot, partitionID, visibleEvents, search).then((graph) => {
      if (!active) return;
      setNodes(graph.nodes); setEdges(graph.edges);
      window.setTimeout(() => flow.current?.fitView({ padding: 0.16, duration: 450 }), 30);
    });
    return () => { active = false; };
  }, [partitionID, search, snapshot, visibleEvents]);

  const selectPartition = (id: string) => { setPartitionID(id); setDetail(null); };
  const focusEvent = (event: MeshEvent) => {
    const sessionID = event.target_session_id || event.session_id || event.source_session_id;
    if (sessionID) {
      const session = snapshot.sessions.find((candidate) => candidate.session_id === sessionID);
      if (session && partitionID !== 'all' && session.partition_id !== partitionID) selectPartition(session.partition_id);
      if (session) setDetail({ kind: 'session', value: session });
      window.setTimeout(() => {
        const node = flow.current?.getNode(sessionID);
        if (node) flow.current?.setCenter(node.position.x + 138, node.position.y + 63, { zoom: 1.08, duration: 500 });
      }, 100);
    }
    if (event.task_id) {
      const task = snapshot.tasks.find((candidate) => candidate.id === event.task_id);
      if (task) setDetail({ kind: 'task', value: task });
    }
  };

  const alertCount = (id: string) => snapshot.tasks.filter((task) => task.partition_id === id && ['failed', 'cancelled', 'submitted', 'revision_requested'].includes(task.status)).length;
  const selectedName = partitionID === 'all' ? '全部分区' : snapshot.partitions.find((item) => item.id === partitionID)?.name || '分区';
  const drawerWidth = drawerOpen ? DRAWER_OPEN : DRAWER_CLOSED;

  return (
    <Box className="app-shell">
      <Box className="window-drag-strip" aria-hidden="true" />
      <Drawer variant="permanent" className="partition-drawer" sx={{ width: drawerWidth, '& .MuiDrawer-paper': { width: drawerWidth } }}>
        <Box className="brand-row">
          <Box component="img" className="brand-mark" src={ddkmIcon} alt="ddkm" draggable={false} />
          {drawerOpen && <Box><Typography className="brand-title">DDKM</Typography><Typography className="brand-subtitle">SESSION MESH</Typography></Box>}
        </Box>
        <Divider />
        <List className="partition-list">
          <Tooltip title={drawerOpen ? '' : '全部'} placement="right">
            <ListItemButton selected={partitionID === 'all'} onClick={() => selectPartition('all')}>
              <ListItemIcon><AllInclusiveRoundedIcon /></ListItemIcon>
              {drawerOpen && <ListItemText primary="全部" secondary={`${snapshot.sessions.length} sessions`} />}
            </ListItemButton>
          </Tooltip>
          {drawerOpen && <Typography className="list-overline">CODEX 分区</Typography>}
          {sortedPartitions.map((partition) => {
            const count = snapshot.sessions.filter((session) => session.partition_id === partition.id).length;
            const alerts = alertCount(partition.id);
            return <Tooltip key={partition.id} title={drawerOpen ? '' : partition.name} placement="right">
              <ListItemButton selected={partitionID === partition.id} onClick={() => selectPartition(partition.id)}>
                <ListItemIcon><Badge badgeContent={alerts} color="warning"><LayersRoundedIcon /></Badge></ListItemIcon>
                {drawerOpen && <ListItemText primary={partition.name} secondary={`${count} sessions`} />}
              </ListItemButton>
            </Tooltip>;
          })}
        </List>
        <Box className="drawer-footer"><Tooltip title={drawerOpen ? '收起侧栏' : '展开侧栏'} placement="right"><IconButton onClick={() => setDrawerOpen((value) => !value)}>{drawerOpen ? <ChevronLeftRoundedIcon /> : <ChevronRightRoundedIcon />}</IconButton></Tooltip></Box>
      </Drawer>

      <Box className="main-column" sx={{ marginLeft: `${drawerWidth}px` }}>
        <AppBar position="static" color="transparent" elevation={0} className="top-bar">
          <Toolbar>
            <Box minWidth={180}><Typography className="page-title">{selectedName}</Typography><Typography className="page-subtitle">只读观测 · 分区隔离</Typography></Box>
            <TextField className="mesh-search" size="small" value={search} onChange={(event) => setSearch(event.target.value)} placeholder="搜索 Session、角色或能力" InputProps={{ startAdornment: <InputAdornment position="start"><SearchRoundedIcon /></InputAdornment> }} />
            <Chip className="live-chip" icon={<SensorsRoundedIcon />} label={error ? 'Core 不可用' : loading ? '正在连接' : '实时'} color={error ? 'error' : 'success'} variant="outlined" />
          </Toolbar>
        </AppBar>

        <Box className="workspace">
          <Box className={`canvas-wrap ${partitionID === 'all' ? 'canvas-wrap--seat-map' : ''}`}>
            {error && <Paper className="error-banner">{error}</Paper>}
            {partitionID === 'all' ? <PartitionSeatMap snapshot={snapshot} events={events} partitions={sortedPartitions} search={search} onSelect={selectPartition} /> : <>
            {!loading && nodes.length === 0 && <Box className="empty-state"><AccountTreeRoundedIcon /><Typography variant="h6">这里还没有可显示的 Session</Typography><Typography>Session 上线并发布档案后，会自动出现在当前分区。</Typography></Box>}
            <ReactFlow nodes={nodes} edges={edges} nodeTypes={nodeTypes} onInit={(instance) => { flow.current = instance; }}
              onNodeClick={(_, node) => { if (node.type === 'session') { const session = snapshot.sessions.find((item) => item.session_id === node.id); if (session) setDetail({ kind: 'session', value: session }); } }}
              onEdgeClick={(_, edge) => { const task = snapshot.tasks.find((item) => item.id === edge.id); if (task) setDetail({ kind: 'task', value: task }); }}
              nodesDraggable={false} nodesConnectable={false} elementsSelectable minZoom={0.2} maxZoom={1.8} fitView>
              <Background variant={BackgroundVariant.Dots} gap={22} size={1} color="#263244" />
              <Controls showInteractive={false} />
              <MiniMap className="mesh-minimap" pannable zoomable nodeColor={(node) => node.type === 'partition' ? '#132333' : '#22d3ee'} />
            </ReactFlow>
            </>}
          </Box>
          <Paper className="event-panel" square elevation={0}>
            <Box className="event-panel__header">
              <Stack direction="row" spacing={1} alignItems="center"><TimelineRoundedIcon /><Typography>事件日志</Typography></Stack>
              <Tabs value={eventView} onChange={(_, value) => setEventView(value)} className="event-tabs">
                <Tab value="live" label={`实时 ${liveEvents.length}`} />
                <Tab value="history" label={`历史 ${events.length}`} />
              </Tabs>
              <TextField size="small" value={eventSearch} onChange={(event) => setEventSearch(event.target.value)} placeholder="搜索任务、输入或结果" className="event-search" InputProps={{ startAdornment: <InputAdornment position="start"><SearchRoundedIcon /></InputAdornment> }} />
              <Typography>{panelEvents.length} EVENTS · SEQ {snapshot.sequence}</Typography>
            </Box>
            <Box className="event-list">
              {panelEvents.length === 0 && <Typography className="event-empty">{eventView === 'live' ? '等待新的实时事件' : '暂无历史事件'}</Typography>}
              {panelEvents.map((event) => <Box className="event-row" key={event.id} onClick={() => focusEvent(event)}>
                <Typography className="event-time">{eventView === 'history' ? new Date(event.timestamp).toLocaleString('zh-CN', { hour12: false }) : new Date(event.timestamp).toLocaleTimeString('zh-CN', { hour12: false })}</Typography>
                <Box className="event-dot" sx={{ backgroundColor: eventTone(event), boxShadow: `0 0 10px ${eventTone(event)}66` }} />
                <Typography className="event-name">{eventTitle(event)}</Typography>
                <Typography className="event-route">{event.source_session_id || event.target_session_id ? `${sessionName(snapshot, event.source_session_id)} → ${sessionName(snapshot, event.target_session_id)}` : sessionName(snapshot, event.session_id)}</Typography>
                <Typography className="event-context">{event.details?.title || String(event.safe_metadata?.tool_name || event.safe_metadata?.name || '')}</Typography>
                <Typography className="event-id">{shortID(event.task_id || event.session_id || event.target_session_id)}</Typography>
              </Box>)}
              {eventView === 'history' && !historyExhausted && <Box className="history-more"><Button size="small" variant="outlined" onClick={() => void loadOlder()}>加载更早记录</Button></Box>}
            </Box>
          </Paper>
        </Box>
      </Box>
      {detail && <DetailPanel detail={detail} events={events} snapshot={snapshot} onClose={() => setDetail(null)} />}
    </Box>
  );
}

function DetailPanel({ detail, events, snapshot, onClose }: { detail: Exclude<Detail, null>; events: MeshEvent[]; snapshot: MeshSnapshot; onClose: () => void }) {
  const isSession = detail.kind === 'session';
  const session = isSession ? detail.value : null;
  const task = !isSession ? detail.value : null;
  const related = events
    .filter((event) => isSession ? [event.session_id, event.source_session_id, event.target_session_id].includes(session!.session_id) : event.task_id === task!.id)
    .sort((a, b) => isSession ? b.sequence - a.sequence : a.sequence - b.sequence)
    .slice(0, isSession ? 12 : 100);
  return <Paper className="detail-panel" elevation={18}>
    <Box className="detail-header"><Box><Typography className="detail-kicker">{isSession ? 'EXPERT SESSION' : 'DELEGATED TASK'}</Typography><Typography variant="h6">{isSession ? session!.profile?.display_name || shortID(session!.session_id) : task!.title}</Typography></Box><IconButton onClick={onClose}><CloseRoundedIcon /></IconButton></Box>
    <Divider />
    <Box className="detail-body">
      {isSession ? <>
        <DetailField label="主要职责" value={session!.profile?.primary_role || '尚未发布专家档案'} />
        <DetailField label="简介" value={session!.profile?.summary || '—'} />
        <DetailField label="Session ID" value={session!.session_id} mono />
        <DetailField label="工作目录" value={session!.cwd || '—'} mono />
        <Typography className="detail-label">擅长领域</Typography>
        <Stack direction="row" gap={0.8} flexWrap="wrap">{session!.profile?.expertise?.map((item) => <Chip key={item.name} size="small" label={item.name} />) || <Typography>—</Typography>}</Stack>
        <Typography className="detail-label">明确边界</Typography>
        {(session!.profile?.out_of_scope || []).map((item) => <Typography className="detail-list" key={item}>• {item}</Typography>)}
      </> : <>
        <DetailField label="状态" value={task!.status} /><DetailField label="任务 ID" value={task!.id} mono />
        <DetailField label="委派者" value={`${sessionName(snapshot, task!.from_session_id)} · ${task!.from_session_id}`} mono />
        <DetailField label="执行者" value={`${sessionName(snapshot, task!.to_session_id)} · ${task!.to_session_id}`} mono />
        <DetailField label="父任务" value={task!.parent_task_id || '根任务'} mono />
        <DetailField label="尝试 / 返工" value={`${task!.attempt || 1} / ${task!.revision_count || 0}`} />
        <DetailField label="更新时间" value={new Date(task!.updated_at).toLocaleString('zh-CN', { hour12: false })} />
        <LogBlock label="任务输入" value={task!.objective} />
        {!!task!.context?.length && <LogBlock label="上下文" value={task!.context.join('\n')} />}
        <LogBlock label="期望输出" value={task!.expected_output || '—'} />
        {!!task!.acceptance_criteria?.length && <LogBlock label="验收条件" value={task!.acceptance_criteria.map((item, index) => `${index + 1}. ${item}`).join('\n')} />}
        <LogBlock label="执行结果" value={task!.result || '—'} tone="result" />
        {!!task!.review_feedback && <LogBlock label="审核 / 返工意见" value={task!.review_feedback} tone="warning" />}
        {!!task!.error && <LogBlock label="失败原因" value={task!.error} tone="error" />}
      </>}
      <Divider sx={{ my: 2 }} /><Typography className="detail-label">{isSession ? '最近活动' : '完整流程日志'}</Typography>
      {related.map((event) => <Box className="detail-event-card" key={event.id}>
        <Box className="detail-event">
          <Box sx={{ backgroundColor: eventTone(event) }} /><span>{eventTitle(event)}</span><time>{new Date(event.timestamp).toLocaleString('zh-CN', { hour12: false })}</time>
        </Box>
        {!isSession && <>
          <Typography className="event-route-detail">{sessionName(snapshot, event.source_session_id)} → {sessionName(snapshot, event.target_session_id)}</Typography>
          {!!event.details?.result && <Typography className="event-payload"><b>结果</b>{event.details.result}</Typography>}
          {!!event.details?.review_feedback && <Typography className="event-payload"><b>审核</b>{event.details.review_feedback}</Typography>}
          {!!event.details?.error && <Typography className="event-payload event-payload--error"><b>异常</b>{event.details.error}</Typography>}
        </>}
      </Box>)}
    </Box>
  </Paper>;
}

function DetailField({ label, value, mono = false }: { label: string; value: string; mono?: boolean }) {
  return <Box className="detail-field"><Typography className="detail-label">{label}</Typography><Typography className={mono ? 'mono' : ''}>{value}</Typography></Box>;
}

function LogBlock({ label, value, tone = '' }: { label: string; value: string; tone?: string }) {
  return <Box className={`log-block ${tone ? `log-block--${tone}` : ''}`}><Typography className="detail-label">{label}</Typography><Typography component="pre">{value}</Typography></Box>;
}

export default function App() { return <ThemeProvider theme={theme}><CssBaseline /><ReactFlowProvider><AppContent /></ReactFlowProvider></ThemeProvider>; }
