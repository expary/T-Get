<script setup lang="ts">
import { useRouter } from "vue-router";
import { House, LogOut, ShieldCheck, UserRound } from "lucide-vue-next";
import { useAuthStore } from "../stores/auth";

const router = useRouter();
const auth = useAuthStore();

function logout(): void {
  auth.logout();
  void router.replace({ name: "login" });
}
</script>

<template>
  <el-container class="admin-layout">
    <el-aside width="232px" class="admin-layout__aside">
      <div class="admin-brand">
        <ShieldCheck :size="22" aria-hidden="true" />
        <div>
          <strong class="admin-brand__title">T-Get</strong>
          <span class="admin-brand__desc">管理控制台</span>
        </div>
      </div>
      <el-menu router default-active="/" class="admin-menu">
        <el-menu-item index="/">
          <House :size="18" aria-hidden="true" />
          <span>仪表盘</span>
        </el-menu-item>
      </el-menu>
    </el-aside>

    <el-container class="admin-layout__main">
      <el-header class="admin-header">
        <div class="admin-header__title">仪表盘</div>
        <el-dropdown trigger="click">
          <el-button text class="admin-user" aria-label="管理员菜单">
            <UserRound :size="18" aria-hidden="true" />
            <span>{{ auth.user?.displayName || auth.user?.username || "管理员" }}</span>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item @click="logout">
                <LogOut :size="16" aria-hidden="true" />
                退出登录
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </el-header>

      <el-main class="admin-main">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<style scoped>
.admin-layout {
  min-height: 100vh;
  background: var(--el-bg-color-page);
}

.admin-layout__aside {
  background: var(--menu-background);
  border-right: 1px solid var(--el-border-color-extra-light);
}

.admin-layout__main {
  min-width: 0;
}

.admin-brand {
  display: flex;
  height: 64px;
  padding: 0 20px;
  align-items: center;
  gap: 12px;
  color: var(--menu-active-text);
  border-bottom: 1px solid var(--menu-hover);
}

.admin-brand__title,
.admin-brand__desc {
  display: block;
}

.admin-brand__title {
  font-size: 16px;
  line-height: 22px;
}

.admin-brand__desc {
  color: var(--menu-text);
  font-size: 12px;
  line-height: 18px;
}

.admin-menu {
  border-right: 0;
  background: transparent;
  --el-menu-text-color: var(--menu-text);
  --el-menu-hover-bg-color: var(--menu-hover);
  --el-menu-active-color: var(--menu-active-text);
  --el-menu-bg-color: transparent;
}

.admin-menu .el-menu-item {
  gap: 12px;
  margin: 8px;
  border-radius: 4px;
}

.admin-menu .el-menu-item.is-active {
  background: var(--el-color-primary);
}

.admin-header {
  display: flex;
  height: 64px;
  padding: 0 24px;
  align-items: center;
  gap: 12px;
  background: var(--el-bg-color);
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.admin-header__title {
  flex: 1;
  color: var(--el-text-color-primary);
  font-size: 16px;
  font-weight: 600;
}

.admin-user {
  display: flex;
  gap: 8px;
  color: var(--el-text-color-regular);
}

.admin-main {
  padding: 24px;
}
</style>
