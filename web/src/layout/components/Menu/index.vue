<script setup lang="ts">
import { computed, h, type Component } from "vue";
import { useRoute, useRouter } from "vue-router";
import { NIcon, NMenu, type MenuOption } from "naive-ui";
import { LayoutDashboard, ListTodo, ScrollText, Settings } from "lucide-vue-next";

defineProps<{ collapsed: boolean; inverted?: boolean }>();

const route = useRoute();
const router = useRouter();
const selectedKey = computed(() => String(route.name ?? "dashboard"));

function renderIcon(icon: Component): () => ReturnType<typeof h> {
  return () => h(NIcon, null, { default: () => h(icon, { size: 18 }) });
}

const menus: MenuOption[] = [
  { label: "仪表盘", key: "dashboard", icon: renderIcon(LayoutDashboard) },
  { label: "下载任务", key: "tasks", icon: renderIcon(ListTodo) },
  { label: "任务日志", key: "logs", icon: renderIcon(ScrollText) },
  { label: "系统设置", key: "settings", icon: renderIcon(Settings) },
];

function clickMenuItem(key: string): void {
  void router.push({ name: key });
}
</script>

<template>
  <n-menu
    :options="menus"
    :inverted="inverted"
    :collapsed="collapsed"
    :collapsed-width="64"
    :collapsed-icon-size="20"
    :indent="24"
    :value="selectedKey"
    @update:value="clickMenuItem"
  />
</template>
