import React, { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  BadgeCheck,
  Bell,
  Check,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  ShieldCheck,
  User as UserIcon,
  X,
} from 'lucide-react';
import { authApi, extractErrorMessage } from '../api/client';
import { useAuth } from '../context/AuthContext';
import { getInitials } from './AssigneeBadge';
import { useToast } from './Toast';

interface ProfileSettingsViewProps {
  onClose: () => void;
}

const AVATAR_COLOR_PRESETS = [
  '#4F46E5', // Indigo
  '#7C3AED', // Violet
  '#2563EB', // Blue
  '#059669', // Emerald
  '#D97706', // Amber
  '#DC2626', // Rose/Red
  '#DB2777', // Pink
  '#0F766E', // Teal
];

export function ProfileSettingsView({ onClose }: ProfileSettingsViewProps) {
  const { user, token, setSession } = useAuth();
  const { showToast } = useToast();
  const queryClient = useQueryClient();

  const [activeTab, setActiveTab] = useState<'profile' | 'security'>('profile');

  // Tab 1: Profile & Preferences
  const [name, setName] = useState(user?.name || '');
  const [jobTitle, setJobTitle] = useState(user?.job_title || '');
  const [avatarColor, setAvatarColor] = useState(user?.avatar_color || '#4F46E5');
  const [emailNotifications, setEmailNotifications] = useState(
    user?.email_notifications ?? true
  );
  const [profileError, setProfileError] = useState('');

  // Tab 2: Security (Change Password)
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showCurrent, setShowCurrent] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);
  const [pwError, setPwError] = useState('');

  const profileMutation = useMutation({
    mutationFn: () =>
      authApi.updateProfile({
        name: name.trim(),
        job_title: jobTitle.trim(),
        avatar_color: avatarColor,
        email_notifications: emailNotifications,
      }),
    onSuccess: (updatedUser) => {
      if (token) {
        setSession({ token, user: updatedUser });
      }
      queryClient.invalidateQueries({ queryKey: ['users'] });
      queryClient.invalidateQueries({ queryKey: ['workspace-members'] });
      setProfileError('');
      showToast('Profile settings saved.', 'success');
    },
    onError: (err) => {
      setProfileError(extractErrorMessage(err));
    },
  });

  const passwordMutation = useMutation({
    mutationFn: () =>
      authApi.changePassword({
        current_password: currentPassword,
        new_password: newPassword,
        confirm_password: confirmPassword,
      }),
    onSuccess: () => {
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setPwError('');
      showToast('Password updated successfully.', 'success');
    },
    onError: (err) => {
      const msg = extractErrorMessage(err);
      setPwError(msg);
      showToast(msg, 'error');
    },
  });

  const handleProfileSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (name.trim().length < 2) {
      setProfileError('Full name must be at least 2 characters.');
      return;
    }
    setProfileError('');
    profileMutation.mutate();
  };

  const handlePasswordSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentPassword) {
      setPwError('Current password is required.');
      return;
    }
    if (newPassword.length < 8) {
      setPwError('New password must be at least 8 characters.');
      return;
    }
    if (newPassword !== confirmPassword) {
      setPwError('Confirm password does not match new password.');
      return;
    }
    setPwError('');
    passwordMutation.mutate();
  };

  const passwordStrength =
    newPassword.length === 0
      ? null
      : newPassword.length < 8
      ? { label: 'Too short (min 8 characters)', color: 'text-df-danger', width: '30%', bar: 'bg-df-danger' }
      : newPassword.length < 12
      ? { label: 'Good', color: 'text-amber-400', width: '65%', bar: 'bg-amber-400' }
      : { label: 'Strong', color: 'text-emerald-400', width: '100%', bar: 'bg-emerald-500' };

  if (!user) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-4 bg-black/60 backdrop-blur-xs"
      role="dialog"
      aria-modal="true"
      aria-labelledby="account-settings-title"
    >
      <div className="w-full max-w-xl max-h-[92dvh] overflow-y-auto flex flex-col rounded-t-2xl sm:rounded-2xl bg-df-surface border border-df-border shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-df-border shrink-0">
          <div>
            <h2 id="account-settings-title" className="text-base font-bold text-df-text">
              Account Settings
            </h2>
            <p className="text-xs text-df-text-secondary">
              Manage your profile appearance, notification preferences, and password.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close account settings"
            className="p-1.5 rounded-lg text-df-text-muted hover:text-df-text hover:bg-df-hover"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {/* Tabs */}
        <div className="px-6 pt-3 border-b border-df-border flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={() => setActiveTab('profile')}
            className={`inline-flex items-center gap-1.5 px-3.5 py-2 text-xs font-semibold border-b-2 transition-colors ${
              activeTab === 'profile'
                ? 'border-df-accent text-df-accent'
                : 'border-transparent text-df-text-secondary hover:text-df-text'
            }`}
          >
            <UserIcon className="w-3.5 h-3.5" />
            Profile &amp; Preferences
          </button>
          <button
            type="button"
            onClick={() => setActiveTab('security')}
            className={`inline-flex items-center gap-1.5 px-3.5 py-2 text-xs font-semibold border-b-2 transition-colors ${
              activeTab === 'security'
                ? 'border-df-accent text-df-accent'
                : 'border-transparent text-df-text-secondary hover:text-df-text'
            }`}
          >
            <ShieldCheck className="w-3.5 h-3.5" />
            Security
          </button>
        </div>

        {/* Body */}
        <div className="p-6 overflow-y-auto">
          {activeTab === 'profile' ? (
            <form onSubmit={handleProfileSubmit} className="space-y-5">
              {/* Avatar Preview & Color Presets */}
              <div className="flex flex-col sm:flex-row sm:items-center gap-4 p-4 rounded-xl bg-df-raised/60 border border-df-border">
                <div
                  className="w-16 h-16 rounded-2xl text-white flex items-center justify-center text-xl font-bold shadow-md shrink-0 transition-colors"
                  style={{ backgroundColor: avatarColor }}
                >
                  {getInitials(name || user.name)}
                </div>
                <div className="space-y-2">
                  <p className="text-xs font-semibold text-df-text">Avatar Accent Color</p>
                  <div className="flex flex-wrap gap-2">
                    {AVATAR_COLOR_PRESETS.map((color) => {
                      const selected = avatarColor.toLowerCase() === color.toLowerCase();
                      return (
                        <button
                          key={color}
                          type="button"
                          onClick={() => setAvatarColor(color)}
                          aria-label={`Select color ${color}`}
                          className={`w-7 h-7 rounded-full flex items-center justify-center border-2 transition-transform ${
                            selected ? 'border-white scale-110 shadow-sm' : 'border-transparent'
                          }`}
                          style={{ backgroundColor: color }}
                        >
                          {selected && <Check className="w-3.5 h-3.5 text-white" />}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>

              {/* Full Name */}
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Full Name <span className="text-df-danger">*</span>
                </label>
                <input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>

              {/* Read-only Email + Verified Badge */}
              <div>
                <div className="flex items-center justify-between mb-1.5">
                  <label className="text-xs font-medium text-df-text-secondary">
                    Email Address
                  </label>
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/15 text-emerald-400 border border-emerald-500/30 text-[10px] font-semibold">
                    <BadgeCheck className="w-3 h-3" />
                    Verified
                  </span>
                </div>
                <input
                  type="email"
                  readOnly
                  value={user.email}
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised/40 border border-df-border text-sm text-df-text-muted cursor-not-allowed"
                />
              </div>

              {/* Job Title */}
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Job Title / Role Headline
                </label>
                <input
                  type="text"
                  value={jobTitle}
                  onChange={(e) => setJobTitle(e.target.value)}
                  placeholder="e.g., Full-Stack Engineer, QA Lead"
                  className="w-full px-3.5 py-2 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                />
              </div>

              {/* Email Notifications Toggle */}
              <div className="flex items-center justify-between gap-4 p-3.5 rounded-xl bg-df-raised/60 border border-df-border">
                <div className="flex items-start gap-2.5">
                  <Bell className="w-4 h-4 text-df-accent shrink-0 mt-0.5" />
                  <div>
                    <p className="text-xs font-semibold text-df-text">
                      Email Notifications for @mentions
                    </p>
                    <p className="text-[11px] text-df-text-secondary mt-0.5">
                      Receive an email alert whenever a teammate mentions you in a Task or Bug.
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  role="switch"
                  aria-checked={emailNotifications}
                  onClick={() => setEmailNotifications((prev) => !prev)}
                  className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors ${
                    emailNotifications ? 'bg-df-accent' : 'bg-df-border'
                  }`}
                >
                  <span
                    className={`pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow-sm transition ${
                      emailNotifications ? 'translate-x-5' : 'translate-x-0'
                    }`}
                  />
                </button>
              </div>

              {profileError && (
                <p className="text-xs font-medium text-df-danger">{profileError}</p>
              )}

              <div className="flex justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={onClose}
                  className="px-4 py-2 rounded-lg border border-df-border text-sm font-medium text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={profileMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-semibold"
                >
                  {profileMutation.isPending && <Loader2 className="w-4 h-4 animate-spin" />}
                  Save Profile Changes
                </button>
              </div>
            </form>
          ) : (
            <form onSubmit={handlePasswordSubmit} className="space-y-4">
              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Current Password
                </label>
                <div className="relative">
                  <input
                    type={showCurrent ? 'text' : 'password'}
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                    placeholder="Enter current password"
                    className="w-full px-3.5 py-2 pr-10 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  <button
                    type="button"
                    onClick={() => setShowCurrent((p) => !p)}
                    aria-label={showCurrent ? 'Hide current password' : 'Show current password'}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-df-text-muted hover:text-df-text"
                  >
                    {showCurrent ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  New Password (min 8 characters)
                </label>
                <div className="relative">
                  <input
                    type={showNew ? 'text' : 'password'}
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    placeholder="Enter new password"
                    className="w-full px-3.5 py-2 pr-10 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  <button
                    type="button"
                    onClick={() => setShowNew((p) => !p)}
                    aria-label={showNew ? 'Hide new password' : 'Show new password'}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-df-text-muted hover:text-df-text"
                  >
                    {showNew ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                </div>
                {passwordStrength && (
                  <div className="mt-2 space-y-1">
                    <div className="w-full h-1.5 rounded-full bg-df-raised overflow-hidden">
                      <div
                        className={`h-full transition-all ${passwordStrength.bar}`}
                        style={{ width: passwordStrength.width }}
                      />
                    </div>
                    <p className={`text-[11px] font-medium ${passwordStrength.color}`}>
                      {passwordStrength.label}
                    </p>
                  </div>
                )}
              </div>

              <div>
                <label className="block text-xs font-medium text-df-text-secondary mb-1.5">
                  Confirm New Password
                </label>
                <div className="relative">
                  <input
                    type={showConfirm ? 'text' : 'password'}
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    placeholder="Confirm new password"
                    className="w-full px-3.5 py-2 pr-10 rounded-lg bg-df-raised border border-df-border text-sm text-df-text focus:outline-none focus:border-df-accent"
                  />
                  <button
                    type="button"
                    onClick={() => setShowConfirm((p) => !p)}
                    aria-label={showConfirm ? 'Hide confirm password' : 'Show confirm password'}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-df-text-muted hover:text-df-text"
                  >
                    {showConfirm ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                </div>
              </div>

              {pwError && <p className="text-xs font-medium text-df-danger">{pwError}</p>}

              <div className="flex justify-end gap-2.5 pt-2">
                <button
                  type="button"
                  onClick={onClose}
                  className="px-4 py-2 rounded-lg border border-df-border text-sm font-medium text-df-text-secondary hover:bg-df-hover"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={passwordMutation.isPending}
                  className="inline-flex items-center gap-2 px-4 py-2 rounded-lg bg-df-accent hover:bg-df-accent-hover disabled:opacity-60 text-white text-sm font-semibold"
                >
                  {passwordMutation.isPending ? (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  ) : (
                    <KeyRound className="w-4 h-4" />
                  )}
                  Update Password
                </button>
              </div>
            </form>
          )}
        </div>
      </div>
    </div>
  );
}
