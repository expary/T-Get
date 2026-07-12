<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, ref, type Component } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  NAvatar,
  NBreadcrumb,
  NBreadcrumbItem,
  NButton,
  NDivider,
  NDropdown,
  NIcon,
  NTooltip,
  type DropdownOption,
  useDialog,
  useMessage,
} from "naive-ui";
import {
  LogOut,
  Maximize,
  Minimize,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Settings,
  Sun,
  UserRound,
} from "lucide-vue-next";
import { useTheme } from "../../../components/Application/theme";
import { useAuthStore } from "../../../stores/auth";

defineProps<{ collapsed: boolean }>();
const emit = defineEmits<{ "update:collapsed": [value: boolean] }>();

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const dialog = useDialog();
const message = useMessage();
const { isDark, toggleTheme } = useTheme();
const isFullscreen = ref(Boolean(document.fullscreenElement));
const breadcrumbList = computed(() =>
  route.matched.filter((item) => typeof item.meta.title === "string"),
);
const username = computed(
  () => auth.user?.displayName || auth.user?.username || "管理员",
);

function renderIcon(icon: Component): () => ReturnType<typeof h> {
  return () => h(NIcon, null, { default: () => h(icon, { size: 16 }) });
}

const avatarOptions: DropdownOption[] = [
  { label: "系统设置", key: "settings", icon: renderIcon(Settings) },
  { type: "divider", key: "divider" },
  { label: "退出登录", key: "logout", icon: renderIcon(LogOut) },
];

function reloadPage(): void {
  window.location.reload();
}

async function toggleFullScreen(): Promise<void> {
  try {
    if (document.fullscreenElement) await document.exitFullscreen();
    else await document.documentElement.requestFullscreen();
  } catch {
    message.error("当前浏览器无法切换全屏");
  }
}

function avatarSelect(key: string): void {
  if (key === "settings") {
    void router.push({ name: "settings" });
    return;
  }
  if (key !== "logout") return;

  dialog.info({
    title: "退出登录",
    content: "确定退出当前管理员账号吗？",
    positiveText: "确定退出",
    negativeText: "取消",
    onPositiveClick: () => {
      auth.logout();
      message.success("已退出登录");
      void router.replace({ name: "login" });
    },
  });
}

function syncFullscreenState(): void {
  isFullscreen.value = Boolean(document.fullscreenElement);
}

onMounted(() => document.addEventListener("fullscreenchange", syncFullscreenState));
onUnmounted(() => document.removeEventListener("fullscreenchange", syncFullscreenState));
</script>

<template>
  <div class="layout-header layout-header-light">
    <div class="layout-header-left">
      <n-tooltip placement="bottom">
        <template #trigger>
          <n-button
            quaternary
            class="layout-header-trigger"
            :aria-label="collapsed ? '展开侧栏' : '收起侧栏'"
            @click="emit('update:collapsed', !collapsed)"
          >
            <template #icon>
              <n-icon>
                <panel-left-open v-if="collapsed" />
                <panel-left-close v-else />
              </n-icon>
            </template>
          </n-button>
        </template>
        {{ collapsed ? "展开侧栏" : "收起侧栏" }}
      </n-tooltip>

      <n-tooltip placement="bottom">
        <template #trigger>
          <n-button quaternary class="layout-header-trigger" aria-label="刷新页面" @click="reloadPage">
            <template #icon><n-icon><refresh-cw /></n-icon></template>
          </n-button>
        </template>
        刷新页面
      </n-tooltip>

      <n-breadcrumb>
        <n-breadcrumb-item v-for="item in breadcrumbList" :key="String(item.name)">
          {{ item.meta.title }}
        </n-breadcrumb-item>
      </n-breadcrumb>
    </div>

    <div class="layout-header-right">
      <n-tooltip placement="bottom">
        <template #trigger>
          <n-button
            quaternary
            class="layout-header-trigger"
            :aria-label="isDark ? '切换至亮色模式' : '切换至暗色模式'"
            @click="toggleTheme"
          >
            <template #icon>
              <n-icon>
                <sun v-if="isDark" />
                <moon v-else />
              </n-icon>
            </template>
          </n-button>
        </template>
        {{ isDark ? "亮色模式" : "暗色模式" }}
      </n-tooltip>

      <n-tooltip placement="bottom">
        <template #trigger>
          <n-button
            quaternary
            class="layout-header-trigger"
            :aria-label="isFullscreen ? '退出全屏' : '进入全屏'"
            @click="toggleFullScreen"
          >
            <template #icon>
              <n-icon>
                <minimize v-if="isFullscreen" />
                <maximize v-else />
              </n-icon>
            </template>
          </n-button>
        </template>
        {{ isFullscreen ? "退出全屏" : "全屏" }}
      </n-tooltip>

      <n-dropdown trigger="hover" :options="avatarOptions" @select="avatarSelect">
        <button type="button" class="avatar" aria-label="管理员菜单">
          <n-avatar round :size="30">
            <n-icon><user-round /></n-icon>
          </n-avatar>
          <n-divider vertical />
          <span class="avatar__name" :title="username">{{ username }}</span>
        </button>
      </n-dropdown>
    </div>
  </div>
</template>

<style lang="less" scoped>
.layout-header {
  display: flex;
  width: 100%;
  height: 64px;
  align-items: center;
  justify-content: space-between;
  padding: 0;
  box-shadow: 0 1px 4px rgb(0 21 41 / 8%);
  transition: all 0.2s ease-in-out;

  &-left,
  &-right,
  .avatar {
    display: flex;
    align-items: center;
  }

  &-left {
    min-width: 0;
    overflow: hidden;
  }

  &-right {
    flex: 0 0 auto;
    margin-right: 20px;
  }

  &-trigger {
    width: auto;
    height: 64px;
    margin: 0;
    padding: 0 12px;
    border-radius: 0;
  }
}

.layout-header-light {
  background: var(--app-surface);
  color: var(--app-text-secondary);
}

.avatar {
  height: 64px;
  padding: 0 8px;
  border: 0;
  background: transparent;
  color: var(--app-text-secondary);
  cursor: pointer;
  font: inherit;
  white-space: nowrap;
}

.avatar__name {
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
