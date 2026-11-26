const STYLE_MAP: Record<string, string> = {
  // Task Statuses (legacy + dynamic slugs)
  'To Do': 'bg-slate-500/15 text-slate-500 dark:text-slate-300 border-slate-500/30',
  'to-do': 'bg-slate-500/15 text-slate-500 dark:text-slate-300 border-slate-500/30',
  backlog: 'bg-slate-500/15 text-slate-500 dark:text-slate-300 border-slate-500/30',
  reported: 'bg-slate-500/15 text-slate-500 dark:text-slate-300 border-slate-500/30',
  'sprint-backlog': 'bg-slate-500/15 text-slate-500 dark:text-slate-300 border-slate-500/30',
  'In Progress': 'bg-df-accent/15 text-df-accent border-df-accent/30',
  'in-progress': 'bg-df-accent/15 text-df-accent border-df-accent/30',
  'in-development': 'bg-df-accent/15 text-df-accent border-df-accent/30',
  reproducing: 'bg-df-accent/15 text-df-accent border-df-accent/30',
  fixing: 'bg-df-warning/15 text-df-warning border-df-warning/30',
  'code-review': 'bg-purple-500/15 text-purple-500 dark:text-purple-300 border-purple-500/30',
  'qa-verification': 'bg-purple-500/15 text-purple-500 dark:text-purple-300 border-purple-500/30',
  testing: 'bg-purple-500/15 text-purple-500 dark:text-purple-300 border-purple-500/30',
  staging: 'bg-df-info/15 text-df-info border-df-info/30',
  Done: 'bg-df-success/15 text-df-success border-df-success/30',
  done: 'bg-df-success/15 text-df-success border-df-success/30',
  resolved: 'bg-df-success/15 text-df-success border-df-success/30',
  production: 'bg-df-success/15 text-df-success border-df-success/30',

  // Bug Status
  Open: 'bg-df-danger/15 text-df-danger border-df-danger/30',
  Resolved: 'bg-df-success/15 text-df-success border-df-success/30',

  // Priority & Severity
  Critical: 'bg-rose-600/20 text-rose-500 dark:text-rose-400 border-rose-500/40',
  High: 'bg-df-danger/15 text-df-danger border-df-danger/30',
  Medium: 'bg-df-warning/15 text-df-warning border-df-warning/30',
  Low: 'bg-df-success/15 text-df-success border-df-success/30',
};

const DISPLAY_MAP: Record<string, string> = {
  'to-do': 'To Do',
  'in-progress': 'In Progress',
  done: 'Done',
  backlog: 'Backlog',
  'code-review': 'Code Review',
  reported: 'Reported',
  reproducing: 'Reproducing',
  fixing: 'Fixing',
  'qa-verification': 'QA Verification',
  resolved: 'Resolved',
  'sprint-backlog': 'Sprint Backlog',
  'in-development': 'In Development',
  testing: 'Testing',
  staging: 'Staging',
  production: 'Production',
};

interface BadgeProps {
  label: string;
  displayText?: string;
}

export function Badge({ label, displayText }: BadgeProps) {
  const classes =
    STYLE_MAP[label] || 'bg-df-raised text-df-text-secondary border-df-border';
  const text = displayText || DISPLAY_MAP[label] || label;
  return (
    <span
      className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium border ${classes}`}
    >
      {text}
    </span>
  );
}
