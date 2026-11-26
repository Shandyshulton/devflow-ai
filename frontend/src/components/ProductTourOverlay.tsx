import React, { useCallback, useEffect, useState } from 'react';
import {
  ArrowLeft,
  ArrowRight,
  Bug,
  Building2,
  CheckCircle2,
  CheckSquare,
  LayoutDashboard,
  Search,
  Sparkles,
  Users,
  X,
} from 'lucide-react';

export interface TourStep {
  target: string;
  title: string;
  description: string;
  icon: React.ComponentType<{ className?: string }>;
  isSidebarTarget?: boolean;
}

const TOUR_STEPS: TourStep[] = [
  {
    target: 'workspace-switcher',
    title: 'Workspace & Project Isolation',
    description:
      'Kelola banyak workspace dengan peran berbeda (Owner, Admin, Member, Viewer) dan isolasi akses anggota di tiap proyek.',
    icon: Building2,
    isSidebarTarget: true,
  },
  {
    target: 'nav-dashboard',
    title: 'Live Dashboard & Reports',
    description:
      'Pantau progres penyelesaian tugas, distribusi severity bug, aktivitas tim, serta ekspor laporan ke CSV maupun PDF.',
    icon: LayoutDashboard,
    isSidebarTarget: true,
  },
  {
    target: 'nav-tasks',
    title: 'Kanban Tasks & Subtasks',
    description:
      'Atur alur kerja lewat papan Kanban dinamis lengkap dengan subtask checklist, due date, dan kolom diskusi @mention.',
    icon: CheckSquare,
    isSidebarTarget: true,
  },
  {
    target: 'nav-bugs',
    title: 'Smart Bug Tracking & Auto-Sync',
    description:
      'Catat laporan QA, analisis akar masalah dengan AI Bug Triage, dan hubungkan bug ke Task agar statusnya tersinkronisasi otomatis.',
    icon: Bug,
    isSidebarTarget: true,
  },
  {
    target: 'nav-ai',
    title: 'AI Assistant & Breakdown',
    description:
      'Konsultasikan prioritas proyek secara real-time dengan AI atau pecah dokumen kebutuhan menjadi daftar Task hanya dalam satu klik.',
    icon: Sparkles,
    isSidebarTarget: true,
  },
  {
    target: 'nav-team',
    title: 'Team & Access Sharing',
    description:
      'Undang anggota tim via email (wajib register sebelum bergabung) atau atur visibilitas workspace menjadi Private maupun Public.',
    icon: Users,
    isSidebarTarget: true,
  },
  {
    target: 'global-search',
    title: 'Instant Search Ctrl+K & Notifications',
    description:
      'Tekan Ctrl+K (atau Cmd+K) dari halaman mana pun untuk mencari kode bug, task, atau memicu aksi cepat, serta pantau notifikasi @mention di ikon lonceng.',
    icon: Search,
    isSidebarTarget: false,
  },
];

interface ProductTourOverlayProps {
  open: boolean;
  onFinish: () => void;
  onSkip: () => void;
  onStepTargetChange?: (step: TourStep) => void;
}

interface SpotlightRect {
  top: number;
  left: number;
  width: number;
  height: number;
}

function findVisibleTourElement(target: string): HTMLElement | null {
  const candidates = document.querySelectorAll<HTMLElement>(`[data-tour="${target}"]`);
  for (const el of Array.from(candidates)) {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) {
      return el;
    }
  }
  return null;
}

export function ProductTourOverlay({
  open,
  onFinish,
  onSkip,
  onStepTargetChange,
}: ProductTourOverlayProps) {
  const [stepIdx, setStepIdx] = useState(0);
  const [rect, setRect] = useState<SpotlightRect | null>(null);

  const currentStep = TOUR_STEPS[stepIdx];
  const isLast = stepIdx === TOUR_STEPS.length - 1;

  useEffect(() => {
    if (open) {
      setStepIdx(0);
    }
  }, [open]);

  const measureTarget = useCallback(() => {
    if (!open || !currentStep) return;
    const el = findVisibleTourElement(currentStep.target);
    if (!el) {
      setRect(null);
      return;
    }
    el.scrollIntoView({ behavior: 'smooth', block: 'nearest', inline: 'nearest' });
    const r = el.getBoundingClientRect();
    const pad = 6;
    setRect({
      top: Math.max(4, r.top - pad),
      left: Math.max(4, r.left - pad),
      width: r.width + pad * 2,
      height: r.height + pad * 2,
    });
  }, [open, currentStep]);

  useEffect(() => {
    if (!open || !currentStep) return;
    onStepTargetChange?.(currentStep);
    const t1 = setTimeout(measureTarget, 80);
    const t2 = setTimeout(measureTarget, 260);
    window.addEventListener('resize', measureTarget);
    window.addEventListener('scroll', measureTarget, true);
    return () => {
      clearTimeout(t1);
      clearTimeout(t2);
      window.removeEventListener('resize', measureTarget);
      window.removeEventListener('scroll', measureTarget, true);
    };
  }, [open, currentStep, measureTarget, onStepTargetChange]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onSkip();
      } else if (e.key === 'ArrowRight') {
        e.preventDefault();
        if (isLast) {
          onFinish();
        } else {
          setStepIdx((prev) => prev + 1);
        }
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault();
        setStepIdx((prev) => Math.max(0, prev - 1));
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, isLast, onFinish, onSkip]);

  if (!open || !currentStep) return null;

  const Icon = currentStep.icon;

  // Compute responsive tooltip position (above/below on mobile/tablet; right -> bottom -> left -> top on desktop)
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800;
  const isMobileOrTablet = vw < 1024;
  const cardWidth = Math.min(360, vw - 32);
  const gap = 14;

  let tooltipStyle: React.CSSProperties = {
    top: Math.max(16, vh / 2 - 120),
    left: Math.max(16, vw / 2 - cardWidth / 2),
    width: cardWidth,
  };

  if (rect) {
    const spaceRight = vw - (rect.left + rect.width);
    const spaceLeft = rect.left;
    const spaceBottom = vh - (rect.top + rect.height);

    if (!isMobileOrTablet && spaceRight >= cardWidth + gap + 12) {
      tooltipStyle = {
        top: Math.min(Math.max(16, rect.top), vh - 260),
        left: rect.left + rect.width + gap,
        width: cardWidth,
      };
    } else if (spaceBottom >= 240) {
      tooltipStyle = {
        top: Math.min(rect.top + rect.height + gap, vh - 260),
        left: Math.min(Math.max(16, rect.left), vw - cardWidth - 16),
        width: cardWidth,
      };
    } else if (!isMobileOrTablet && spaceLeft >= cardWidth + gap + 12) {
      tooltipStyle = {
        top: Math.min(Math.max(16, rect.top), vh - 260),
        left: rect.left - cardWidth - gap,
        width: cardWidth,
      };
    } else {
      tooltipStyle = {
        top: Math.max(16, rect.top - 240 - gap),
        left: Math.min(Math.max(16, rect.left), vw - cardWidth - 16),
        width: cardWidth,
      };
    }
  }

  return (
    <div
      className="fixed inset-0 z-[70] pointer-events-auto"
      role="dialog"
      aria-modal="true"
      aria-label="DevFlow AI Feature Tour"
    >
      {/* Dimmed backdrop when no rect is measured */}
      {!rect && <div className="fixed inset-0 bg-slate-950/65 transition-opacity" />}

      {/* Spotlight Cutout Frame with large box-shadow */}
      {rect && (
        <div
          aria-hidden="true"
          className="fixed rounded-xl ring-2 ring-indigo-500 transition-all duration-300 pointer-events-none"
          style={{
            top: rect.top,
            left: rect.left,
            width: rect.width,
            height: rect.height,
            boxShadow: '0 0 0 9999px rgba(2, 6, 23, 0.65)',
          }}
        />
      )}

      {/* Floating Tooltip Card */}
      <div
        className="fixed z-[75] max-w-[calc(100vw-2rem)] rounded-2xl bg-df-surface border border-df-border shadow-2xl p-5 space-y-4 transition-all duration-300"
        style={tooltipStyle}
      >
        <div className="flex items-start justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="p-1.5 rounded-lg bg-indigo-500/15 text-indigo-400 border border-indigo-500/30">
              <Icon className="w-4 h-4" />
            </span>
            <span className="text-[11px] font-semibold uppercase tracking-wider text-indigo-400">
              Step {stepIdx + 1} of {TOUR_STEPS.length}
            </span>
          </div>
          <button
            type="button"
            onClick={onSkip}
            aria-label="Close tour"
            className="p-1 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="space-y-1.5">
          <h3 className="text-base font-bold text-df-text">{currentStep.title}</h3>
          <p className="text-xs text-df-text-secondary leading-relaxed">
            {currentStep.description}
          </p>
        </div>

        {/* Step Dots */}
        <div className="flex items-center gap-1.5">
          {TOUR_STEPS.map((s, idx) => (
            <span
              key={s.target}
              className={`h-1.5 rounded-full transition-all ${
                idx === stepIdx
                  ? 'w-5 bg-indigo-500'
                  : idx < stepIdx
                  ? 'w-2.5 bg-indigo-500/50'
                  : 'w-2 bg-df-raised border border-df-border'
              }`}
            />
          ))}
        </div>

        {/* Footer Controls */}
        <div className="flex items-center justify-between gap-2 pt-2 border-t border-df-border-subtle">
          <button
            type="button"
            onClick={onSkip}
            className="text-xs font-medium text-df-text-muted hover:text-df-text transition-colors"
          >
            Skip Tour
          </button>

          <div className="flex items-center gap-2">
            {stepIdx > 0 && (
              <button
                type="button"
                onClick={() => setStepIdx((prev) => prev - 1)}
                className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg border border-df-border text-xs font-semibold text-df-text-secondary hover:bg-df-hover"
              >
                <ArrowLeft className="w-3.5 h-3.5" />
                Back
              </button>
            )}
            <button
              type="button"
              onClick={() => {
                if (isLast) {
                  onFinish();
                } else {
                  setStepIdx((prev) => prev + 1);
                }
              }}
              className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white text-xs font-semibold transition-colors"
            >
              {isLast ? (
                <>
                  <CheckCircle2 className="w-3.5 h-3.5" />
                  Finish &amp; Start Building
                </>
              ) : (
                <>
                  Next
                  <ArrowRight className="w-3.5 h-3.5" />
                </>
              )}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
