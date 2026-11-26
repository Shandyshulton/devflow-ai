import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Activity,
  ArrowRight,
  AtSign,
  BarChart3,
  Bug as BugIcon,
  CheckCircle2,
  ChevronDown,
  Clock,
  Download,
  FileSpreadsheet,
  FolderKanban,
  ListTodo,
  Loader2,
  MessageSquare,
  Printer,
  RefreshCw,
  Sparkles,
} from 'lucide-react';
import {
  activitiesApi,
  bugsApi,
  columnsApi,
  dashboardApi,
  extractErrorMessage,
  notificationsApi,
  projectsApi,
  tasksApi,
} from '../api/client';
import type {
  NotificationItem,
  PriorityLevel,
  Project,
  SectionKey,
  TaskStatus,
  WorkspaceRole,
} from '../types/api';
import { AssigneeBadge } from './AssigneeBadge';
import { Badge } from './Badge';
import { formatRelativeTime } from './EntityDiscussionAndActivity';
import { getDueDateMeta } from './TasksView';
import { useToast } from './Toast';

interface DashboardViewProps {
  projectId: number;
  project?: Project;
  onNavigate: (section: SectionKey) => void;
  currentWorkspaceRole?: WorkspaceRole;
  onOpenNotification?: (notif: NotificationItem) => void;
}

export function DashboardView({
  projectId,
  project,
  onNavigate,
  currentWorkspaceRole = 'owner',
  onOpenNotification,
}: DashboardViewProps) {
  const isViewer = currentWorkspaceRole === 'viewer';
  const queryClient = useQueryClient();
  const { showToast } = useToast();
  const [exportOpen, setExportOpen] = useState(false);
  const [isExportingCSV, setIsExportingCSV] = useState(false);

  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['dashboard-summary', projectId],
    queryFn: () => dashboardApi.getSummary(projectId),
    enabled: projectId > 0,
  });

  const { data: columns = [] } = useQuery({
    queryKey: ['columns', projectId],
    queryFn: () => columnsApi.list(projectId),
    enabled: projectId > 0,
  });

  const { data: allTasks = [] } = useQuery({
    queryKey: ['tasks', projectId, 'all', 'all'],
    queryFn: () => tasksApi.list({ projectId }),
    enabled: projectId > 0,
  });

  const { data: allBugs = [] } = useQuery({
    queryKey: ['bugs', projectId, 'all', 'all', 'all'],
    queryFn: () => bugsApi.list({ projectId }),
    enabled: projectId > 0,
  });

  const { data: recentActivities = [] } = useQuery({
    queryKey: ['project-activities', projectId],
    queryFn: () => activitiesApi.list(projectId, { limit: 12 }),
    enabled: projectId > 0,
  });

  const { data: mentionNotifsData } = useQuery({
    queryKey: ['notifications', 'mentions', projectId],
    queryFn: () => notificationsApi.list({ type: 'mention', limit: 20 }),
    enabled: projectId > 0,
  });

  const projectMentions = (mentionNotifsData?.notifications ?? []).filter(
    (n) => n.project_id === projectId
  );

  const updateTaskMutation = useMutation({
    mutationFn: ({
      id,
      status,
      priority,
    }: {
      id: number;
      status?: TaskStatus;
      priority?: PriorityLevel;
    }) => tasksApi.update(id, { status, priority }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['dashboard-summary'] });
      queryClient.invalidateQueries({ queryKey: ['tasks'] });
      showToast('Task updated.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  if (isLoading) {
    return (
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-df-text">Dashboard</h1>
          <p className="text-sm text-df-text-secondary mt-1">
            Project overview and progress summary.
          </p>
        </div>
        <div className="flex items-center justify-center py-16 text-df-text-secondary gap-2.5">
          <Loader2 className="w-5 h-5 animate-spin text-df-accent" />
          <span className="text-sm">Loading dashboard metrics...</span>
        </div>
      </div>
    );
  }

  if (isError || !data) {
    return (
      <div className="rounded-xl bg-df-surface border border-df-danger/30 p-6 text-center space-y-3">
        <p className="text-sm font-medium text-df-danger">
          Failed to load dashboard: {extractErrorMessage(error)}
        </p>
        <button
          type="button"
          onClick={() => refetch()}
          className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-sm font-medium text-df-text"
        >
          <RefreshCw className="w-4 h-4" />
          Retry
        </button>
      </div>
    );
  }

  const stats = [
    {
      label: 'Total Tasks',
      value: data.total_tasks,
      icon: ListTodo,
      accent: 'text-df-accent',
      bg: 'bg-df-accent/10',
    },
    {
      label: 'Completed',
      value: data.completed_tasks,
      icon: CheckCircle2,
      accent: 'text-df-success',
      bg: 'bg-df-success/10',
    },
    {
      label: 'In Progress',
      value: data.in_progress_tasks,
      icon: Clock,
      accent: 'text-df-info',
      bg: 'bg-df-info/10',
    },
    {
      label: 'Open Bugs',
      value: data.open_bugs,
      icon: BugIcon,
      accent: 'text-df-danger',
      bg: 'bg-df-danger/10',
    },
  ];

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-2xl font-bold text-df-text">Dashboard</h1>
            {project && (
              <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-df-accent/15 border border-df-accent/30 text-xs font-semibold text-df-accent max-w-full truncate">
                <FolderKanban className="w-3.5 h-3.5 shrink-0" />
                <span className="truncate">{project.key} · {project.name}</span>
              </span>
            )}
          </div>
          <p className="text-sm text-df-text-secondary mt-1">
            {project?.description || 'Project overview and progress summary.'}
          </p>
        </div>

        {/* Export Report Dropdown */}
        <div className="relative print-hidden self-start sm:self-center shrink-0">
          <button
            type="button"
            onClick={() => setExportOpen((prev) => !prev)}
            className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg bg-df-surface hover:bg-df-hover border border-df-border text-xs font-semibold text-df-text transition-colors"
          >
            <Download className="w-4 h-4 text-df-accent" />
            Export Report
            <ChevronDown className="w-3.5 h-3.5 text-df-text-muted" />
          </button>

          {exportOpen && (
            <div className="fixed sm:absolute right-3 sm:right-0 left-3 sm:left-auto mt-1.5 w-auto sm:w-52 rounded-xl bg-df-surface border border-df-border shadow-xl z-30 py-1.5 text-xs">
              <button
                type="button"
                disabled={isExportingCSV}
                onClick={async () => {
                  setIsExportingCSV(true);
                  try {
                    await projectsApi.exportCSV(projectId, project?.key);
                    showToast('CSV report downloaded.', 'success');
                  } catch (err) {
                    showToast(extractErrorMessage(err), 'error');
                  } finally {
                    setIsExportingCSV(false);
                    setExportOpen(false);
                  }
                }}
                className="w-full px-3.5 py-2 text-left flex items-center gap-2.5 text-df-text hover:bg-df-hover"
              >
                <FileSpreadsheet className="w-4 h-4 text-emerald-400" />
                <span>Download CSV (.csv)</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  setExportOpen(false);
                  setTimeout(() => window.print(), 60);
                }}
                className="w-full px-3.5 py-2 text-left flex items-center gap-2.5 text-df-text hover:bg-df-hover"
              >
                <Printer className="w-4 h-4 text-indigo-400" />
                <span>Export PDF Report</span>
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Stat Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
        {stats.map(({ label, value, icon: Icon, accent, bg }) => (
          <div
            key={label}
            className="rounded-xl bg-df-surface border border-df-border p-4 sm:p-5 flex items-start justify-between"
          >
            <div>
              <p className="text-xs font-medium uppercase tracking-wider text-df-text-secondary">
                {label}
              </p>
              <p className="text-2xl sm:text-3xl font-bold text-df-text mt-1.5">
                {value}
              </p>
            </div>
            <div className={`p-2.5 rounded-lg ${bg}`}>
              <Icon className={`w-5 h-5 ${accent}`} />
            </div>
          </div>
        ))}
      </div>

      {/* Project Progress Bar */}
      <div className="rounded-xl bg-df-surface border border-df-border p-5 space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold text-df-text">Project Progress</h2>
          <span className="text-sm font-bold text-df-accent">
            {data.completion_percentage}%
          </span>
        </div>
        <div
          className="w-full h-2.5 rounded-full bg-df-raised overflow-hidden"
          role="progressbar"
          aria-valuenow={data.completion_percentage}
          aria-valuemin={0}
          aria-valuemax={100}
        >
          <div
            className="h-full rounded-full bg-df-accent transition-all duration-300"
            style={{ width: `${data.completion_percentage}%` }}
          />
        </div>
        <p className="text-xs text-df-text-secondary">
          {data.total_tasks === 0
            ? 'No tasks in this project yet.'
            : `${data.completed_tasks} of ${data.total_tasks} task${
                data.total_tasks !== 1 ? 's' : ''
              } completed.`}
        </p>
      </div>

      {/* Analytics Charts */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        {/* Chart 1: Task Distribution by Column */}
        <div className="w-full min-w-0 overflow-hidden rounded-xl bg-df-surface border border-df-border p-4 sm:p-5 space-y-4 print-card">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <BarChart3 className="w-4 h-4 text-df-accent" />
              <h2 className="text-sm font-semibold text-df-text">
                Task Distribution by Column
              </h2>
            </div>
            <span className="text-xs text-df-text-muted">{allTasks.length} total</span>
          </div>

          <div className="space-y-2.5">
            {columns.map((col, idx) => {
              const count = allTasks.filter((t) => t.status === col.slug).length;
              const pct = allTasks.length > 0 ? Math.round((count / allTasks.length) * 100) : 0;
              const barColor = col.is_done
                ? 'bg-emerald-500'
                : idx === 0
                ? 'bg-slate-400'
                : 'bg-indigo-500';
              return (
                <div key={col.id} className="space-y-1">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-medium text-df-text truncate">{col.name}</span>
                    <span className="text-df-text-secondary font-semibold">
                      {count} ({pct}%)
                    </span>
                  </div>
                  <div className="w-full h-2 rounded-full bg-df-raised overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all duration-300 ${barColor}`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        {/* Chart 2: Bug Breakdown by Severity & Status */}
        <div className="w-full min-w-0 overflow-hidden rounded-xl bg-df-surface border border-df-border p-4 sm:p-5 space-y-4 print-card">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <BugIcon className="w-4 h-4 text-rose-400" />
              <h2 className="text-sm font-semibold text-df-text">
                Bug Breakdown by Severity &amp; Status
              </h2>
            </div>
            <span className="text-xs text-df-text-muted">{allBugs.length} total</span>
          </div>

          <div className="grid grid-cols-3 gap-2 text-center">
            {[
              {
                label: 'Open',
                count: allBugs.filter((b) => b.status === 'Open').length,
                cls: 'text-rose-400 bg-rose-500/10 border-rose-500/25',
              },
              {
                label: 'In Progress',
                count: allBugs.filter((b) => b.status === 'In Progress').length,
                cls: 'text-amber-400 bg-amber-500/10 border-amber-500/25',
              },
              {
                label: 'Resolved',
                count: allBugs.filter((b) => b.status === 'Resolved').length,
                cls: 'text-emerald-400 bg-emerald-500/10 border-emerald-500/25',
              },
            ].map((s) => (
              <div key={s.label} className={`rounded-lg border p-2.5 ${s.cls}`}>
                <p className="text-lg font-bold">{s.count}</p>
                <p className="text-[11px] font-medium">{s.label}</p>
              </div>
            ))}
          </div>

          <div className="space-y-2">
            {[
              { sev: 'Critical', color: 'bg-rose-500' },
              { sev: 'High', color: 'bg-orange-500' },
              { sev: 'Medium', color: 'bg-amber-400' },
              { sev: 'Low', color: 'bg-sky-400' },
            ].map(({ sev, color }) => {
              const count = allBugs.filter((b) => b.severity === sev).length;
              const pct = allBugs.length > 0 ? Math.round((count / allBugs.length) * 100) : 0;
              return (
                <div key={sev} className="space-y-1">
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-medium text-df-text">{sev}</span>
                    <span className="text-df-text-secondary font-semibold">
                      {count} ({pct}%)
                    </span>
                  </div>
                  <div className="w-full h-1.5 rounded-full bg-df-raised overflow-hidden">
                    <div
                      className={`h-full rounded-full transition-all duration-300 ${color}`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </div>

      {/* Recent Tasks */}
      <div className="rounded-xl bg-df-surface border border-df-border p-5 space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold text-df-text">Recent Tasks</h2>
          <button
            type="button"
            onClick={() => onNavigate('tasks')}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-df-accent hover:text-df-accent-hover transition-colors"
          >
            <span>Open Kanban board</span>
            <ArrowRight className="w-3.5 h-3.5" />
          </button>
        </div>

        {data.recent_tasks.length === 0 ? (
          <p className="text-sm text-df-text-muted py-6 text-center">
            No tasks have been added to this project yet.
          </p>
        ) : (
          <ul className="divide-y divide-df-border-subtle">
            {data.recent_tasks.map((task) => {
              const matchedCol = columns.find((c) => c.slug === task.status);
              return (
                <li
                  key={task.id}
                  className="py-3.5 first:pt-0 last:pb-0 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
                >
                  <div className="min-w-0 space-y-1.5">
                    <p className="text-sm font-medium text-df-text truncate">
                      {task.title}
                    </p>
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge label={task.status} displayText={matchedCol?.name} />
                      <Badge label={task.priority} />
                      <AssigneeBadge assignee={task.assignee} />
                      {(() => {
                        const dueMeta = getDueDateMeta(task.due_date, matchedCol?.is_done);
                        if (!dueMeta) return null;
                        return (
                          <span
                            className={`px-1.5 py-0.5 rounded border text-[10px] font-semibold ${dueMeta.className}`}
                          >
                            {dueMeta.label}
                          </span>
                        );
                      })()}
                    </div>
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    <select
                      aria-label={`Change status for ${task.title}`}
                      value={task.status}
                      disabled={isViewer || updateTaskMutation.isPending}
                      onChange={(e) =>
                        updateTaskMutation.mutate({
                          id: task.id,
                          status: e.target.value,
                        })
                      }
                      className="px-2.5 py-1.5 rounded-lg bg-df-raised border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent disabled:opacity-50"
                    >
                      {columns.length > 0 ? (
                        columns.map((c) => (
                          <option key={c.id} value={c.slug}>
                            {c.name}
                          </option>
                        ))
                      ) : (
                        <>
                          <option value="to-do">To Do</option>
                          <option value="in-progress">In Progress</option>
                          <option value="done">Done</option>
                        </>
                      )}
                    </select>

                    <select
                      aria-label={`Change priority for ${task.title}`}
                      value={task.priority}
                      disabled={isViewer || updateTaskMutation.isPending}
                      onChange={(e) =>
                        updateTaskMutation.mutate({
                          id: task.id,
                          priority: e.target.value as PriorityLevel,
                        })
                      }
                      className="px-2.5 py-1.5 rounded-lg bg-df-raised border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent disabled:opacity-50"
                    >
                      <option value="High">High</option>
                      <option value="Medium">Medium</option>
                      <option value="Low">Low</option>
                    </select>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      {/* Mentions & Recent Project Activity */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        {/* Mentions for You */}
        <div className="w-full min-w-0 overflow-hidden rounded-xl bg-df-surface border border-df-border">
        <div className="px-5 py-4 border-b border-df-border flex items-center justify-between">
          <div className="flex items-center gap-2">
            <AtSign className="w-4 h-4 text-indigo-400" />
            <h2 className="text-base font-semibold text-df-text">Mentions for You</h2>
          </div>
          <span className="text-xs text-df-text-muted">
            {projectMentions.length} in {project?.key || 'project'}
          </span>
        </div>

        {projectMentions.length === 0 ? (
          <div className="py-8 text-center text-sm text-df-text-muted">
            No recent @mentions for you in this project.
          </div>
        ) : (
          <ul className="divide-y divide-df-border-subtle">
            {projectMentions.slice(0, 6).map((m) => (
              <li
                key={m.id}
                className="px-5 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-xs"
              >
                <div className="space-y-1 min-w-0">
                  <div className="flex items-center gap-2">
                    {!m.is_read && (
                      <span className="w-2 h-2 rounded-full bg-indigo-500 shrink-0" />
                    )}
                    <p className="font-semibold text-df-text truncate">{m.title}</p>
                    <span className="text-[11px] text-df-text-muted shrink-0">
                      {formatRelativeTime(m.created_at)}
                    </span>
                  </div>
                  {m.snippet && (
                    <p className="text-df-text-secondary line-clamp-1">“{m.snippet}”</p>
                  )}
                </div>

                {onOpenNotification && (
                  <button
                    type="button"
                    onClick={() => onOpenNotification(m)}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-indigo-500/15 hover:bg-indigo-500/25 text-indigo-400 border border-indigo-500/30 text-xs font-semibold shrink-0 transition-colors"
                  >
                    Open Discussion
                    <ArrowRight className="w-3.5 h-3.5" />
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>

        {/* Recent Project Activity */}
        <div className="w-full min-w-0 overflow-hidden rounded-xl bg-df-surface border border-df-border">
        <div className="px-5 py-4 border-b border-df-border flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Activity className="w-4 h-4 text-df-accent" />
            <h2 className="text-base font-semibold text-df-text">Recent Project Activity</h2>
          </div>
          <span className="text-xs text-df-text-muted">Latest {recentActivities.length} events</span>
        </div>

        {recentActivities.length === 0 ? (
          <div className="py-10 text-center text-sm text-df-text-muted">
            No project activity recorded yet.
          </div>
        ) : (
          <ul className="divide-y divide-df-border-subtle">
            {recentActivities.map((act) => {
              const Icon =
                act.action === 'commented'
                  ? MessageSquare
                  : act.entity_type === 'bug'
                  ? BugIcon
                  : act.entity_type === 'ai' || act.action.includes('_ai')
                  ? Sparkles
                  : ListTodo;

              return (
                <li
                  key={act.id}
                  className="px-5 py-3 flex items-start justify-between gap-3 text-xs"
                >
                  <div className="flex items-start gap-3 min-w-0">
                    <div className="p-1.5 rounded-lg bg-df-raised border border-df-border text-df-accent shrink-0 mt-0.5">
                      <Icon className="w-3.5 h-3.5" />
                    </div>
                    <div className="min-w-0">
                      <p className="text-df-text leading-snug">
                        <strong className="font-semibold">
                          {act.user?.name || `User #${act.user_id}`}
                        </strong>{' '}
                        <span className="text-df-text-secondary">{act.description}</span>
                      </p>
                      {act.entity_code && (
                        <span className="inline-block mt-1 px-1.5 py-0.5 rounded bg-df-raised border border-df-border text-[10px] font-mono text-df-text-muted">
                          {act.entity_code}
                        </span>
                      )}
                    </div>
                  </div>
                  <span className="text-[11px] text-df-text-muted shrink-0">
                    {formatRelativeTime(act.created_at)}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
        </div>
      </div>
    </div>
  );
}
