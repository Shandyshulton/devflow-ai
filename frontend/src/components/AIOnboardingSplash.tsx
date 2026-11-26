import { useEffect, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import {
  ArrowLeft,
  ArrowRight,
  Bug,
  Check,
  Code2,
  FolderKanban,
  Globe,
  Hexagon,
  Layers,
  LayoutGrid,
  Loader2,
  Server,
  Smartphone,
  Sparkles,
  Users,
  Wand2,
} from 'lucide-react';
import { aiApi, authApi, extractErrorMessage } from '../api/client';
import type {
  OnboardingSetupPayload,
  OnboardingSetupResult,
  User,
  Workspace,
} from '../types/api';
import { useToast } from './Toast';

interface AIOnboardingSplashProps {
  user: User;
  onComplete: (result: OnboardingSetupResult) => void;
  onSkip: (workspace: Workspace) => void;
}

const ROLE_OPTIONS: {
  value: OnboardingSetupPayload['user_role_focus'];
  label: string;
  desc: string;
  icon: typeof Code2;
}[] = [
  {
    value: 'solo_dev',
    label: 'Solo Developer',
    desc: 'Building and shipping features independently with AI assistance.',
    icon: Code2,
  },
  {
    value: 'tech_lead',
    label: 'Tech Lead / Manager',
    desc: 'Coordinating sprints, architecture, and team task ownership.',
    icon: Users,
  },
  {
    value: 'product_manager',
    label: 'Product Builder',
    desc: 'Turning product ideas and requirements into actionable roadmaps.',
    icon: Layers,
  },
  {
    value: 'qa_engineer',
    label: 'QA / Support',
    desc: 'Triaging defects, reproducing bugs, and verifying releases.',
    icon: Bug,
  },
];

const PROJECT_TYPES: {
  value: OnboardingSetupPayload['project_type'];
  label: string;
  icon: typeof Globe;
}[] = [
  { value: 'web_app', label: 'Web / SaaS App', icon: Globe },
  { value: 'mobile_app', label: 'Mobile App', icon: Smartphone },
  { value: 'backend_api', label: 'Backend & API', icon: Server },
  { value: 'bug_tracker', label: 'Bug & Issue Tracker', icon: Bug },
];

const WORKFLOW_STYLES: {
  value: OnboardingSetupPayload['workflow_template'];
  label: string;
  desc: string;
}[] = [
  {
    value: 'kanban',
    label: 'Standard Kanban',
    desc: 'Backlog · To Do · In Progress · Code Review · Done',
  },
  {
    value: 'scrum',
    label: 'Agile Sprint',
    desc: 'Sprint Backlog · In Development · Testing · Staging · Production',
  },
  {
    value: 'bug_triage',
    label: 'Bug Triage',
    desc: 'Reported · Reproducing · Fixing · QA Verification · Resolved',
  },
];

const LOADING_MESSAGES = [
  'Creating workspace...',
  'Configuring Kanban columns...',
  'Generating starter tasks with AI...',
];

export function AIOnboardingSplash({
  user,
  onComplete,
  onSkip,
}: AIOnboardingSplashProps) {
  const { showToast } = useToast();
  const [step, setStep] = useState<1 | 2 | 3>(1);

  const [roleFocus, setRoleFocus] =
    useState<OnboardingSetupPayload['user_role_focus']>('solo_dev');
  const [workspaceName, setWorkspaceName] = useState(`${user.name}'s Workspace`);

  const [projectName, setProjectName] = useState('');
  const [projectType, setProjectType] =
    useState<OnboardingSetupPayload['project_type']>('web_app');
  const [workflowTemplate, setWorkflowTemplate] =
    useState<OnboardingSetupPayload['workflow_template']>('kanban');

  const [projectGoal, setProjectGoal] = useState('');
  const [loadingStageIdx, setLoadingStageIdx] = useState(0);
  const [formError, setFormError] = useState('');

  const setupMutation = useMutation({
    mutationFn: () =>
      aiApi.onboardingSetup({
        workspace_name: workspaceName.trim() || `${user.name}'s Workspace`,
        user_role_focus: roleFocus,
        project_name: projectName.trim(),
        project_type: projectType,
        workflow_template: workflowTemplate,
        project_goal: projectGoal.trim(),
      }),
    onSuccess: (res) => {
      showToast(
        `AI Workspace "${res.workspace.name}" ready with ${res.tasks_created} starter tasks!`,
        'success'
      );
      onComplete(res);
    },
    onError: (err) => {
      setFormError(extractErrorMessage(err));
    },
  });

  const skipMutation = useMutation({
    mutationFn: authApi.skipOnboarding,
    onSuccess: (ws) => {
      showToast(`Created workspace "${ws.name}".`, 'success');
      onSkip(ws);
    },
    onError: (err) => {
      showToast(extractErrorMessage(err), 'error');
    },
  });

  useEffect(() => {
    if (!setupMutation.isPending) {
      setLoadingStageIdx(0);
      return;
    }
    const timer = setInterval(() => {
      setLoadingStageIdx((prev) => (prev < LOADING_MESSAGES.length - 1 ? prev + 1 : prev));
    }, 1400);
    return () => clearInterval(timer);
  }, [setupMutation.isPending]);

  const handleNext = () => {
    setFormError('');
    if (step === 1) {
      if (!workspaceName.trim()) {
        setFormError('Please enter a workspace name.');
        return;
      }
      setStep(2);
      return;
    }
    if (step === 2) {
      if (!projectName.trim()) {
        setFormError('Please enter your first project name.');
        return;
      }
      setStep(3);
    }
  };

  return (
    <div className="min-h-screen bg-df-bg text-df-text flex flex-col justify-between px-4 py-6 relative overflow-hidden">
      {/* Subtle Indigo/Violet Ambient Glow */}
      <div
        aria-hidden="true"
        className="pointer-events-none fixed inset-0 bg-[radial-gradient(ellipse_at_top,_rgba(99,102,241,0.14),_transparent_60%)]"
      />

      {/* Top Bar */}
      <header className="relative z-10 max-w-4xl w-full mx-auto flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <Hexagon className="w-6 h-6 text-df-accent fill-df-accent/15" />
          <span className="text-lg font-bold tracking-tight">
            DevFlow <span className="text-df-accent">AI</span>
          </span>
        </div>

        <button
          type="button"
          disabled={skipMutation.isPending || setupMutation.isPending}
          onClick={() => skipMutation.mutate()}
          className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg border border-df-border bg-df-surface/80 hover:bg-df-hover text-xs font-medium text-df-text-secondary hover:text-df-text transition-colors disabled:opacity-50"
        >
          {skipMutation.isPending && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
          Skip for now
        </button>
      </header>

      {/* Main Card */}
      <main className="relative z-10 max-w-2xl w-full mx-auto my-8">
        <div className="rounded-2xl bg-df-surface border border-df-border shadow-2xl overflow-hidden">
          {/* 3-Step Progress Bar */}
          <div className="px-6 sm:px-8 pt-6 pb-5 border-b border-df-border-subtle space-y-4">
            <div className="flex items-center justify-between gap-4">
              <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-indigo-500/15 border border-indigo-500/30 text-indigo-400 text-xs font-semibold">
                <Sparkles className="w-3.5 h-3.5" />
                AI Workspace Personalization · Step {step} of 3
              </div>
              <div className="flex items-center gap-1.5">
                {[1, 2, 3].map((idx) => (
                  <span
                    key={idx}
                    className={`h-2 rounded-full transition-all ${
                      idx === step
                        ? 'w-8 bg-indigo-500'
                        : idx < step
                        ? 'w-4 bg-indigo-500/60'
                        : 'w-4 bg-df-raised border border-df-border'
                    }`}
                  />
                ))}
              </div>
            </div>

            {step === 1 && (
              <div>
                <h1 className="text-xl sm:text-2xl font-bold text-df-text">
                  Welcome to DevFlow AI, {user.name}!
                </h1>
                <p className="text-xs sm:text-sm text-df-text-secondary mt-1">
                  Tell us your primary focus and name your workspace so we can tailor your setup.
                </p>
              </div>
            )}
            {step === 2 && (
              <div>
                <h1 className="text-xl sm:text-2xl font-bold text-df-text">
                  Configure your first project
                </h1>
                <p className="text-xs sm:text-sm text-df-text-secondary mt-1">
                  Choose your project type and Kanban board workflow style.
                </p>
              </div>
            )}
            {step === 3 && (
              <div>
                <h1 className="text-xl sm:text-2xl font-bold text-df-text">
                  Personalize starter tasks with AI
                </h1>
                <p className="text-xs sm:text-sm text-df-text-secondary mt-1">
                  Describe what you are building and DevFlow AI will populate your Kanban board.
                </p>
              </div>
            )}
          </div>

          {/* Step Content */}
          <div className="p-6 sm:p-8 space-y-6">
            {step === 1 && (
              <>
                <div className="space-y-2.5">
                  <label className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary">
                    Your Role Focus
                  </label>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    {ROLE_OPTIONS.map((opt) => {
                      const Icon = opt.icon;
                      const selected = roleFocus === opt.value;
                      return (
                        <button
                          key={opt.value}
                          type="button"
                          onClick={() => setRoleFocus(opt.value)}
                          className={`text-left p-3.5 rounded-xl border transition-all flex items-start gap-3 ${
                            selected
                              ? 'bg-indigo-500/15 border-indigo-500 shadow-xs'
                              : 'bg-df-raised/60 border-df-border hover:bg-df-hover'
                          }`}
                        >
                          <div
                            className={`p-2 rounded-lg shrink-0 ${
                              selected
                                ? 'bg-indigo-500 text-white'
                                : 'bg-df-surface text-df-text-secondary border border-df-border'
                            }`}
                          >
                            <Icon className="w-4 h-4" />
                          </div>
                          <div className="min-w-0">
                            <p className="text-sm font-semibold text-df-text">{opt.label}</p>
                            <p className="text-xs text-df-text-secondary mt-0.5 leading-relaxed">
                              {opt.desc}
                            </p>
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div>
                  <label
                    htmlFor="onboarding-ws-name"
                    className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary mb-1.5"
                  >
                    Workspace Name
                  </label>
                  <input
                    id="onboarding-ws-name"
                    type="text"
                    value={workspaceName}
                    onChange={(e) => setWorkspaceName(e.target.value)}
                    placeholder="e.g., Acme Engineering"
                    className="w-full px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-indigo-500"
                  />
                </div>
              </>
            )}

            {step === 2 && (
              <>
                <div>
                  <label
                    htmlFor="onboarding-proj-name"
                    className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary mb-1.5"
                  >
                    First Project Name
                  </label>
                  <input
                    id="onboarding-proj-name"
                    type="text"
                    value={projectName}
                    onChange={(e) => setProjectName(e.target.value)}
                    placeholder="e.g., Customer Portal v2"
                    className="w-full px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-indigo-500"
                  />
                </div>

                <div className="space-y-2">
                  <label className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary">
                    Project Type
                  </label>
                  <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
                    {PROJECT_TYPES.map((pt) => {
                      const Icon = pt.icon;
                      const selected = projectType === pt.value;
                      return (
                        <button
                          key={pt.value}
                          type="button"
                          onClick={() => setProjectType(pt.value)}
                          className={`p-3 rounded-xl border text-center flex flex-col items-center gap-2 transition-all ${
                            selected
                              ? 'bg-indigo-500/15 border-indigo-500 text-df-text font-semibold'
                              : 'bg-df-raised/60 border-df-border text-df-text-secondary hover:bg-df-hover'
                          }`}
                        >
                          <Icon
                            className={`w-4 h-4 ${selected ? 'text-indigo-400' : ''}`}
                          />
                          <span className="text-xs leading-tight">{pt.label}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>

                <div className="space-y-2">
                  <label className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary">
                    Board Workflow Style
                  </label>
                  <div className="space-y-2">
                    {WORKFLOW_STYLES.map((wf) => {
                      const selected = workflowTemplate === wf.value;
                      return (
                        <button
                          key={wf.value}
                          type="button"
                          onClick={() => setWorkflowTemplate(wf.value)}
                          className={`w-full text-left px-4 py-3 rounded-xl border flex items-center justify-between gap-3 transition-all ${
                            selected
                              ? 'bg-indigo-500/15 border-indigo-500'
                              : 'bg-df-raised/60 border-df-border hover:bg-df-hover'
                          }`}
                        >
                          <div className="flex items-center gap-3 min-w-0">
                            <LayoutGrid
                              className={`w-4 h-4 shrink-0 ${
                                selected ? 'text-indigo-400' : 'text-df-text-muted'
                              }`}
                            />
                            <div className="min-w-0">
                              <p className="text-sm font-semibold text-df-text">{wf.label}</p>
                              <p className="text-xs text-df-text-secondary truncate">{wf.desc}</p>
                            </div>
                          </div>
                          {selected && <Check className="w-4 h-4 text-indigo-400 shrink-0" />}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </>
            )}

            {step === 3 && (
              <>
                <div className="rounded-xl bg-df-raised/70 border border-df-border p-4 flex flex-wrap items-center gap-3 text-xs text-df-text-secondary">
                  <span className="inline-flex items-center gap-1.5 font-semibold text-df-text">
                    <FolderKanban className="w-3.5 h-3.5 text-indigo-400" />
                    {workspaceName}
                  </span>
                  <span>/</span>
                  <span className="font-semibold text-df-text">{projectName}</span>
                </div>

                <div>
                  <label
                    htmlFor="onboarding-goal"
                    className="block text-xs font-semibold uppercase tracking-wider text-df-text-secondary mb-2"
                  >
                    Project Goal (Optional)
                  </label>
                  <textarea
                    id="onboarding-goal"
                    rows={4}
                    value={projectGoal}
                    onChange={(e) => setProjectGoal(e.target.value)}
                    disabled={setupMutation.isPending}
                    placeholder="Ceritakan secara singkat proyek yang sedang Anda bangun agar AI dapat menyiapkan task awal..."
                    className="w-full px-3.5 py-2.5 rounded-xl bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-indigo-500 disabled:opacity-60"
                  />
                </div>

                {setupMutation.isPending && (
                  <div className="rounded-xl bg-indigo-500/10 border border-indigo-500/30 p-4 flex items-center gap-3">
                    <Loader2 className="w-5 h-5 animate-spin text-indigo-400 shrink-0" />
                    <div className="space-y-0.5">
                      <p className="text-sm font-semibold text-df-text">
                        {LOADING_MESSAGES[loadingStageIdx]}
                      </p>
                      <p className="text-xs text-df-text-secondary">
                        Personalizing your Kanban board and starter tasks...
                      </p>
                    </div>
                  </div>
                )}
              </>
            )}

            {formError && (
              <p className="text-xs font-medium text-df-danger">{formError}</p>
            )}

            {/* Navigation Footer */}
            <div className="flex items-center justify-between pt-2 border-t border-df-border-subtle">
              {step > 1 ? (
                <button
                  type="button"
                  disabled={setupMutation.isPending}
                  onClick={() => {
                    setFormError('');
                    setStep((s) => (s === 3 ? 2 : 1));
                  }}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg border border-df-border text-sm font-medium text-df-text-secondary hover:bg-df-hover disabled:opacity-50"
                >
                  <ArrowLeft className="w-4 h-4" />
                  Back
                </button>
              ) : (
                <div />
              )}

              {step < 3 ? (
                <button
                  type="button"
                  onClick={handleNext}
                  className="inline-flex items-center gap-2 px-5 py-2.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white text-sm font-semibold transition-colors"
                >
                  Continue
                  <ArrowRight className="w-4 h-4" />
                </button>
              ) : (
                <button
                  type="button"
                  disabled={setupMutation.isPending}
                  onClick={() => {
                    setFormError('');
                    setupMutation.mutate();
                  }}
                  className="inline-flex items-center gap-2 px-5 py-2.5 rounded-lg bg-gradient-to-r from-indigo-600 to-violet-600 hover:from-indigo-500 hover:to-violet-500 disabled:opacity-60 text-white text-sm font-semibold shadow-md transition-all"
                >
                  {setupMutation.isPending ? (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  ) : (
                    <Wand2 className="w-4 h-4" />
                  )}
                  Generate My AI Workspace
                </button>
              )}
            </div>
          </div>
        </div>
      </main>

      <div />
    </div>
  );
}
