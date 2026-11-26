import React from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { AuthPage } from '../components/AuthPage';
import { TasksView } from '../components/TasksView';
import { BugsView } from '../components/BugsView';
import { ToastProvider } from '../components/Toast';
import { AuthProvider } from '../context/AuthContext';
import * as apiClient from '../api/client';
import type { BoardColumn, Bug, Task, User } from '../types/api';

function renderWithProviders(ui: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <AuthProvider>{ui}</AuthProvider>
      </ToastProvider>
    </QueryClientProvider>
  );
}

const mockUsers: User[] = [
  {
    id: 1,
    name: 'Alex Rivera',
    email: 'demo@devflow.ai',
    role: 'developer',
    created_at: '2025-01-10T09:00:00Z',
    updated_at: '2025-01-10T09:00:00Z',
  },
  {
    id: 2,
    name: 'Sarah Chen',
    email: 'sarah@devflow.ai',
    role: 'developer',
    created_at: '2025-01-10T09:00:00Z',
    updated_at: '2025-01-10T09:00:00Z',
  },
];

const mockColumns: BoardColumn[] = [
  { id: 1, project_id: 1, name: 'To Do', slug: 'to-do', position: 0, is_done: false, created_at: '', updated_at: '' },
  { id: 2, project_id: 1, name: 'In Progress', slug: 'in-progress', position: 1, is_done: false, created_at: '', updated_at: '' },
  { id: 3, project_id: 1, name: 'Done', slug: 'done', position: 2, is_done: true, created_at: '', updated_at: '' },
];

const mockTasks: Task[] = [
  {
    id: 1,
    project_id: 1,
    assignee_id: 1,
    assignee: mockUsers[0],
    title: 'Implement JWT authentication',
    description: 'Add login and register endpoints',
    status: 'in-progress',
    priority: 'High',
    created_at: '2025-01-10T09:00:00Z',
    updated_at: '2025-01-10T09:00:00Z',
  },
  {
    id: 2,
    project_id: 1,
    assignee_id: 2,
    assignee: mockUsers[1],
    title: 'Write unit tests',
    description: 'Add Vitest coverage',
    status: 'done',
    priority: 'Low',
    created_at: '2025-01-11T09:00:00Z',
    updated_at: '2025-01-11T09:00:00Z',
  },
];

describe('DevFlow AI Frontend Tests', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it('1. renders AuthPage without demo fill, requires login after register, and submits login', async () => {
    const registerSpy = vi.spyOn(apiClient.authApi, 'register').mockResolvedValue({
      token: 'mock-reg-token',
      user: mockUsers[0],
    });
    const loginSpy = vi.spyOn(apiClient.authApi, 'login').mockResolvedValue({
      token: 'mock-jwt-token',
      user: mockUsers[0],
    });

    renderWithProviders(<AuthPage theme="dark" onToggleTheme={vi.fn()} />);

    expect(screen.getByText(/sign in to your workspace/i)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /fill demo account/i })).not.toBeInTheDocument();

    // Switch to Register tab and create account
    await userEvent.click(screen.getByRole('button', { name: /^register$/i }));
    await userEvent.type(screen.getByPlaceholderText('Alex Rivera'), 'Alex Rivera');
    await userEvent.type(screen.getByPlaceholderText('you@devflow.ai'), 'alex@devflow.ai');
    await userEvent.type(screen.getByPlaceholderText('••••••••'), 'password123');
    await userEvent.click(screen.getByRole('button', { name: /create account/i }));

    await waitFor(() => {
      expect(registerSpy).toHaveBeenCalledWith('Alex Rivera', 'alex@devflow.ai', 'password123');
    });

    // Should switch back to Login with email pre-filled and no session saved yet
    await waitFor(() => {
      expect(screen.getByText(/sign in to your workspace/i)).toBeInTheDocument();
    });
    expect((screen.getByPlaceholderText('you@devflow.ai') as HTMLInputElement).value).toBe(
      'alex@devflow.ai'
    );
    expect(localStorage.getItem(apiClient.TOKEN_STORAGE_KEY)).toBeNull();

    // Now enter password and Sign In
    await userEvent.type(screen.getByPlaceholderText('••••••••'), 'password123');
    const signInButtons = screen.getAllByRole('button', { name: /^sign in$/i });
    await userEvent.click(signInButtons[signInButtons.length - 1]);

    await waitFor(() => {
      expect(loginSpy).toHaveBeenCalledWith('alex@devflow.ai', 'password123');
    });
  });

  it('2. renders TasksView Kanban columns and filters by status and priority', async () => {
    vi.spyOn(apiClient.columnsApi, 'list').mockResolvedValue(mockColumns);
    const listSpy = vi.spyOn(apiClient.tasksApi, 'list').mockImplementation(async (filters) => {
      return mockTasks.filter((t) => {
        if (filters.status && filters.status !== 'all' && t.status !== filters.status) return false;
        if (filters.priority && filters.priority !== 'all' && t.priority !== filters.priority) return false;
        return true;
      });
    });

    renderWithProviders(<TasksView projectId={1} users={mockUsers} />);

    expect(await screen.findByText('Implement JWT authentication')).toBeInTheDocument();
    expect(screen.getByText('Write unit tests')).toBeInTheDocument();

    const statusSelect = screen.getByLabelText('Status');
    await userEvent.selectOptions(statusSelect, 'done');

    await waitFor(() => {
      expect(listSpy).toHaveBeenCalledWith({
        projectId: 1,
        status: 'done',
        priority: 'all',
      });
    });

    expect(screen.queryByText('Implement JWT authentication')).not.toBeInTheDocument();
    expect(screen.getByText('Write unit tests')).toBeInTheDocument();
  });

  it('3. validates required fields and submits Report Bug modal in BugsView', async () => {
    vi.spyOn(apiClient.bugsApi, 'list').mockResolvedValue([]);
    vi.spyOn(apiClient.tasksApi, 'list').mockResolvedValue(mockTasks);

    const createdBug: Bug = {
      id: 1,
      project_id: 1,
      task_id: 1,
      task: mockTasks[0],
      assignee_id: 1,
      assignee: mockUsers[0],
      bug_code: 'BUG-001',
      title: 'Token expires too early',
      description: 'JWT expires after 5 seconds instead of 72h',
      related_feature: 'Authentication',
      steps_to_reproduce: 'Log in and wait 5 seconds',
      expected_result: 'Session remains active',
      actual_result: 'User is logged out',
      severity: 'Critical',
      priority: 'High',
      status: 'Open',
      created_at: '2025-01-12T09:00:00Z',
      updated_at: '2025-01-12T09:00:00Z',
    };
    const createBugSpy = vi.spyOn(apiClient.bugsApi, 'create').mockResolvedValue(createdBug);

    renderWithProviders(<BugsView projectId={1} users={mockUsers} />);

    const openReportBtn = await screen.findByRole('button', { name: /report bug/i });
    await userEvent.click(openReportBtn);

    // Submit empty form to trigger validation messages
    const submitReportBtn = screen.getByRole('button', { name: /submit report/i });
    await userEvent.click(submitReportBtn);

    expect(await screen.findByText('Bug title is required.')).toBeInTheDocument();
    expect(screen.getByText('Description is required.')).toBeInTheDocument();
    expect(screen.getByText('Related feature is required.')).toBeInTheDocument();
    expect(createBugSpy).not.toHaveBeenCalled();

    // Fill required fields and submit
    await userEvent.type(screen.getByPlaceholderText('Short, descriptive bug title'), 'Token expires too early');
    await userEvent.type(screen.getByPlaceholderText('Describe the defect clearly'), 'JWT expires after 5 seconds');
    await userEvent.type(screen.getByPlaceholderText('e.g. Auth, Dashboard'), 'Authentication');

    await userEvent.click(submitReportBtn);

    await waitFor(() => {
      expect(createBugSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          project_id: 1,
          title: 'Token expires too early',
          description: 'JWT expires after 5 seconds',
          related_feature: 'Authentication',
        })
      );
    });
  });
});
