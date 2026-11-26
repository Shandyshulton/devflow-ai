import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AtSign, Bell, CheckCheck, Loader2, UserCheck } from 'lucide-react';
import { notificationsApi } from '../api/client';
import type { NotificationItem } from '../types/api';
import { getInitials } from './AssigneeBadge';
import { formatRelativeTime } from './EntityDiscussionAndActivity';

interface NotificationBellProps {
  onOpenNotification?: (notif: NotificationItem) => void;
}

export function NotificationBell({ onOpenNotification }: NotificationBellProps) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  const { data, isLoading } = useQuery({
    queryKey: ['notifications'],
    queryFn: () => notificationsApi.list({ limit: 20 }),
    refetchInterval: 30000,
  });

  const notifications = data?.notifications ?? [];
  const unreadCount = data?.unread_count ?? 0;

  const markReadMutation = useMutation({
    mutationFn: (id: number) => notificationsApi.markRead(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['notifications'] });
    },
  });

  const markAllMutation = useMutation({
    mutationFn: () => notificationsApi.markAllRead(),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['notifications'] });
    },
  });

  useEffect(() => {
    if (!open) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, [open]);

  const handleSelect = (notif: NotificationItem) => {
    if (!notif.is_read) {
      markReadMutation.mutate(notif.id);
    }
    setOpen(false);
    onOpenNotification?.(notif);
  };

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((prev) => !prev)}
        aria-label="Notifications"
        className="relative p-2 rounded-lg bg-df-surface hover:bg-df-hover border border-df-border text-df-text-secondary hover:text-df-text transition-colors"
      >
        <Bell className="w-4 h-4" />
        {unreadCount > 0 && (
          <span className="absolute -top-1 -right-1 min-w-[18px] h-[18px] px-1 rounded-full bg-df-danger text-white text-[10px] font-bold flex items-center justify-center shadow-xs">
            {unreadCount > 99 ? '99+' : unreadCount}
          </span>
        )}
      </button>

      {open && (
        <div className="fixed sm:absolute right-3 sm:right-0 left-3 sm:left-auto mt-2 w-auto sm:w-80 md:w-96 rounded-xl bg-df-surface border border-df-border shadow-2xl z-50 overflow-hidden">
          <div className="px-4 py-3 border-b border-df-border flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold text-df-text">Notifications</span>
              {unreadCount > 0 && (
                <span className="px-1.5 py-0.5 rounded-full bg-df-danger/15 text-df-danger text-[10px] font-bold">
                  {unreadCount} unread
                </span>
              )}
            </div>
            {unreadCount > 0 && (
              <button
                type="button"
                disabled={markAllMutation.isPending}
                onClick={() => markAllMutation.mutate()}
                className="inline-flex items-center gap-1 text-[11px] font-semibold text-df-accent hover:text-df-accent-hover disabled:opacity-50"
              >
                <CheckCheck className="w-3.5 h-3.5" />
                Mark all as read
              </button>
            )}
          </div>

          <div className="max-h-96 overflow-y-auto divide-y divide-df-border-subtle">
            {isLoading ? (
              <div className="flex items-center justify-center py-8 gap-2 text-xs text-df-text-secondary">
                <Loader2 className="w-4 h-4 animate-spin text-df-accent" />
                Loading notifications...
              </div>
            ) : notifications.length === 0 ? (
              <div className="py-10 text-center text-xs text-df-text-muted">
                No notifications yet.
              </div>
            ) : (
              notifications.map((n) => {
                const actorName = n.actor?.name || `User #${n.actor_id}`;
                return (
                  <button
                    key={n.id}
                    type="button"
                    onClick={() => handleSelect(n)}
                    className={`w-full text-left px-4 py-3 flex items-start gap-3 hover:bg-df-hover transition-colors ${
                      !n.is_read ? 'bg-df-accent/5' : ''
                    }`}
                  >
                    <div className="w-8 h-8 rounded-full bg-df-accent/15 text-df-accent border border-df-accent/30 flex items-center justify-center text-xs font-bold shrink-0 mt-0.5">
                      {getInitials(actorName)}
                    </div>
                    <div className="flex-1 min-w-0 space-y-1">
                      <div className="flex items-start justify-between gap-2">
                        <p className="text-xs font-semibold text-df-text leading-snug">
                          {n.title}
                        </p>
                        {!n.is_read && (
                          <span className="w-2 h-2 rounded-full bg-df-accent shrink-0 mt-1" />
                        )}
                      </div>
                      {n.snippet && (
                        <p className="text-[11px] text-df-text-secondary line-clamp-2">
                          “{n.snippet}”
                        </p>
                      )}
                      <div className="flex items-center gap-2 text-[10px] text-df-text-muted">
                        <span className="inline-flex items-center gap-1">
                          {n.type === 'mention' ? (
                            <AtSign className="w-3 h-3 text-indigo-400" />
                          ) : (
                            <UserCheck className="w-3 h-3 text-emerald-400" />
                          )}
                          {n.type === 'mention' ? 'Mention' : 'Assigned'}
                        </span>
                        <span>·</span>
                        <span>{formatRelativeTime(n.created_at)}</span>
                      </div>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
}
