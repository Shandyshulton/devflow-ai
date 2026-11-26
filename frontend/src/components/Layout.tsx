import React, { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  LayoutDashboard,
  CheckSquare,
  Bug,
  Sparkles,
  Sun,
  Moon,
  Menu,
  X,
  Hexagon,
  FolderKanban,
  Plus,
  LogOut,
  Loader2,
  Check,
  Users,
  Building2,
  Eye,
  HelpCircle,
  Search,
} from 'lucide-react';
import {
  extractErrorMessage,
  projectsApi,
  templatesApi,
  workspacesApi,
} from '../api/client';
import { useAuth } from '../context/AuthContext';
import type { ThemeMode } from '../hooks/useTheme';
import type {
  NotificationItem,
  Project,
  SectionKey,
  Workspace,
  WorkspaceRole,
} from '../types/api';
import { getInitials } from './AssigneeBadge';
import { NotificationBell } from './NotificationBell';
import { ProfileSettingsView } from './ProfileSettingsView';
import { ProjectMembersModal } from './ProjectMembersModal';
import { ROLE_BADGE_STYLES, ROLE_LABELS } from './TeamView';
import { useToast } from './Toast';

interface LayoutProps {
  activeSection: SectionKey;
  onNavigate: (section: SectionKey) => void;
  workspaces?: Workspace[];
  activeWorkspaceId?: number | null;
  onSelectWorkspace?: (workspaceId: number) => void;
  currentWorkspaceRole?: WorkspaceRole;
  projects: Project[];
  activeProjectId: number | null;
  onSelectProject: (projectId: number) => void;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onOpenNotification?: (notif: NotificationItem) => void;
  onOpenSearch?: () => void;
  onStartTour?: () => void;
  forceDrawerOpen?: boolean | null;
  children: React.ReactNode;
}

const NAV_ITEMS: {
  key: SectionKey;
  label: string;
  icon: React.ComponentType<{ className?: string }>;
}[] = [
  { key: 'dashboard', label: 'Dashboard', icon: LayoutDashboard },
  { key: 'tasks', label: 'Tasks', icon: CheckSquare },
  { key: 'bugs', label: 'Bug Tracking', icon: Bug },
  { key: 'assistant', label: 'AI Assistant', icon: Sparkles },
  { key: 'team', label: 'Team & RBAC', icon: Users },
];

export function Layout({
  activeSection,
  onNavigate,
  workspaces = [],
  activeWorkspaceId = null,
  onSelectWorkspace,
  currentWorkspaceRole = 'owner',
  projects,
  activeProjectId,
  onSelectProject,
  theme,
  onToggleTheme,
  onOpenNotification,
  onOpenSearch,
  onStartTour,
  forceDrawerOpen = null,
  children,
}: LayoutProps) {
  const { user, logout } = useAuth();
  const { showToast } = useToast();
  const queryClient = useQueryClient();

  const canManageProjects =
    currentWorkspaceRole === 'owner' || currentWorkspaceRole === 'admin';

  const [drawerOpen, setDrawerOpen] = useState(false);
  const [profileOpen, setProfileOpen] = useState(false);
  const [projectMembersOpen, setProjectMembersOpen] = useState(false);
  const [newWorkspaceOpen, setNewWorkspaceOpen] = useState(false);
  const [wsName, setWsName] = useState('');
  const [wsError, setWsError] = useState('');

  const [newProjectOpen, setNewProjectOpen] = useState(false);
  const [projName, setProjName] = useState('');
  const [projKey, setProjKey] = useState('');
  const [projDesc, setProjDesc] = useState('');
  const [selectedTemplateId, setSelectedTemplateId] = useState('software-dev');
  const [projError, setProjError] = useState('');

  const { data: templates = [] } = useQuery({
    queryKey: ['kanban-templates'],
    queryFn: templatesApi.list,
    enabled: newProjectOpen,
  });

  const createWorkspaceMutation = useMutation({
    mutationFn: () => workspacesApi.create({ name: wsName.trim() }),
    onSuccess: (created) => {
      queryClient.invalidateQueries({ queryKey: ['workspaces'] });
      onSelectWorkspace?.(created.id);
      setNewWorkspaceOpen(false);
      setWsName('');
      setWsError('');
      showToast(`Workspace "${created.name}" created.`, 'success');
    },
    onError: (err) => {
      setWsError(extractErrorMessage(err));
    },
  });

  const createProjectMutation = useMutation({
    mutationFn: async () => {
      const created = await projectsApi.create({
        workspace_id: activeWorkspaceId ?? undefined,
        name: projName.trim(),
        key: projKey.trim().toUpperCase() || undefined,
        description: projDesc.trim(),
      });
      await projectsApi.applyTemplate(created.id, selectedTemplateId);
      return created;
    },
    onSuccess: (created) => {
      queryClient.invalidateQueries({ queryKey: ['projects'] });
      queryClient.invalidateQueries({ queryKey: ['columns', created.id] });
      queryClient.invalidateQueries({ queryKey: ['tasks'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard-summary'] });
      onSelectProject(created.id);
      setNewProjectOpen(false);
      setProjName('');
      setProjKey('');
      setProjDesc('');
      setSelectedTemplateId('software-dev');
      setProjError('');
      showToast(`Project "${created.name}" (${created.key}) created.`, 'success');
    },
    onError: (err) => {
      setProjError(extractErrorMessage(err));
    },
  });

  const handleCreateProject = (e: React.FormEvent) => {
    e.preventDefault();
    if (!projName.trim()) {
      setProjError('Project name is required.');
      return;
    }
    setProjError('');
    createProjectMutation.mutate();
  };

  const activeLabel =
    NAV_ITEMS.find((item) => item.key === activeSection)?.label || 'Dashboard';

  const activeProject = projects.find((p) => p.id === activeProjectId);

  const handleSelectSection = (key: SectionKey) => {
    onNavigate(key);
    setDrawerOpen(false);
  };

  const SidebarContent = (
    <div className="flex flex-col h-full">
      {/* Brand */}
      <div className="flex items-center gap-2.5 px-5 py-4 border-b border-df-border-subtle">
        <Hexagon className="w-6 h-6 text-df-accent fill-df-accent/15 shrink-0" />
        <span className="text-lg font-bold tracking-tight text-df-text">
          DevFlow <span className="text-df-accent">AI</span>
        </span>
      </div>

      {/* Workspace Switcher */}
      {workspaces.length > 0 && (
        <div
          data-tour="workspace-switcher"
          className="px-3.5 py-3 border-b border-df-border-subtle space-y-2"
        >
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-df-text-muted">
              <Building2 className="w-3.5 h-3.5" />
              Workspace
            </span>
            <div className="flex items-center gap-2">
              <span
                className={`px-2 py-0.5 rounded-full text-[10px] font-semibold border ${
                  ROLE_BADGE_STYLES[currentWorkspaceRole]
                }`}
              >
                {ROLE_LABELS[currentWorkspaceRole]}
              </span>
              <button
                type="button"
                onClick={() => {
                  setNewWorkspaceOpen(true);
                  setDrawerOpen(false);
                }}
                className="inline-flex items-center gap-0.5 text-[11px] font-semibold text-df-accent hover:text-df-accent-hover transition-colors"
              >
                <Plus className="w-3.5 h-3.5" />
                New
              </button>
            </div>
          </div>

          <select
            aria-label="Select active workspace"
            value={activeWorkspaceId ?? ''}
            onChange={(e) => {
              onSelectWorkspace?.(Number(e.target.value));
              setDrawerOpen(false);
            }}
            className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs font-semibold text-df-text focus:outline-none focus:border-df-accent"
          >
            {workspaces.map((ws) => (
              <option key={ws.id} value={ws.id}>
                {ws.name} ({ROLE_LABELS[ws.current_user_role]})
              </option>
            ))}
          </select>
        </div>
      )}

      {/* Project Switcher */}
      <div className="px-3.5 py-3.5 border-b border-df-border-subtle space-y-2">
        <div className="flex items-center justify-between">
          <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-df-text-muted">
            <FolderKanban className="w-3.5 h-3.5" />
            Project
          </span>
          {canManageProjects && (
            <button
              type="button"
              onClick={() => {
                setNewProjectOpen(true);
                setDrawerOpen(false);
              }}
              className="inline-flex items-center gap-1 text-[11px] font-semibold text-df-accent hover:text-df-accent-hover transition-colors"
            >
              <Plus className="w-3.5 h-3.5" />
              New
            </button>
          )}
        </div>

        <select
          aria-label="Select active project"
          value={activeProjectId ?? ''}
          onChange={(e) => {
            onSelectProject(Number(e.target.value));
            setDrawerOpen(false);
          }}
          disabled={projects.length === 0}
          className="w-full px-3 py-2 rounded-lg bg-df-raised border border-df-border text-xs font-semibold text-df-text focus:outline-none focus:border-df-accent disabled:opacity-50"
        >
          {projects.length === 0 ? (
            <option value="">No projects yet</option>
          ) : (
            projects.map((p) => (
              <option key={p.id} value={p.id}>
                [{p.key}] {p.name}
              </option>
            ))
          )}
        </select>

        {activeProject && (
          <button
            type="button"
            onClick={() => {
              setProjectMembersOpen(true);
              setDrawerOpen(false);
            }}
            className="w-full inline-flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs font-medium text-df-text-secondary hover:text-df-text transition-colors"
          >
            <Users className="w-3.5 h-3.5 text-df-accent" />
            Project Members
          </button>
        )}
      </div>

      {/* Navigation */}
      <nav className="flex-1 px-3 py-4 space-y-1 overflow-y-auto" aria-label="Main navigation">
        {NAV_ITEMS.map(({ key, label, icon: Icon }) => {
          const isActive = activeSection === key;
          const tourKey = key === 'assistant' ? 'nav-ai' : `nav-${key}`;
          return (
            <button
              key={key}
              type="button"
              data-tour={tourKey}
              onClick={() => handleSelectSection(key)}
              aria-current={isActive ? 'page' : undefined}
              className={`w-full flex items-center gap-3 px-3.5 py-2.5 rounded-lg text-sm font-medium transition-colors ${
                isActive
                  ? 'bg-df-accent/15 text-df-accent'
                  : 'text-df-text-secondary hover:bg-df-hover hover:text-df-text'
              }`}
            >
              <Icon className="w-4 h-4 shrink-0" />
              <span>{label}</span>
            </button>
          );
        })}
      </nav>

      {/* User Profile, Theme Toggle & Logout */}
      <div className="p-3.5 border-t border-df-border-subtle space-y-2.5">
        {user && (
          <div className="flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg bg-df-raised/60 border border-df-border">
            <button
              type="button"
              onClick={() => {
                setProfileOpen(true);
                setDrawerOpen(false);
              }}
              title="Account Settings"
              className="flex items-center gap-2.5 min-w-0 flex-1 text-left rounded-md hover:opacity-85 transition-opacity"
            >
              <div
                className="w-7 h-7 rounded-full text-white flex items-center justify-center text-xs font-bold shrink-0"
                style={{ backgroundColor: user.avatar_color || '#4F46E5' }}
              >
                {getInitials(user.name)}
              </div>
              <div className="min-w-0">
                <p className="text-xs font-semibold text-df-text truncate">{user.name}</p>
                <p className="text-[11px] text-df-text-muted truncate">
                  {user.job_title || user.email}
                </p>
              </div>
            </button>
            <button
              type="button"
              onClick={logout}
              title="Sign out"
              aria-label="Sign out"
              className="p-1.5 rounded-lg text-df-text-muted hover:text-df-danger hover:bg-df-danger/10 transition-colors shrink-0"
            >
              <LogOut className="w-4 h-4" />
            </button>
          </div>
        )}

        <button
          type="button"
          onClick={onToggleTheme}
          aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
          className="w-full flex items-center justify-between px-3 py-2 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs font-medium text-df-text transition-colors"
        >
          <span className="flex items-center gap-2">
            {theme === 'dark' ? (
              <Moon className="w-3.5 h-3.5 text-df-accent" />
            ) : (
              <Sun className="w-3.5 h-3.5 text-df-warning" />
            )}
            <span>{theme === 'dark' ? 'Dark Mode' : 'Light Mode'}</span>
          </span>
          <span className="text-[11px] text-df-text-muted">Toggle</span>
        </button>
      </div>
    </div>
  );

  return (
    <div className="min-h-screen w-full overflow-x-hidden flex flex-col lg:flex-row bg-df-bg text-df-text">
      {/* Desktop Sidebar */}
      <aside className="hidden lg:flex lg:flex-col lg:w-64 lg:shrink-0 bg-df-surface border-r border-df-border sticky top-0 h-screen">
        {SidebarContent}
      </aside>

      {/* Mobile & Tablet Topbar */}
      <header className="lg:hidden sticky top-0 z-30 flex items-center justify-between gap-2 h-14 px-3 sm:px-4 bg-df-surface border-b border-df-border">
        <div className="flex items-center gap-2 min-w-0 flex-1">
          <button
            type="button"
            onClick={() => setDrawerOpen(true)}
            className="p-2 -ml-1.5 rounded-lg text-df-text-secondary hover:bg-df-hover hover:text-df-text shrink-0"
            aria-label="Open navigation menu"
          >
            <Menu className="w-5 h-5" />
          </button>

          {activeProject && (
            <span className="px-1.5 py-0.5 rounded bg-df-accent/15 text-df-accent text-[11px] font-mono font-bold shrink-0">
              {activeProject.key}
            </span>
          )}
          <span className="font-semibold text-sm text-df-text truncate">{activeLabel}</span>
        </div>

        <div data-tour="global-search" className="flex items-center gap-1.5 sm:gap-2.5 shrink-0">
          {onOpenSearch && (
            <button
              type="button"
              onClick={onOpenSearch}
              aria-label="Open global search"
              className="inline-flex items-center gap-2 p-2 md:px-3 md:py-1.5 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs text-df-text-secondary hover:text-df-text transition-colors"
            >
              <Search className="w-4 h-4 text-df-text-muted shrink-0" />
              <span className="hidden md:inline-flex items-center gap-2">
                <span>Search...</span>
                <kbd className="px-1.5 py-0.5 rounded bg-df-surface border border-df-border text-[10px] font-mono text-df-text-muted">
                  ⌘K
                </kbd>
              </span>
            </button>
          )}
          <NotificationBell onOpenNotification={onOpenNotification} />
          {onStartTour && (
            <button
              type="button"
              onClick={onStartTour}
              title="Feature Tour"
              aria-label="Start Feature Tour"
              className="p-2 rounded-lg bg-df-surface hover:bg-df-hover border border-df-border text-df-text-secondary hover:text-df-accent transition-colors"
            >
              <HelpCircle className="w-4 h-4" />
            </button>
          )}
          <button
            type="button"
            onClick={onToggleTheme}
            className="p-2 rounded-lg text-df-text-secondary hover:bg-df-hover hover:text-df-text"
            aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
          >
            {theme === 'dark' ? (
              <Moon className="w-4 h-4 text-df-accent" />
            ) : (
              <Sun className="w-4 h-4 text-df-warning" />
            )}
          </button>
          {user && (
            <button
              type="button"
              onClick={() => setProfileOpen(true)}
              title="Account Settings"
              aria-label="Open Account Settings"
              className="inline-flex items-center gap-2 rounded-full hover:opacity-90 transition-opacity shrink-0"
            >
              <span
                className="w-8 h-8 rounded-full text-white flex items-center justify-center text-xs font-bold shadow-xs shrink-0"
                style={{ backgroundColor: user.avatar_color || '#4F46E5' }}
              >
                {getInitials(user.name)}
              </span>
              <span className="hidden sm:block max-w-[120px] truncate text-xs font-medium text-df-text">
                {user.name}
              </span>
            </button>
          )}
        </div>
      </header>

      {/* Mobile & Tablet Slide-over Drawer */}
      {(forceDrawerOpen === true || (forceDrawerOpen !== false && drawerOpen)) && (
        <div className="fixed inset-0 z-40 lg:hidden flex">
          <div
            className="fixed inset-0 bg-black/60 backdrop-blur-xs"
            onClick={() => setDrawerOpen(false)}
            aria-hidden="true"
          />
          <aside className="fixed inset-y-0 left-0 z-50 w-72 max-w-[85vw] bg-df-surface border-r border-df-border flex flex-col shadow-2xl">
            <button
              type="button"
              onClick={() => setDrawerOpen(false)}
              className="absolute top-3.5 right-3 p-1.5 rounded-lg text-df-text-secondary hover:bg-df-hover hover:text-df-text"
              aria-label="Close navigation menu"
            >
              <X className="w-5 h-5" />
            </button>
            {SidebarContent}
          </aside>
        </div>
      )}

      {/* Main Content */}
      <main className="flex-1 min-w-0 flex flex-col">
        {/* Desktop Topbar with Notification Bell */}
        <div className="print-hidden hidden lg:flex items-center justify-between gap-4 px-6 lg:px-8 h-14 border-b border-df-border bg-df-surface/60 sticky top-0 z-20 backdrop-blur-xs">
          <div className="flex items-center gap-2 min-w-0 text-xs text-df-text-secondary">
            {activeProject && (
              <span className="px-2 py-0.5 rounded bg-df-accent/15 text-df-accent font-mono font-bold shrink-0">
                {activeProject.key}
              </span>
            )}
            <span className="font-semibold text-sm text-df-text truncate">
              {activeProject ? activeProject.name : activeLabel}
            </span>
          </div>
          <div data-tour="global-search" className="flex items-center gap-1.5 sm:gap-2.5 shrink-0">
            {onOpenSearch && (
              <button
                type="button"
                onClick={onOpenSearch}
                className="inline-flex items-center gap-2.5 px-3 py-1.5 rounded-lg bg-df-raised hover:bg-df-hover border border-df-border text-xs text-df-text-secondary hover:text-df-text transition-colors"
              >
                <Search className="w-3.5 h-3.5 text-df-text-muted shrink-0" />
                <span className="hidden md:inline-flex items-center gap-2">
                  <span>Search...</span>
                  <kbd className="px-1.5 py-0.5 rounded bg-df-surface border border-df-border text-[10px] font-mono text-df-text-muted">
                    ⌘K
                  </kbd>
                </span>
              </button>
            )}
            <NotificationBell onOpenNotification={onOpenNotification} />
            {onStartTour && (
              <button
                type="button"
                onClick={onStartTour}
                title="Feature Tour"
                aria-label="Start Feature Tour"
                className="p-2 rounded-lg bg-df-surface hover:bg-df-hover border border-df-border text-df-text-secondary hover:text-df-accent transition-colors"
              >
                <HelpCircle className="w-4 h-4" />
              </button>
            )}
            {user && (
              <button
                type="button"
                onClick={() => setProfileOpen(true)}
                title="Account Settings"
                aria-label="Open Account Settings"
                className="inline-flex items-center gap-2 rounded-full hover:opacity-90 transition-opacity shrink-0"
              >
                <span
                  className="w-8 h-8 rounded-full text-white flex items-center justify-center text-xs font-bold shadow-xs shrink-0"
                  style={{ backgroundColor: user.avatar_color || '#4F46E5' }}
                >
                  {getInitials(user.name)}
                </span>
                <span className="hidden sm:block max-w-[120px] truncate text-xs font-medium text-df-text">
                  {user.name}
                </span>
              </button>
            )}
          </div>
        </div>

        {currentWorkspaceRole === 'viewer' && (
          <div className="bg-slate-500/10 border-b border-slate-500/25 px-4 sm:px-6 lg:px-8 py-2.5 flex items-center gap-2 text-xs font-medium text-slate-300">
            <Eye className="w-4 h-4 text-slate-400 shrink-0" />
            <span>
              <strong>View-Only Access:</strong> You have Viewer permissions in this workspace.
              Creating, editing, and deleting items is disabled.
            </span>
          </div>
        )}
        <div className="w-full max-w-7xl mx-auto px-3 sm:px-6 lg:px-8 py-4 sm:py-8">
          {children}
        </div>
      </main>

      {/* Account Settings Modal */}
      {profileOpen && <ProfileSettingsView onClose={() => setProfileOpen(false)} />}

      {/* Project Members Modal */}
      {projectMembersOpen && activeProject && activeWorkspaceId && (
        <ProjectMembersModal
          project={activeProject}
          workspaceId={activeWorkspaceId}
          currentWorkspaceRole={currentWorkspaceRole}
          onClose={() => setProjectMembersOpen(false)}
        />
      )}

      {/* New Workspace Modal */}
      {newWorkspaceOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="new-workspace-title"
        >
          <div className="w-full max-w-md max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border">
              <h2 id="new-workspace-title" className="text-base font-semibold text-df-text">
                Create New Workspace
              </h2>
              <button
                type="button"
                onClick={() => setNewWorkspaceOpen(false)}
                className="p-1 rounded-lg text-df-text-muted hover:bg-df-hover"
                aria-label="Close modal"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!wsName.trim()) {
                  setWsError('Workspace name is required.');
                  return;
                }
                setWsError('');
                createWorkspaceMutation.mutate();
              }}
              className="p-5 space-y-4"
            >
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Workspace Name
                </label>
                <input
                  type="text"
                  value={wsName}
                  onChange={(e) => setWsName(e.target.value)}
                  placeholder="e.g., Core Platform Team"
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>
              {wsError && <p className="text-xs text-df-danger font-medium">{wsError}</p>}
              <div className="flex justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={() => setNewWorkspaceOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={createWorkspaceMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium"
                >
                  {createWorkspaceMutation.isPending && (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  )}
                  Create Workspace
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* New Project Modal with Kanban Template Picker */}
      {newProjectOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
          role="dialog"
          aria-modal="true"
          aria-labelledby="new-project-title"
        >
          <div className="w-full max-w-2xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-xl">
            <div className="flex items-center justify-between px-5 py-4 border-b border-df-border shrink-0">
              <h2 id="new-project-title" className="text-base font-semibold text-df-text">
                Create New Project
              </h2>
              <button
                type="button"
                onClick={() => setNewProjectOpen(false)}
                className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
                aria-label="Close modal"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <form onSubmit={handleCreateProject} className="p-5 space-y-4 overflow-y-auto">
              {projError && (
                <div className="rounded-lg bg-df-danger/10 border border-df-danger/30 px-3 py-2 text-xs text-df-danger">
                  {projError}
                </div>
              )}

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div className="sm:col-span-2">
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Project Name <span className="text-df-danger">*</span>
                  </label>
                  <input
                    type="text"
                    value={projName}
                    onChange={(e) => setProjName(e.target.value)}
                    placeholder="e.g. E-Commerce Checkout API"
                    maxLength={150}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                </div>

                <div>
                  <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                    Project Key (Optional)
                  </label>
                  <input
                    type="text"
                    value={projKey}
                    onChange={(e) => setProjKey(e.target.value.toUpperCase())}
                    placeholder="e.g. ECA"
                    maxLength={10}
                    className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm font-mono uppercase text-df-text focus:outline-none focus:border-df-accent"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Description
                </label>
                <textarea
                  rows={2}
                  value={projDesc}
                  onChange={(e) => setProjDesc(e.target.value)}
                  placeholder="Short summary of the project scope..."
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>

              {/* Kanban Template Selector */}
              <div className="space-y-2">
                <label className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary">
                  Choose Kanban Template
                </label>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  {templates.map((tpl) => {
                    const isSelected = selectedTemplateId === tpl.id;
                    return (
                      <button
                        key={tpl.id}
                        type="button"
                        onClick={() => setSelectedTemplateId(tpl.id)}
                        className={`text-left rounded-xl p-3.5 border transition-all ${
                          isSelected
                            ? 'bg-df-accent/10 border-df-accent ring-1 ring-df-accent/40'
                            : 'bg-df-raised border-df-border hover:border-df-accent/40'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-sm font-semibold text-df-text">
                            {tpl.name}
                          </span>
                          {isSelected && (
                            <span className="w-5 h-5 rounded-full bg-df-accent text-white flex items-center justify-center shrink-0">
                              <Check className="w-3 h-3" />
                            </span>
                          )}
                        </div>
                        <p className="text-[11px] text-df-text-secondary mt-1 line-clamp-2">
                          {tpl.description}
                        </p>
                        <div className="flex flex-wrap gap-1 mt-2.5">
                          {tpl.columns.map((c) => (
                            <span
                              key={c.slug}
                              className="px-1.5 py-0.5 rounded bg-df-surface border border-df-border text-[10px] font-medium text-df-text-secondary"
                            >
                              {c.name}
                            </span>
                          ))}
                        </div>
                        <p className="text-[10px] text-df-text-muted mt-2">
                          {tpl.tasks.length} starter task{tpl.tasks.length !== 1 ? 's' : ''}
                        </p>
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="flex items-center justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={() => setNewProjectOpen(false)}
                  className="px-4 py-2 rounded-lg text-sm font-medium text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={createProjectMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium"
                >
                  {createProjectMutation.isPending && (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  )}
                  Create Project
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
