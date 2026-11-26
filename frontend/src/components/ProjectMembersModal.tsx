import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Loader2, Trash2, UserPlus, Users, X } from 'lucide-react';
import { extractErrorMessage, projectsApi, workspacesApi } from '../api/client';
import type { Project, WorkspaceRole } from '../types/api';
import { getInitials } from './AssigneeBadge';
import { ROLE_BADGE_STYLES, ROLE_LABELS } from './TeamView';
import { useToast } from './Toast';

interface ProjectMembersModalProps {
  project: Project;
  workspaceId: number;
  currentWorkspaceRole: WorkspaceRole;
  onClose: () => void;
}

export function ProjectMembersModal({
  project,
  workspaceId,
  currentWorkspaceRole,
  onClose,
}: ProjectMembersModalProps) {
  const { showToast } = useToast();
  const queryClient = useQueryClient();
  const canManage =
    currentWorkspaceRole === 'owner' || currentWorkspaceRole === 'admin';

  const [selectedUserId, setSelectedUserId] = useState<number | ''>('');

  const { data: projectMembers = [], isLoading: pmLoading } = useQuery({
    queryKey: ['project-members', project.id],
    queryFn: () => projectsApi.listMembers(project.id),
  });

  const { data: workspaceMembers = [] } = useQuery({
    queryKey: ['workspace-members', workspaceId],
    queryFn: () => workspacesApi.listMembers(workspaceId),
    enabled: canManage && workspaceId > 0,
  });

  const assignedIds = new Set(projectMembers.map((m) => m.user_id));
  const availableWorkspaceMembers = workspaceMembers.filter(
    (wm) => !assignedIds.has(wm.user_id)
  );

  const addMutation = useMutation({
    mutationFn: (userId: number) => projectsApi.addMember(project.id, userId),
    onSuccess: (added) => {
      queryClient.invalidateQueries({ queryKey: ['project-members', project.id] });
      queryClient.invalidateQueries({ queryKey: ['workspace-members', workspaceId] });
      setSelectedUserId('');
      showToast(`Granted ${added.name} access to ${project.name}.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const removeMutation = useMutation({
    mutationFn: (userId: number) => projectsApi.removeMember(project.id, userId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['project-members', project.id] });
      queryClient.invalidateQueries({ queryKey: ['workspace-members', workspaceId] });
      showToast(`Revoked project access.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  return (
    <div
      className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="project-members-title"
    >
      <div className="w-full max-w-xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-df-border shrink-0">
          <div className="flex items-center gap-2.5 min-w-0">
            <Users className="w-5 h-5 text-df-accent shrink-0" />
            <div className="min-w-0">
              <h2 id="project-members-title" className="text-base font-semibold text-df-text truncate">
                Project Members · [{project.key}] {project.name}
              </h2>
              <p className="text-xs text-df-text-muted">
                Workspace Owners &amp; Admins always have access; Members &amp; Viewers require
                explicit project access.
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close project members modal"
            className="p-1.5 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover shrink-0"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Add Workspace Member Form (Owner & Admin) */}
        {canManage && (
          <div className="px-5 py-3.5 border-b border-df-border-subtle bg-df-raised/40 flex flex-col sm:flex-row gap-2.5 shrink-0">
            <select
              aria-label="Select workspace member to add"
              value={selectedUserId}
              onChange={(e) =>
                setSelectedUserId(e.target.value ? Number(e.target.value) : '')
              }
              className="flex-1 px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent"
            >
              <option value="">
                {availableWorkspaceMembers.length === 0
                  ? 'All workspace members already have access'
                  : 'Select workspace member to grant access...'}
              </option>
              {availableWorkspaceMembers.map((wm) => (
                <option key={wm.user_id} value={wm.user_id}>
                  {wm.name || wm.user?.name} ({wm.email || wm.user?.email}) · {ROLE_LABELS[wm.role]}
                </option>
              ))}
            </select>
            <button
              type="button"
              disabled={!selectedUserId || addMutation.isPending}
              onClick={() => selectedUserId && addMutation.mutate(Number(selectedUserId))}
              className="inline-flex items-center justify-center gap-1.5 px-3.5 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-50 text-white text-xs font-semibold transition-colors shrink-0"
            >
              {addMutation.isPending ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <UserPlus className="w-3.5 h-3.5" />
              )}
              Add to Project
            </button>
          </div>
        )}

        {/* Members List */}
        <div className="flex-1 overflow-y-auto divide-y divide-df-border-subtle">
          {pmLoading ? (
            <div className="flex items-center justify-center py-10 text-df-text-secondary gap-2">
              <Loader2 className="w-4 h-4 animate-spin text-df-accent" />
              <span className="text-xs">Loading project members...</span>
            </div>
          ) : projectMembers.length === 0 ? (
            <div className="py-10 text-center text-xs text-df-text-muted">
              No members explicitly assigned to this project yet.
            </div>
          ) : (
            projectMembers.map((pm) => {
              const role = (pm.role || 'member') as WorkspaceRole;
              const isPrivileged = role === 'owner' || role === 'admin';
              return (
                <div
                  key={pm.id}
                  className="px-5 py-3 flex items-center justify-between gap-3"
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <div className="w-8 h-8 rounded-full bg-df-accent/15 text-df-accent border border-df-accent/30 flex items-center justify-center text-xs font-bold shrink-0">
                      {getInitials(pm.name)}
                    </div>
                    <div className="min-w-0">
                      <p className="text-sm font-semibold text-df-text truncate">{pm.name}</p>
                      <p className="text-xs text-df-text-muted truncate">{pm.email}</p>
                    </div>
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    <span
                      className={`px-2 py-0.5 rounded-full text-[11px] font-semibold border ${
                        ROLE_BADGE_STYLES[role] || ROLE_BADGE_STYLES.member
                      }`}
                    >
                      {ROLE_LABELS[role] || role}
                    </span>

                    {canManage && !isPrivileged && (
                      <button
                        type="button"
                        disabled={removeMutation.isPending}
                        onClick={() => removeMutation.mutate(pm.user_id)}
                        title="Revoke project access"
                        aria-label={`Remove ${pm.name} from project`}
                        className="p-1.5 rounded-lg text-df-text-muted hover:text-df-danger hover:bg-df-danger/10 transition-colors"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}
