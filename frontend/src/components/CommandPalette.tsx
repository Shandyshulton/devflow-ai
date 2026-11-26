import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  Bug as BugIcon,
  CheckSquare,
  FolderKanban,
  Loader2,
  Moon,
  Plus,
  Search,
  Sparkles,
  Sun,
  X,
} from 'lucide-react';
import { searchApi } from '../api/client';
import type { ThemeMode } from '../hooks/useTheme';
import type {
  Project,
  SearchBugItem,
  SearchProjectItem,
  SearchTaskItem,
  WorkspaceRole,
} from '../types/api';
import { Badge } from './Badge';

interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  workspaceId: number | null;
  projects: Project[];
  currentWorkspaceRole: WorkspaceRole;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onSelectProject: (projectId: number) => void;
  onNavigateAssistant: () => void;
  onQuickCreateTask: () => void;
  onQuickReportBug: () => void;
  onOpenTask: (item: SearchTaskItem) => void;
  onOpenBug: (item: SearchBugItem) => void;
}

type PaletteEntry =
  | {
      id: string;
      kind: 'action';
      label: string;
      sublabel?: string;
      icon: React.ComponentType<{ className?: string }>;
      run: () => void;
    }
  | {
      id: string;
      kind: 'project';
      item: SearchProjectItem;
      run: () => void;
    }
  | {
      id: string;
      kind: 'task';
      item: SearchTaskItem;
      run: () => void;
    }
  | {
      id: string;
      kind: 'bug';
      item: SearchBugItem;
      run: () => void;
    };

export function CommandPalette({
  open,
  onClose,
  workspaceId,
  projects,
  currentWorkspaceRole,
  theme,
  onToggleTheme,
  onSelectProject,
  onNavigateAssistant,
  onQuickCreateTask,
  onQuickReportBug,
  onOpenTask,
  onOpenBug,
}: CommandPaletteProps) {
  const [query, setQuery] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const canMutate = currentWorkspaceRole !== 'viewer';

  useEffect(() => {
    if (!open) {
      setQuery('');
      setDebouncedQuery('');
      setActiveIndex(0);
      return;
    }
    const timer = setTimeout(() => inputRef.current?.focus(), 20);
    return () => clearTimeout(timer);
  }, [open]);

  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedQuery(query.trim());
      setActiveIndex(0);
    }, 250);
    return () => clearTimeout(timer);
  }, [query]);

  const { data: searchResults, isFetching } = useQuery({
    queryKey: ['global-search', workspaceId, debouncedQuery],
    queryFn: () => searchApi.global(debouncedQuery, workspaceId),
    enabled: open && debouncedQuery.length > 0,
  });

  const entries: PaletteEntry[] = useMemo(() => {
    if (!debouncedQuery) {
      const list: PaletteEntry[] = [];
      if (canMutate) {
        list.push({
          id: 'action-new-task',
          kind: 'action',
          label: 'Create New Task',
          sublabel: 'Add a task to the active Kanban board',
          icon: Plus,
          run: () => {
            onClose();
            onQuickCreateTask();
          },
        });
        list.push({
          id: 'action-new-bug',
          kind: 'action',
          label: 'Report New Bug',
          sublabel: 'Log a defect in Bug Tracking',
          icon: BugIcon,
          run: () => {
            onClose();
            onQuickReportBug();
          },
        });
      }
      list.push({
        id: 'action-ai',
        kind: 'action',
        label: 'Open AI Assistant',
        sublabel: 'Chat or run Requirement Breakdown',
        icon: Sparkles,
        run: () => {
          onClose();
          onNavigateAssistant();
        },
      });
      list.push({
        id: 'action-theme',
        kind: 'action',
        label: theme === 'dark' ? 'Switch to Light Mode' : 'Switch to Dark Mode',
        sublabel: 'Toggle workspace color theme',
        icon: theme === 'dark' ? Sun : Moon,
        run: () => {
          onToggleTheme();
          onClose();
        },
      });
      for (const p of projects.slice(0, 5)) {
        list.push({
          id: `switch-proj-${p.id}`,
          kind: 'action',
          label: `Switch Project: [${p.key}] ${p.name}`,
          icon: FolderKanban,
          run: () => {
            onSelectProject(p.id);
            onClose();
          },
        });
      }
      return list;
    }

    const list: PaletteEntry[] = [];
    for (const p of searchResults?.projects ?? []) {
      list.push({
        id: `proj-${p.id}`,
        kind: 'project',
        item: p,
        run: () => {
          onSelectProject(p.id);
          onClose();
        },
      });
    }
    for (const t of searchResults?.tasks ?? []) {
      list.push({
        id: `task-${t.id}`,
        kind: 'task',
        item: t,
        run: () => {
          onOpenTask(t);
          onClose();
        },
      });
    }
    for (const b of searchResults?.bugs ?? []) {
      list.push({
        id: `bug-${b.id}`,
        kind: 'bug',
        item: b,
        run: () => {
          onOpenBug(b);
          onClose();
        },
      });
    }
    return list;
  }, [
    debouncedQuery,
    canMutate,
    projects,
    searchResults,
    theme,
    onClose,
    onQuickCreateTask,
    onQuickReportBug,
    onNavigateAssistant,
    onToggleTheme,
    onSelectProject,
    onOpenTask,
    onOpenBug,
  ]);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.preventDefault();
      onClose();
      return;
    }
    if (entries.length === 0) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIndex((prev) => (prev + 1) % entries.length);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIndex((prev) => (prev - 1 + entries.length) % entries.length);
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const target = entries[activeIndex];
      if (target) target.run();
    }
  };

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-end sm:items-start justify-center p-0 sm:pt-[12vh] sm:px-4 bg-black/60 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-label="Global Search and Command Palette"
      onClick={onClose}
    >
      <div
        className="w-full max-w-2xl max-h-[92dvh] overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-2xl"
        onClick={(e) => e.stopPropagation()}
        onKeyDown={handleKeyDown}
      >
        {/* Search Input */}
        <div className="flex items-center gap-3 px-4 py-3.5 border-b border-df-border">
          {isFetching ? (
            <Loader2 className="w-4 h-4 animate-spin text-df-accent shrink-0" />
          ) : (
            <Search className="w-4 h-4 text-df-text-muted shrink-0" />
          )}
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search projects, tasks, BUG-XXX, or run a quick action..."
            className="flex-1 bg-transparent text-sm text-df-text placeholder:text-df-text-muted focus:outline-none"
          />
          <button
            type="button"
            onClick={onClose}
            aria-label="Close command palette"
            className="p-1 rounded-md text-df-text-muted hover:text-df-text hover:bg-df-hover"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Results / Quick Actions */}
        <div className="max-h-[58vh] overflow-y-auto p-2 space-y-1">
          {entries.length === 0 ? (
            <div className="py-10 text-center text-xs text-df-text-muted">
              {debouncedQuery
                ? `No matching projects, tasks, or bugs found for "${debouncedQuery}".`
                : 'No quick actions available.'}
            </div>
          ) : (
            entries.map((entry, idx) => {
              const isSelected = idx === activeIndex;
              const baseClass = `w-full text-left px-3 py-2.5 rounded-xl flex items-center justify-between gap-3 transition-colors ${
                isSelected ? 'bg-df-accent/15 text-df-text' : 'hover:bg-df-hover text-df-text-secondary'
              }`;

              if (entry.kind === 'action') {
                const Icon = entry.icon;
                return (
                  <button
                    key={entry.id}
                    type="button"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={entry.run}
                    className={baseClass}
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <Icon className="w-4 h-4 text-df-accent shrink-0" />
                      <div className="min-w-0">
                        <p className="text-xs font-semibold text-df-text truncate">{entry.label}</p>
                        {entry.sublabel && (
                          <p className="text-[11px] text-df-text-muted truncate">{entry.sublabel}</p>
                        )}
                      </div>
                    </div>
                    <span className="text-[10px] font-medium text-df-text-muted shrink-0">
                      Action
                    </span>
                  </button>
                );
              }

              if (entry.kind === 'project') {
                return (
                  <button
                    key={entry.id}
                    type="button"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={entry.run}
                    className={baseClass}
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <FolderKanban className="w-4 h-4 text-df-accent shrink-0" />
                      <span className="px-1.5 py-0.5 rounded bg-df-raised border border-df-border text-[10px] font-mono font-bold text-df-accent">
                        {entry.item.key}
                      </span>
                      <span className="text-xs font-semibold text-df-text truncate">
                        {entry.item.name}
                      </span>
                    </div>
                    <span className="text-[10px] text-df-text-muted shrink-0">Project</span>
                  </button>
                );
              }

              if (entry.kind === 'task') {
                return (
                  <button
                    key={entry.id}
                    type="button"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={entry.run}
                    className={baseClass}
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <CheckSquare className="w-4 h-4 text-emerald-400 shrink-0" />
                      <div className="min-w-0">
                        <p className="text-xs font-semibold text-df-text truncate">
                          {entry.item.title}
                        </p>
                        <p className="text-[11px] text-df-text-muted truncate">
                          [{entry.item.project_key}] {entry.item.project_name}
                        </p>
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0">
                      <Badge label={entry.item.status} />
                    </div>
                  </button>
                );
              }

              return (
                <button
                  key={entry.id}
                  type="button"
                  onMouseEnter={() => setActiveIndex(idx)}
                  onClick={entry.run}
                  className={baseClass}
                >
                  <div className="flex items-center gap-3 min-w-0">
                    <BugIcon className="w-4 h-4 text-rose-400 shrink-0" />
                    <div className="min-w-0">
                      <p className="text-xs font-semibold text-df-text truncate">
                        <span className="font-mono text-df-accent mr-1.5">
                          {entry.item.bug_code}
                        </span>
                        {entry.item.title}
                      </p>
                      <p className="text-[11px] text-df-text-muted truncate">
                        [{entry.item.project_key}] {entry.item.project_name}
                      </p>
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Badge label={entry.item.severity} />
                    <Badge label={entry.item.status} />
                  </div>
                </button>
              );
            })
          )}
        </div>

        {/* Footer Hints */}
        <div className="px-4 py-2 border-t border-df-border bg-df-raised/50 flex items-center justify-between text-[11px] text-df-text-muted">
          <span>↑↓ Navigate · Enter Open · Esc Close</span>
          <span>Ctrl+K / ⌘K</span>
        </div>
      </div>
    </div>
  );
}
