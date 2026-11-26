import React, { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ArrowRightLeft,
  CheckCircle2,
  FileText,
  Link2,
  Loader2,
  Pencil,
  Plus,
  Search,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react';
import { bugsApi, extractErrorMessage, tasksApi } from '../api/client';
import type {
  Bug,
  BugAnalysisResult,
  BugSeverity,
  BugStatus,
  CreateBugPayload,
  PriorityLevel,
  UpdateBugPayload,
  User,
  WorkspaceRole,
} from '../types/api';
import { AssigneeBadge } from './AssigneeBadge';
import { Badge } from './Badge';
import { EntityDiscussionAndActivity } from './EntityDiscussionAndActivity';
import { useToast } from './Toast';

interface BugsViewProps {
  projectId: number;
  users: User[];
  currentWorkspaceRole?: WorkspaceRole;
  deepLinkBugId?: number | null;
  onClearDeepLink?: () => void;
  quickOpenReport?: boolean;
  onClearQuickReport?: () => void;
  onOpenLinkedTask?: (taskId: number) => void;
}

export function BugsView({
  projectId,
  users,
  currentWorkspaceRole = 'owner',
  deepLinkBugId = null,
  onClearDeepLink,
  quickOpenReport = false,
  onClearQuickReport,
  onOpenLinkedTask,
}: BugsViewProps) {
  const canEditBugs = currentWorkspaceRole !== 'viewer';
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  // Filters
  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState('all');
  const [severityFilter, setSeverityFilter] = useState('all');
  const [priorityFilter, setPriorityFilter] = useState('all');

  // Modals
  const [reportOpen, setReportOpen] = useState(false);
  const [selectedBug, setSelectedBug] = useState<Bug | null>(null);
  const [isEditingDetail, setIsEditingDetail] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [confirmReanalyze, setConfirmReanalyze] = useState(false);
  const [detailStatus, setDetailStatus] = useState<BugStatus>('Open');
  const [bugAnalysis, setBugAnalysis] = useState<BugAnalysisResult | null>(null);

  // Report Bug form state
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [relatedFeature, setRelatedFeature] = useState('');
  const [taskId, setTaskId] = useState<string>('');
  const [assigneeId, setAssigneeId] = useState<string>('');
  const [steps, setSteps] = useState('');
  const [expected, setExpected] = useState('');
  const [actual, setActual] = useState('');
  const [severity, setSeverity] = useState<BugSeverity>('Medium');
  const [priority, setPriority] = useState<PriorityLevel>('Medium');
  const [status, setStatus] = useState<BugStatus>('Open');
  const [formErrors, setFormErrors] = useState<Record<string, string>>({});

  // Edit Bug form state
  const [editTitle, setEditTitle] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editFeature, setEditFeature] = useState('');
  const [editTaskId, setEditTaskId] = useState<string>('');
  const [editAssigneeId, setEditAssigneeId] = useState<string>('');
  const [editSteps, setEditSteps] = useState('');
  const [editExpected, setEditExpected] = useState('');
  const [editActual, setEditActual] = useState('');
  const [editSeverity, setEditSeverity] = useState<BugSeverity>('Medium');
  const [editPriority, setEditPriority] = useState<PriorityLevel>('Medium');
  const [editStatus, setEditStatus] = useState<BugStatus>('Open');
  const [editErrors, setEditErrors] = useState<Record<string, string>>({});

  const { data: bugs = [], isLoading, isError, error } = useQuery({
    queryKey: ['bugs', projectId, search, statusFilter, severityFilter, priorityFilter],
    queryFn: () =>
      bugsApi.list({
        projectId,
        search,
        status: statusFilter,
        severity: severityFilter,
        priority: priorityFilter,
      }),
    enabled: projectId > 0,
  });

  // Load project tasks for the Related Task dropdown
  const { data: projectTasks = [] } = useQuery({
    queryKey: ['tasks', projectId, 'all', 'all'],
    queryFn: () => tasksApi.list({ projectId }),
    enabled: projectId > 0,
  });

  const invalidateAll = () => {
    queryClient.invalidateQueries({ queryKey: ['bugs'] });
    queryClient.invalidateQueries({ queryKey: ['dashboard-summary'] });
  };

  const createBugMutation = useMutation({
    mutationFn: (payload: CreateBugPayload) => bugsApi.create(payload),
    onSuccess: (created) => {
      invalidateAll();
      setReportOpen(false);
      setTitle('');
      setDescription('');
      setRelatedFeature('');
      setTaskId('');
      setAssigneeId('');
      setSteps('');
      setExpected('');
      setActual('');
      setSeverity('Medium');
      setPriority('Medium');
      setStatus('Open');
      setFormErrors({});
      showToast(`Bug ${created.bug_code} reported successfully.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const updateBugMutation = useMutation({
    mutationFn: ({ id, payload }: { id: number; payload: UpdateBugPayload }) =>
      bugsApi.update(id, payload),
    onSuccess: (updated) => {
      invalidateAll();
      setSelectedBug(updated);
      setDetailStatus(updated.status);
      setIsEditingDetail(false);
      showToast(`${updated.bug_code} updated successfully.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const inlinePatchStatusMutation = useMutation({
    mutationFn: ({ id, newStatus }: { id: number; newStatus: BugStatus }) =>
      bugsApi.patch(id, { status: newStatus }),
    onSuccess: (updated) => {
      invalidateAll();
      if (selectedBug && selectedBug.id === updated.id) {
        setSelectedBug(updated);
        setDetailStatus(updated.status);
      }
      showToast(`${updated.bug_code} status updated to "${updated.status}".`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const deleteBugMutation = useMutation({
    mutationFn: (id: number) => bugsApi.remove(id),
    onSuccess: () => {
      invalidateAll();
      setSelectedBug(null);
      setConfirmDelete(false);
      setIsEditingDetail(false);
      setBugAnalysis(null);
      showToast('Bug report deleted.', 'info');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const analyzeBugMutation = useMutation({
    mutationFn: (id: number) => bugsApi.analyze(id),
    onSuccess: (res) => {
      setBugAnalysis(res);
      setConfirmReanalyze(false);
      setSelectedBug((prev) => (prev && prev.id === res.bug_id ? { ...prev, ai_analysis: res } : prev));
      invalidateAll();
      showToast(`AI analysis completed for ${res.bug_code}.`, 'success');
    },
    onError: (err) => {
      setConfirmReanalyze(false);
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const applySeverityMutation = useMutation({
    mutationFn: ({ id, sev }: { id: number; sev: BugSeverity }) =>
      bugsApi.patch(id, { severity: sev }),
    onSuccess: (updated) => {
      invalidateAll();
      setSelectedBug(updated);
      showToast(`${updated.bug_code} severity updated to "${updated.severity}".`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const applyPriorityMutation = useMutation({
    mutationFn: ({ id, prio }: { id: number; prio: PriorityLevel }) =>
      bugsApi.patch(id, { priority: prio }),
    onSuccess: (updated) => {
      invalidateAll();
      setSelectedBug(updated);
      showToast(`${updated.bug_code} priority updated to "${updated.priority}".`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const convertToTaskMutation = useMutation({
    mutationFn: ({ id, priorityOverride }: { id: number; priorityOverride?: PriorityLevel }) =>
      bugsApi.convertToTask(id, priorityOverride ? { priority: priorityOverride } : undefined),
    onSuccess: (res) => {
      invalidateAll();
      queryClient.invalidateQueries({ queryKey: ['tasks'] });
      setSelectedBug(res.bug);
      showToast(`Created Kanban task "${res.task.title}" and linked to ${res.bug.bug_code}.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const handleReportSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const errs: Record<string, string> = {};
    if (!title.trim()) errs.title = 'Bug title is required.';
    if (!description.trim()) errs.description = 'Description is required.';
    if (!relatedFeature.trim()) errs.relatedFeature = 'Related feature is required.';
    if (Object.keys(errs).length > 0) {
      setFormErrors(errs);
      return;
    }
    setFormErrors({});
    createBugMutation.mutate({
      project_id: projectId,
      task_id: taskId ? Number(taskId) : null,
      assignee_id: assigneeId ? Number(assigneeId) : null,
      title: title.trim(),
      description: description.trim(),
      related_feature: relatedFeature.trim(),
      steps_to_reproduce: steps.trim(),
      expected_result: expected.trim(),
      actual_result: actual.trim(),
      severity,
      priority,
      status,
    });
  };

  const openDetailModal = (bug: Bug) => {
    setSelectedBug(bug);
    setDetailStatus(bug.status);
    setIsEditingDetail(false);
    setConfirmDelete(false);
    setConfirmReanalyze(false);
    setBugAnalysis(bug.ai_analysis ?? null);
  };

  useEffect(() => {
    if (!deepLinkBugId || bugs.length === 0) return;
    const target = bugs.find((b) => b.id === deepLinkBugId);
    if (target) {
      openDetailModal(target);
      onClearDeepLink?.();
    }
  }, [deepLinkBugId, bugs]);

  useEffect(() => {
    if (quickOpenReport && canEditBugs) {
      setReportOpen(true);
      onClearQuickReport?.();
    }
  }, [quickOpenReport]);

  const startEditMode = (bug: Bug) => {
    setEditTitle(bug.title);
    setEditDesc(bug.description);
    setEditFeature(bug.related_feature);
    setEditTaskId(bug.task_id ? String(bug.task_id) : '');
    setEditAssigneeId(bug.assignee_id ? String(bug.assignee_id) : '');
    setEditSteps(bug.steps_to_reproduce || '');
    setEditExpected(bug.expected_result || '');
    setEditActual(bug.actual_result || '');
    setEditSeverity(bug.severity);
    setEditPriority(bug.priority);
    setEditStatus(bug.status);
    setEditErrors({});
    setConfirmDelete(false);
    setIsEditingDetail(true);
  };

  const handleEditSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedBug) return;
    const errs: Record<string, string> = {};
    if (!editTitle.trim()) errs.title = 'Bug title is required.';
    if (!editDesc.trim()) errs.description = 'Description is required.';
    if (!editFeature.trim()) errs.relatedFeature = 'Related feature is required.';
    if (Object.keys(errs).length > 0) {
      setEditErrors(errs);
      return;
    }
    setEditErrors({});
    updateBugMutation.mutate({
      id: selectedBug.id,
      payload: {
        title: editTitle.trim(),
        description: editDesc.trim(),
        related_feature: editFeature.trim(),
        task_id: editTaskId ? Number(editTaskId) : null,
        assignee_id: editAssigneeId ? Number(editAssigneeId) : null,
        steps_to_reproduce: editSteps.trim(),
        expected_result: editExpected.trim(),
        actual_result: editActual.trim(),
        severity: editSeverity,
        priority: editPriority,
        status: editStatus,
      },
    });
  };

  const hasActiveFilters =
    search.trim() !== '' ||
    statusFilter !== 'all' ||
    severityFilter !== 'all' ||
    priorityFilter !== 'all';

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-df-text">Bug Tracking</h1>
          <p className="text-sm text-df-text-secondary mt-1">
            QA bug reports, task linkage, assignees, and full defect lifecycle management.
          </p>
        </div>
        {canEditBugs && (
          <button
            type="button"
            onClick={() => setReportOpen(true)}
            className="inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-medium transition-colors"
          >
            <Plus className="w-4 h-4" />
            Report Bug
          </button>
        )}
      </div>

      {/* Search & Multi-Dropdown Filter Bar */}
      <div className="rounded-xl bg-df-surface border border-df-border p-3.5 sm:p-4 flex flex-wrap items-center gap-2.5">
        <div className="relative flex-1 min-w-[180px] w-full sm:w-auto">
          <Search className="w-4 h-4 text-df-text-muted absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search by title or BUG-XXX..."
            aria-label="Search bugs by title or code"
            className="w-full pl-9 pr-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
          />
        </div>

        <select
          aria-label="Filter bugs by status"
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
        >
          <option value="all">All Statuses</option>
          <option value="Open">Open</option>
          <option value="In Progress">In Progress</option>
          <option value="Resolved">Resolved</option>
        </select>

        <select
          aria-label="Filter bugs by severity"
          value={severityFilter}
          onChange={(e) => setSeverityFilter(e.target.value)}
          className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
        >
          <option value="all">All Severities</option>
          <option value="Critical">Critical</option>
          <option value="High">High</option>
          <option value="Medium">Medium</option>
          <option value="Low">Low</option>
        </select>

        <select
          aria-label="Filter bugs by priority"
          value={priorityFilter}
          onChange={(e) => setPriorityFilter(e.target.value)}
          className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
        >
          <option value="all">All Priorities</option>
          <option value="High">High</option>
          <option value="Medium">Medium</option>
          <option value="Low">Low</option>
        </select>

        {hasActiveFilters && (
          <button
            type="button"
            onClick={() => {
              setSearch('');
              setStatusFilter('all');
              setSeverityFilter('all');
              setPriorityFilter('all');
            }}
            className="px-3 py-1.5 rounded-lg text-xs font-medium text-df-text-secondary hover:text-df-text hover:bg-df-hover transition-colors"
          >
            Clear
          </button>
        )}
      </div>

      {/* Bug List */}
      {isLoading ? (
        <div className="flex items-center justify-center py-16 text-df-text-secondary gap-2.5">
          <Loader2 className="w-5 h-5 animate-spin text-df-accent" />
          <span className="text-sm">Loading bug reports...</span>
        </div>
      ) : isError ? (
        <div className="rounded-xl bg-df-surface border border-df-danger/30 p-6 text-sm text-df-danger">
          Failed to load bugs: {extractErrorMessage(error)}
        </div>
      ) : bugs.length === 0 ? (
        <div className="rounded-xl bg-df-surface border border-df-border p-10 text-center text-sm text-df-text-muted">
          No bugs match the current search or filter in this project.
        </div>
      ) : (
        <ul className="space-y-3">
          {bugs.map((bug) => (
            <li
              key={bug.id}
              onClick={() => openDetailModal(bug)}
              className="rounded-xl bg-df-surface border border-df-border p-4 sm:p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4 hover:border-df-accent/50 cursor-pointer transition-colors"
            >
              <div className="space-y-1.5 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="px-2 py-0.5 rounded bg-df-raised border border-df-border text-xs font-mono font-semibold text-df-accent">
                    {bug.bug_code}
                  </span>
                  <h3 className="text-sm sm:text-base font-semibold text-df-text">
                    {bug.title}
                  </h3>
                </div>
                <p className="text-sm text-df-text-secondary line-clamp-2">
                  {bug.description}
                </p>
                <div className="flex flex-wrap items-center gap-3 text-xs text-df-text-muted pt-0.5">
                  <span className="inline-flex items-center gap-1.5">
                    <FileText className="w-3.5 h-3.5" />
                    {bug.related_feature}
                  </span>
                  {bug.task && (
                    <span className="inline-flex items-center gap-1 text-df-accent font-medium">
                      <Link2 className="w-3.5 h-3.5" />
                      Task: {bug.task.title}
                    </span>
                  )}
                  <AssigneeBadge assignee={bug.assignee} />
                </div>
              </div>

              <div
                className="flex flex-wrap items-center gap-2 shrink-0"
                onClick={(e) => e.stopPropagation()}
              >
                <Badge label={bug.severity} />
                <Badge label={bug.priority} />
                <Badge label={bug.status} />

                <select
                  aria-label={`Update status for ${bug.bug_code}`}
                  value={bug.status}
                  disabled={!canEditBugs || inlinePatchStatusMutation.isPending}
                  onChange={(e) =>
                    inlinePatchStatusMutation.mutate({
                      id: bug.id,
                      newStatus: e.target.value as BugStatus,
                    })
                  }
                  className="ml-1 px-2.5 py-1.5 rounded-lg bg-df-raised border border-df-border text-xs font-medium text-df-text focus:outline-none focus:border-df-accent disabled:opacity-50"
                >
                  <option value="Open">Open</option>
                  <option value="In Progress">In Progress</option>
                  <option value="Resolved">Resolved</option>
                </select>
              </div>
            </li>
          ))}
        </ul>
      )}

      {/* Report Bug Modal */}
      {reportOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="report-bug-title"
        >
          <div className="w-full max-w-2xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border shrink-0">
              <h2 id="report-bug-title" className="text-base font-semibold text-df-text">
                Report a Bug
              </h2>
              <button
                type="button"
                onClick={() => setReportOpen(false)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
                aria-label="Close modal"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form onSubmit={handleReportSubmit} className="p-5 space-y-4 overflow-y-auto">
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Title <span className="text-df-danger">*</span>
                </label>
                <input
                  type="text"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="Short, descriptive bug title"
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
                {formErrors.title && (
                  <p className="text-xs text-df-danger mt-1">{formErrors.title}</p>
                )}
              </div>

              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Description <span className="text-df-danger">*</span>
                </label>
                <textarea
                  rows={3}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="Describe the defect clearly"
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
                {formErrors.description && (
                  <p className="text-xs text-df-danger mt-1">{formErrors.description}</p>
                )}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Related Feature <span className="text-df-danger">*</span>
                  </label>
                  <input
                    type="text"
                    value={relatedFeature}
                    onChange={(e) => setRelatedFeature(e.target.value)}
                    placeholder="e.g. Auth, Dashboard"
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  {formErrors.relatedFeature && (
                    <p className="text-xs text-df-danger mt-1">{formErrors.relatedFeature}</p>
                  )}
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Related Task (Optional)
                  </label>
                  <select
                    value={taskId}
                    onChange={(e) => setTaskId(e.target.value)}
                    className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  >
                    <option value="">None</option>
                    {projectTasks.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.title}
                      </option>
                    ))}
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
                  Steps to Reproduce
                </label>
                <textarea
                  rows={2}
                  value={steps}
                  onChange={(e) => setSteps(e.target.value)}
                  placeholder="1. Go to...&#10;2. Click..."
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Expected Result
                  </label>
                  <textarea
                    rows={2}
                    value={expected}
                    onChange={(e) => setExpected(e.target.value)}
                    placeholder="What should happen?"
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Actual Result
                  </label>
                  <textarea
                    rows={2}
                    value={actual}
                    onChange={(e) => setActual(e.target.value)}
                    placeholder="What actually happens?"
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Severity
                  </label>
                  <select
                    value={severity}
                    onChange={(e) => setSeverity(e.target.value as BugSeverity)}
                    className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  >
                    <option value="Critical">Critical</option>
                    <option value="High">High</option>
                    <option value="Medium">Medium</option>
                    <option value="Low">Low</option>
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
                    Status
                  </label>
                  <select
                    value={status}
                    onChange={(e) => setStatus(e.target.value as BugStatus)}
                    className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  >
                    <option value="Open">Open</option>
                    <option value="In Progress">In Progress</option>
                    <option value="Resolved">Resolved</option>
                  </select>
                </div>
              </div>

              <div className="flex items-center justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={() => setReportOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium text-df-text-secondary hover:bg-df-hover transition-colors"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={createBugMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium transition-colors"
                >
                  {createBugMutation.isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                  Submit Report
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* Bug Detail & Full Edit / Delete Modal */}
      {selectedBug && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="bug-detail-title"
        >
          <div className="w-full max-w-2xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border shrink-0">
              <div className="flex items-center gap-2.5">
                <span className="px-2 py-0.5 rounded bg-df-raised border border-df-border text-xs font-mono font-semibold text-df-accent">
                  {selectedBug.bug_code}
                </span>
                <h2 id="bug-detail-title" className="text-base font-semibold text-df-text">
                  {isEditingDetail ? 'Edit Bug Report' : 'Bug Detail'}
                </h2>
              </div>

              <div className="flex items-center gap-1.5">
                {!isEditingDetail && canEditBugs && (
                  <>
                    <button
                      type="button"
                      onClick={() => startEditMode(selectedBug)}
                      className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium text-df-text-secondary hover:text-df-accent hover:bg-df-accent/10 transition-colors"
                    >
                      <Pencil className="w-3.5 h-3.5" />
                      Edit
                    </button>
                    <button
                      type="button"
                      onClick={() => setConfirmDelete(true)}
                      className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-medium text-df-text-secondary hover:text-df-danger hover:bg-df-danger/10 transition-colors"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                      Delete
                    </button>
                  </>
                )}
                <button
                  type="button"
                  onClick={() => {
                    setSelectedBug(null);
                    setIsEditingDetail(false);
                    setConfirmDelete(false);
                  }}
                  className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
                  aria-label="Close detail modal"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>
            </div>

            {isEditingDetail ? (
              <form onSubmit={handleEditSubmit} className="p-5 space-y-4 overflow-y-auto">
                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Title <span className="text-df-danger">*</span>
                  </label>
                  <input
                    type="text"
                    value={editTitle}
                    onChange={(e) => setEditTitle(e.target.value)}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  {editErrors.title && (
                    <p className="text-xs text-df-danger mt-1">{editErrors.title}</p>
                  )}
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Description <span className="text-df-danger">*</span>
                  </label>
                  <textarea
                    rows={3}
                    value={editDesc}
                    onChange={(e) => setEditDesc(e.target.value)}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  {editErrors.description && (
                    <p className="text-xs text-df-danger mt-1">{editErrors.description}</p>
                  )}
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Related Feature <span className="text-df-danger">*</span>
                    </label>
                    <input
                      type="text"
                      value={editFeature}
                      onChange={(e) => setEditFeature(e.target.value)}
                      className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    />
                    {editErrors.relatedFeature && (
                      <p className="text-xs text-df-danger mt-1">{editErrors.relatedFeature}</p>
                    )}
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Related Task
                    </label>
                    <select
                      value={editTaskId}
                      onChange={(e) => setEditTaskId(e.target.value)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    >
                      <option value="">None</option>
                      {projectTasks.map((t) => (
                        <option key={t.id} value={t.id}>
                          {t.title}
                        </option>
                      ))}
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Assignee
                    </label>
                    <select
                      value={editAssigneeId}
                      onChange={(e) => setEditAssigneeId(e.target.value)}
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
                    Steps to Reproduce
                  </label>
                  <textarea
                    rows={2}
                    value={editSteps}
                    onChange={(e) => setEditSteps(e.target.value)}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Expected Result
                    </label>
                    <textarea
                      rows={2}
                      value={editExpected}
                      onChange={(e) => setEditExpected(e.target.value)}
                      className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Actual Result
                    </label>
                    <textarea
                      rows={2}
                      value={editActual}
                      onChange={(e) => setEditActual(e.target.value)}
                      className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    />
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Severity
                    </label>
                    <select
                      value={editSeverity}
                      onChange={(e) => setEditSeverity(e.target.value as BugSeverity)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    >
                      <option value="Critical">Critical</option>
                      <option value="High">High</option>
                      <option value="Medium">Medium</option>
                      <option value="Low">Low</option>
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Priority
                    </label>
                    <select
                      value={editPriority}
                      onChange={(e) => setEditPriority(e.target.value as PriorityLevel)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    >
                      <option value="High">High</option>
                      <option value="Medium">Medium</option>
                      <option value="Low">Low</option>
                    </select>
                  </div>

                  <div>
                    <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                      Status
                    </label>
                    <select
                      value={editStatus}
                      onChange={(e) => setEditStatus(e.target.value as BugStatus)}
                      className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    >
                      <option value="Open">Open</option>
                      <option value="In Progress">In Progress</option>
                      <option value="Resolved">Resolved</option>
                    </select>
                  </div>
                </div>

                <div className="flex items-center justify-end gap-2.5 pt-2">
                  <button
                    type="button"
                    onClick={() => setIsEditingDetail(false)}
                    className="px-4 py-2 rounded-lg text-sm font-medium text-df-text-secondary hover:bg-df-hover"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    disabled={updateBugMutation.isPending}
                    className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium"
                  >
                    {updateBugMutation.isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                    Save Bug Report
                  </button>
                </div>
              </form>
            ) : (
              <div className="p-5 space-y-4 overflow-y-auto text-sm">
                {confirmDelete && (
                  <div className="rounded-xl bg-df-danger/10 border border-df-danger/35 p-3.5 flex flex-wrap items-center justify-between gap-3">
                    <p className="text-xs font-medium text-df-danger">
                      Permanently delete <strong>{selectedBug.bug_code}</strong>? This action cannot
                      be undone.
                    </p>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        onClick={() => setConfirmDelete(false)}
                        className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-xs font-medium text-df-text"
                      >
                        Cancel
                      </button>
                      <button
                        type="button"
                        disabled={deleteBugMutation.isPending}
                        onClick={() => deleteBugMutation.mutate(selectedBug.id)}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-df-danger text-white text-xs font-semibold"
                      >
                        {deleteBugMutation.isPending && (
                          <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        )}
                        Confirm Delete
                      </button>
                    </div>
                  </div>
                )}

                <div>
                  <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                    Title
                  </p>
                  <p className="text-base font-semibold text-df-text mt-1">
                    {selectedBug.title}
                  </p>
                </div>

                <div>
                  <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                    Description
                  </p>
                  <p className="text-df-text-secondary mt-1 whitespace-pre-line">
                    {selectedBug.description}
                  </p>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                  <div>
                    <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                      Related Feature
                    </p>
                    <p className="text-df-text mt-1">{selectedBug.related_feature}</p>
                  </div>
                  <div>
                    <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                      Related Task
                    </p>
                    <p className="text-df-text mt-1">
                      {selectedBug.task ? (
                        <span className="inline-flex items-center gap-1 text-df-accent font-medium">
                          <Link2 className="w-3.5 h-3.5" />
                          {selectedBug.task.title}
                        </span>
                      ) : (
                        <span className="text-df-text-muted">None</span>
                      )}
                    </p>
                  </div>
                  <div>
                    <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                      Assignee
                    </p>
                    <div className="mt-1">
                      <AssigneeBadge assignee={selectedBug.assignee} />
                    </div>
                  </div>
                </div>

                {selectedBug.steps_to_reproduce && (
                  <div>
                    <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                      Steps to Reproduce
                    </p>
                    <p className="text-df-text-secondary mt-1 whitespace-pre-line bg-df-raised p-3 rounded-lg border border-df-border">
                      {selectedBug.steps_to_reproduce}
                    </p>
                  </div>
                )}

                {(selectedBug.expected_result || selectedBug.actual_result) && (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                    <div>
                      <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                        Expected Result
                      </p>
                      <p className="text-df-text-secondary mt-1">
                        {selectedBug.expected_result || '—'}
                      </p>
                    </div>
                    <div>
                      <p className="text-xs font-medium uppercase tracking-wider text-df-text-muted">
                        Actual Result
                      </p>
                      <p className="text-df-text-secondary mt-1">
                        {selectedBug.actual_result || '—'}
                      </p>
                    </div>
                  </div>
                )}

                <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge label={selectedBug.severity} />
                    <Badge label={selectedBug.priority} />
                    <Badge label={selectedBug.status} />
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    {canEditBugs &&
                      (() => {
                        const activeAnalysis =
                          bugAnalysis && bugAnalysis.bug_id === selectedBug.id
                            ? bugAnalysis
                            : selectedBug.ai_analysis ?? null;
                        const hasExisting = Boolean(activeAnalysis);
                        return (
                          <button
                            type="button"
                            disabled={analyzeBugMutation.isPending}
                            onClick={() => {
                              if (hasExisting) {
                                setConfirmReanalyze(true);
                              } else {
                                analyzeBugMutation.mutate(selectedBug.id);
                              }
                            }}
                            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-df-accent/15 hover:bg-df-accent/25 text-df-accent border border-df-accent/30 text-xs font-semibold transition-colors disabled:opacity-60"
                          >
                            {analyzeBugMutation.isPending ? (
                              <Loader2 className="w-3.5 h-3.5 animate-spin" />
                            ) : (
                              <Sparkles className="w-3.5 h-3.5" />
                            )}
                            {analyzeBugMutation.isPending
                              ? 'Analyzing...'
                              : hasExisting
                              ? 'Re-analyze with AI'
                              : 'Analyze with AI'}
                          </button>
                        );
                      })()}

                    {selectedBug.task_id ? (
                      <div className="flex flex-wrap items-center gap-2 px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs">
                        <CheckCircle2 className="w-3.5 h-3.5 text-df-success shrink-0" />
                        <span className="font-semibold text-df-text truncate max-w-[180px]">
                          {selectedBug.task?.title || `Task #${selectedBug.task_id}`}
                        </span>
                        {selectedBug.task?.status && <Badge label={selectedBug.task.status} />}
                        {selectedBug.task?.assignee && (
                          <AssigneeBadge assignee={selectedBug.task.assignee} />
                        )}
                        {onOpenLinkedTask && (
                          <button
                            type="button"
                            onClick={() => {
                              const tid = selectedBug.task_id!;
                              setSelectedBug(null);
                              onOpenLinkedTask(tid);
                            }}
                            className="ml-1 px-2 py-1 rounded bg-df-accent/15 hover:bg-df-accent/25 text-df-accent font-semibold transition-colors"
                          >
                            Open Task
                          </button>
                        )}
                      </div>
                    ) : canEditBugs ? (
                      <button
                        type="button"
                        disabled={convertToTaskMutation.isPending}
                        onClick={() =>
                          convertToTaskMutation.mutate({
                            id: selectedBug.id,
                            priorityOverride:
                              bugAnalysis && bugAnalysis.bug_id === selectedBug.id
                                ? bugAnalysis.recommended_priority
                                : undefined,
                          })
                        }
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs font-semibold text-df-text transition-colors disabled:opacity-60"
                      >
                        {convertToTaskMutation.isPending ? (
                          <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        ) : (
                          <ArrowRightLeft className="w-3.5 h-3.5 text-df-accent" />
                        )}
                        Convert to Kanban Task
                      </button>
                    ) : null}
                  </div>
                </div>

                {/* Re-analyze Confirmation Modal */}
                {confirmReanalyze && (
                  <div
                    className="fixed inset-0 z-[60] flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="reanalyze-confirm-title"
                  >
                    <div className="w-full max-w-md max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-2xl">
                      <div className="px-5 py-4 border-b border-df-border flex items-center gap-2.5">
                        <Sparkles className="w-4 h-4 text-df-accent shrink-0" />
                        <h3 id="reanalyze-confirm-title" className="text-sm font-semibold text-df-text">
                          Re-analyze Bug with AI?
                        </h3>
                      </div>
                      <div className="p-5 space-y-4">
                        <p className="text-xs text-df-text-secondary leading-relaxed">
                          Hasil analisis AI sebelumnya sudah tersimpan. Menganalisis ulang akan
                          menimpa hasil lama dan menggunakan kuota token AI baru.
                        </p>
                        <div className="flex items-center justify-end gap-2.5">
                          <button
                            type="button"
                            onClick={() => setConfirmReanalyze(false)}
                            className="px-3.5 py-2 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs font-medium text-df-text"
                          >
                            Batal
                          </button>
                          <button
                            type="button"
                            disabled={analyzeBugMutation.isPending}
                            onClick={() => {
                              setConfirmReanalyze(false);
                              analyzeBugMutation.mutate(selectedBug.id);
                            }}
                            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-xs font-semibold transition-colors"
                          >
                            {analyzeBugMutation.isPending && (
                              <Loader2 className="w-3.5 h-3.5 animate-spin" />
                            )}
                            Ya, Analisis Ulang
                          </button>
                        </div>
                      </div>
                    </div>
                  </div>
                )}

                {/* AI Triage & Root Cause Analysis Result */}
                {(() => {
                  const displayedAnalysis =
                    bugAnalysis && bugAnalysis.bug_id === selectedBug.id
                      ? bugAnalysis
                      : selectedBug.ai_analysis ?? null;
                  if (!displayedAnalysis) return null;
                  return (
                    <div className="rounded-xl bg-df-raised border border-df-accent/35 p-4 space-y-3">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <Sparkles className="w-4 h-4 text-df-accent" />
                          <span className="text-xs font-bold uppercase tracking-wider text-df-accent">
                            AI Triage &amp; Root Cause Analysis
                          </span>
                        </div>
                        <span className="text-[11px] text-df-text-muted">
                          {displayedAnalysis.model} {displayedAnalysis.is_simulated ? '(Simulated)' : ''}
                        </span>
                      </div>

                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                        <div className="bg-df-surface p-3 rounded-lg border border-df-border space-y-2">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className="text-[11px] font-semibold uppercase tracking-wider text-df-text-muted">
                                Recommended Severity
                              </span>
                              <Badge label={displayedAnalysis.recommended_severity} />
                            </div>
                            {canEditBugs &&
                              displayedAnalysis.recommended_severity !== selectedBug.severity && (
                              <button
                                type="button"
                                disabled={applySeverityMutation.isPending}
                                onClick={() =>
                                  applySeverityMutation.mutate({
                                    id: selectedBug.id,
                                    sev: displayedAnalysis.recommended_severity,
                                  })
                                }
                                className="px-2 py-1 rounded bg-df-accent hover:bg-df-accent-hover text-white text-[11px] font-semibold transition-colors"
                              >
                                Apply
                              </button>
                            )}
                          </div>
                          <p className="text-xs text-df-text-secondary">
                            {displayedAnalysis.severity_reason}
                          </p>
                        </div>

                        <div className="bg-df-surface p-3 rounded-lg border border-df-border space-y-2">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className="text-[11px] font-semibold uppercase tracking-wider text-df-text-muted">
                                Recommended Priority
                              </span>
                              <Badge label={displayedAnalysis.recommended_priority} />
                            </div>
                            {canEditBugs &&
                              displayedAnalysis.recommended_priority !== selectedBug.priority && (
                              <button
                                type="button"
                                disabled={applyPriorityMutation.isPending}
                                onClick={() =>
                                  applyPriorityMutation.mutate({
                                    id: selectedBug.id,
                                    prio: displayedAnalysis.recommended_priority,
                                  })
                                }
                                className="px-2 py-1 rounded bg-df-accent hover:bg-df-accent-hover text-white text-[11px] font-semibold transition-colors"
                              >
                                Apply
                              </button>
                            )}
                          </div>
                          <p className="text-xs text-df-text-secondary">
                            {displayedAnalysis.priority_reason}
                          </p>
                        </div>
                      </div>

                      <div className="space-y-1">
                        <p className="text-[11px] font-semibold uppercase tracking-wider text-df-text-muted">
                          Suspected Root Cause
                        </p>
                        <p className="text-xs text-df-text">{displayedAnalysis.root_cause}</p>
                      </div>

                      <div className="space-y-1.5">
                        <p className="text-[11px] font-semibold uppercase tracking-wider text-df-text-muted">
                          Suggested Fix Steps
                        </p>
                        <ol className="list-decimal list-inside space-y-1 text-xs text-df-text-secondary">
                          {displayedAnalysis.suggested_steps.map((step, i) => (
                            <li key={i}>{step}</li>
                          ))}
                        </ol>
                      </div>
                    </div>
                  );
                })()}

                <div className="pt-3 border-t border-df-border flex flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-2.5">
                    <label
                      htmlFor="detail-bug-status"
                      className="text-xs font-medium text-df-text-secondary"
                    >
                      Quick Status:
                    </label>
                    <select
                      id="detail-bug-status"
                      value={detailStatus}
                      onChange={(e) => setDetailStatus(e.target.value as BugStatus)}
                      className="px-3 py-1.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                    >
                      <option value="Open">Open</option>
                      <option value="In Progress">In Progress</option>
                      <option value="Resolved">Resolved</option>
                    </select>
                  </div>

                  <button
                    type="button"
                    disabled={
                      inlinePatchStatusMutation.isPending ||
                      detailStatus === selectedBug.status
                    }
                    onClick={() =>
                      inlinePatchStatusMutation.mutate({
                        id: selectedBug.id,
                        newStatus: detailStatus,
                      })
                    }
                    className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-50 text-white text-xs font-medium transition-colors"
                  >
                    {inlinePatchStatusMutation.isPending && (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    )}
                    Save Status
                  </button>
                </div>

                <EntityDiscussionAndActivity
                  projectId={projectId}
                  entityType="bug"
                  entityId={selectedBug.id}
                  currentWorkspaceRole={currentWorkspaceRole}
                />
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
