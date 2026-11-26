import axios from 'axios';
import type {
  AddWorkspaceMemberPayload,
  AIChatPayload,
  AIChatResult,
  APIResponse,
  ActivityLog,
  ApplyTemplateResponse,
  AuthResponse,
  BoardColumn,
  BreakdownMeta,
  Bug,
  BugAnalysisResult,
  ChangePasswordPayload,
  ChatMessageRecord,
  CommentEntityType,
  CommentInfo,
  ConvertBugToTaskPayload,
  ConvertBugToTaskResult,
  CreateBugPayload,
  CreateColumnPayload,
  CreateCommentPayload,
  CreateInvitationPayload,
  CreateProjectPayload,
  CreateTaskPayload,
  CreateWorkspacePayload,
  DashboardSummary,
  GlobalSearchResponse,
  InvitationInfo,
  KanbanTemplate,
  NotificationListResult,
  OnboardingSetupPayload,
  OnboardingSetupResult,
  Project,
  ProjectMemberInfo,
  SuggestedTask,
  Task,
  TaskSubtask,
  TransferOwnershipPayload,
  UpdateBugPayload,
  UpdateColumnPayload,
  UpdateCommentPayload,
  UpdateProfilePayload,
  UpdateTaskPayload,
  UpdateWorkspaceMemberRolePayload,
  UpdateWorkspaceVisibilityPayload,
  User,
  Workspace,
  WorkspaceMemberInfo,
} from '../types/api';

export const TOKEN_STORAGE_KEY = 'devflow-token';
export const USER_STORAGE_KEY = 'devflow-user';
export const UNAUTHORIZED_EVENT = 'devflow:unauthorized';

const baseURL =
  import.meta.env.VITE_API_URL ||
  import.meta.env.VITE_API_BASE_URL ||
  'http://localhost:8080/api/v1';

export const apiClient = axios.create({
  baseURL,
  timeout: 180000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// Attach JWT Bearer token to outgoing requests
apiClient.interceptors.request.use((config) => {
  try {
    const token = localStorage.getItem(TOKEN_STORAGE_KEY);
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  } catch {
    // localStorage unavailable
  }
  return config;
});

// Auto-logout on HTTP 401 responses (excluding login/register attempts)
apiClient.interceptors.response.use(
  (response) => response,
  (error) => {
    if (axios.isAxiosError(error) && error.response?.status === 401) {
      const reqUrl = error.config?.url || '';
      if (!reqUrl.includes('/auth/login') && !reqUrl.includes('/auth/register')) {
        try {
          localStorage.removeItem(TOKEN_STORAGE_KEY);
          localStorage.removeItem(USER_STORAGE_KEY);
        } catch {
          // ignore
        }
        window.dispatchEvent(new Event(UNAUTHORIZED_EVENT));
      }
    }
    return Promise.reject(error);
  }
);

export function extractErrorMessage(err: unknown): string {
  if (axios.isAxiosError(err)) {
    const data = err.response?.data as { message?: string; error?: string } | undefined;
    if (data?.error) return data.error;
    if (data?.message) return data.message;
    if (err.message) return err.message;
  }
  if (err instanceof Error) return err.message;
  return 'An unexpected error occurred';
}

export const authApi = {
  login: async (email: string, password: string): Promise<AuthResponse> => {
    const res = await apiClient.post<APIResponse<AuthResponse>>('/auth/login', {
      email,
      password,
    });
    return res.data.data;
  },

  register: async (name: string, email: string, password: string): Promise<AuthResponse> => {
    const res = await apiClient.post<APIResponse<AuthResponse>>('/auth/register', {
      name,
      email,
      password,
    });
    return res.data.data;
  },

  me: async (): Promise<User> => {
    const res = await apiClient.get<APIResponse<User>>('/auth/me');
    return res.data.data;
  },

  listUsers: async (): Promise<User[]> => {
    const res = await apiClient.get<APIResponse<User[]>>('/users');
    return res.data.data;
  },

  skipOnboarding: async (): Promise<Workspace> => {
    const res = await apiClient.post<APIResponse<Workspace>>('/auth/skip-onboarding');
    return res.data.data;
  },

  updateProfile: async (payload: UpdateProfilePayload): Promise<User> => {
    const res = await apiClient.patch<APIResponse<User>>('/auth/profile', payload);
    return res.data.data;
  },

  changePassword: async (payload: ChangePasswordPayload): Promise<void> => {
    await apiClient.patch('/auth/password', payload);
  },
};

export const workspacesApi = {
  list: async (): Promise<Workspace[]> => {
    const res = await apiClient.get<APIResponse<Workspace[]>>('/workspaces');
    return res.data.data;
  },

  get: async (workspaceId: number): Promise<Workspace> => {
    const res = await apiClient.get<APIResponse<Workspace>>(`/workspaces/${workspaceId}`);
    return res.data.data;
  },

  create: async (payload: CreateWorkspacePayload): Promise<Workspace> => {
    const res = await apiClient.post<APIResponse<Workspace>>('/workspaces', payload);
    return res.data.data;
  },

  remove: async (workspaceId: number): Promise<void> => {
    await apiClient.delete(`/workspaces/${workspaceId}`);
  },

  transferOwnership: async (
    workspaceId: number,
    payload: TransferOwnershipPayload
  ): Promise<void> => {
    await apiClient.post(`/workspaces/${workspaceId}/transfer-ownership`, payload);
  },

  listMembers: async (workspaceId: number): Promise<WorkspaceMemberInfo[]> => {
    const res = await apiClient.get<APIResponse<WorkspaceMemberInfo[]>>(
      `/workspaces/${workspaceId}/members`
    );
    return res.data.data;
  },

  addMember: async (
    workspaceId: number,
    payload: AddWorkspaceMemberPayload
  ): Promise<WorkspaceMemberInfo> => {
    const res = await apiClient.post<APIResponse<WorkspaceMemberInfo>>(
      `/workspaces/${workspaceId}/members`,
      payload
    );
    return res.data.data;
  },

  updateMemberRole: async (
    workspaceId: number,
    userId: number,
    payload: UpdateWorkspaceMemberRolePayload
  ): Promise<WorkspaceMemberInfo> => {
    const res = await apiClient.patch<APIResponse<WorkspaceMemberInfo>>(
      `/workspaces/${workspaceId}/members/${userId}`,
      payload
    );
    return res.data.data;
  },

  removeMember: async (workspaceId: number, userId: number): Promise<void> => {
    await apiClient.delete(`/workspaces/${workspaceId}/members/${userId}`);
  },

  updateVisibility: async (
    workspaceId: number,
    payload: UpdateWorkspaceVisibilityPayload
  ): Promise<Workspace> => {
    const res = await apiClient.patch<APIResponse<Workspace>>(
      `/workspaces/${workspaceId}/visibility`,
      payload
    );
    return res.data.data;
  },

  listInvitations: async (workspaceId: number): Promise<InvitationInfo[]> => {
    const res = await apiClient.get<APIResponse<InvitationInfo[]>>(
      `/workspaces/${workspaceId}/invitations`
    );
    return res.data.data;
  },

  createInvitation: async (
    workspaceId: number,
    payload: CreateInvitationPayload
  ): Promise<InvitationInfo> => {
    const res = await apiClient.post<APIResponse<InvitationInfo>>(
      `/workspaces/${workspaceId}/invitations`,
      payload
    );
    return res.data.data;
  },

  revokeInvitation: async (workspaceId: number, invId: number): Promise<void> => {
    await apiClient.delete(`/workspaces/${workspaceId}/invitations/${invId}`);
  },

  getInvitationByToken: async (token: string): Promise<InvitationInfo> => {
    const res = await apiClient.get<APIResponse<InvitationInfo>>(
      `/invitations/${encodeURIComponent(token)}`
    );
    return res.data.data;
  },

  acceptInvitation: async (token: string): Promise<Workspace> => {
    const res = await apiClient.post<APIResponse<Workspace>>('/invitations/accept', {
      token,
    });
    return res.data.data;
  },

  joinPublic: async (inviteCode: string): Promise<Workspace> => {
    const res = await apiClient.post<APIResponse<Workspace>>(
      `/workspaces/join/${encodeURIComponent(inviteCode)}`
    );
    return res.data.data;
  },
};

export const projectsApi = {
  list: async (workspaceId?: number): Promise<Project[]> => {
    const res = await apiClient.get<APIResponse<Project[]>>('/projects', {
      params: workspaceId ? { workspace_id: workspaceId } : undefined,
    });
    return res.data.data;
  },

  create: async (payload: CreateProjectPayload): Promise<Project> => {
    const res = await apiClient.post<APIResponse<Project>>('/projects', payload);
    return res.data.data;
  },

  remove: async (projectId: number): Promise<void> => {
    await apiClient.delete(`/projects/${projectId}`);
  },

  listMembers: async (projectId: number): Promise<ProjectMemberInfo[]> => {
    const res = await apiClient.get<APIResponse<ProjectMemberInfo[]>>(
      `/projects/${projectId}/members`
    );
    return res.data.data;
  },

  addMember: async (projectId: number, userId: number): Promise<ProjectMemberInfo> => {
    const res = await apiClient.post<APIResponse<ProjectMemberInfo>>(
      `/projects/${projectId}/members`,
      { user_id: userId }
    );
    return res.data.data;
  },

  removeMember: async (projectId: number, userId: number): Promise<void> => {
    await apiClient.delete(`/projects/${projectId}/members/${userId}`);
  },

  exportCSV: async (projectId: number, projectKey?: string): Promise<void> => {
    const res = await apiClient.get(`/projects/${projectId}/export/csv`, {
      responseType: 'blob',
    });
    const blob = new Blob([res.data], { type: 'text/csv;charset=utf-8;' });
    const url = window.URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    const safeKey = (projectKey || String(projectId)).toLowerCase();
    link.setAttribute('download', `devflow-report-${safeKey}.csv`);
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.URL.revokeObjectURL(url);
  },

  applyTemplate: async (
    projectId: number,
    templateId: string
  ): Promise<ApplyTemplateResponse> => {
    const res = await apiClient.post<APIResponse<ApplyTemplateResponse>>(
      `/projects/${projectId}/apply-template`,
      { template_id: templateId }
    );
    return res.data.data;
  },
};

export const templatesApi = {
  list: async (): Promise<KanbanTemplate[]> => {
    const res = await apiClient.get<APIResponse<KanbanTemplate[]>>('/templates/kanban');
    return res.data.data;
  },
};

export const columnsApi = {
  list: async (projectId: number): Promise<BoardColumn[]> => {
    const res = await apiClient.get<APIResponse<BoardColumn[]>>(
      `/projects/${projectId}/columns`
    );
    return res.data.data;
  },

  create: async (
    projectId: number,
    payload: CreateColumnPayload
  ): Promise<BoardColumn> => {
    const res = await apiClient.post<APIResponse<BoardColumn>>(
      `/projects/${projectId}/columns`,
      payload
    );
    return res.data.data;
  },

  update: async (
    projectId: number,
    colId: number,
    payload: UpdateColumnPayload
  ): Promise<BoardColumn> => {
    const res = await apiClient.patch<APIResponse<BoardColumn>>(
      `/projects/${projectId}/columns/${colId}`,
      payload
    );
    return res.data.data;
  },

  remove: async (projectId: number, colId: number): Promise<void> => {
    await apiClient.delete(`/projects/${projectId}/columns/${colId}`);
  },
};

export const dashboardApi = {
  getSummary: async (projectId: number): Promise<DashboardSummary> => {
    const res = await apiClient.get<APIResponse<DashboardSummary>>('/dashboard/summary', {
      params: { project_id: projectId },
    });
    return res.data.data;
  },
};

export const tasksApi = {
  list: async (filters: {
    projectId: number;
    status?: string;
    priority?: string;
  }): Promise<Task[]> => {
    const params: Record<string, string | number> = {
      project_id: filters.projectId,
    };
    if (filters.status && filters.status !== 'all') params.status = filters.status;
    if (filters.priority && filters.priority !== 'all') params.priority = filters.priority;
    const res = await apiClient.get<APIResponse<Task[]>>('/tasks', { params });
    return res.data.data;
  },

  create: async (payload: CreateTaskPayload): Promise<Task> => {
    const res = await apiClient.post<APIResponse<Task>>('/tasks', payload);
    return res.data.data;
  },

  bulkCreate: async (
    projectId: number,
    tasks: Omit<CreateTaskPayload, 'project_id'>[]
  ): Promise<Task[]> => {
    const res = await apiClient.post<APIResponse<Task[]>>('/tasks/bulk', {
      project_id: projectId,
      tasks,
    });
    return res.data.data;
  },

  update: async (id: number, payload: UpdateTaskPayload): Promise<Task> => {
    const res = await apiClient.patch<APIResponse<Task>>(`/tasks/${id}`, payload);
    return res.data.data;
  },

  remove: async (id: number): Promise<void> => {
    await apiClient.delete(`/tasks/${id}`);
  },

  createSubtask: async (taskId: number, title: string): Promise<TaskSubtask> => {
    const res = await apiClient.post<APIResponse<TaskSubtask>>(`/tasks/${taskId}/subtasks`, {
      title,
    });
    return res.data.data;
  },

  updateSubtask: async (
    taskId: number,
    subtaskId: number,
    payload: { title?: string; is_completed?: boolean; position?: number }
  ): Promise<TaskSubtask> => {
    const res = await apiClient.patch<APIResponse<TaskSubtask>>(
      `/tasks/${taskId}/subtasks/${subtaskId}`,
      payload
    );
    return res.data.data;
  },

  deleteSubtask: async (taskId: number, subtaskId: number): Promise<void> => {
    await apiClient.delete(`/tasks/${taskId}/subtasks/${subtaskId}`);
  },
};

export const searchApi = {
  global: async (q: string, workspaceId?: number | null): Promise<GlobalSearchResponse> => {
    const params: Record<string, string | number> = { q };
    if (workspaceId) params.workspace_id = workspaceId;
    const res = await apiClient.get<APIResponse<GlobalSearchResponse>>('/search', { params });
    return res.data.data;
  },
};

export const bugsApi = {
  list: async (filters: {
    projectId: number;
    search?: string;
    status?: string;
    severity?: string;
    priority?: string;
  }): Promise<Bug[]> => {
    const params: Record<string, string | number> = {
      project_id: filters.projectId,
    };
    if (filters.search?.trim()) params.search = filters.search.trim();
    if (filters.status && filters.status !== 'all') params.status = filters.status;
    if (filters.severity && filters.severity !== 'all') params.severity = filters.severity;
    if (filters.priority && filters.priority !== 'all') params.priority = filters.priority;
    const res = await apiClient.get<APIResponse<Bug[]>>('/bugs', { params });
    return res.data.data;
  },

  create: async (payload: CreateBugPayload): Promise<Bug> => {
    const res = await apiClient.post<APIResponse<Bug>>('/bugs', payload);
    return res.data.data;
  },

  update: async (id: number, payload: UpdateBugPayload): Promise<Bug> => {
    const res = await apiClient.put<APIResponse<Bug>>(`/bugs/${id}`, payload);
    return res.data.data;
  },

  patch: async (id: number, payload: UpdateBugPayload): Promise<Bug> => {
    const res = await apiClient.patch<APIResponse<Bug>>(`/bugs/${id}`, payload);
    return res.data.data;
  },

  remove: async (id: number): Promise<void> => {
    await apiClient.delete(`/bugs/${id}`);
  },

  analyze: async (id: number): Promise<BugAnalysisResult> => {
    const res = await apiClient.post<APIResponse<BugAnalysisResult>>(
      `/bugs/${id}/analyze`,
      {},
      { timeout: 180000 }
    );
    return res.data.data;
  },

  convertToTask: async (
    id: number,
    payload?: ConvertBugToTaskPayload
  ): Promise<ConvertBugToTaskResult> => {
    const res = await apiClient.post<APIResponse<ConvertBugToTaskResult>>(
      `/bugs/${id}/convert-to-task`,
      payload ?? {}
    );
    return res.data.data;
  },
};

export const aiApi = {
  chat: async (payload: AIChatPayload): Promise<AIChatResult> => {
    const res = await apiClient.post<APIResponse<AIChatResult>>('/ai/chat', payload, {
      timeout: 180000,
    });
    return res.data.data;
  },

  getHistory: async (projectId: number): Promise<ChatMessageRecord[]> => {
    const res = await apiClient.get<APIResponse<ChatMessageRecord[]>>('/ai/chat/history', {
      params: { project_id: projectId },
    });
    return res.data.data;
  },

  clearHistory: async (projectId: number): Promise<void> => {
    await apiClient.delete('/ai/chat/history', {
      params: { project_id: projectId },
    });
  },

  breakdown: async (
    requirement: string
  ): Promise<{ tasks: SuggestedTask[]; meta?: BreakdownMeta }> => {
    const res = await apiClient.post<APIResponse<SuggestedTask[], BreakdownMeta>>(
      '/ai/breakdown',
      { requirement },
      { timeout: 180000 }
    );
    return {
      tasks: res.data.data,
      meta: res.data.meta,
    };
  },

  onboardingSetup: async (payload: OnboardingSetupPayload): Promise<OnboardingSetupResult> => {
    const res = await apiClient.post<APIResponse<OnboardingSetupResult>>(
      '/ai/onboarding-setup',
      payload,
      { timeout: 180000 }
    );
    return res.data.data;
  },
};

export const commentsApi = {
  list: async (
    projectId: number,
    entityType: CommentEntityType,
    entityId: number
  ): Promise<CommentInfo[]> => {
    const res = await apiClient.get<APIResponse<CommentInfo[]>>(
      `/projects/${projectId}/comments`,
      { params: { entity_type: entityType, entity_id: entityId } }
    );
    return res.data.data;
  },

  create: async (projectId: number, payload: CreateCommentPayload): Promise<CommentInfo> => {
    const res = await apiClient.post<APIResponse<CommentInfo>>(
      `/projects/${projectId}/comments`,
      payload
    );
    return res.data.data;
  },

  update: async (
    projectId: number,
    commentId: number,
    payload: UpdateCommentPayload
  ): Promise<CommentInfo> => {
    const res = await apiClient.patch<APIResponse<CommentInfo>>(
      `/projects/${projectId}/comments/${commentId}`,
      payload
    );
    return res.data.data;
  },

  remove: async (projectId: number, commentId: number): Promise<void> => {
    await apiClient.delete(`/projects/${projectId}/comments/${commentId}`);
  },
};

export const activitiesApi = {
  list: async (
    projectId: number,
    opts?: { entityType?: string; entityId?: number; limit?: number }
  ): Promise<ActivityLog[]> => {
    const params: Record<string, string | number> = {};
    if (opts?.entityType) params.entity_type = opts.entityType;
    if (opts?.entityId) params.entity_id = opts.entityId;
    if (opts?.limit) params.limit = opts.limit;
    const res = await apiClient.get<APIResponse<ActivityLog[]>>(
      `/projects/${projectId}/activities`,
      { params }
    );
    return res.data.data;
  },
};

export const notificationsApi = {
  list: async (opts?: {
    unreadOnly?: boolean;
    type?: string;
    limit?: number;
  }): Promise<NotificationListResult> => {
    const params: Record<string, string | number | boolean> = {};
    if (opts?.unreadOnly) params.unread_only = true;
    if (opts?.type) params.type = opts.type;
    if (opts?.limit) params.limit = opts.limit;
    const res = await apiClient.get<APIResponse<NotificationListResult>>('/notifications', {
      params,
    });
    return res.data.data;
  },

  markRead: async (id: number): Promise<void> => {
    await apiClient.patch(`/notifications/${id}/read`);
  },

  markAllRead: async (): Promise<void> => {
    await apiClient.post('/notifications/read-all');
  },
};
