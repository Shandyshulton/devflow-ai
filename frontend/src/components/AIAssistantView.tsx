import React, { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Bot,
  Check,
  Database,
  Import,
  ListPlus,
  Loader2,
  MessageSquare,
  Send,
  Sparkles,
  Trash2,
  User as UserIcon,
} from 'lucide-react';
import { aiApi, bugsApi, extractErrorMessage, tasksApi } from '../api/client';
import type {
  BreakdownMeta,
  Project,
  SuggestedTask,
  WorkspaceRole,
} from '../types/api';
import { Badge } from './Badge';
import { useToast } from './Toast';

interface AIAssistantViewProps {
  projectId: number;
  project?: Project;
  currentWorkspaceRole?: WorkspaceRole;
}

/**
 * Strips raw Markdown artifacts (headings, bold/italic asterisks, backticks, and pipe tables)
 * and splits text into clean paragraph blocks for readable rendering.
 */
function formatCleanAssistantBlocks(raw: string): string[] {
  const lines = raw.replace(/\r\n/g, '\n').split('\n');
  const cleanedLines: string[] = [];

  for (const line of lines) {
    // Drop Markdown table separator lines like |---|---| or | :--- | ---: |
    if (/^\s*\|?[\s:-]+\|[\s|:-]*$/.test(line)) {
      continue;
    }

    let cleaned = line
      // Strip heading hashes at start of line
      .replace(/^\s*#+\s*/, '')
      // Convert Markdown bullet "* item" to "- item"
      .replace(/^\s*\*\s+/, '- ')
      // Strip bold/italic asterisks and inline backticks
      .replace(/\*\*/g, '')
      .replace(/\*([^*\n]+)\*/g, '$1')
      .replace(/\*/g, '')
      .replace(/`+/g, '');

    // Convert Markdown pipe table row "| a | b | c |" into a clean dash-separated line
    if (cleaned.includes('|')) {
      const cells = cleaned
        .split('|')
        .map((c) => c.trim())
        .filter(Boolean);
      if (cells.length > 0) {
        cleaned = cells.join(' — ');
      }
    }

    cleanedLines.push(cleaned);
  }

  return cleanedLines
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .split(/\n\n+/)
    .map((block) => block.trim())
    .filter(Boolean);
}

export function AIAssistantView({
  projectId,
  project,
  currentWorkspaceRole = 'owner',
}: AIAssistantViewProps) {
  const canUseAI = currentWorkspaceRole !== 'viewer';
  const queryClient = useQueryClient();
  const { showToast } = useToast();

  const [activeTab, setActiveTab] = useState<'chat' | 'breakdown'>('chat');

  // Chat state
  const [chatInput, setChatInput] = useState('');
  const [includeProjectContext, setIncludeProjectContext] = useState(true);
  const [pendingUserMessage, setPendingUserMessage] = useState<string | null>(null);
  const msgEndRef = useRef<HTMLDivElement | null>(null);

  // Breakdown state
  const [requirement, setRequirement] = useState('');
  const [reqError, setReqError] = useState('');
  const [suggestions, setSuggestions] = useState<SuggestedTask[]>([]);
  const [breakdownMeta, setBreakdownMeta] = useState<BreakdownMeta | undefined>(undefined);
  const [addedIndexes, setAddedIndexes] = useState<Set<number>>(new Set());

  // Load persisted chat history for the active project
  const {
    data: history = [],
    isLoading: historyLoading,
  } = useQuery({
    queryKey: ['ai-chat-history', projectId],
    queryFn: () => aiApi.getHistory(projectId),
    enabled: projectId > 0,
  });

  // Live counts of active tasks & bugs for the context indicator
  const { data: projectTasks = [] } = useQuery({
    queryKey: ['tasks', projectId, 'all', 'all'],
    queryFn: () => tasksApi.list({ projectId }),
    enabled: projectId > 0,
  });

  const { data: projectBugs = [] } = useQuery({
    queryKey: ['bugs', projectId, '', 'all', 'all', 'all'],
    queryFn: () => bugsApi.list({ projectId }),
    enabled: projectId > 0,
  });

  const activeTasksCount = projectTasks.filter((t) => t.status !== 'Done').length;
  const activeBugsCount = projectBugs.filter(
    (b) => b.status === 'Open' || b.status === 'In Progress'
  ).length;

  useEffect(() => {
    if (history.length > 0 || pendingUserMessage) {
      msgEndRef.current?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [history.length, pendingUserMessage]);

  const chatMutation = useMutation({
    mutationFn: aiApi.chat,
    onSuccess: () => {
      setPendingUserMessage(null);
      queryClient.invalidateQueries({ queryKey: ['ai-chat-history', projectId] });
    },
    onError: (err) => {
      setPendingUserMessage(null);
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const clearHistoryMutation = useMutation({
    mutationFn: () => aiApi.clearHistory(projectId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ai-chat-history', projectId] });
      showToast('Chat history cleared.', 'info');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const breakdownMutation = useMutation({
    mutationFn: (reqText: string) => aiApi.breakdown(reqText),
    onSuccess: (res) => {
      setSuggestions(res.tasks);
      setBreakdownMeta(res.meta);
      setAddedIndexes(new Set());
      showToast(`Generated ${res.tasks.length} suggested tasks.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const addSingleTaskMutation = useMutation({
    mutationFn: async ({ task }: { task: SuggestedTask; index: number }) =>
      tasksApi.create({
        project_id: projectId,
        title: task.title,
        description: task.description,
        priority: task.priority,
        status: 'To Do',
      }),
    onSuccess: (_, variables) => {
      setAddedIndexes((prev) => new Set(prev).add(variables.index));
      queryClient.invalidateQueries({ queryKey: ['tasks'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard-summary'] });
      showToast(`Added "${variables.task.title}" to ${project?.key || 'project'}.`, 'success');
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const bulkImportMutation = useMutation({
    mutationFn: (tasks: SuggestedTask[]) =>
      tasksApi.bulkCreate(
        projectId,
        tasks.map((t) => ({
          title: t.title,
          description: t.description,
          priority: t.priority,
          status: 'To Do',
        }))
      ),
    onSuccess: (created) => {
      setAddedIndexes(new Set(suggestions.map((_, idx) => idx)));
      queryClient.invalidateQueries({ queryKey: ['tasks'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard-summary'] });
      showToast(
        `Imported ${created.length} tasks into ${project?.name || 'active project'}.`,
        'success'
      );
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  const handleSendChat = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = chatInput.trim();
    if (!trimmed || chatMutation.isPending) return;

    setPendingUserMessage(trimmed);
    setChatInput('');

    chatMutation.mutate({
      project_id: projectId,
      message: trimmed,
      include_project_context: includeProjectContext,
    });
  };

  const handleBreakdownSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!requirement.trim()) {
      setReqError('Please enter a project requirement first.');
      return;
    }
    setReqError('');
    breakdownMutation.mutate(requirement.trim());
  };

  const remainingToImport = suggestions.filter((_, idx) => !addedIndexes.has(idx));

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-df-text">AI Assistant</h1>
        <p className="text-sm text-df-text-secondary mt-1">
          Persistent project-aware AI engineering advisor for{' '}
          <strong className="text-df-text">{project?.name || 'your active project'}</strong>.
        </p>
      </div>

      {/* Tabs */}
      <div className="flex border-b border-df-border gap-2" role="tablist">
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'chat'}
          onClick={() => setActiveTab('chat')}
          className={`inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition-colors ${
            activeTab === 'chat'
              ? 'border-df-accent text-df-accent'
              : 'border-transparent text-df-text-secondary hover:text-df-text'
          }`}
        >
          <MessageSquare className="w-4 h-4" />
          Chat
        </button>

        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'breakdown'}
          onClick={() => setActiveTab('breakdown')}
          className={`inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition-colors ${
            activeTab === 'breakdown'
              ? 'border-df-accent text-df-accent'
              : 'border-transparent text-df-text-secondary hover:text-df-text'
          }`}
        >
          <Sparkles className="w-4 h-4" />
          Requirement Breakdown
        </button>
      </div>

      {/* TAB 1: Persistent Project-Aware Chat */}
      {activeTab === 'chat' && (
        <div className="rounded-xl bg-df-surface border border-df-border overflow-hidden flex flex-col h-[calc(100dvh-11rem)] min-h-[420px]">
          {/* Chat Header: Live Context Toggle & Clear History */}
          <div className="px-3.5 sm:px-4 py-3 bg-df-raised border-b border-df-border flex flex-wrap items-center justify-between gap-2.5">
            <label className="inline-flex flex-wrap items-center gap-2 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={includeProjectContext}
                onChange={(e) => setIncludeProjectContext(e.target.checked)}
                className="w-4 h-4 rounded border-df-border text-df-accent focus:ring-df-accent"
              />
              <span className="text-xs font-medium text-df-text">
                Include Live Project Context (Tasks &amp; Bugs)
              </span>
              {includeProjectContext && (
                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-df-accent/15 border border-df-accent/30 text-[11px] font-medium text-df-accent">
                  <Database className="w-3 h-3" />
                  {activeTasksCount} active task{activeTasksCount !== 1 ? 's' : ''},{' '}
                  {activeBugsCount} open bug{activeBugsCount !== 1 ? 's' : ''}
                </span>
              )}
            </label>

            {canUseAI && (
              <button
                type="button"
                disabled={clearHistoryMutation.isPending || history.length === 0}
                onClick={() => clearHistoryMutation.mutate()}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-df-surface hover:bg-df-hover disabled:opacity-40 border border-df-border text-xs font-medium text-df-text-secondary hover:text-df-danger transition-colors"
              >
                {clearHistoryMutation.isPending ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <Trash2 className="w-3.5 h-3.5" />
                )}
                Clear History
              </button>
            )}
          </div>

          {/* Messages */}
          <div className="flex-1 overflow-y-auto p-4 sm:p-5 space-y-4">
            {historyLoading ? (
              <div className="flex items-center justify-center h-full text-df-text-secondary gap-2.5">
                <Loader2 className="w-5 h-5 animate-spin text-df-accent" />
                <span className="text-sm">Loading conversation history...</span>
              </div>
            ) : (
              <>
                {history.length === 0 && !pendingUserMessage && (
                  <div className="flex gap-3 justify-start">
                    <div className="w-8 h-8 rounded-lg bg-df-accent/15 text-df-accent flex items-center justify-center shrink-0">
                      <Bot className="w-4 h-4" />
                    </div>
                    <div className="max-w-[85%] sm:max-w-[82%] min-w-0 break-words rounded-xl px-4 py-3 text-sm bg-df-raised border border-df-border text-df-text whitespace-pre-line">
                      {`Hello! I'm DevFlow AI Assistant.\n\nAsk me anything about ${
                        project?.name || 'your project'
                      } — sprint planning, task prioritization, or bug triage. Your conversation history is saved per project.`}
                    </div>
                  </div>
                )}

                {history.map((msg) => (
                  <div
                    key={msg.id}
                    className={`flex gap-3 ${
                      msg.role === 'user' ? 'justify-end' : 'justify-start'
                    }`}
                  >
                    {msg.role === 'assistant' && (
                      <div className="w-8 h-8 rounded-lg bg-df-accent/15 text-df-accent flex items-center justify-center shrink-0">
                        <Bot className="w-4 h-4" />
                      </div>
                    )}

                    <div
                      className={`max-w-[85%] sm:max-w-[82%] min-w-0 break-words rounded-xl px-4 py-3 text-sm leading-relaxed ${
                        msg.role === 'user'
                          ? 'bg-df-accent text-white whitespace-pre-line'
                          : 'bg-df-raised border border-df-border text-df-text'
                      }`}
                    >
                      {msg.role === 'assistant' ? (
                        <div className="space-y-2.5">
                          {formatCleanAssistantBlocks(msg.content).map((block, idx) => (
                            <p key={idx} className="whitespace-pre-line">
                              {block}
                            </p>
                          ))}
                        </div>
                      ) : (
                        <p>{msg.content}</p>
                      )}
                      {msg.role === 'assistant' && msg.model && (
                        <p className="text-[11px] text-df-text-muted mt-2.5 pt-2 border-t border-df-border-subtle">
                          {msg.model} {msg.is_simulated ? '(Simulated fallback)' : ''}
                        </p>
                      )}
                    </div>

                    {msg.role === 'user' && (
                      <div className="w-8 h-8 rounded-lg bg-df-raised border border-df-border text-df-text-secondary flex items-center justify-center shrink-0">
                        <UserIcon className="w-4 h-4" />
                      </div>
                    )}
                  </div>
                ))}

                {pendingUserMessage && (
                  <div className="flex gap-3 justify-end">
                    <div className="max-w-[85%] sm:max-w-[82%] min-w-0 break-words rounded-xl px-4 py-3 text-sm whitespace-pre-line bg-df-accent text-white">
                      <p>{pendingUserMessage}</p>
                    </div>
                    <div className="w-8 h-8 rounded-lg bg-df-raised border border-df-border text-df-text-secondary flex items-center justify-center shrink-0">
                      <UserIcon className="w-4 h-4" />
                    </div>
                  </div>
                )}

                {chatMutation.isPending && (
                  <div className="flex items-center gap-2.5 text-df-text-secondary text-xs">
                    <Loader2 className="w-4 h-4 animate-spin text-df-accent" />
                    <span>DevFlow AI is analyzing your project...</span>
                  </div>
                )}
              </>
            )}
            <div ref={msgEndRef} />
          </div>

          {/* Input Form */}
          {canUseAI ? (
            <form
              onSubmit={handleSendChat}
              className="p-3 sm:p-4 border-t border-df-border bg-df-surface flex items-center gap-2.5"
            >
              <input
                type="text"
                value={chatInput}
                onChange={(e) => setChatInput(e.target.value)}
                placeholder="Ask about task prioritization, bug triage, sprint planning..."
                className="flex-1 px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
              />
              <button
                type="submit"
                disabled={chatMutation.isPending || !chatInput.trim()}
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-50 text-white text-sm font-medium transition-colors"
              >
                <Send className="w-4 h-4" />
                <span className="hidden sm:inline">Send</span>
              </button>
            </form>
          ) : (
            <div className="p-3.5 border-t border-df-border bg-df-surface text-xs text-df-text-muted text-center">
              View-Only Access: Viewer role cannot send new AI chat messages.
            </div>
          )}
        </div>
      )}

      {/* TAB 2: Requirement Breakdown */}
      {activeTab === 'breakdown' && (
        <div className="space-y-6">
          <form
            onSubmit={handleBreakdownSubmit}
            className="rounded-xl bg-df-surface border border-df-border p-5 space-y-4"
          >
            <div>
              <label
                htmlFor="req-textarea"
                className="block text-sm font-medium text-df-text mb-1.5"
              >
                Project Requirement
              </label>
              <textarea
                id="req-textarea"
                rows={4}
                value={requirement}
                onChange={(e) => {
                  setRequirement(e.target.value);
                  if (reqError) setReqError('');
                }}
                placeholder="e.g. Users must be able to register, log in with JWT, and reset their password."
                className="w-full px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
              />
              {reqError && <p className="text-xs text-df-danger mt-1.5">{reqError}</p>}
            </div>

            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              <p className="text-xs text-df-text-muted">
                Generates structured tasks ready to import into{' '}
                <strong>{project?.key || 'active project'}</strong>.
              </p>
              <button
                type="submit"
                disabled={!canUseAI || breakdownMutation.isPending}
                className="inline-flex items-center gap-2 px-4 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-medium transition-colors shrink-0"
              >
                {breakdownMutation.isPending ? (
                  <Loader2 className="w-4 h-4 animate-spin" />
                ) : (
                  <Sparkles className="w-4 h-4" />
                )}
                Generate Tasks
              </button>
            </div>
          </form>

          {suggestions.length > 0 && (
            <div className="space-y-4">
              <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                <div>
                  <h2 className="text-base font-semibold text-df-text">
                    Suggested Tasks ({suggestions.length})
                  </h2>
                  {breakdownMeta && (
                    <p className="text-xs text-df-text-muted mt-0.5">
                      Model: {breakdownMeta.model}{' '}
                      {breakdownMeta.is_simulated ? '(Simulated fallback)' : ''}
                    </p>
                  )}
                </div>

                {canUseAI && (
                  <button
                    type="button"
                    disabled={bulkImportMutation.isPending || remainingToImport.length === 0}
                    onClick={() => bulkImportMutation.mutate(remainingToImport)}
                    className="inline-flex items-center justify-center gap-2 px-4 py-2 rounded-lg bg-df-success hover:opacity-90 disabled:opacity-50 text-white text-sm font-medium transition-opacity"
                  >
                    {bulkImportMutation.isPending ? (
                      <Loader2 className="w-4 h-4 animate-spin" />
                    ) : (
                      <Import className="w-4 h-4" />
                    )}
                    {remainingToImport.length === 0
                      ? 'All Imported'
                      : `Import All to Tasks (${remainingToImport.length})`}
                  </button>
                )}
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                {suggestions.map((task, idx) => {
                  const isAdded = addedIndexes.has(idx);
                  return (
                    <div
                      key={`${task.title}-${idx}`}
                      className="rounded-xl bg-df-surface border border-df-border p-4 flex flex-col justify-between gap-3"
                    >
                      <div className="space-y-2">
                        <div className="flex items-start justify-between gap-2">
                          <h3 className="text-sm font-semibold text-df-text">
                            {task.title}
                          </h3>
                          <Badge label={task.priority} />
                        </div>
                        <p className="text-xs text-df-text-secondary leading-relaxed">
                          {task.description}
                        </p>
                      </div>

                      <div className="pt-2 border-t border-df-border-subtle flex justify-end">
                        <button
                          type="button"
                          disabled={isAdded || addSingleTaskMutation.isPending}
                          onClick={() => addSingleTaskMutation.mutate({ task, index: idx })}
                          className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                            isAdded
                              ? 'bg-df-success/15 text-df-success border border-df-success/30'
                              : 'bg-df-raised hover:bg-df-hover border border-df-border text-df-text'
                          }`}
                        >
                          {isAdded ? (
                            <>
                              <Check className="w-3.5 h-3.5" />
                              Added
                            </>
                          ) : (
                            <>
                              <ListPlus className="w-3.5 h-3.5" />
                              Add to Tasks
                            </>
                          )}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
