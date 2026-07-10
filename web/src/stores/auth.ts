import { ref } from "vue";
import { defineStore } from "pinia";
import {
  TOKEN_KEY,
  getCurrentUser,
  login as loginRequest,
  type LoginCredentials,
  type User,
} from "../api";

export const useAuthStore = defineStore("auth", () => {
  const token = ref(localStorage.getItem(TOKEN_KEY) ?? "");
  const user = ref<User | null>(null);

  async function login(credentials: LoginCredentials): Promise<void> {
    const result = await loginRequest(credentials);
    token.value = result.token;
    user.value = result.user;
    localStorage.setItem(TOKEN_KEY, result.token);
  }

  async function fetchCurrentUser(): Promise<void> {
    user.value = await getCurrentUser();
  }

  function logout(): void {
    token.value = "";
    user.value = null;
    localStorage.removeItem(TOKEN_KEY);
  }

  return { token, user, login, fetchCurrentUser, logout };
});
