import React, { useState } from 'react';
import { Hexagon, Loader2, Moon, Sparkles, Sun, UserPlus } from 'lucide-react';
import { authApi, extractErrorMessage } from '../api/client';
import { useAuth } from '../context/AuthContext';
import type { ThemeMode } from '../hooks/useTheme';
import { useToast } from './Toast';

interface AuthPageProps {
  theme: ThemeMode;
  onToggleTheme: () => void;
  initialMode?: 'login' | 'register';
  initialEmail?: string;
  bannerMessage?: string;
}

export function AuthPage({
  theme,
  onToggleTheme,
  initialMode = 'login',
  initialEmail = '',
  bannerMessage,
}: AuthPageProps) {
  const { setSession } = useAuth();
  const { showToast } = useToast();

  const [mode, setMode] = useState<'login' | 'register'>(initialMode);
  const [name, setName] = useState('');
  const [email, setEmail] = useState(initialEmail);
  const [password, setPassword] = useState('');
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [successMsg, setSuccessMsg] = useState('');

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrorMsg('');
    setSuccessMsg('');

    if (mode === 'register' && name.trim().length < 2) {
      setErrorMsg('Name must be at least 2 characters.');
      return;
    }
    if (!email.trim() || !password) {
      setErrorMsg('Email and password are required.');
      return;
    }
    if (mode === 'register' && password.length < 6) {
      setErrorMsg('Password must be at least 6 characters.');
      return;
    }

    setIsSubmitting(true);
    try {
      if (mode === 'login') {
        const auth = await authApi.login(email.trim(), password);
        setSession(auth);
        showToast(`Welcome back, ${auth.user.name}!`, 'success');
      } else {
        const registeredEmail = email.trim();
        await authApi.register(name.trim(), registeredEmail, password);
        setMode('login');
        setEmail(registeredEmail);
        setPassword('');
        setName('');
        const msg = 'Registrasi berhasil! Silakan login dengan akun yang baru Anda buat.';
        setSuccessMsg(msg);
        showToast(msg, 'success');
      }
    } catch (err) {
      setErrorMsg(extractErrorMessage(err));
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen flex flex-col justify-between bg-df-bg text-df-text px-4 py-6">
      {/* Top Bar */}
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
              <Moon className="w-3.5 h-3.5 text-df-accent" />
              Dark
            </>
          ) : (
            <>
              <Sun className="w-3.5 h-3.5 text-df-warning" />
              Light
            </>
          )}
        </button>
      </div>

      {/* Auth Card */}
      <div className="max-w-md w-full mx-auto my-8 rounded-2xl bg-df-surface border border-df-border shadow-xl overflow-hidden">
        <div className="p-6 sm:p-8 space-y-6">
          <div className="text-center space-y-1.5">
            <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-df-accent/10 border border-df-accent/25 text-df-accent text-xs font-medium mb-1">
              <Sparkles className="w-3.5 h-3.5" />
              Intelligent Developer Workspace
            </div>
            <h1 className="text-2xl font-bold text-df-text">
              {mode === 'login' ? 'Sign in to your workspace' : 'Create developer account'}
            </h1>
            <p className="text-xs text-df-text-secondary">
              {mode === 'login'
                ? 'Manage multi-project tasks, QA bugs, and AI sprint planning.'
                : 'Start organizing projects, tasks, and bug tracking in seconds.'}
            </p>
          </div>

          {bannerMessage && (
            <div className="rounded-xl bg-df-accent/10 border border-df-accent/25 px-3.5 py-2.5 text-xs text-df-text">
              {bannerMessage}
            </div>
          )}

          {/* Mode Switch Tabs */}
          <div className="grid grid-cols-2 p-1 rounded-xl bg-df-raised border border-df-border text-xs font-semibold">
            <button
              type="button"
              onClick={() => {
                setMode('login');
                setErrorMsg('');
              }}
              className={`py-2 rounded-lg transition-colors ${
                mode === 'login'
                  ? 'bg-df-surface text-df-text shadow-xs border border-df-border/60'
                  : 'text-df-text-secondary hover:text-df-text'
              }`}
            >
              Sign In
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('register');
                setErrorMsg('');
                setSuccessMsg('');
              }}
              className={`py-2 rounded-lg transition-colors ${
                mode === 'register'
                  ? 'bg-df-surface text-df-text shadow-xs border border-df-border/60'
                  : 'text-df-text-secondary hover:text-df-text'
              }`}
            >
              Register
            </button>
          </div>

          {successMsg && (
            <div className="rounded-lg bg-df-success/10 border border-df-success/30 px-3.5 py-2.5 text-xs font-medium text-df-success">
              {successMsg}
            </div>
          )}

          {errorMsg && (
            <div className="rounded-lg bg-df-danger/10 border border-df-danger/30 px-3.5 py-2.5 text-xs font-medium text-df-danger">
              {errorMsg}
            </div>
          )}

          <form onSubmit={handleSubmit} className="space-y-4">
            {mode === 'register' && (
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Full Name
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Alex Rivera"
                  autoComplete="name"
                  className="w-full px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>
            )}

            <div>
              <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                Email Address
              </label>
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@devflow.ai"
                autoComplete="email"
                className="w-full px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                Password
              </label>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
                autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                className="w-full px-3.5 py-2.5 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
              />
            </div>

            <button
              type="submit"
              disabled={isSubmitting}
              className="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-semibold transition-colors"
            >
              {isSubmitting ? (
                <Loader2 className="w-4 h-4 animate-spin" />
              ) : mode === 'register' ? (
                <UserPlus className="w-4 h-4" />
              ) : null}
              {mode === 'login' ? 'Sign In' : 'Create Account'}
            </button>
          </form>
        </div>
      </div>

      <p className="text-center text-xs text-df-text-muted">
        DevFlow AI · Multi-Project & JWT Edition
      </p>
    </div>
  );
}
