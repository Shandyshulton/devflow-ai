import React, { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Calendar,
  Check,
  CheckSquare,
  GripVertical,
  LayoutTemplate,
  Loader2,
  MessageSquare,
  MoreVertical,
  Pencil,
  Plus,
  Trash2,
  X,
} from 'lucide-react';
import { columnsApi, extractErrorMessage, tasksApi, templatesApi } from '../api/client';
import type {
  BoardColumn,
  CreateTaskPayload,
  PriorityLevel,
  Task,
  UpdateTaskPayload,
  User,
  WorkspaceRole,
} from '../types/api';
import { AssigneeBadge } from './AssigneeBadge';
import { Badge } from './Badge';
import { EntityDiscussionAndActivity } from './EntityDiscussionAndActivity';
import { useToast } from './Toast';

interface TasksViewProps {
  projectId: number;
  users: User[];
  currentWorkspaceRole?: WorkspaceRole;
  deepLinkTaskId?: number | null;
  onClearDeepLink?: () => void;
  quickOpenCreate?: boolean;
  onClearQuickCreate?: () => void;
}

export function getDueDateMeta(
  dueDateIso?: string | null,
  isDoneColumn = false
): { label: string; className: string } | null {
  if (!dueDateIso) return null;
  const datePart = dueDateIso.slice(0, 10);
  const [y, m, d] = datePart.split('-').map(Number);
  if (!y || !m || !d) return null;
  const dueLocal = new Date(y, m - 1, d);
  const now = new Date();
  const todayLocal = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const diffDays = Math.round((dueLocal.getTime() - todayLocal.getTime()) / 86400000);
  const shortDate = dueLocal.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });

  if (!isDoneColumn && diffDays < 0) {
    return {
      label: `Overdue · ${shortDate}`,
      className: 'bg-df-danger/15 text-df-danger border-df-danger/30',
    };
  }
  if (!isDoneColumn && diffDays === 0) {
    return {
      label: `Due Today · ${shortDate}`,
      className: 'bg-df-warning/15 text-df-warning border-df-warning/30',
    };
  }
  if (!isDoneColumn && diffDays === 1) {
    return {
      label: `Due Tomorrow · ${shortDate}`,
      className: 'bg-df-warning/15 text-df-warning border-df-warning/30',
    };
  }
  return {
    label: shortDate,
    className: 'bg-df-surface text-df-text-muted border-df-border',
  };
}

export function TasksView({
  projectId,
  users,
  currentWorkspaceRole = 'owner',
  deepLinkTaskId = null,
  onClearDeepLink,
  quickOpenCreate = false,
  onClearQuickCreate,
}: TasksViewProps) {
  const canEditTasks = currentWorkspaceRole !== 'viewer';
  const canManageBoard =
    currentWorkspaceRole === 'owner' || currentWorkspaceRole === 'admin';
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [statusFilter, setStatusFilter] = useState<string>('all');
  const [priorityFilter, setPriorityFilter] = useState<string>('all');
  const [draggedTaskId, setDraggedTaskId] = useState<number | null>(null);
  const [dragOverSlug, setDragOverSlug] = useState<string | null>(null);

  // Add Task modal
  const [addOpen, setAddOpen] = useState(false);
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [status, setStatus] = useState<string>('');
  const [priority, setPriority] = useState<PriorityLevel>('Medium');
  const [assigneeId, setAssigneeId] = useState<string>('');
  const [dueDate, setDueDate] = useState<string>('');
  const [titleError, setTitleError] = useState('');

  // Edit Task modal
  const [editingTask, setEditingTask] = useState<Task | null>(null);
  const [editTitle, setEditTitle] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editStatus, setEditStatus] = useState<string>('');
  const [editPriority, setEditPriority] = useState<PriorityLevel>('Medium');
  const [editAssigneeId, setEditAssigneeId] = useState<string>('');
  const [editDueDate, setEditDueDate] = useState<string>('');
  const [editTitleError, setEditTitleError] = useState('');
  const [newSubtaskTitle, setNewSubtaskTitle] = useState('');

  // Templates modal
  const [templatesOpen, setTemplatesOpen] = useState(false);

  // Add / Edit Column modals & menu
  const [openColMenuId, setOpenColMenuId] = useState<number | null>(null);
  const [addColOpen, setAddColOpen] = useState(false);
  const [newColName, setNewColName] = useState('');
  const [newColIsDone, setNewColIsDone] = useState(false);
  const [newColError, setNewColError] = useState('');

  const [editingCol, setEditingCol] = useState<BoardColumn | null>(null);
  const [editColName, setEditColName] = useState('');
  const [editColIsDone, setEditColIsDone] = useState(false);
  const [editColError, setEditColError] = useState('');

  // Queries
  const { data: columns = [], isLoading: columnsLoading } = useQuery({
    queryKey: ['columns', projectId],
    queryFn: () => columnsApi.list(projectId),
    enabled: projectId > 0,
  });

  const { data: tasks = [], isLoading: tasksLoading, isError, error } = useQuery({
    queryKey: ['tasks', projectId, statusFilter, priorityFilter],
    queryFn: () =>
      tasksApi.list({
        projectId,
        status: statusFilter,
        priority: priorityFilter,
      }),
    enabled: projectId > 0,
  });

  const { data: templates = [] } = useQuery({
    queryKey: ['kanban-templates'],
    queryFn: templatesApi.list,
    enabled: templatesOpen,
  });

  const invalidateAll = () => {
    queryClient.invalidateQueries({ queryKey: ['tasks'] });
    queryClient.invalidateQueries({ queryKey: ['columns', projectId] });
    queryClient.invalidateQueries({ queryKey: ['dashboard-summary'] });
    queryClient.invalidateQueries({ queryKey: ['bugs'] });
    queryClient.invalidateQueries({ queryKey: ['project-activities', projectId] });
    queryClient.invalidateQueries({ queryKey: ['notifications'] });
  };

  // Task Mutations
  const createTaskMutation = useMutation({
    mutationFn: (payload: CreateTaskPayload) => tasksApi.create(payload),
    onSuccess: () => {
      invalidateAll();
      setAddOpen(false);
      setTitle('');
      setDescription('');
      setStatus('');
      setPriority('Medium');
      setAssigneeId('');
      setTitleError('');
      showToast('Task added successfully.', 'success');
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const updateTaskMutation = useMutation({
    mutationFn: ({ id, payload }: { id: number; payload: UpdateTaskPayload }) =>
      tasksApi.update(id, payload),
    onSuccess: () => {
      invalidateAll();
      setEditingTask(null);
      showToast('Task updated.', 'success');
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const deleteTaskMutation = useMutation({
    mutationFn: (id: number) => tasksApi.remove(id),
    onSuccess: () => {
      invalidateAll();
      showToast('Task deleted.', 'info');
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const createSubtaskMutation = useMutation({
    mutationFn: ({ taskId, title }: { taskId: number; title: string }) =>
      tasksApi.createSubtask(taskId, title),
    onSuccess: (created) => {
      setNewSubtaskTitle('');
      setEditingTask((prev) =>
        prev ? { ...prev, subtasks: [...(prev.subtasks ?? []), created] } : prev
      );
      invalidateAll();
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const toggleSubtaskMutation = useMutation({
    mutationFn: ({
      taskId,
      subtaskId,
      isCompleted,
    }: {
      taskId: number;
      subtaskId: number;
      isCompleted: boolean;
    }) => tasksApi.updateSubtask(taskId, subtaskId, { is_completed: isCompleted }),
    onSuccess: (updated) => {
      setEditingTask((prev) =>
        prev
          ? {
              ...prev,
              subtasks: (prev.subtasks ?? []).map((s) =>
                s.id === updated.id ? updated : s
              ),
            }
          : prev
      );
      invalidateAll();
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const deleteSubtaskMutation = useMutation({
    mutationFn: ({ taskId, subtaskId }: { taskId: number; subtaskId: number }) =>
      tasksApi.deleteSubtask(taskId, subtaskId),
    onSuccess: (_void, vars) => {
      setEditingTask((prev) =>
        prev
          ? {
              ...prev,
              subtasks: (prev.subtasks ?? []).filter((s) => s.id !== vars.subtaskId),
            }
          : prev
      );
      invalidateAll();
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  // Template & Column Mutations
  const applyTemplateMutation = useMutation({
    mutationFn: (templateId: string) => projectsApiApplyTemplate(projectId, templateId),
    onSuccess: () => {
      setStatusFilter('all');
      invalidateAll();
      setTemplatesOpen(false);
      showToast('Kanban template applied to project.', 'success');
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const createColMutation = useMutation({
    mutationFn: () =>
      columnsApi.create(projectId, {
        name: newColName.trim(),
        is_done: newColIsDone,
      }),
    onSuccess: (created) => {
      invalidateAll();
      setAddColOpen(false);
      setNewColName('');
      setNewColIsDone(false);
      setNewColError('');
      showToast(`Column "${created.name}" added.`, 'success');
    },
    onError: (err) => setNewColError(extractErrorMessage(err)),
  });

  const updateColMutation = useMutation({
    mutationFn: () =>
      columnsApi.update(projectId, editingCol!.id, {
        name: editColName.trim(),
        is_done: editColIsDone,
      }),
    onSuccess: (updated) => {
      invalidateAll();
      setEditingCol(null);
      showToast(`Column "${updated.name}" updated.`, 'success');
    },
    onError: (err) => setEditColError(extractErrorMessage(err)),
  });

  const deleteColMutation = useMutation({
    mutationFn: (colId: number) => columnsApi.remove(projectId, colId),
    onSuccess: () => {
      setStatusFilter('all');
      invalidateAll();
      setOpenColMenuId(null);
      showToast('Column deleted; tasks moved to first column.', 'info');
    },
    onError: (err) => showToast(extractErrorMessage(err), 'error'),
  });

  const openAddTaskModal = (defaultSlug?: string) => {
    setStatus(defaultSlug || columns[0]?.slug || 'to-do');
    setTitle('');
    setDescription('');
    setPriority('Medium');
    setAssigneeId('');
    setDueDate('');
    setTitleError('');
    setAddOpen(true);
  };

  useEffect(() => {
    if (quickOpenCreate && canEditTasks) {
      openAddTaskModal();
      onClearQuickCreate?.();
    }
  }, [quickOpenCreate]);

  const handleCreateSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) {
      setTitleError('Task title is required.');
      return;
    }
    setTitleError('');
    createTaskMutation.mutate({
      project_id: projectId,
      title: title.trim(),
      description: description.trim(),
      status: status || columns[0]?.slug || 'to-do',
      priority,
      assignee_id: assigneeId ? Number(assigneeId) : null,
      due_date: dueDate || null,
    });
  };

  const openEditModal = (task: Task) => {
    setEditingTask(task);
    setEditTitle(task.title);
    setEditDesc(task.description || '');
    setEditStatus(task.status);
    setEditPriority(task.priority);
    setEditAssigneeId(task.assignee_id ? String(task.assignee_id) : '');
    setEditDueDate(task.due_date ? task.due_date.slice(0, 10) : '');
    setEditTitleError('');
    setNewSubtaskTitle('');
  };

  useEffect(() => {
    if (!deepLinkTaskId || tasks.length === 0) return;
    const target = tasks.find((t) => t.id === deepLinkTaskId);
    if (target) {
      openEditModal(target);
      onClearDeepLink?.();
    }
  }, [deepLinkTaskId, tasks]);

  const handleEditSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingTask) return;
    if (!editTitle.trim()) {
      setEditTitleError('Task title is required.');
      return;
    }
    setEditTitleError('');
    updateTaskMutation.mutate({
      id: editingTask.id,
      payload: {
        title: editTitle.trim(),
        description: editDesc.trim(),
        status: editStatus,
        priority: editPriority,
        assignee_id: editAssigneeId ? Number(editAssigneeId) : null,
        due_date: editDueDate ? editDueDate : null,
      },
    });
  };

  const handleDropOnColumn = (targetSlug: string) => {
    setDragOverSlug(null);
    if (draggedTaskId == null) return;
    const task = tasks.find((t) => t.id === draggedTaskId);
    setDraggedTaskId(null);
    if (!task || task.status.toLowerCase() === targetSlug.toLowerCase()) return;
    updateTaskMutation.mutate({
      id: task.id,
      payload: { status: targetSlug },
    });
  };

  const visibleColumns =
    statusFilter === 'all'
      ? columns
      : columns.filter((c) => c.slug.toLowerCase() === statusFilter.toLowerCase());

  const isLoading = columnsLoading || tasksLoading;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-df-text">Tasks · Kanban Board</h1>
          <p className="text-sm text-df-text-secondary mt-1">
            Drag tasks across columns, customize workflow stages, or apply a preset template.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {canManageBoard && (
            <button
              type="button"
              onClick={() => setTemplatesOpen(true)}
              className="inline-flex items-center gap-2 px-3.5 py-2.5 rounded-lg bg-df-surface hover:bg-df-hover border border-df-border text-sm font-medium text-df-text transition-colors"
            >
              <LayoutTemplate className="w-4 h-4 text-df-accent" />
              Templates
            </button>
          )}
          {canEditTasks && (
            <button
              type="button"
              onClick={() => openAddTaskModal()}
              className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-medium transition-colors"
            >
              <Plus className="w-4 h-4" />
              Add Task
            </button>
          )}
        </div>
      </div>

      {/* Filter Bar */}
      <div className="rounded-xl bg-df-surface border border-df-border p-4 flex flex-wrap items-center gap-2">
        <div className="flex items-center gap-2">
          <label htmlFor="task-filter-status" className="text-xs font-medium text-df-text-secondary">
            Status
          </label>
          <select
            id="task-filter-status"
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
            className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
          >
            <option value="all">All Columns</option>
            {columns.map((c) => (
              <option key={c.id} value={c.slug}>
                {c.name}
              </option>
            ))}
          </select>
        </div>

        <div className="flex items-center gap-2">
          <label
            htmlFor="task-filter-priority"
            className="text-xs font-medium text-df-text-secondary"
          >
            Priority
          </label>
          <select
            id="task-filter-priority"
            value={priorityFilter}
            onChange={(e) => setPriorityFilter(e.target.value)}
            className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
          >
            <option value="all">All Priorities</option>
            <option value="High">High</option>
            <option value="Medium">Medium</option>
            <option value="Low">Low</option>
          </select>
        </div>

        {(statusFilter !== 'all' || priorityFilter !== 'all') && (
          <button
            type="button"
            onClick={() => {
              setStatusFilter('all');
              setPriorityFilter('all');
            }}
            className="px-3 py-1.5 rounded-lg text-xs font-medium text-df-text-secondary hover:text-df-text hover:bg-df-hover transition-colors"
          >
            Clear
          </button>
        )}
      </div>

      {/* Dynamic Kanban Board */}
      {isLoading ? (
        <div className="flex items-center justify-center py-16 text-df-text-secondary gap-2.5">
          <Loader2 className="w-5 h-5 animate-spin text-df-accent" />
          <span className="text-sm">Loading Kanban board...</span>
        </div>
      ) : isError ? (
        <div className="rounded-xl bg-df-surface border border-df-danger/30 p-6 text-sm text-df-danger">
          Failed to load tasks: {extractErrorMessage(error)}
        </div>
      ) : (
        <div className="flex items-start gap-4 overflow-x-auto pb-4 snap-x snap-mandatory">
          {visibleColumns.map((col) => {
            const colTasks = tasks.filter(
              (t) => t.status.toLowerCase() === col.slug.toLowerCase()
            );
            const isDragTarget = dragOverSlug === col.slug;

            return (
              <div
                key={col.id}
                onDragOver={(e) => {
                  e.preventDefault();
                  if (dragOverSlug !== col.slug) setDragOverSlug(col.slug);
                }}
                onDragLeave={() => {
                  if (dragOverSlug === col.slug) setDragOverSlug(null);
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  handleDropOnColumn(col.slug);
                }}
                className={`w-[280px] sm:w-[320px] shrink-0 snap-start rounded-xl bg-df-surface border transition-colors flex flex-col max-h-[72vh] ${
                  isDragTarget ? 'border-df-accent ring-2 ring-df-accent/30' : 'border-df-border'
                }`}
              >
                {/* Column Header */}
                <div className="px-4 py-3 border-b border-df-border-subtle flex items-center justify-between gap-2 relative">
                  <div className="flex items-center gap-2 min-w-0">
                    <h2 className="text-sm font-semibold text-df-text truncate">
                      {col.name}
                    </h2>
                    <span className="px-2 py-0.5 rounded-full bg-df-raised border border-df-border text-[11px] font-semibold text-df-text-secondary">
                      {colTasks.length}
                    </span>
                    {col.is_done && (
                      <span className="px-1.5 py-0.5 rounded bg-df-success/15 text-df-success text-[10px] font-semibold">
                        Done
                      </span>
                    )}
                  </div>

                  {canManageBoard && (
                    <div className="relative">
                      <button
                        type="button"
                        onClick={() =>
                          setOpenColMenuId(openColMenuId === col.id ? null : col.id)
                        }
                        aria-label={`Column options for ${col.name}`}
                        className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover transition-colors"
                      >
                        <MoreVertical className="w-4 h-4" />
                      </button>

                      {openColMenuId === col.id && (
                        <div className="absolute right-0 mt-1 w-40 rounded-lg bg-df-surface border border-df-border shadow-lg z-20 py-1 text-xs">
                          <button
                            type="button"
                            onClick={() => {
                              setOpenColMenuId(null);
                              setEditingCol(col);
                              setEditColName(col.name);
                              setEditColIsDone(col.is_done);
                              setEditColError('');
                            }}
                            className="w-full px-3 py-2 text-left flex items-center gap-2 text-df-text hover:bg-df-hover"
                          >
                            <Pencil className="w-3.5 h-3.5" />
                            Rename / Edit
                          </button>
                          {columns.length > 1 && (
                            <button
                              type="button"
                              disabled={deleteColMutation.isPending}
                              onClick={() => deleteColMutation.mutate(col.id)}
                              className="w-full px-3 py-2 text-left flex items-center gap-2 text-df-danger hover:bg-df-danger/10"
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                              Delete Column
                            </button>
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>

                {/* Column Cards */}
                <div className="p-3 space-y-2.5 overflow-y-auto flex-1">
                  {colTasks.length === 0 ? (
                    <p className="text-xs text-df-text-muted text-center py-6 border border-dashed border-df-border rounded-lg">
                      No tasks here
                    </p>
                  ) : (
                    colTasks.map((task) => (
                      <div
                        key={task.id}
                        draggable={canEditTasks}
                        onDragStart={() => {
                          if (canEditTasks) setDraggedTaskId(task.id);
                        }}
                        onDragEnd={() => {
                          setDraggedTaskId(null);
                          setDragOverSlug(null);
                        }}
                        className={`rounded-lg bg-df-raised border border-df-border p-3 space-y-2.5 hover:border-df-accent/40 transition-colors ${
                          canEditTasks ? 'cursor-grab active:cursor-grabbing' : ''
                        }`}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="flex items-start gap-1.5 min-w-0">
                            {canEditTasks && (
                              <GripVertical className="w-4 h-4 text-df-text-muted shrink-0 mt-0.5" />
                            )}
                            <button
                              type="button"
                              onClick={() => openEditModal(task)}
                              className="text-left text-sm font-semibold text-df-text hover:text-df-accent leading-snug transition-colors"
                            >
                              {task.title}
                            </button>
                          </div>

                          <div className="flex items-center gap-1 shrink-0">
                            <button
                              type="button"
                              onClick={() => openEditModal(task)}
                              aria-label={`Open discussion for ${task.title}`}
                              title="Comments & Activity"
                              className="p-1 rounded text-df-text-muted hover:text-df-accent hover:bg-df-accent/10"
                            >
                              <MessageSquare className="w-3.5 h-3.5" />
                            </button>
                            {canEditTasks && (
                              <>
                                <button
                                  type="button"
                                  onClick={() => openEditModal(task)}
                                  aria-label={`Edit task ${task.title}`}
                                  className="p-1 rounded text-df-text-muted hover:text-df-accent hover:bg-df-accent/10"
                                >
                                  <Pencil className="w-3.5 h-3.5" />
                                </button>
                                <button
                                  type="button"
                                  disabled={deleteTaskMutation.isPending}
                                  onClick={() => deleteTaskMutation.mutate(task.id)}
                                  aria-label={`Delete task ${task.title}`}
                                  className="p-1 rounded text-df-text-muted hover:text-df-danger hover:bg-df-danger/10"
                                >
                                  <Trash2 className="w-3.5 h-3.5" />
                                </button>
                              </>
                            )}
                          </div>
                        </div>

                        {task.description && (
                          <p className="text-xs text-df-text-secondary line-clamp-2 pl-5">
                            {task.description}
                          </p>
                        )}

                        <div className="flex flex-wrap items-center gap-1.5 pl-5">
                          <Badge label={task.priority} />
                          <AssigneeBadge assignee={task.assignee} />
                          {(() => {
                            const dueMeta = getDueDateMeta(task.due_date, col.is_done);
                            if (!dueMeta) return null;
                            return (
                              <span
                                className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded border text-[10px] font-semibold ${dueMeta.className}`}
                              >
                                <Calendar className="w-2.5 h-2.5" />
                                {dueMeta.label}
                              </span>
                            );
                          })()}
                          {task.subtasks && task.subtasks.length > 0 && (
                            <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-df-surface border border-df-border text-[10px] font-semibold text-df-text-secondary">
                              <CheckSquare className="w-2.5 h-2.5 text-df-accent" />
                              {task.subtasks.filter((s) => s.is_completed).length}/
                              {task.subtasks.length}
                            </span>
                          )}
                        </div>

                        <div className="pt-1.5 border-t border-df-border-subtle flex items-center justify-between gap-2">
                          <select
                            aria-label={`Status for ${task.title}`}
                            value={task.status}
                            disabled={!canEditTasks || updateTaskMutation.isPending}
                            onChange={(e) =>
                              updateTaskMutation.mutate({
                                id: task.id,
                                payload: { status: e.target.value },
                              })
                            }
                            className="w-full px-2 py-1 rounded bg-df-surface border border-df-border text-[11px] font-medium text-df-text focus:outline-none focus:border-df-accent disabled:opacity-50"
                          >
                            {columns.map((c) => (
                              <option key={c.id} value={c.slug}>
                                {c.name}
                              </option>
                            ))}
                          </select>
                        </div>
                      </div>
                    ))
                  )}
                </div>

                {/* Column Footer Quick Add */}
                {canEditTasks && (
                  <div className="p-2.5 border-t border-df-border-subtle">
                    <button
                      type="button"
                      onClick={() => openAddTaskModal(col.slug)}
                      className="w-full flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-medium text-df-text-secondary hover:text-df-text hover:bg-df-hover transition-colors"
                    >
                      <Plus className="w-3.5 h-3.5" />
                      Add task
                    </button>
                  </div>
                )}
              </div>
            );
          })}

          {/* + Add Column Button */}
          {canManageBoard && (
            <button
              type="button"
              onClick={() => {
                setNewColName('');
                setNewColIsDone(false);
                setNewColError('');
                setAddColOpen(true);
              }}
              className="w-[280px] sm:w-64 shrink-0 snap-start h-28 rounded-xl border-2 border-dashed border-df-border hover:border-df-accent/60 bg-df-surface/50 hover:bg-df-surface flex flex-col items-center justify-center gap-1.5 text-sm font-medium text-df-text-secondary hover:text-df-accent transition-colors"
            >
              <Plus className="w-5 h-5" />
              <span>Add Column</span>
            </button>
          )}
        </div>
      )}

      {/* Templates Modal */}
      {templatesOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="templates-modal-title"
        >
          <div className="w-full max-w-2xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border shrink-0">
              <h2 id="templates-modal-title" className="text-base font-semibold text-df-text">
                Apply Kanban Board Template
              </h2>
              <button
                type="button"
                onClick={() => setTemplatesOpen(false)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
                aria-label="Close modal"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="p-5 space-y-4 overflow-y-auto">
              <p className="text-xs text-df-text-secondary">
                Applying a template replaces this project&apos;s current columns and adds the
                template&apos;s starter tasks (existing tasks are safely remapped).
              </p>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
                {templates.map((tpl) => (
                  <div
                    key={tpl.id}
                    className="rounded-xl bg-df-raised border border-df-border p-4 flex flex-col justify-between gap-3"
                  >
                    <div>
                      <h3 className="text-sm font-semibold text-df-text">{tpl.name}</h3>
                      <p className="text-xs text-df-text-secondary mt-1">{tpl.description}</p>
                      <div className="flex flex-wrap gap-1.5 mt-3">
                        {tpl.columns.map((c) => (
                          <span
                            key={c.slug}
                            className="px-2 py-0.5 rounded bg-df-surface border border-df-border text-[11px] font-medium text-df-text"
                          >
                            {c.name}
                          </span>
                        ))}
                      </div>
                    </div>

                    <div className="flex items-center justify-between pt-2 border-t border-df-border-subtle">
                      <span className="text-[11px] text-df-text-muted">
                        {tpl.tasks.length} starter task{tpl.tasks.length !== 1 ? 's' : ''}
                      </span>
                      <button
                        type="button"
                        disabled={applyTemplateMutation.isPending}
                        onClick={() => applyTemplateMutation.mutate(tpl.id)}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-xs font-medium transition-colors"
                      >
                        {applyTemplateMutation.isPending ? (
                          <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        ) : (
                          <Check className="w-3.5 h-3.5" />
                        )}
                        Apply
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Add Column Modal */}
      {addColOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-sm max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border">
              <h2 className="text-base font-semibold text-df-text">Add Kanban Column</h2>
              <button
                type="button"
                onClick={() => setAddColOpen(false)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!newColName.trim()) {
                  setNewColError('Column name is required.');
                  return;
                }
                createColMutation.mutate();
              }}
              className="p-5 space-y-4"
            >
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Column Name <span className="text-df-danger">*</span>
                </label>
                <input
                  type="text"
                  value={newColName}
                  onChange={(e) => {
                    setNewColName(e.target.value);
                    if (newColError) setNewColError('');
                  }}
                  placeholder="e.g. QA Review"
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
                {newColError && <p className="text-xs text-df-danger mt-1">{newColError}</p>}
              </div>

              <label className="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={newColIsDone}
                  onChange={(e) => setNewColIsDone(e.target.checked)}
                  className="w-4 h-4 rounded border-df-border text-df-accent"
                />
                <span className="text-xs text-df-text">
                  Counts as completed (&ldquo;Done&rdquo; stage)
                </span>
              </label>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setAddColOpen(false)}
                  className="px-3.5 py-2 rounded-lg text-sm text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={createColMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-medium"
                >
                  {createColMutation.isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                  Add Column
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Edit Column Modal */}
      {editingCol && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-sm max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border">
              <h2 className="text-base font-semibold text-df-text">Edit Column</h2>
              <button
                type="button"
                onClick={() => setEditingCol(null)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!editColName.trim()) {
                  setEditColError('Column name is required.');
                  return;
                }
                updateColMutation.mutate();
              }}
              className="p-5 space-y-4"
            >
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Column Name <span className="text-df-danger">*</span>
                </label>
                <input
                  type="text"
                  value={editColName}
                  onChange={(e) => {
                    setEditColName(e.target.value);
                    if (editColError) setEditColError('');
                  }}
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
                {editColError && <p className="text-xs text-df-danger mt-1">{editColError}</p>}
              </div>

              <label className="inline-flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={editColIsDone}
                  onChange={(e) => setEditColIsDone(e.target.checked)}
                  className="w-4 h-4 rounded border-df-border text-df-accent"
                />
                <span className="text-xs text-df-text">
                  Counts as completed (&ldquo;Done&rdquo; stage)
                </span>
              </label>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setEditingCol(null)}
                  className="px-3.5 py-2 rounded-lg text-sm text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={updateColMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-medium"
                >
                  {updateColMutation.isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                  Save
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Add Task Modal */}
      {addOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="add-task-title"
        >
          <div className="w-full max-w-lg max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border">
              <h2 id="add-task-title" className="text-base font-semibold text-df-text">
                Add New Task
              </h2>
              <button
                type="button"
                onClick={() => setAddOpen(false)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
                aria-label="Close modal"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form onSubmit={handleCreateSubmit} className="p-5 space-y-4">
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Title <span className="text-df-danger">*</span>
                </label>
                <input
                  type="text"
                  value={title}
                  onChange={(e) => {
                    setTitle(e.target.value);
                    if (titleError) setTitleError('');
                  }}
                  placeholder="Short task title"
                  maxLength={200}
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
                {titleError && <p className="text-xs text-df-danger mt-1">{titleError}</p>}
              </div>

              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Description
                </label>
                <textarea
                  rows={3}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="Optional technical description"
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Column / Status
                  </label>
                  <select
                    value={status}
                    onChange={(e) => setStatus(e.target.value)}
                    className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  >
                    {columns.map((c) => (
                      <option key={c.id} value={c.slug}>
                        {c.name}
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Priority
                  </label>
                  <select
                    value={priority}
                    onChange={(e) => setPriority(e.target.value as PriorityLevel)}
                    className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  >
                    <option value="High">High</option>
                    <option value="Medium">Medium</option>
                    <option value="Low">Low</option>
                  </select>
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Assignee
                  </label>
                  <select
                    value={assigneeId}
                    onChange={(e) => setAssigneeId(e.target.value)}
                    className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  >
                    <option value="">Unassigned</option>
                    {users.map((u) => (
                      <option key={u.id} value={u.id}>
                        {u.name}
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Due Date (Optional)
                </label>
                <div className="flex items-center gap-2">
                  <input
                    type="date"
                    value={dueDate}
                    onChange={(e) => setDueDate(e.target.value)}
                    className="flex-1 px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  {dueDate && (
                    <button
                      type="button"
                      onClick={() => setDueDate('')}
                      className="px-2.5 py-2 rounded-lg border border-df-border text-xs text-df-text-secondary hover:bg-df-hover"
                    >
                      Clear
                    </button>
                  )}
                </div>
              </div>

              <div className="flex items-center justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={() => setAddOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium text-df-text-secondary hover:bg-df-hover transition-colors"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={createTaskMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium transition-colors"
                >
                  {createTaskMutation.isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                  Add Task
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Edit / Detail Task Modal */}
      {editingTask && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="edit-task-title"
        >
          <div className="w-full max-w-2xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border shrink-0">
              <h2 id="edit-task-title" className="text-base font-semibold text-df-text">
                {canEditTasks ? 'Task Details & Discussion' : 'Task Details (View Only)'}
              </h2>
              <button
                type="button"
                onClick={() => setEditingTask(null)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
                aria-label="Close modal"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="p-5 space-y-5 overflow-y-auto">
              <form onSubmit={handleEditSubmit} className="space-y-4">
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Title <span className="text-df-danger">*</span>
                  </label>
                  <input
                    type="text"
                    disabled={!canEditTasks}
                    value={editTitle}
                    onChange={(e) => {
                      setEditTitle(e.target.value);
                      if (editTitleError) setEditTitleError('');
                    }}
                    maxLength={200}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent disabled:opacity-60"
                  />
                  {editTitleError && (
                    <p className="text-xs text-df-danger mt-1">{editTitleError}</p>
                  )}
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Description
                  </label>
                  <textarea
                    rows={3}
                    disabled={!canEditTasks}
                    value={editDesc}
                    onChange={(e) => setEditDesc(e.target.value)}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent disabled:opacity-60"
                  />
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Column / Status
                    </label>
                    <select
                      disabled={!canEditTasks}
                      value={editStatus}
                      onChange={(e) => setEditStatus(e.target.value)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent disabled:opacity-60"
                    >
                      {columns.map((c) => (
                        <option key={c.id} value={c.slug}>
                          {c.name}
                        </option>
                      ))}
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Priority
                    </label>
                    <select
                      disabled={!canEditTasks}
                      value={editPriority}
                      onChange={(e) => setEditPriority(e.target.value as PriorityLevel)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent disabled:opacity-60"
                    >
                      <option value="High">High</option>
                      <option value="Medium">Medium</option>
                      <option value="Low">Low</option>
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Assignee
                    </label>
                    <select
                      disabled={!canEditTasks}
                      value={editAssigneeId}
                      onChange={(e) => setEditAssigneeId(e.target.value)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent disabled:opacity-60"
                    >
                      <option value="">Unassigned</option>
                      {users.map((u) => (
                        <option key={u.id} value={u.id}>
                          {u.name}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Due Date (Optional)
                  </label>
                  <div className="flex items-center gap-2">
                    <input
                      type="date"
                      disabled={!canEditTasks}
                      value={editDueDate}
                      onChange={(e) => setEditDueDate(e.target.value)}
                      className="flex-1 px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent disabled:opacity-60"
                    />
                    {canEditTasks && editDueDate && (
                      <button
                        type="button"
                        onClick={() => setEditDueDate('')}
                        className="px-2.5 py-2 rounded-lg border border-df-border text-xs text-df-text-secondary hover:bg-df-hover"
                      >
                        Clear
                      </button>
                    )}
                  </div>
                </div>

                {canEditTasks && (
                  <div className="flex items-center justify-end gap-2.5 pt-2">
                    <button
                      type="button"
                      onClick={() => setEditingTask(null)}
                      className="px-4 py-2 rounded-lg text-sm font-medium text-df-text-secondary hover:bg-df-hover"
                    >
                      Cancel
                    </button>
                    <button
                      type="submit"
                      disabled={updateTaskMutation.isPending}
                      className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium"
                    >
                      {updateTaskMutation.isPending && (
                        <Loader2 className="w-4 h-4 animate-spin" />
                      )}
                      Save Changes
                    </button>
                  </div>
                )}
              </form>

              {/* Subtasks / Checklist */}
              {(() => {
                const subtasks = editingTask.subtasks ?? [];
                const completedCount = subtasks.filter((s) => s.is_completed).length;
                const pct = subtasks.length > 0 ? Math.round((completedCount / subtasks.length) * 100) : 0;
                return (
                  <div className="pt-4 border-t border-df-border space-y-3">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <CheckSquare className="w-4 h-4 text-df-accent" />
                        <h3 className="text-xs font-semibold uppercase tracking-wider text-df-text-secondary">
                          Subtasks / Checklist
                        </h3>
                      </div>
                      <span className="text-xs font-semibold text-df-text-muted">
                        {completedCount}/{subtasks.length} completed
                      </span>
                    </div>

                    {subtasks.length > 0 && (
                      <div className="w-full h-1.5 rounded-full bg-df-raised overflow-hidden">
                        <div
                          className="h-full bg-df-accent transition-all duration-300"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    )}

                    {subtasks.length > 0 && (
                      <ul className="space-y-1.5">
                        {subtasks.map((sub) => (
                          <li
                            key={sub.id}
                            className="flex items-center justify-between gap-2 px-3 py-2 rounded-lg bg-df-raised/60 border border-df-border"
                          >
                            <label className="flex items-center gap-2.5 min-w-0 cursor-pointer flex-1">
                              <input
                                type="checkbox"
                                checked={sub.is_completed}
                                disabled={!canEditTasks || toggleSubtaskMutation.isPending}
                                onChange={() =>
                                  toggleSubtaskMutation.mutate({
                                    taskId: editingTask.id,
                                    subtaskId: sub.id,
                                    isCompleted: !sub.is_completed,
                                  })
                                }
                                className="accent-df-accent w-3.5 h-3.5 shrink-0"
                              />
                              <span
                                className={`text-xs truncate ${
                                  sub.is_completed
                                    ? 'line-through text-df-text-muted'
                                    : 'text-df-text'
                                }`}
                              >
                                {sub.title}
                              </span>
                            </label>
                            {canEditTasks && (
                              <button
                                type="button"
                                disabled={deleteSubtaskMutation.isPending}
                                onClick={() =>
                                  deleteSubtaskMutation.mutate({
                                    taskId: editingTask.id,
                                    subtaskId: sub.id,
                                  })
                                }
                                aria-label={`Delete subtask ${sub.title}`}
                                className="p-1 rounded text-df-text-muted hover:text-df-danger hover:bg-df-danger/10 shrink-0"
                              >
                                <Trash2 className="w-3.5 h-3.5" />
                              </button>
                            )}
                          </li>
                        ))}
                      </ul>
                    )}

                    {canEditTasks && (
                      <div className="flex items-center gap-2">
                        <input
                          type="text"
                          value={newSubtaskTitle}
                          onChange={(e) => setNewSubtaskTitle(e.target.value)}
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') {
                              e.preventDefault();
                              if (newSubtaskTitle.trim()) {
                                createSubtaskMutation.mutate({
                                  taskId: editingTask.id,
                                  title: newSubtaskTitle.trim(),
                                });
                              }
                            }
                          }}
                          placeholder="Add a subtask... (press Enter)"
                          className="flex-1 px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent"
                        />
                        <button
                          type="button"
                          disabled={!newSubtaskTitle.trim() || createSubtaskMutation.isPending}
                          onClick={() =>
                            newSubtaskTitle.trim() &&
                            createSubtaskMutation.mutate({
                              taskId: editingTask.id,
                              title: newSubtaskTitle.trim(),
                            })
                          }
                          className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-50 text-white text-xs font-semibold shrink-0"
                        >
                          <Plus className="w-3.5 h-3.5" />
                          Add
                        </button>
                      </div>
                    )}
                  </div>
                );
              })()}

              <EntityDiscussionAndActivity
                projectId={projectId}
                entityType="task"
                entityId={editingTask.id}
                currentWorkspaceRole={currentWorkspaceRole}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

// Helper wrapper to keep mutation clean
function projectsApiApplyTemplate(projectId: number, templateId: string) {
  return import('../api/client').then((m) => m.projectsApi.applyTemplate(projectId, templateId));
}
