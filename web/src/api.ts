import axios from "axios";

export const TOKEN_KEY = "t-get.token";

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
      localStorage.removeItem(TOKEN_KEY);
      if (window.location.pathname !== "/login") {
        const redirect = encodeURIComponent(window.location.pathname + window.location.search);
        window.location.replace(`/login?redirect=${redirect}`);
      }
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
