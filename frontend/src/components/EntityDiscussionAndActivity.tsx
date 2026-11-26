import React, { useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AtSign,
  Check,
  History,
  Loader2,
  MessageSquare,
  Pencil,
  Send,
  Trash2,
  X,
} from 'lucide-react';
import {
  activitiesApi,
  commentsApi,
  extractErrorMessage,
  projectsApi,
} from '../api/client';
import { useAuth } from '../context/AuthContext';
import type {
  CommentEntityType,
  CommentInfo,
  ProjectMemberInfo,
  WorkspaceRole,
} from '../types/api';
import { getInitials } from './AssigneeBadge';
import { ROLE_BADGE_STYLES, ROLE_LABELS } from './TeamView';
import { useToast } from './Toast';

interface EntityDiscussionAndActivityProps {
  projectId: number;
  entityType: CommentEntityType;
  entityId: number;
  currentWorkspaceRole?: WorkspaceRole;
}

export function formatRelativeTime(isoString: string): string {
  const date = new Date(isoString);
  const diffSec = Math.floor((Date.now() - date.getTime()) / 1000);
  if (Number.isNaN(diffSec) || diffSec < 10) return 'just now';
  if (diffSec < 60) return `${diffSec}s ago`;
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin} min${diffMin !== 1 ? 's' : ''} ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr} hr${diffHr !== 1 ? 's' : ''} ago`;
  const diffDay = Math.floor(diffHr / 24);
  if (diffDay < 7) return `${diffDay} day${diffDay !== 1 ? 's' : ''} ago`;
  return date.toLocaleDateString();
}

function renderCommentWithMentions(
  text: string,
  members: ProjectMemberInfo[]
): React.ReactNode {
  const names = members
    .map((m) => m.name.trim())
    .filter(Boolean)
    .sort((a, b) => b.length - a.length);

  if (names.length === 0) {
    // Generic @word highlight fallback
    const parts = text.split(/(@[A-Za-z0-9._-]+)/g);
    return parts.map((part, i) =>
      part.startsWith('@') && part.length > 1 ? (
        <span
          key={i}
          className="px-1 py-0.5 rounded bg-indigo-500/15 text-indigo-400 font-semibold"
        >
          {part}
        </span>
      ) : (
        <React.Fragment key={i}>{part}</React.Fragment>
      )
    );
  }

  const escaped = names.map((n) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const regex = new RegExp(`(@(?:${escaped.join('|')}))`, 'gi');
  const parts = text.split(regex);
  return parts.map((part, i) => {
    if (part.startsWith('@') && part.length > 1) {
      return (
        <span
          key={i}
          className="px-1 py-0.5 rounded bg-indigo-500/15 text-indigo-400 font-semibold"
        >
          {part}
        </span>
      );
    }
    return <React.Fragment key={i}>{part}</React.Fragment>;
  });
}

export function EntityDiscussionAndActivity({
  projectId,
  entityType,
  entityId,
  currentWorkspaceRole = 'owner',
}: EntityDiscussionAndActivityProps) {
  const { user } = useAuth();
  const { showToast } = useToast();
  const queryClient = useQueryClient();

  const [activeTab, setActiveTab] = useState<'comments' | 'activity'>('comments');
  const [content, setContent] = useState('');
  const [selectedMentions, setSelectedMentions] = useState<number[]>([]);
  const [mentionQuery, setMentionQuery] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editContent, setEditContent] = useState('');
  const inputRef = useRef<HTMLTextAreaElement | null>(null);

  const canComment = currentWorkspaceRole !== 'viewer';
  const isPrivileged =
    currentWorkspaceRole === 'owner' || currentWorkspaceRole === 'admin';

  const { data: comments = [], isLoading: commentsLoading } = useQuery({
    queryKey: ['comments', projectId, entityType, entityId],
    queryFn: () => commentsApi.list(projectId, entityType, entityId),
    enabled: projectId > 0 && entityId > 0,
  });

  const { data: activities = [], isLoading: activitiesLoading } = useQuery({
    queryKey: ['entity-activities', projectId, entityType, entityId],
    queryFn: () =>
      activitiesApi.list(projectId, { entityType, entityId, limit: 30 }),
    enabled: projectId > 0 && entityId > 0,
  });

  const { data: projectMembers = [] } = useQuery({
    queryKey: ['project-members', projectId],
    queryFn: () => projectsApi.listMembers(projectId),
    enabled: projectId > 0,
  });

  const filteredMentions = useMemo(() => {
    if (mentionQuery === null) return [];
    const q = mentionQuery.toLowerCase();
    return projectMembers.filter(
      (m) =>
        m.name.toLowerCase().includes(q) || m.email.toLowerCase().includes(q)
    );
  }, [mentionQuery, projectMembers]);

  const invalidate = () => {
    queryClient.invalidateQueries({
      queryKey: ['comments', projectId, entityType, entityId],
    });
    queryClient.invalidateQueries({
      queryKey: ['entity-activities', projectId, entityType, entityId],
    });
    queryClient.invalidateQueries({
      queryKey: ['project-activities', projectId],
    });
  };

  const createMutation = useMutation({
    mutationFn: () =>
      commentsApi.create(projectId, {
        entity_type: entityType,
        entity_id: entityId,
        content: content.trim(),
        mentioned_user_ids: selectedMentions,
      }),
    onSuccess: () => {
      setContent('');
      setSelectedMentions([]);
      setMentionQuery(null);
      invalidate();
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, text }: { id: number; text: string }) =>
      commentsApi.update(projectId, id, { content: text.trim() }),
    onSuccess: () => {
      setEditingId(null);
      setEditContent('');
      invalidate();
      showToast('Comment updated.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => commentsApi.remove(projectId, id),
    onSuccess: () => {
      invalidate();
      showToast('Comment deleted.', 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const handleTextChange = (val: string) => {
    setContent(val);
    const cursorPos = inputRef.current?.selectionStart ?? val.length;
    const beforeCursor = val.slice(0, cursorPos);
    const match = beforeCursor.match(/(?:^|\s)@([^\s@]*)$/);
    if (match) {
      setMentionQuery(match[1]);
    } else {
      setMentionQuery(null);
    }
  };

  const insertMention = (member: ProjectMemberInfo) => {
    const cursorPos = inputRef.current?.selectionStart ?? content.length;
    const beforeCursor = content.slice(0, cursorPos);
    const afterCursor = content.slice(cursorPos);
    const replaced = beforeCursor.replace(/@([^\s@]*)$/, `@${member.name} `);
    setContent(replaced + afterCursor);
    setSelectedMentions((prev) =>
      prev.includes(member.user_id) ? prev : [...prev, member.user_id]
    );
    setMentionQuery(null);
    setTimeout(() => inputRef.current?.focus(), 0);
  };

  const canEditComment = (c: CommentInfo) =>
    isPrivileged || (user && c.user_id === user.id);

  return (
    <div className="pt-4 border-t border-df-border space-y-3">
      {/* Tabs */}
      <div className="flex items-center gap-2 border-b border-df-border-subtle pb-2">
        <button
          type="button"
          onClick={() => setActiveTab('comments')}
          className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold transition-colors ${
            activeTab === 'comments'
              ? 'bg-df-accent/15 text-df-accent'
              : 'text-df-text-secondary hover:bg-df-hover hover:text-df-text'
          }`}
        >
          <MessageSquare className="w-3.5 h-3.5" />
          Comments ({comments.length})
        </button>
        <button
          type="button"
          onClick={() => setActiveTab('activity')}
          className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold transition-colors ${
            activeTab === 'activity'
              ? 'bg-df-accent/15 text-df-accent'
              : 'text-df-text-secondary hover:bg-df-hover hover:text-df-text'
          }`}
        >
          <History className="w-3.5 h-3.5" />
          Activity History ({activities.length})
        </button>
      </div>

      {/* Tab 1: Comments */}
      {activeTab === 'comments' && (
        <div className="space-y-3">
          {commentsLoading ? (
            <div className="flex items-center gap-2 py-4 text-xs text-df-text-secondary">
              <Loader2 className="w-4 h-4 animate-spin text-df-accent" />
              Loading comments...
            </div>
          ) : comments.length === 0 ? (
            <p className="text-xs text-df-text-muted py-2">
              No comments yet. Start the discussion below.
            </p>
          ) : (
            <ul className="space-y-2.5 max-h-60 overflow-y-auto pr-1">
              {comments.map((c) => {
                const isEditing = editingId === c.id;
                const role = (c.workspace_role || 'member') as WorkspaceRole;
                return (
                  <li
                    key={c.id}
                    className="rounded-lg bg-df-raised/70 border border-df-border p-3 space-y-1.5"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2 min-w-0">
                        <div className="w-6 h-6 rounded-full bg-df-accent/15 text-df-accent border border-df-accent/30 flex items-center justify-center text-[10px] font-bold shrink-0">
                          {getInitials(c.user_name)}
                        </div>
                        <span className="text-xs font-semibold text-df-text truncate">
                          {c.user_name}
                        </span>
                        <span
                          className={`px-1.5 py-0.5 rounded-full text-[10px] font-semibold border ${
                            ROLE_BADGE_STYLES[role] || ROLE_BADGE_STYLES.member
                          }`}
                        >
                          {ROLE_LABELS[role] || role}
                        </span>
                        <span className="text-[11px] text-df-text-muted">
                          {formatRelativeTime(c.created_at)}
                        </span>
                      </div>

                      {canEditComment(c) && !isEditing && (
                        <div className="flex items-center gap-1 shrink-0">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingId(c.id);
                              setEditContent(c.content);
                            }}
                            aria-label="Edit comment"
                            className="p-1 rounded text-df-text-muted hover:text-df-accent hover:bg-df-accent/10"
                          >
                            <Pencil className="w-3 h-3" />
                          </button>
                          <button
                            type="button"
                            disabled={deleteMutation.isPending}
                            onClick={() => deleteMutation.mutate(c.id)}
                            aria-label="Delete comment"
                            className="p-1 rounded text-df-text-muted hover:text-df-danger hover:bg-df-danger/10"
                          >
                            <Trash2 className="w-3 h-3" />
                          </button>
                        </div>
                      )}
                    </div>

                    {isEditing ? (
                      <div className="space-y-2 pt-1">
                        <textarea
                          rows={2}
                          value={editContent}
                          onChange={(e) => setEditContent(e.target.value)}
                          className="w-full px-2.5 py-1.5 rounded-lg bg-df-surface border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent"
                        />
                        <div className="flex justify-end gap-1.5">
                          <button
                            type="button"
                            onClick={() => setEditingId(null)}
                            className="inline-flex items-center gap-1 px-2.5 py-1 rounded border border-df-border text-[11px] text-df-text-secondary hover:bg-df-hover"
                          >
                            <X className="w-3 h-3" /> Cancel
                          </button>
                          <button
                            type="button"
                            disabled={updateMutation.isPending || !editContent.trim()}
                            onClick={() =>
                              updateMutation.mutate({ id: c.id, text: editContent })
                            }
                            className="inline-flex items-center gap-1 px-2.5 py-1 rounded bg-df-accent text-white text-[11px] font-semibold disabled:opacity-50"
                          >
                            <Check className="w-3 h-3" /> Save
                          </button>
                        </div>
                      </div>
                    ) : (
                      <p className="text-xs text-df-text-secondary whitespace-pre-wrap leading-relaxed">
                        {renderCommentWithMentions(c.content, projectMembers)}
                      </p>
                    )}
                  </li>
                );
              })}
            </ul>
          )}

          {/* Comment Input with @mention autocomplete */}
          {canComment && (
            <div className="relative">
              {mentionQuery !== null && filteredMentions.length > 0 && (
                <div className="absolute bottom-full mb-1.5 left-0 w-72 max-h-44 overflow-y-auto rounded-xl bg-df-surface border border-df-border shadow-xl z-30 py-1">
                  <div className="px-3 py-1 text-[10px] font-semibold uppercase tracking-wider text-df-text-muted flex items-center gap-1">
                    <AtSign className="w-3 h-3" />
                    Mention Project Member
                  </div>
                  {filteredMentions.map((m) => (
                    <button
                      key={m.user_id}
                      type="button"
                      onClick={() => insertMention(m)}
                      className="w-full px-3 py-2 text-left flex items-center justify-between gap-2 hover:bg-df-hover text-xs"
                    >
                      <span className="font-semibold text-df-text truncate">{m.name}</span>
                      <span className="text-[11px] text-df-text-muted truncate">{m.email}</span>
                    </button>
                  ))}
                </div>
              )}

              <div className="flex items-end gap-2">
                <textarea
                  ref={inputRef}
                  rows={2}
                  value={content}
                  onChange={(e) => handleTextChange(e.target.value)}
                  placeholder="Write a comment... Type @ to mention a teammate"
                  className="flex-1 px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs text-df-text focus:outline-none focus:border-df-accent"
                />
                <button
                  type="button"
                  disabled={createMutation.isPending || !content.trim()}
                  onClick={() => createMutation.mutate()}
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-50 text-white text-xs font-semibold transition-colors shrink-0"
                >
                  {createMutation.isPending ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : (
                    <Send className="w-3.5 h-3.5" />
                  )}
                  Send
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {/* Tab 2: Activity History */}
      {activeTab === 'activity' && (
        <div className="space-y-2 max-h-64 overflow-y-auto pr-1">
          {activitiesLoading ? (
            <div className="flex items-center gap-2 py-4 text-xs text-df-text-secondary">
              <Loader2 className="w-4 h-4 animate-spin text-df-accent" />
              Loading activity history...
            </div>
          ) : activities.length === 0 ? (
            <p className="text-xs text-df-text-muted py-2">No activity recorded yet.</p>
          ) : (
            <ol className="relative border-l border-df-border ml-2.5 space-y-3 pl-4 py-1">
              {activities.map((act) => (
                <li key={act.id} className="relative text-xs">
                  <span className="absolute -left-[21px] top-1 w-2.5 h-2.5 rounded-full bg-df-accent border-2 border-df-surface" />
                  <p className="text-df-text leading-snug">
                    <strong className="font-semibold">
                      {act.user?.name || `User #${act.user_id}`}
                    </strong>{' '}
                    <span className="text-df-text-secondary">{act.description}</span>
                  </p>
                  <p className="text-[11px] text-df-text-muted mt-0.5">
                    {formatRelativeTime(act.created_at)}
                  </p>
                </li>
              ))}
            </ol>
          )}
        </div>
      )}
    </div>
  );
}
