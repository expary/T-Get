import axios from "axios";

export const TOKEN_KEY = "t-get.token";
const TELEGRAM_AUTH_TIMEOUT = 30_000;

interface ApiResponse<T> {
  code: number;
  msg: string;
  data: T;
}

export interface User {
  username: string;
  displayName: string;
  role: string;
}

export interface LoginCredentials {
  username: string;
  password: string;
}

export interface LoginResult {
  token: string;
  expiresAt: string;
  user: User;
}

export interface Health {
  status: string;
  service: string;
  version: string;
  environment: string;
  time: string;
  uptimeSeconds: number;
}

export interface DashboardSummary {
  totalTasks: number;
  runningTasks: number;
  successTasks: number;
  failedTasks: number;
  downloadSpeedBytes: number;
}

export type TaskType = "download" | "forward" | "video" | "chat_export";
export type TaskStatus = "pending" | "running" | "succeeded" | "failed" | "cancelled";
export type TaskMode = "messages" | "chat";
export type TaskRangeType = "time" | "message_id";

export interface Task {
  id: number;
  sourceUrl: string;
  type: TaskType;
  mode: TaskMode;
  detectGroupedMedia: boolean;
  rangeType: TaskRangeType | "";
  rangeStart: number;
  rangeEnd: number;
  includeDiscussion: boolean;
  targetUrl: string;
  silent: boolean;
  dropAuthor: boolean;
  dropMediaCaptions: boolean;
  status: TaskStatus;
  progress: number;
  bytesDownloaded: number;
  totalBytes: number;
  outputPath: string;
  errorMessage: string;
  createdAt: string;
  updatedAt: string;
}

export interface TaskPage {
  items: Task[];
  total: number;
  page: number;
  pageSize: number;
}

export interface CreateMessagesTaskInput {
  type: "download";
  mode: "messages";
  sourceUrls: string[];
  detectGroupedMedia: boolean;
}

export interface CreateChatTaskInput {
  type: "download";
  mode: "chat";
  sourceUrl: string;
  rangeType: TaskRangeType;
  rangeStart: number;
  rangeEnd: number;
  includeDiscussion: boolean;
}

export interface CreateForwardTaskInput {
  type: "forward";
  mode: "messages";
  sourceUrls: string[];
  targetUrl: string;
  detectGroupedMedia: boolean;
  silent: boolean;
  dropAuthor: boolean;
  dropMediaCaptions: boolean;
}

export type CreateTaskInput =
  | CreateMessagesTaskInput
  | CreateChatTaskInput
  | CreateForwardTaskInput;

export type TaskLogLevel = "debug" | "info" | "warn" | "error";

export interface TaskLog {
  id: number;
  taskId: number;
  level: TaskLogLevel;
  message: string;
  createdAt: string;
}

export interface Settings {
  downloadDir: string;
  proxyUrl: string;
  downloadConcurrency: number;
  downloadSpeedLimit: number;
  apiId: number | null;
  apiHash: string;
  hasApiHash: boolean;
  phone?: string;
}

export interface DirectoryEntry {
  name: string;
  path: string;
}

export interface DirectoryListing {
  path: string;
  parentPath: string;
  directories: DirectoryEntry[];
}

export type UpdateGeneralSettingsInput = Pick<
  Settings,
  "downloadDir" | "proxyUrl" | "downloadConcurrency" | "downloadSpeedLimit"
>;

export interface UpdateTelegramAPIInput {
  apiId: number | null;
  apiHash: string;
}

export type TelegramAuthState =
  | "logged_out"
  | "qr_required"
  | "code_required"
  | "password_required"
  | "authenticated";

export interface TelegramAuthStatus {
  status: TelegramAuthState;
  phone: string;
  displayName?: string;
  qrUrl?: string;
  qrExpiresAt?: string;
}

function redirectToLogin(): void {
  localStorage.removeItem(TOKEN_KEY);
  if (window.location.pathname === "/login") return;

  const redirect = encodeURIComponent(window.location.pathname + window.location.search);
  window.location.replace(`/login?redirect=${redirect}`);
}

const request = axios.create({
  baseURL: "/api/v1",
  timeout: 10_000,
});

request.interceptors.request.use((config) => {
  const token = localStorage.getItem(TOKEN_KEY);
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});

request.interceptors.response.use(
  (response) => {
    const result = response.data as ApiResponse<unknown>;
    if (result.code !== 0) return Promise.reject(new Error(result.msg || "请求失败"));
    return response;
  },
  (error: unknown) => {
    if (axios.isAxiosError<ApiResponse<unknown>>(error) && error.response?.status === 401) {
      redirectToLogin();
    }
    if (axios.isAxiosError<ApiResponse<unknown>>(error) && error.response?.data.msg) {
      return Promise.reject(new Error(error.response.data.msg));
    }
    return Promise.reject(error);
  },
);

export async function login(credentials: LoginCredentials): Promise<LoginResult> {
  const response = await request.post<ApiResponse<LoginResult>>("/auth/login", credentials);
  return response.data.data;
}

export async function getCurrentUser(): Promise<User> {
  const response = await request.get<ApiResponse<User>>("/auth/me");
  return response.data.data;
}

export async function getHealth(): Promise<Health> {
  const response = await request.get<ApiResponse<Health>>("/health");
  return response.data.data;
}

export async function getDashboardSummary(): Promise<DashboardSummary> {
  const response = await request.get<ApiResponse<DashboardSummary>>("/dashboard/summary");
  return response.data.data;
}

export async function getTasks(page = 1, pageSize = 20): Promise<TaskPage> {
  const response = await request.get<ApiResponse<TaskPage>>("/tasks", { params: { page, pageSize } });
  return response.data.data;
}

export async function getTask(taskId: number): Promise<Task> {
  const response = await request.get<ApiResponse<Task>>(`/tasks/${taskId}`);
  return response.data.data;
}

export async function createTask(input: CreateTaskInput): Promise<Task[]> {
  const response = await request.post<ApiResponse<Task[]>>("/tasks", input);
  return response.data.data;
}

export async function getTaskLogs(taskId: number, signal?: AbortSignal): Promise<TaskLog[]> {
  const response = await request.get<ApiResponse<TaskLog[]>>(`/tasks/${taskId}/logs`, { signal });
  return response.data.data;
}

function parseStreamLog(data: string, taskId: number): TaskLog {
  try {
    const parsed = JSON.parse(data) as Partial<TaskLog>;
    if (typeof parsed.message === "string") {
      return {
        id: typeof parsed.id === "number" ? parsed.id : Date.now(),
        taskId: typeof parsed.taskId === "number" ? parsed.taskId : taskId,
        level: ["debug", "info", "warn", "error"].includes(parsed.level ?? "")
          ? (parsed.level as TaskLogLevel)
          : "info",
        message: parsed.message,
        createdAt: typeof parsed.createdAt === "string" ? parsed.createdAt : new Date().toISOString(),
      };
    }
  } catch {
    // Plain-text SSE data is also a valid log line.
  }

  return {
    id: Date.now(),
    taskId,
    level: "info",
    message: data,
    createdAt: new Date().toISOString(),
  };
}

export async function streamTaskLogs(
  taskId: number,
  onLog: (log: TaskLog) => void,
  signal: AbortSignal,
  lastEventId?: number,
): Promise<void> {
  const headers = new Headers({ Accept: "text/event-stream" });
  const token = localStorage.getItem(TOKEN_KEY);
  if (token) headers.set("Authorization", `Bearer ${token}`);
  if (lastEventId) headers.set("Last-Event-ID", String(lastEventId));

  const response = await fetch(`/api/v1/tasks/${taskId}/logs/stream`, { headers, signal });
  if (response.status === 401) redirectToLogin();
  if (!response.ok) {
    const result = (await response.json().catch(() => null)) as ApiResponse<null> | null;
    throw new Error(result?.msg || `日志流连接失败 (${response.status})`);
  }
  if (!response.body) throw new Error("浏览器不支持日志流");

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";

  const emitEvent = (event: string): void => {
    const data = event
      .split(/\r?\n/)
      .filter((line) => line.startsWith("data:"))
      .map((line) => line.slice(5).trimStart())
      .join("\n");
    if (data && data !== "[DONE]") onLog(parseStreamLog(data, taskId));
  };

  try {
    while (true) {
      const { done, value } = await reader.read();
      buffer += decoder.decode(value, { stream: !done });
      const events = buffer.split(/\r?\n\r?\n/);
      buffer = events.pop() ?? "";
      events.forEach(emitEvent);
      if (done) break;
    }
    if (buffer.trim()) emitEvent(buffer);
  } finally {
    reader.releaseLock();
  }
}

export async function getSettings(): Promise<Settings> {
  const response = await request.get<ApiResponse<Settings>>("/settings");
  return response.data.data;
}

export async function getDirectoryListing(path: string): Promise<DirectoryListing> {
  const response = await request.get<ApiResponse<DirectoryListing>>("/settings/directories", {
    params: { path },
  });
  return response.data.data;
}

export async function updateGeneralSettings(
  input: UpdateGeneralSettingsInput,
): Promise<Settings> {
  const response = await request.put<ApiResponse<Settings>>("/settings/general", input);
  return response.data.data;
}

export async function updateTelegramAPISettings(
  input: UpdateTelegramAPIInput,
): Promise<Settings> {
  const response = await request.put<ApiResponse<Settings>>("/settings/telegram-api", input);
  return response.data.data;
}

export async function getTelegramAuthStatus(): Promise<TelegramAuthStatus> {
  const response = await request.get<ApiResponse<TelegramAuthStatus>>("/telegram/auth/status");
  return response.data.data;
}

export async function startTelegramAuth(phone: string): Promise<TelegramAuthStatus> {
  const response = await request.post<ApiResponse<TelegramAuthStatus>>(
    "/telegram/auth/start",
    { phone },
    { timeout: TELEGRAM_AUTH_TIMEOUT },
  );
  return response.data.data;
}

export async function startTelegramQRAuth(): Promise<TelegramAuthStatus> {
  const response = await request.post<ApiResponse<TelegramAuthStatus>>(
    "/telegram/auth/qr/start",
    {},
    { timeout: TELEGRAM_AUTH_TIMEOUT },
  );
  return response.data.data;
}

export async function submitTelegramCode(code: string): Promise<TelegramAuthStatus> {
  const response = await request.post<ApiResponse<TelegramAuthStatus>>(
    "/telegram/auth/code",
    { code },
    { timeout: TELEGRAM_AUTH_TIMEOUT },
  );
  return response.data.data;
}

export async function submitTelegramPassword(password: string): Promise<TelegramAuthStatus> {
  const response = await request.post<ApiResponse<TelegramAuthStatus>>(
    "/telegram/auth/password",
    { password },
    { timeout: TELEGRAM_AUTH_TIMEOUT },
  );
  return response.data.data;
}

export async function logoutTelegramAuth(): Promise<TelegramAuthStatus> {
  const response = await request.post<ApiResponse<TelegramAuthStatus>>(
    "/telegram/auth/logout",
    {},
    { timeout: TELEGRAM_AUTH_TIMEOUT },
  );
  return response.data.data;
}
