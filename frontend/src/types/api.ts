export type SectionKey = 'dashboard' | 'tasks' | 'bugs' | 'assistant' | 'team';

export type WorkspaceRole = 'owner' | 'admin' | 'member' | 'viewer';
export type WorkspaceVisibility = 'private' | 'public';

export type TaskStatus = string;
export type PriorityLevel = 'High' | 'Medium' | 'Low';
export type BugSeverity = 'Critical' | 'High' | 'Medium' | 'Low';
export type BugStatus = 'Open' | 'In Progress' | 'Resolved';

export interface APIResponse<T, M = Record<string, unknown>> {
  success: boolean;
  message: string;
  data: T;
  meta?: M;
  error?: string;
}

export interface User {
  id: number;
  name: string;
  email: string;
  role: string;
  avatar_color?: string;
  job_title?: string;
  email_notifications?: boolean;
  has_completed_onboarding?: boolean;
  created_at: string;
  updated_at: string;
}

export interface UpdateProfilePayload {
  name?: string;
  job_title?: string;
  avatar_color?: string;
  email_notifications?: boolean;
}

export interface ChangePasswordPayload {
  current_password: string;
  new_password: string;
  confirm_password: string;
}

export interface OnboardingSetupPayload {
  workspace_name: string;
  user_role_focus: 'solo_dev' | 'tech_lead' | 'product_manager' | 'qa_engineer';
  project_name: string;
  project_type: 'web_app' | 'mobile_app' | 'backend_api' | 'bug_tracker';
  workflow_template: 'kanban' | 'scrum' | 'bug_triage';
  project_goal: string;
}

export interface OnboardingSetupResult {
  workspace: Workspace;
  project: Project;
  tasks_created: number;
  ai_generated: boolean;
  model: string;
}

export type CommentEntityType = 'task' | 'bug';

export interface CommentInfo {
  id: number;
  project_id: number;
  entity_type: CommentEntityType;
  entity_id: number;
  user_id: number;
  user_name: string;
  user_email: string;
  workspace_role: WorkspaceRole;
  content: string;
  mentioned_user_ids: number[];
  created_at: string;
  updated_at: string;
}

export interface CreateCommentPayload {
  entity_type: CommentEntityType;
  entity_id: number;
  content: string;
  mentioned_user_ids?: number[];
}

export interface UpdateCommentPayload {
  content: string;
  mentioned_user_ids?: number[];
}

export interface ActivityLog {
  id: number;
  project_id: number;
  user_id: number;
  user?: User;
  entity_type: 'task' | 'bug' | 'project' | 'ai';
  entity_id?: number | null;
  entity_code: string;
  action: string;
  description: string;
  created_at: string;
}

export interface NotificationItem {
  id: number;
  user_id: number;
  actor_id: number;
  actor?: User;
  workspace_id: number;
  project_id: number;
  entity_type: CommentEntityType;
  entity_id: number;
  entity_code: string;
  type: 'mention' | 'assigned';
  title: string;
  snippet: string;
  is_read: boolean;
  created_at: string;
}

export interface NotificationListResult {
  notifications: NotificationItem[];
  unread_count: number;
}

export interface AuthResponse {
  token: string;
  user: User;
}

export interface ProjectSummary {
  id: number;
  name: string;
  key: string;
}

export interface Workspace {
  id: number;
  name: string;
  description?: string;
  slug?: string;
  owner_id: number;
  visibility: WorkspaceVisibility;
  invite_code: string;
  current_user_role: WorkspaceRole;
  created_at: string;
  updated_at: string;
}

export interface WorkspaceMemberInfo {
  id: number;
  workspace_id: number;
  user_id: number;
  name?: string;
  email?: string;
  role: WorkspaceRole;
  joined_at: string;
  projects?: ProjectSummary[];
  user?: User;
}

export interface ProjectMemberInfo {
  id: number;
  project_id: number;
  user_id: number;
  name: string;
  email: string;
  role: WorkspaceRole;
  added_by: number;
  created_at: string;
}

export interface InvitationInfo {
  id: number;
  workspace_id: number;
  workspace_name: string;
  email: string;
  role: WorkspaceRole;
  project_ids: number[];
  projects: ProjectSummary[];
  token?: string;
  invite_url?: string;
  status: 'pending' | 'accepted' | 'expired';
  is_registered: boolean;
  expires_at: string;
  created_at: string;
}

export interface CreateWorkspacePayload {
  name: string;
  visibility?: WorkspaceVisibility;
}

export interface UpdateWorkspaceVisibilityPayload {
  visibility: WorkspaceVisibility;
  regenerate_code?: boolean;
}

export interface CreateInvitationPayload {
  email: string;
  role: WorkspaceRole;
  project_ids?: number[];
}

export interface AddWorkspaceMemberPayload {
  email: string;
  role: WorkspaceRole;
}

export interface UpdateWorkspaceMemberRolePayload {
  role: WorkspaceRole;
}

export interface TransferOwnershipPayload {
  new_owner_id: number;
}

export interface Project {
  id: number;
  workspace_id?: number;
  name: string;
  description: string;
  key: string;
  owner_id: number;
  owner?: User;
  created_at: string;
  updated_at: string;
}

export interface CreateProjectPayload {
  workspace_id?: number;
  name: string;
  description?: string;
  key?: string;
  template_id?: string;
}

export interface BoardColumn {
  id: number;
  project_id: number;
  name: string;
  slug: string;
  position: number;
  is_done: boolean;
  created_at: string;
  updated_at: string;
}

export interface CreateColumnPayload {
  name: string;
  position?: number;
  is_done?: boolean;
}

export interface UpdateColumnPayload {
  name?: string;
  position?: number;
  is_done?: boolean;
}

export interface TemplateColumnDef {
  name: string;
  slug: string;
  position: number;
  is_done: boolean;
}

export interface TemplateTaskDef {
  title: string;
  description: string;
  status: string;
  priority: PriorityLevel;
}

export interface KanbanTemplate {
  id: string;
  name: string;
  description: string;
  columns: TemplateColumnDef[];
  tasks: TemplateTaskDef[];
}

export interface ApplyTemplateResponse {
  template_id: string;
  columns: BoardColumn[];
  tasks: Task[];
}

export interface TaskSubtask {
  id: number;
  task_id: number;
  title: string;
  is_completed: boolean;
  position: number;
  created_at: string;
  updated_at: string;
}

export interface Task {
  id: number;
  project_id: number;
  assignee_id: number | null;
  assignee?: User | null;
  title: string;
  description: string;
  status: TaskStatus;
  priority: PriorityLevel;
  due_date?: string | null;
  subtasks?: TaskSubtask[];
  created_at: string;
  updated_at: string;
}

export interface CreateTaskPayload {
  project_id: number;
  assignee_id?: number | null;
  title: string;
  description?: string;
  status?: TaskStatus;
  priority?: PriorityLevel;
  due_date?: string | null;
}

export interface UpdateTaskPayload {
  title?: string;
  description?: string;
  status?: TaskStatus;
  priority?: PriorityLevel;
  assignee_id?: number | null;
  due_date?: string | null;
}

export interface SearchProjectItem {
  id: number;
  workspace_id: number;
  name: string;
  key: string;
}

export interface SearchTaskItem {
  id: number;
  workspace_id: number;
  project_id: number;
  project_name: string;
  project_key: string;
  title: string;
  status: string;
  priority: PriorityLevel;
}

export interface SearchBugItem {
  id: number;
  workspace_id: number;
  project_id: number;
  project_name: string;
  project_key: string;
  bug_code: string;
  title: string;
  status: string;
  severity: BugSeverity;
}

export interface GlobalSearchResponse {
  projects: SearchProjectItem[];
  tasks: SearchTaskItem[];
  bugs: SearchBugItem[];
}

export interface UpdateTaskPayload {
  title?: string;
  description?: string;
  status?: TaskStatus;
  priority?: PriorityLevel;
  assignee_id?: number | null;
}

export interface DashboardSummary {
  total_tasks: number;
  completed_tasks: number;
  in_progress_tasks: number;
  open_bugs: number;
  completion_percentage: number;
  recent_tasks: Task[];
}

export interface Bug {
  id: number;
  project_id: number;
  task_id: number | null;
  task?: Task | null;
  assignee_id: number | null;
  assignee?: User | null;
  bug_code: string;
  title: string;
  description: string;
  related_feature: string;
  steps_to_reproduce: string;
  expected_result: string;
  actual_result: string;
  severity: BugSeverity;
  priority: PriorityLevel;
  status: BugStatus;
  ai_analysis?: BugAnalysisResult | null;
  created_at: string;
  updated_at: string;
}

export interface CreateBugPayload {
  project_id: number;
  task_id?: number | null;
  assignee_id?: number | null;
  title: string;
  description: string;
  related_feature: string;
  steps_to_reproduce?: string;
  expected_result?: string;
  actual_result?: string;
  severity: BugSeverity;
  priority?: PriorityLevel;
  status?: BugStatus;
}

export interface UpdateBugPayload {
  title?: string;
  description?: string;
  related_feature?: string;
  task_id?: number | null;
  assignee_id?: number | null;
  steps_to_reproduce?: string;
  expected_result?: string;
  actual_result?: string;
  severity?: BugSeverity;
  priority?: PriorityLevel;
  status?: BugStatus;
}

export interface ChatMessageRecord {
  id: number;
  project_id: number;
  user_id: number;
  role: 'user' | 'assistant';
  content: string;
  model?: string;
  is_simulated?: boolean;
  created_at: string;
}

export interface AIChatPayload {
  project_id: number;
  message: string;
  context?: string;
  include_project_context: boolean;
}

export interface AIChatResult {
  reply: string;
  model: string;
  is_simulated: boolean;
}

export interface SuggestedTask {
  title: string;
  description: string;
  priority: PriorityLevel;
}

export interface BreakdownMeta {
  model: string;
  is_simulated: boolean;
  count: number;
}

export interface BugAnalysisResult {
  bug_id: number;
  bug_code: string;
  recommended_severity: BugSeverity;
  severity_reason: string;
  recommended_priority: PriorityLevel;
  priority_reason: string;
  root_cause: string;
  suggested_steps: string[];
  model: string;
  is_simulated: boolean;
}

export interface ConvertBugToTaskPayload {
  status?: string;
  priority?: PriorityLevel;
  assignee_id?: number | null;
}

export interface ConvertBugToTaskResult {
  bug: Bug;
  task: Task;
}
