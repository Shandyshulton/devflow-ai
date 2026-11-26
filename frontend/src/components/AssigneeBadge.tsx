import type { User } from '../types/api';
import { UserX } from 'lucide-react';

export function getInitials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return '?';
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

const AVATAR_COLORS = [
  'bg-indigo-500/20 text-indigo-400 border-indigo-500/30',
  'bg-emerald-500/20 text-emerald-400 border-emerald-500/30',
  'bg-amber-500/20 text-amber-400 border-amber-500/30',
  'bg-rose-500/20 text-rose-400 border-rose-500/30',
  'bg-sky-500/20 text-sky-400 border-sky-500/30',
];

interface AssigneeBadgeProps {
  assignee?: User | null;
  compact?: boolean;
}

export function AssigneeBadge({ assignee, compact = false }: AssigneeBadgeProps) {
  if (!assignee) {
    return (
      <span className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-xs text-df-text-muted bg-df-raised border border-df-border">
        <UserX className="w-3 h-3" />
        {!compact && <span>Unassigned</span>}
      </span>
    );
  }

  const colorCls = AVATAR_COLORS[assignee.id % AVATAR_COLORS.length];

  return (
    <span
      title={`Assigned to ${assignee.name} (${assignee.email})`}
      className="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-xs font-medium bg-df-raised border border-df-border text-df-text"
    >
      <span
        className={`w-4 h-4 rounded-full inline-flex items-center justify-center text-[10px] font-bold border ${colorCls}`}
      >
        {getInitials(assignee.name)}
      </span>
      {!compact && <span className="truncate max-w-[120px]">{assignee.name}</span>}
    </span>
  );
}
