import { useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider, useQuery, useQueryClient } from '@tanstack/react-query';
import { FolderKanban, Loader2 } from 'lucide-react';
import { authApi, projectsApi, workspacesApi } from './api/client';
import { AIAssistantView } from './components/AIAssistantView';
import { AIOnboardingSplash } from './components/AIOnboardingSplash';
import { AuthPage } from './components/AuthPage';
import { BugsView } from './components/BugsView';
import { CommandPalette } from './components/CommandPalette';
import { DashboardView } from './components/DashboardView';
import { InvitePage } from './components/InvitePage';
import { Layout } from './components/Layout';
import { ProductTourOverlay } from './components/ProductTourOverlay';
import { TasksView } from './components/TasksView';
import { TeamView } from './components/TeamView';
import { ToastProvider } from './components/Toast';
import { AuthProvider, useAuth } from './context/AuthContext';
import { useTheme } from './hooks/useTheme';
import type { CommentEntityType, NotificationItem, SectionKey } from './types/api';

const ACTIVE_WORKSPACE_KEY = 'devflow-active-workspace';
const ACTIVE_PROJECT_KEY = 'devflow-active-project';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

function readStoredId(key: string): number | null {
  try {
    const raw = localStorage.getItem(key);
    const parsed = raw ? Number(raw) : NaN;
    return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
  } catch {
    return null;
  }
}

function readRouteInviteParams(): {
  inviteToken: string | null;
  joinCode: string | null;
} {
  try {
    const path = window.location.pathname;
    const params = new URLSearchParams(window.location.search);
    if (path === '/invite' || params.get('invite_token') || params.get('token')) {
      const token = params.get('token') || params.get('invite_token');
      if (token) return { inviteToken: token, joinCode: null };
    }
    const match = path.match(/^\/w\/([A-Za-z0-9_-]+)$/);
    if (match && match[1]) {
      return { inviteToken: null, joinCode: match[1] };
    }
  } catch {
    // ignore
  }
  return { inviteToken: null, joinCode: null };
}

function readDeepLinkFromURL(): {
  projectId: number | null;
  entityType: CommentEntityType | null;
  entityId: number | null;
} {
  try {
    const params = new URLSearchParams(window.location.search);
    const pid = Number(params.get('project_id'));
    const eid = Number(params.get('entity_id'));
    const etype = params.get('entity_type');
    if (
      Number.isFinite(pid) &&
      pid > 0 &&
      Number.isFinite(eid) &&
      eid > 0 &&
      (etype === 'task' || etype === 'bug')
    ) {
      return { projectId: pid, entityType: etype, entityId: eid };
    }
  } catch {
    // ignore
  }
  return { projectId: null, entityType: null, entityId: null };
}

function WorkspaceShell() {
  const { user, token, isInitializing, setSession } = useAuth();
  const { theme, toggleTheme } = useTheme();
  const rqClient = useQueryClient();
  const [routeInvite, setRouteInvite] = useState(readRouteInviteParams);
  const [initialDeepLink] = useState(readDeepLinkFromURL);
  const [activeSection, setActiveSection] = useState<SectionKey>(() =>
    initialDeepLink.entityType === 'bug'
      ? 'bugs'
      : initialDeepLink.entityType === 'task'
      ? 'tasks'
      : 'dashboard'
  );
  const [deepLinkEntity, setDeepLinkEntity] = useState<{
    type: CommentEntityType;
    id: number;
  } | null>(() =>
    initialDeepLink.entityType && initialDeepLink.entityId
      ? { type: initialDeepLink.entityType, id: initialDeepLink.entityId }
      : null
  );
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [quickCreateTask, setQuickCreateTask] = useState(false);
  const [quickReportBug, setQuickReportBug] = useState(false);
  const [tourOpen, setTourOpen] = useState(false);
  const [tourForceDrawer, setTourForceDrawer] = useState<boolean | null>(null);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPaletteOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);
  const [activeWorkspaceId, setActiveWorkspaceId] = useState<number | null>(() =>
    readStoredId(ACTIVE_WORKSPACE_KEY)
  );
  const [activeProjectId, setActiveProjectId] = useState<number | null>(() =>
    initialDeepLink.projectId ?? readStoredId(ACTIVE_PROJECT_KEY)
  );

  const isAuthed = Boolean(user && token);
  const tourStorageKey = user ? `devflow-tour-completed-${user.id}` : null;

  const markTourCompleted = () => {
    setTourOpen(false);
    setTourForceDrawer(null);
    if (tourStorageKey) {
      try {
        localStorage.setItem(tourStorageKey, 'true');
      } catch {
        // ignore
      }
    }
  };

  const { data: workspaces = [], isLoading: workspacesLoading } = useQuery({
    queryKey: ['workspaces'],
    queryFn: workspacesApi.list,
    enabled: isAuthed,
  });

  // Auto-start Product Tour (600ms delay) once dashboard loads for users who haven't completed it
  useEffect(() => {
    if (!isAuthed || workspacesLoading || !user || !tourStorageKey) return;
    const isOnboarded = user.has_completed_onboarding === true || workspaces.length > 0;
    if (!isOnboarded) return;
    if (routeInvite.inviteToken || routeInvite.joinCode) return;

    try {
      if (localStorage.getItem(tourStorageKey) === 'true') return;
    } catch {
      // ignore
    }

    const timer = setTimeout(() => {
      setTourOpen(true);
    }, 600);
    return () => clearTimeout(timer);
  }, [isAuthed, workspacesLoading, user, workspaces.length, tourStorageKey, routeInvite.inviteToken, routeInvite.joinCode]);

  useEffect(() => {
    if (workspaces.length === 0) return;
    const exists = workspaces.some((ws) => ws.id === activeWorkspaceId);
    if (!exists) {
      const firstId = workspaces[0].id;
      setActiveWorkspaceId(firstId);
      try {
        localStorage.setItem(ACTIVE_WORKSPACE_KEY, String(firstId));
      } catch {
        // ignore
      }
    }
  }, [workspaces, activeWorkspaceId]);

  const activeWorkspace = workspaces.find((ws) => ws.id === activeWorkspaceId);
  const currentWorkspaceRole = activeWorkspace?.current_user_role ?? 'viewer';

  const { data: projects = [], isLoading: projectsLoading } = useQuery({
    queryKey: ['projects', activeWorkspaceId],
    queryFn: () => projectsApi.list(activeWorkspaceId ?? undefined),
    enabled: isAuthed && activeWorkspaceId !== null,
  });

  const { data: users = [] } = useQuery({
    queryKey: ['users'],
    queryFn: authApi.listUsers,
    enabled: isAuthed,
  });

  // Ensure activeProjectId always points to a valid project within the active workspace
  useEffect(() => {
    if (projects.length === 0) {
      if (activeProjectId !== null) setActiveProjectId(null);
      return;
    }
    const exists = projects.some((p) => p.id === activeProjectId);
    if (!exists) {
      const firstId = projects[0].id;
      setActiveProjectId(firstId);
      try {
        localStorage.setItem(ACTIVE_PROJECT_KEY, String(firstId));
      } catch {
        // ignore
      }
    }
  }, [projects, activeProjectId]);

  const handleSelectWorkspace = (workspaceId: number) => {
    setActiveWorkspaceId(workspaceId);
    setActiveProjectId(null);
    try {
      localStorage.setItem(ACTIVE_WORKSPACE_KEY, String(workspaceId));
      localStorage.removeItem(ACTIVE_PROJECT_KEY);
    } catch {
      // ignore
    }
  };

  const handleSelectProject = (projectId: number) => {
    setActiveProjectId(projectId);
    try {
      localStorage.setItem(ACTIVE_PROJECT_KEY, String(projectId));
    } catch {
      // ignore
    }
  };

  const handleOpenNotification = (notif: NotificationItem) => {
    if (notif.workspace_id > 0 && notif.workspace_id !== activeWorkspaceId) {
      handleSelectWorkspace(notif.workspace_id);
    }
    if (notif.project_id > 0) {
      handleSelectProject(notif.project_id);
    }
    setActiveSection(notif.entity_type === 'bug' ? 'bugs' : 'tasks');
    setDeepLinkEntity({ type: notif.entity_type, id: notif.entity_id });
    rqClient.invalidateQueries({ queryKey: ['notifications'] });
  };

  if (isInitializing) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-df-bg text-df-text-secondary gap-2.5">
        <Loader2 className="w-5 h-5 animate-spin text-df-accent" />
        <span className="text-sm font-medium">Restoring workspace session...</span>
      </div>
    );
  }

  if (routeInvite.inviteToken || routeInvite.joinCode) {
    return (
      <InvitePage
        inviteToken={routeInvite.inviteToken}
        joinCode={routeInvite.joinCode}
        theme={theme}
        onToggleTheme={toggleTheme}
        onJoinedWorkspace={(ws) => {
          handleSelectWorkspace(ws.id);
          setRouteInvite({ inviteToken: null, joinCode: null });
          window.history.replaceState({}, '', '/');
          rqClient.invalidateQueries({ queryKey: ['workspaces'] });
          rqClient.invalidateQueries({ queryKey: ['projects'] });
        }}
        onCancel={() => {
          setRouteInvite({ inviteToken: null, joinCode: null });
          window.history.replaceState({}, '', '/');
        }}
      />
    );
  }

  if (!isAuthed) {
    return <AuthPage theme={theme} onToggleTheme={toggleTheme} />;
  }

  // Show AI Personalization Onboarding Splash for brand-new users with 0 workspaces
  if (
    !workspacesLoading &&
    user &&
    user.has_completed_onboarding === false &&
    workspaces.length === 0
  ) {
    return (
      <AIOnboardingSplash
        user={user}
        onComplete={(res) => {
          if (token) {
            setSession({
              token,
              user: { ...user, has_completed_onboarding: true },
            });
          }
          handleSelectWorkspace(res.workspace.id);
          handleSelectProject(res.project.id);
          setActiveSection('tasks');
          rqClient.invalidateQueries({ queryKey: ['workspaces'] });
          rqClient.invalidateQueries({ queryKey: ['projects'] });
          rqClient.invalidateQueries({ queryKey: ['columns'] });
          rqClient.invalidateQueries({ queryKey: ['tasks'] });
        }}
        onSkip={(ws) => {
          if (token) {
            setSession({
              token,
              user: { ...user, has_completed_onboarding: true },
            });
          }
          handleSelectWorkspace(ws.id);
          rqClient.invalidateQueries({ queryKey: ['workspaces'] });
        }}
      />
    );
  }

  const activeProject = projects.find((p) => p.id === activeProjectId);

  return (
    <Layout
      activeSection={activeSection}
      onNavigate={setActiveSection}
      workspaces={workspaces}
      activeWorkspaceId={activeWorkspaceId}
      onSelectWorkspace={handleSelectWorkspace}
      currentWorkspaceRole={currentWorkspaceRole}
      projects={projects}
      activeProjectId={activeProjectId}
      onSelectProject={handleSelectProject}
      theme={theme}
      onToggleTheme={toggleTheme}
      onOpenNotification={handleOpenNotification}
      onOpenSearch={() => setPaletteOpen(true)}
      onStartTour={() => setTourOpen(true)}
      forceDrawerOpen={tourForceDrawer}
    >
      {workspacesLoading || projectsLoading ? (
        <div className="flex items-center justify-center py-20 text-df-text-secondary gap-2.5">
          <Loader2 className="w-5 h-5 animate-spin text-df-accent" />
          <span className="text-sm">Loading workspace projects...</span>
        </div>
      ) : activeSection === 'team' && activeWorkspace && user ? (
        <TeamView
          workspace={activeWorkspace}
          projects={projects}
          currentUserId={user.id}
          onWorkspaceUpdated={() => {
            rqClient.invalidateQueries({ queryKey: ['workspaces'] });
          }}
          onWorkspaceDeleted={() => {
            setActiveWorkspaceId(null);
            setActiveSection('dashboard');
            rqClient.invalidateQueries({ queryKey: ['workspaces'] });
          }}
        />
      ) : !activeProjectId ? (
        <div className="rounded-xl bg-df-surface border border-df-border p-10 text-center space-y-2">
          <FolderKanban className="w-8 h-8 text-df-text-muted mx-auto" />
          <h2 className="text-base font-semibold text-df-text">
            No projects in this workspace yet
          </h2>
          <p className="text-sm text-df-text-secondary">
            {currentWorkspaceRole === 'owner' || currentWorkspaceRole === 'admin'
              ? 'Use "+ New" in the sidebar to create your first project.'
              : 'Ask a workspace Admin or Owner to create a project.'}
          </p>
        </div>
      ) : (
        <>
          {activeSection === 'dashboard' && (
            <DashboardView
              projectId={activeProjectId}
              project={activeProject}
              onNavigate={setActiveSection}
              currentWorkspaceRole={currentWorkspaceRole}
              onOpenNotification={handleOpenNotification}
            />
          )}
          {activeSection === 'tasks' && (
            <TasksView
              projectId={activeProjectId}
              users={users}
              currentWorkspaceRole={currentWorkspaceRole}
              deepLinkTaskId={deepLinkEntity?.type === 'task' ? deepLinkEntity.id : null}
              onClearDeepLink={() => setDeepLinkEntity(null)}
              quickOpenCreate={quickCreateTask}
              onClearQuickCreate={() => setQuickCreateTask(false)}
            />
          )}
          {activeSection === 'bugs' && (
            <BugsView
              projectId={activeProjectId}
              users={users}
              currentWorkspaceRole={currentWorkspaceRole}
              deepLinkBugId={deepLinkEntity?.type === 'bug' ? deepLinkEntity.id : null}
              onClearDeepLink={() => setDeepLinkEntity(null)}
              quickOpenReport={quickReportBug}
              onClearQuickReport={() => setQuickReportBug(false)}
              onOpenLinkedTask={(taskId) => {
                setActiveSection('tasks');
                setDeepLinkEntity({ type: 'task', id: taskId });
              }}
            />
          )}
          {activeSection === 'assistant' && (
            <AIAssistantView
              projectId={activeProjectId}
              project={activeProject}
              currentWorkspaceRole={currentWorkspaceRole}
            />
          )}
        </>
      )}

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        workspaceId={activeWorkspaceId}
        projects={projects}
        currentWorkspaceRole={currentWorkspaceRole}
        theme={theme}
        onToggleTheme={toggleTheme}
        onSelectProject={handleSelectProject}
        onNavigateAssistant={() => setActiveSection('assistant')}
        onQuickCreateTask={() => {
          setActiveSection('tasks');
          setQuickCreateTask(true);
        }}
        onQuickReportBug={() => {
          setActiveSection('bugs');
          setQuickReportBug(true);
        }}
        onOpenTask={(item) => {
          if (item.workspace_id > 0 && item.workspace_id !== activeWorkspaceId) {
            handleSelectWorkspace(item.workspace_id);
          }
          handleSelectProject(item.project_id);
          setActiveSection('tasks');
          setDeepLinkEntity({ type: 'task', id: item.id });
        }}
        onOpenBug={(item) => {
          if (item.workspace_id > 0 && item.workspace_id !== activeWorkspaceId) {
            handleSelectWorkspace(item.workspace_id);
          }
          handleSelectProject(item.project_id);
          setActiveSection('bugs');
          setDeepLinkEntity({ type: 'bug', id: item.id });
        }}
      />
      <ProductTourOverlay
        open={tourOpen}
        onFinish={markTourCompleted}
        onSkip={markTourCompleted}
        onStepTargetChange={(step) => {
          if (typeof window !== 'undefined' && window.innerWidth < 768) {
            setTourForceDrawer(Boolean(step.isSidebarTarget));
          } else {
            setTourForceDrawer(null);
          }
        }}
      />
    </Layout>
  );
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <AuthProvider>
          <WorkspaceShell />
        </AuthProvider>
      </ToastProvider>
    </QueryClientProvider>
  );
}
