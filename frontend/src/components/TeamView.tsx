import React, { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AlertTriangle,
  ArrowRightLeft,
  Calendar,
  Check,
  Clock,
  Copy,
  Crown,
  Eye,
  FolderKanban,
  Globe,
  Loader2,
  Lock,
  Mail,
  RefreshCw,
  Shield,
  Trash2,
  UserPlus,
  Users,
  XCircle,
} from 'lucide-react';
import { extractErrorMessage, workspacesApi } from '../api/client';
import type {
  Project,
  Workspace,
  WorkspaceMemberInfo,
  WorkspaceRole,
  WorkspaceVisibility,
} from '../types/api';
import { getInitials } from './AssigneeBadge';
import { useToast } from './Toast';

interface TeamViewProps {
  workspace: Workspace;
  projects: Project[];
  currentUserId: number;
  onWorkspaceUpdated: () => void;
  onWorkspaceDeleted: () => void;
}

export const ROLE_BADGE_STYLES: Record<WorkspaceRole, string> = {
  owner: 'bg-amber-500/15 text-amber-400 border-amber-500/30',
  admin: 'bg-df-accent/15 text-df-accent border-df-accent/30',
  member: 'bg-emerald-500/15 text-emerald-400 border-emerald-500/30',
  viewer: 'bg-slate-500/15 text-slate-300 border-slate-500/30',
};

export const ROLE_LABELS: Record<WorkspaceRole, string> = {
  owner: 'Owner',
  admin: 'Admin',
  member: 'Member',
  viewer: 'Viewer',
};

export function TeamView({
  workspace,
  projects,
  currentUserId,
  onWorkspaceUpdated,
  onWorkspaceDeleted,
}: TeamViewProps) {
  const { showToast } = useToast();
  const queryClient = useQueryClient();

  const role = workspace.current_user_role;
  const canManageMembers = role === 'owner' || role === 'admin';
  const isOwner = role === 'owner';

  const [inviteEmail, setInviteEmail] = useState('');
  const [inviteRole, setInviteRole] = useState<WorkspaceRole>('member');
  const [selectedProjectIds, setSelectedProjectIds] = useState<number[]>([]);
  const [inviteError, setInviteError] = useState('');
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const [transferTargetId, setTransferTargetId] = useState<number | ''>('');
  const [confirmTransferOpen, setConfirmTransferOpen] = useState(false);
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);

  const { data: members = [], isLoading } = useQuery({
    queryKey: ['workspace-members', workspace.id],
    queryFn: () => workspacesApi.listMembers(workspace.id),
  });

  const { data: invitations = [] } = useQuery({
    queryKey: ['workspace-invitations', workspace.id],
    queryFn: () => workspacesApi.listInvitations(workspace.id),
    enabled: canManageMembers,
  });

  const ownerCount = members.filter((m) => m.role === 'owner').length;
  const otherMembers = members.filter((m) => m.user_id !== currentUserId);

  const publicLink = `${window.location.origin}/w/${workspace.invite_code}`;

  const copyText = async (text: string, key: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(key);
      showToast(`${label} copied to clipboard.`, 'success');
      setTimeout(() => setCopiedId((prev) => (prev === key ? null : prev)), 2000);
    } catch {
      showToast('Failed to copy link.', 'error');
    }
  };

  const invalidateAll = () => {
    queryClient.invalidateQueries({ queryKey: ['workspace-members', workspace.id] });
    queryClient.invalidateQueries({ queryKey: ['workspace-invitations', workspace.id] });
    queryClient.invalidateQueries({ queryKey: ['workspaces'] });
  };

  const visibilityMutation = useMutation({
    mutationFn: (payload: { visibility: WorkspaceVisibility; regenerate_code?: boolean }) =>
      workspacesApi.updateVisibility(workspace.id, payload),
    onSuccess: (updated) => {
      invalidateAll();
      onWorkspaceUpdated();
      showToast(
        `Workspace visibility set to ${updated.visibility === 'public' ? 'Public' : 'Private'}.`,
        'success'
      );
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const inviteMutation = useMutation({
    mutationFn: () =>
      workspacesApi.createInvitation(workspace.id, {
        email: inviteEmail.trim(),
        role: inviteRole,
        project_ids:
          inviteRole === 'member' || inviteRole === 'viewer' ? selectedProjectIds : [],
      }),
    onSuccess: (inv) => {
      invalidateAll();
      setInviteEmail('');
      setInviteRole('member');
      setSelectedProjectIds([]);
      setInviteError('');
      showToast(`Invitation created for ${inv.email}.`, 'success');
    },
    onError: (err) => {
      setInviteError(extractErrorMessage(err));
    },
  });

  const revokeInviteMutation = useMutation({
    mutationFn: (invId: number) => workspacesApi.revokeInvitation(workspace.id, invId),
    onSuccess: () => {
      invalidateAll();
      showToast('Invitation revoked.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const updateRoleMutation = useMutation({
    mutationFn: ({ userId, nextRole }: { userId: number; nextRole: WorkspaceRole }) =>
      workspacesApi.updateMemberRole(workspace.id, userId, { role: nextRole }),
    onSuccess: () => {
      invalidateAll();
      onWorkspaceUpdated();
      showToast('Member role updated.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const removeMemberMutation = useMutation({
    mutationFn: (userId: number) => workspacesApi.removeMember(workspace.id, userId),
    onSuccess: () => {
      invalidateAll();
      showToast('Member removed from workspace.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const transferOwnershipMutation = useMutation({
    mutationFn: (newOwnerId: number) =>
      workspacesApi.transferOwnership(workspace.id, { new_owner_id: newOwnerId }),
    onSuccess: () => {
      setConfirmTransferOpen(false);
      setTransferTargetId('');
      invalidateAll();
      onWorkspaceUpdated();
      showToast('Workspace ownership transferred.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const deleteWorkspaceMutation = useMutation({
    mutationFn: () => workspacesApi.remove(workspace.id),
    onSuccess: () => {
      setConfirmDeleteOpen(false);
      showToast(`Workspace "${workspace.name}" deleted.`, 'success');
      onWorkspaceDeleted();
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const handleInviteSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!inviteEmail.trim()) {
      setInviteError('User email is required.');
      return;
    }
    setInviteError('');
    inviteMutation.mutate();
  };

  const toggleProjectSelection = (projectId: number) => {
    setSelectedProjectIds((prev) =>
      prev.includes(projectId) ? prev.filter((id) => id !== projectId) : [...prev, projectId]
    );
  };

  const renderRoleBadge = (memberRole: WorkspaceRole) => (
    <span
      className={`inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-xs font-semibold border ${
        ROLE_BADGE_STYLES[memberRole] || ROLE_BADGE_STYLES.member
      }`}
    >
      {memberRole === 'owner' && <Crown className="w-3 h-3" />}
      {memberRole === 'admin' && <Shield className="w-3 h-3" />}
      {memberRole === 'viewer' && <Eye className="w-3 h-3" />}
      {ROLE_LABELS[memberRole] || memberRole}
    </span>
  );

  const isSoleOwner = (member: WorkspaceMemberInfo) =>
    member.role === 'owner' && ownerCount <= 1;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-xl sm:text-2xl font-bold text-df-text">
              Workspace Members &amp; Share
            </h1>
            {renderRoleBadge(role)}
          </div>
          <p className="text-sm text-df-text-secondary mt-1">
            Manage access, visibility, invitations, and project assignments for{' '}
            <span className="font-semibold text-df-text">{workspace.name}</span>.
          </p>
        </div>
      </div>

      {/* Workspace Visibility Panel (Owner & Admin) */}
      {canManageMembers && (
        <section className="rounded-xl bg-df-surface border border-df-border p-5 space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                {workspace.visibility === 'public' ? (
                  <Globe className="w-4 h-4 text-emerald-400" />
                ) : (
                  <Lock className="w-4 h-4 text-df-text-muted" />
                )}
                <h2 className="text-sm font-semibold text-df-text">Workspace Visibility</h2>
              </div>
              <p className="text-xs text-df-text-secondary">
                {workspace.visibility === 'public'
                  ? 'Public: Anyone with the share link can join this workspace as a Viewer.'
                  : 'Private: Only users invited via email can join this workspace.'}
              </p>
            </div>

            <div className="inline-flex rounded-lg bg-df-raised border border-df-border p-1 shrink-0">
              <button
                type="button"
                disabled={visibilityMutation.isPending}
                onClick={() =>
                  visibilityMutation.mutate({ visibility: 'private' })
                }
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-semibold transition-colors ${
                  workspace.visibility !== 'public'
                    ? 'bg-df-surface text-df-text shadow-xs'
                    : 'text-df-text-muted hover:text-df-text'
                }`}
              >
                <Lock className="w-3.5 h-3.5" />
                Private
              </button>
              <button
                type="button"
                disabled={visibilityMutation.isPending}
                onClick={() =>
                  visibilityMutation.mutate({ visibility: 'public' })
                }
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-semibold transition-colors ${
                  workspace.visibility === 'public'
                    ? 'bg-emerald-500/20 text-emerald-400 shadow-xs'
                    : 'text-df-text-muted hover:text-df-text'
                }`}
              >
                <Globe className="w-3.5 h-3.5" />
                Public
              </button>
            </div>
          </div>

          {workspace.visibility === 'public' && (
            <div className="flex flex-col sm:flex-row items-stretch sm:items-center gap-2 pt-2 border-t border-df-border-subtle">
              <input
                type="text"
                readOnly
                value={publicLink}
                aria-label="Public workspace link"
                className="flex-1 px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs font-mono text-df-text-secondary"
              />
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => copyText(publicLink, 'public-link', 'Public link')}
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-xs font-semibold transition-colors"
                >
                  {copiedId === 'public-link' ? (
                    <Check className="w-3.5 h-3.5" />
                  ) : (
                    <Copy className="w-3.5 h-3.5" />
                  )}
                  Copy Public Link
                </button>
                <button
                  type="button"
                  disabled={visibilityMutation.isPending}
                  onClick={() =>
                    visibilityMutation.mutate({
                      visibility: 'public',
                      regenerate_code: true,
                    })
                  }
                  title="Regenerate public link"
                  className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs font-medium text-df-text transition-colors"
                >
                  <RefreshCw className="w-3.5 h-3.5" />
                  Reset
                </button>
              </div>
            </div>
          )}
        </section>
      )}

      {/* Invite via Email Card (Owner & Admin) */}
      {canManageMembers && (
        <section className="rounded-xl bg-df-surface border border-df-border p-5 space-y-4">
          <div className="flex items-center gap-2">
            <Mail className="w-4 h-4 text-df-accent" />
            <h2 className="text-sm font-semibold text-df-text">Invite via Email</h2>
          </div>

          <form onSubmit={handleInviteSubmit} className="space-y-3">
            <div className="flex flex-col sm:flex-row gap-3">
              <input
                type="email"
                value={inviteEmail}
                onChange={(e) => setInviteEmail(e.target.value)}
                placeholder="teammate@devflow.ai"
                className="flex-1 px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text placeholder:text-df-text-muted focus:outline-none focus:border-df-accent"
              />
              <select
                aria-label="Member role"
                value={inviteRole}
                onChange={(e) => setInviteRole(e.target.value as WorkspaceRole)}
                className="sm:w-40 px-3 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
              >
                <option value="admin">Admin</option>
                <option value="member">Member</option>
                <option value="viewer">Viewer</option>
              </select>
              <button
                type="submit"
                disabled={inviteMutation.isPending}
                className="inline-flex items-center justify-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-semibold transition-colors disabled:opacity-50"
              >
                {inviteMutation.isPending ? (
                  <Loader2 className="w-4 h-4 animate-spin" />
                ) : (
                  <UserPlus className="w-4 h-4" />
                )}
                Send Invite
              </button>
            </div>

            {(inviteRole === 'member' || inviteRole === 'viewer') && projects.length > 0 && (
              <div className="rounded-lg bg-df-raised/60 border border-df-border p-3 space-y-2">
                <span className="text-xs font-medium text-df-text-secondary flex items-center gap-1.5">
                  <FolderKanban className="w-3.5 h-3.5 text-df-accent" />
                  Assign to Projects (optional — grants immediate access upon acceptance)
                </span>
                <div className="flex flex-wrap gap-2">
                  {projects.map((p) => {
                    const checked = selectedProjectIds.includes(p.id);
                    return (
                      <label
                        key={p.id}
                        className={`inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border text-xs cursor-pointer transition-colors ${
                          checked
                            ? 'bg-df-accent/15 border-df-accent text-df-text font-semibold'
                            : 'bg-df-surface border-df-border text-df-text-secondary hover:bg-df-hover'
                        }`}
                      >
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleProjectSelection(p.id)}
                          className="accent-df-accent"
                        />
                        <span>
                          [{p.key}] {p.name}
                        </span>
                      </label>
                    );
                  })}
                </div>
              </div>
            )}
          </form>

          {inviteError && <p className="text-xs text-df-danger font-medium">{inviteError}</p>}

          {/* Pending Invitations */}
          {invitations.length > 0 && (
            <div className="pt-3 border-t border-df-border-subtle space-y-2">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-df-text-muted flex items-center gap-1.5">
                <Clock className="w-3.5 h-3.5" />
                Pending Invitations ({invitations.length})
              </h3>
              <div className="w-full overflow-x-auto">
                <ul className="divide-y divide-df-border-subtle rounded-lg border border-df-border bg-df-raised/30 min-w-0">
                {invitations.map((inv) => (
                  <li
                    key={inv.id}
                    className="px-3.5 py-2.5 flex flex-col sm:flex-row sm:items-center justify-between gap-2 text-xs"
                  >
                    <div className="space-y-1 min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="font-semibold text-df-text">{inv.email}</span>
                        {renderRoleBadge(inv.role)}
                      </div>
                      {inv.projects && inv.projects.length > 0 && (
                        <div className="flex flex-wrap gap-1">
                          {inv.projects.map((p) => (
                            <span
                              key={p.id}
                              className="px-1.5 py-0.5 rounded bg-df-surface border border-df-border text-[10px] text-df-text-muted"
                            >
                              {p.key}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      {inv.invite_url && (
                        <button
                          type="button"
                          onClick={() =>
                            copyText(inv.invite_url!, `inv-${inv.id}`, 'Invite link')
                          }
                          className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-df-surface hover:bg-df-hover border border-df-border text-[11px] font-medium text-df-text"
                        >
                          {copiedId === `inv-${inv.id}` ? (
                            <Check className="w-3 h-3 text-df-success" />
                          ) : (
                            <Copy className="w-3 h-3" />
                          )}
                          Copy Link
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={revokeInviteMutation.isPending}
                        onClick={() => revokeInviteMutation.mutate(inv.id)}
                        className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md text-[11px] font-medium text-df-danger hover:bg-df-danger/10"
                      >
                        <XCircle className="w-3 h-3" />
                        Revoke
                      </button>
                    </div>
                  </li>
                ))}
              </ul>
              </div>
            </div>
          )}
        </section>
      )}

      {/* Members List */}
      <section className="rounded-xl bg-df-surface border border-df-border overflow-hidden">
        <div className="px-5 py-4 border-b border-df-border flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Users className="w-4 h-4 text-df-accent" />
            <h2 className="text-sm font-semibold text-df-text">
              Workspace Members ({members.length})
            </h2>
          </div>
        </div>

        {isLoading ? (
          <div className="flex items-center justify-center py-12 text-df-text-secondary gap-2">
            <Loader2 className="w-4 h-4 animate-spin text-df-accent" />
            <span className="text-sm">Loading members...</span>
          </div>
        ) : members.length === 0 ? (
          <div className="py-10 text-center text-sm text-df-text-muted">
            No members found in this workspace.
          </div>
        ) : (
          <div className="w-full overflow-x-auto">
            <ul className="divide-y divide-df-border-subtle">
            {members.map((member) => {
              const name = member.name || member.user?.name || `User #${member.user_id}`;
              const email = member.email || member.user?.email || '';
              const isSelf = member.user_id === currentUserId;
              const soleOwner = isSoleOwner(member);
              const joinedDate = member.joined_at
                ? new Date(member.joined_at).toLocaleDateString()
                : '';

              return (
                <li
                  key={member.id}
                  className="px-5 py-3.5 flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3"
                >
                  <div className="flex items-start gap-3 min-w-0">
                    <div className="w-9 h-9 rounded-full bg-df-accent/15 text-df-accent border border-df-accent/30 flex items-center justify-center text-xs font-bold shrink-0 mt-0.5">
                      {getInitials(name)}
                    </div>
                    <div className="min-w-0 space-y-1">
                      <div className="flex items-center gap-2 flex-wrap">
                        <p className="text-sm font-semibold text-df-text truncate">{name}</p>
                        {isSelf && (
                          <span className="px-1.5 py-0.5 rounded bg-df-raised border border-df-border text-[10px] font-semibold text-df-text-muted">
                            You
                          </span>
                        )}
                        {joinedDate && (
                          <span className="inline-flex items-center gap-1 text-[11px] text-df-text-muted">
                            <Calendar className="w-3 h-3" />
                            Joined {joinedDate}
                          </span>
                        )}
                      </div>
                      <p className="text-xs text-df-text-muted truncate">{email}</p>
                      {member.projects && member.projects.length > 0 && (
                        <div className="flex flex-wrap gap-1 pt-0.5">
                          {member.projects.map((p) => (
                            <span
                              key={p.id}
                              className="px-1.5 py-0.5 rounded bg-df-raised border border-df-border text-[10px] font-medium text-df-text-secondary"
                            >
                              [{p.key}] {p.name}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center gap-2.5 self-end lg:self-center shrink-0">
                    {canManageMembers && !soleOwner && (member.role !== 'owner' || isOwner) ? (
                      <select
                        aria-label={`Role for ${name}`}
                        value={member.role}
                        disabled={updateRoleMutation.isPending}
                        onChange={(e) =>
                          updateRoleMutation.mutate({
                            userId: member.user_id,
                            nextRole: e.target.value as WorkspaceRole,
                          })
                        }
                        className="px-2.5 py-1.5 rounded-lg bg-df-raised border border-df-border text-xs font-semibold text-df-text focus:outline-none focus:border-df-accent"
                      >
                        {isOwner && <option value="owner">Owner</option>}
                        <option value="admin">Admin</option>
                        <option value="member">Member</option>
                        <option value="viewer">Viewer</option>
                      </select>
                    ) : (
                      renderRoleBadge(member.role)
                    )}

                    {canManageMembers && (
                      <button
                        type="button"
                        disabled={soleOwner || removeMemberMutation.isPending}
                        title={
                          soleOwner
                            ? 'Cannot remove the sole workspace owner'
                            : 'Remove member'
                        }
                        aria-label={`Remove ${name}`}
                        onClick={() => removeMemberMutation.mutate(member.user_id)}
                        className="p-1.5 rounded-lg text-df-text-muted hover:text-df-danger hover:bg-df-danger/10 transition-colors disabled:opacity-30 disabled:pointer-events-none"
                      >
                        <Trash2 className="w-4 h-4" />
                      </button>
                    )}
                  </div>
                </li>
              );
            })}
            </ul>
          </div>
        )}
      </section>

      {/* Owner-Only Controls */}
      {isOwner && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <section className="rounded-xl bg-df-surface border border-df-border p-5 space-y-3">
            <div className="flex items-center gap-2">
              <ArrowRightLeft className="w-4 h-4 text-amber-400" />
              <h2 className="text-sm font-semibold text-df-text">Transfer Ownership</h2>
            </div>
            <p className="text-xs text-df-text-secondary">
              Transfer workspace ownership to another member. Your role will become Admin.
            </p>
            <div className="flex flex-col sm:flex-row gap-2.5">
              <select
                aria-label="Select new owner"
                value={transferTargetId}
                onChange={(e) =>
                  setTransferTargetId(e.target.value ? Number(e.target.value) : '')
                }
                className="flex-1 px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent"
              >
                <option value="">Select member...</option>
                {otherMembers.map((m) => (
                  <option key={m.user_id} value={m.user_id}>
                    {m.name || m.user?.name || `User #${m.user_id}`} ({ROLE_LABELS[m.role]})
                  </option>
                ))}
              </select>
              <button
                type="button"
                disabled={!transferTargetId}
                onClick={() => setConfirmTransferOpen(true)}
                className="px-3.5 py-2 rounded-lg bg-amber-500/15 hover:bg-amber-500/25 border border-amber-500/30 text-amber-400 text-xs font-semibold transition-colors disabled:opacity-40"
              >
                Transfer
              </button>
            </div>
          </section>

          <section className="rounded-xl bg-df-surface border border-df-danger/30 p-5 space-y-3">
            <div className="flex items-center gap-2">
              <AlertTriangle className="w-4 h-4 text-df-danger" />
              <h2 className="text-sm font-semibold text-df-text">Delete Workspace</h2>
            </div>
            <p className="text-xs text-df-text-secondary">
              Permanently delete <span className="font-semibold text-df-text">{workspace.name}</span>{' '}
              and remove all member access. This action cannot be undone.
            </p>
            <button
              type="button"
              onClick={() => setConfirmDeleteOpen(true)}
              className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg bg-df-danger/15 hover:bg-df-danger/25 border border-df-danger/30 text-df-danger text-xs font-semibold transition-colors"
            >
              <Trash2 className="w-3.5 h-3.5" />
              Delete Workspace
            </button>
          </section>
        </div>
      )}

      {/* Confirm Transfer Modal */}
      {confirmTransferOpen && transferTargetId && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-md max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border p-5 space-y-4 shadow-xl">
            <h3 className="text-base font-semibold text-df-text">Transfer Workspace Ownership?</h3>
            <p className="text-sm text-df-text-secondary">
              You will transfer Owner privileges for{' '}
              <span className="font-semibold text-df-text">{workspace.name}</span> and become an
              Admin.
            </p>
            <div className="flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setConfirmTransferOpen(false)}
                className="px-4 py-2 rounded-lg border border-df-border text-sm font-medium text-df-text-secondary hover:bg-df-hover"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={transferOwnershipMutation.isPending}
                onClick={() => transferOwnershipMutation.mutate(Number(transferTargetId))}
                className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-amber-500 hover:bg-amber-600 text-white text-sm font-semibold disabled:opacity-50"
              >
                {transferOwnershipMutation.isPending && (
                  <Loader2 className="w-4 h-4 animate-spin" />
                )}
                Confirm Transfer
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Confirm Delete Workspace Modal */}
      {confirmDeleteOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-md max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border p-5 space-y-4 shadow-xl">
            <h3 className="text-base font-semibold text-df-text">Delete Workspace?</h3>
            <p className="text-sm text-df-text-secondary">
              Are you sure you want to permanently delete{' '}
              <span className="font-semibold text-df-text">{workspace.name}</span>?
            </p>
            <div className="flex justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setConfirmDeleteOpen(false)}
                className="px-4 py-2 rounded-lg border border-df-border text-sm font-medium text-df-text-secondary hover:bg-df-hover"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={deleteWorkspaceMutation.isPending}
                onClick={() => deleteWorkspaceMutation.mutate()}
                className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-danger hover:bg-red-600 text-white text-sm font-semibold disabled:opacity-50"
              >
                {deleteWorkspaceMutation.isPending && (
                  <Loader2 className="w-4 h-4 animate-spin" />
                )}
                Delete Workspace
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
