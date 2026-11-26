import { useEffect, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  AlertCircle,
  CheckCircle2,
  FolderKanban,
  Hexagon,
  Loader2,
  LogIn,
  Moon,
  Sun,
  UserPlus,
} from 'lucide-react';
import { extractErrorMessage, workspacesApi } from '../api/client';
import { useAuth } from '../context/AuthContext';
import type { ThemeMode } from '../hooks/useTheme';
import type { Workspace } from '../types/api';
import { AuthPage } from './AuthPage';
import { ROLE_BADGE_STYLES, ROLE_LABELS } from './TeamView';
import { useToast } from './Toast';

interface InvitePageProps {
  inviteToken?: string | null;
  joinCode?: string | null;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onJoinedWorkspace: (ws: Workspace) => void;
  onCancel: () => void;
}

export function InvitePage({
  inviteToken,
  joinCode,
  theme,
  onToggleTheme,
  onJoinedWorkspace,
  onCancel,
}: InvitePageProps) {
  const { user, token } = useAuth();
  const { showToast } = useToast();
  const isAuthed = Boolean(user && token);

  const [authMode, setAuthMode] = useState<'login' | 'register' | null>(null);

  const {
    data: invitation,
    isLoading: invLoading,
    error: invError,
  } = useQuery({
    queryKey: ['public-invitation', inviteToken],
    queryFn: () => workspacesApi.getInvitationByToken(inviteToken!),
    enabled: Boolean(inviteToken),
    retry: false,
  });

  const acceptMutation = useMutation({
    mutationFn: () => workspacesApi.acceptInvitation(inviteToken!),
    onSuccess: (ws) => {
      showToast(`Joined workspace "${ws.name}" as ${ROLE_LABELS[ws.current_user_role]}.`, 'success');
      onJoinedWorkspace(ws);
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const joinPublicMutation = useMutation({
    mutationFn: () => workspacesApi.joinPublic(joinCode!),
    onSuccess: (ws) => {
      showToast(`Joined public workspace "${ws.name}" as Viewer.`, 'success');
      onJoinedWorkspace(ws);
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  // Auto-accept or auto-join once authenticated
  useEffect(() => {
    if (!isAuthed) return;
    if (inviteToken && invitation && !acceptMutation.isPending && !acceptMutation.isSuccess && !acceptMutation.isError) {
      acceptMutation.mutate();
    } else if (joinCode && !joinPublicMutation.isPending && !joinPublicMutation.isSuccess && !joinPublicMutation.isError) {
      joinPublicMutation.mutate();
    }
  }, [isAuthed, inviteToken, joinCode, invitation]);

  // If user chose Register or Login while unauthenticated, show AuthPage with prefilled email & banner
  if (!isAuthed && authMode) {
    return (
      <AuthPage
        theme={theme}
        onToggleTheme={onToggleTheme}
        initialMode={authMode}
        initialEmail={invitation?.email || ''}
        bannerMessage={
          invitation
            ? `Complete ${authMode === 'register' ? 'registration' : 'sign in'} with ${invitation.email} to join "${invitation.workspace_name}".`
            : 'Sign in or create an account to join this public workspace.'
        }
      />
    );
  }

  return (
    <div className="min-h-screen flex flex-col justify-between bg-df-bg text-df-text px-4 py-6">
      <div className="max-w-5xl w-full mx-auto flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <Hexagon className="w-6 h-6 text-df-accent fill-df-accent/15" />
          <span className="text-lg font-bold tracking-tight">
            DevFlow <span className="text-df-accent">AI</span>
          </span>
        </div>
        <button
          type="button"
          onClick={onToggleTheme}
          className="inline-flex items-center gap-2 px-3 py-1.5 rounded-lg bg-df-surface border border-df-border text-xs font-medium text-df-text hover:bg-df-hover transition-colors"
        >
          {theme === 'dark' ? (
            <>
              <Moon className="w-3.5 h-3.5 text-df-accent" /> Dark
            </>
          ) : (
            <>
              <Sun className="w-3.5 h-3.5 text-df-warning" /> Light
            </>
          )}
        </button>
      </div>

      <div className="max-w-md w-full mx-auto my-8 rounded-2xl bg-df-surface border border-df-border shadow-xl p-6 sm:p-8 space-y-5">
        {inviteToken ? (
          invLoading ? (
            <div className="flex flex-col items-center py-8 gap-3 text-df-text-secondary">
              <Loader2 className="w-6 h-6 animate-spin text-df-accent" />
              <p className="text-sm">Validating workspace invitation...</p>
            </div>
          ) : invError || !invitation ? (
            <div className="space-y-4 text-center">
              <AlertCircle className="w-10 h-10 text-df-danger mx-auto" />
              <h1 className="text-lg font-bold text-df-text">Invitation Unavailable</h1>
              <p className="text-xs text-df-text-secondary">
                {invError ? extractErrorMessage(invError) : 'This invitation link is invalid or expired.'}
              </p>
              <button
                type="button"
                onClick={onCancel}
                className="px-4 py-2 rounded-lg bg-df-accent text-white text-sm font-semibold"
              >
                Go to DevFlow AI
              </button>
            </div>
          ) : (
            <>
              <div className="space-y-2 text-center">
                <CheckCircle2 className="w-9 h-9 text-df-accent mx-auto" />
                <h1 className="text-xl font-bold text-df-text">
                  Join {invitation.workspace_name}
                </h1>
                <p className="text-xs text-df-text-secondary">
                  Invitation for <strong className="text-df-text">{invitation.email}</strong>
                </p>
              </div>

              <div className="rounded-xl bg-df-raised border border-df-border p-4 space-y-3 text-xs">
                <div className="flex items-center justify-between">
                  <span className="text-df-text-muted">Assigned Role</span>
                  <span
                    className={`px-2.5 py-0.5 rounded-full font-semibold border ${
                      ROLE_BADGE_STYLES[invitation.role]
                    }`}
                  >
                    {ROLE_LABELS[invitation.role]}
                  </span>
                </div>

                {invitation.projects && invitation.projects.length > 0 && (
                  <div className="space-y-1.5 pt-2 border-t border-df-border-subtle">
                    <span className="text-df-text-muted flex items-center gap-1.5">
                      <FolderKanban className="w-3.5 h-3.5" />
                      Assigned Projects
                    </span>
                    <div className="flex flex-wrap gap-1.5">
                      {invitation.projects.map((p) => (
                        <span
                          key={p.id}
                          className="px-2 py-0.5 rounded bg-df-surface border border-df-border text-[11px] font-medium text-df-text"
                        >
                          [{p.key}] {p.name}
                        </span>
                      ))}
                    </div>
                  </div>
                )}
              </div>

              {isAuthed ? (
                <div className="space-y-3">
                  {acceptMutation.isError && (
                    <p className="text-xs text-df-danger text-center">
                      {extractErrorMessage(acceptMutation.error)}
                    </p>
                  )}
                  <button
                    type="button"
                    disabled={acceptMutation.isPending}
                    onClick={() => acceptMutation.mutate()}
                    className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-semibold disabled:opacity-60"
                  >
                    {acceptMutation.isPending && (
                      <Loader2 className="w-4 h-4 animate-spin" />
                    )}
                    Accept Invitation &amp; Enter Workspace
                  </button>
                  <button
                    type="button"
                    onClick={onCancel}
                    className="w-full py-2 rounded-lg border border-df-border text-xs font-medium text-df-text-secondary hover:bg-df-hover"
                  >
                    Back to Dashboard
                  </button>
                </div>
              ) : (
                <div className="space-y-2.5">
                  <button
                    type="button"
                    onClick={() =>
                      setAuthMode(invitation.is_registered ? 'login' : 'register')
                    }
                    className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-semibold"
                  >
                    {invitation.is_registered ? (
                      <>
                        <LogIn className="w-4 h-4" /> Sign In to Accept
                      </>
                    ) : (
                      <>
                        <UserPlus className="w-4 h-4" /> Register Account to Accept
                      </>
                    )}
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      setAuthMode(invitation.is_registered ? 'register' : 'login')
                    }
                    className="w-full py-2 rounded-lg border border-df-border text-xs font-medium text-df-text-secondary hover:bg-df-hover"
                  >
                    {invitation.is_registered
                      ? 'Need a new account? Register'
                      : 'Already have an account? Sign In'}
                  </button>
                </div>
              )}
            </>
          )
        ) : (
          /* Public Workspace Join (/w/:invite_code) */
          <div className="space-y-4 text-center">
            <CheckCircle2 className="w-9 h-9 text-df-accent mx-auto" />
            <h1 className="text-xl font-bold text-df-text">Join Public Workspace</h1>
            <p className="text-xs text-df-text-secondary">
              You are joining a public DevFlow AI workspace with <strong>Viewer</strong> access.
            </p>
            {isAuthed ? (
              <div className="space-y-3">
                {joinPublicMutation.isError && (
                  <p className="text-xs text-df-danger">
                    {extractErrorMessage(joinPublicMutation.error)}
                  </p>
                )}
                <button
                  type="button"
                  disabled={joinPublicMutation.isPending}
                  onClick={() => joinPublicMutation.mutate()}
                  className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-semibold"
                >
                  {joinPublicMutation.isPending && (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  )}
                  Join Workspace
                </button>
                <button
                  type="button"
                  onClick={onCancel}
                  className="w-full py-2 rounded-lg border border-df-border text-xs font-medium text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
              </div>
            ) : (
              <div className="space-y-2.5">
                <button
                  type="button"
                  onClick={() => setAuthMode('login')}
                  className="w-full inline-flex items-center justify-center gap-2 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover text-white text-sm font-semibold"
                >
                  <LogIn className="w-4 h-4" /> Sign In to Join
                </button>
                <button
                  type="button"
                  onClick={() => setAuthMode('register')}
                  className="w-full py-2 rounded-lg border border-df-border text-xs font-medium text-df-text-secondary hover:bg-df-hover"
                >
                  Register New Account
                </button>
              </div>
            )}
          </div>
        )}
      </div>

      <div />
    </div>
  );
}
