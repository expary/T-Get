import { computed, ref } from "vue";

type ThemeMode = "light" | "dark";

const storageKey = "t-get-theme";
const systemTheme = window.matchMedia("(prefers-color-scheme: dark)");

function storedTheme(): ThemeMode | null {
  try {
    const value = localStorage.getItem(storageKey);
    return value === "light" || value === "dark" ? value : null;
  } catch {
    return null;
  }
}

const preferredTheme = storedTheme();
let followsSystemTheme = preferredTheme === null;
const themeMode = ref<ThemeMode>(
  preferredTheme ?? (systemTheme.matches ? "dark" : "light"),
);
const isDark = computed(() => themeMode.value === "dark");

function applyTheme(): void {
  document.documentElement.dataset.theme = themeMode.value;
  document.documentElement.style.colorScheme = themeMode.value;
}

function toggleTheme(): void {
  themeMode.value = isDark.value ? "light" : "dark";
  followsSystemTheme = false;
  applyTheme();
  try {
    localStorage.setItem(storageKey, themeMode.value);
  } catch {
    // The active theme still applies when browser storage is unavailable.
  }
}

systemTheme.addEventListener("change", (event) => {
  if (!followsSystemTheme) return;
  themeMode.value = event.matches ? "dark" : "light";
  applyTheme();
});

applyTheme();

export function useTheme() {
  return { isDark, toggleTheme };
}
