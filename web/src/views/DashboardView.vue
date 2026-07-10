<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { CircleAlert, RefreshCw, Server, ShieldCheck, UserRound } from "lucide-vue-next";
import { getHealth, type Health } from "../api";
import { useAuthStore } from "../stores/auth";

const auth = useAuthStore();
const health = ref<Health | null>(null);
const isLoading = ref(true);
const errorMessage = ref("");
const serverTime = computed(() =>
  health.value ? new Date(health.value.time).toLocaleString("zh-CN") : "-",
);

async function fetchHealth(): Promise<void> {
  isLoading.value = true;
  errorMessage.value = "";
  try {
    health.value = await getHealth();
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : "无法获取系统状态";
  } finally {
    isLoading.value = false;
  }
}

onMounted(fetchHealth);
</script>

<template>
  <div class="dashboard-page">
    <header class="dashboard-page__header">
      <div>
        <h1 class="dashboard-page__title">系统概览</h1>
        <p class="dashboard-page__desc">欢迎回来，{{ auth.user?.displayName || auth.user?.username }}</p>
      </div>
      <el-tooltip content="刷新状态" placement="bottom">
        <el-button circle aria-label="刷新状态" :loading="isLoading" @click="fetchHealth">
          <RefreshCw v-if="!isLoading" :size="18" />
        </el-button>
      </el-tooltip>
    </header>

    <div class="dashboard-page__grid">
      <el-card shadow="never" class="dashboard-card">
        <template #header>
          <div class="dashboard-card__header">
            <div class="dashboard-card__title">
              <Server :size="19" aria-hidden="true" />
              系统状态
            </div>
            <el-tag v-if="health" :type="health.status === 'ok' ? 'success' : 'danger'" effect="light">
              {{ health.status === "ok" ? "运行正常" : health.status }}
            </el-tag>
          </div>
        </template>

        <el-skeleton v-if="isLoading" :rows="5" animated />
        <el-result v-else-if="errorMessage" title="状态获取失败" :sub-title="errorMessage">
          <template #icon>
            <CircleAlert :size="44" color="var(--el-color-danger)" />
          </template>
          <template #extra>
            <el-button type="primary" @click="fetchHealth">重试</el-button>
          </template>
        </el-result>
        <dl v-else-if="health" class="dashboard-details">
          <div class="dashboard-details__item">
            <dt>服务名称</dt>
            <dd>{{ health.service }}</dd>
          </div>
          <div class="dashboard-details__item">
            <dt>当前版本</dt>
            <dd>{{ health.version }}</dd>
          </div>
          <div class="dashboard-details__item">
            <dt>运行环境</dt>
            <dd>{{ health.environment }}</dd>
          </div>
          <div class="dashboard-details__item">
            <dt>运行时长</dt>
            <dd>{{ health.uptimeSeconds.toLocaleString() }} 秒</dd>
          </div>
          <div class="dashboard-details__item dashboard-details__item--wide">
            <dt>服务器时间</dt>
            <dd>{{ serverTime }}</dd>
          </div>
        </dl>
      </el-card>

      <el-card shadow="never" class="dashboard-card">
        <template #header>
          <div class="dashboard-card__title">
            <UserRound :size="19" aria-hidden="true" />
            当前用户
          </div>
        </template>
        <div class="dashboard-user">
          <div class="dashboard-user__avatar" aria-hidden="true">
            <ShieldCheck :size="26" />
          </div>
          <div>
            <strong class="dashboard-user__name">
              {{ auth.user?.displayName || auth.user?.username || "-" }}
            </strong>
            <span class="dashboard-user__role">{{ auth.user?.role || "-" }}</span>
          </div>
        </div>
        <dl class="dashboard-user__details">
          <div class="dashboard-user__item">
            <dt>用户名</dt>
            <dd>{{ auth.user?.username || "-" }}</dd>
          </div>
          <div class="dashboard-user__item">
            <dt>显示名称</dt>
            <dd>{{ auth.user?.displayName || "-" }}</dd>
          </div>
          <div class="dashboard-user__item">
            <dt>角色</dt>
            <dd><el-tag type="info" effect="plain">{{ auth.user?.role || "-" }}</el-tag></dd>
          </div>
        </dl>
      </el-card>
    </div>
  </div>
</template>

<style scoped>
.dashboard-page {
  width: 100%;
  max-width: 1240px;
  margin: 0 auto;
}

.dashboard-page__header {
  display: flex;
  margin-bottom: 24px;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.dashboard-page__title {
  margin: 0;
  color: var(--el-text-color-primary);
  font-size: 24px;
  line-height: 32px;
}

.dashboard-page__desc {
  margin: 4px 0 0;
  color: var(--el-text-color-secondary);
  font-size: 14px;
}

.dashboard-page__grid {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(300px, 1fr);
  gap: 16px;
}

.dashboard-card {
  border-radius: var(--el-border-radius-base);
}

.dashboard-card__header,
.dashboard-card__title {
  display: flex;
  align-items: center;
}

.dashboard-card__header {
  justify-content: space-between;
  gap: 16px;
}

.dashboard-card__title {
  gap: 8px;
  color: var(--el-text-color-primary);
  font-weight: 600;
}

.dashboard-details {
  display: grid;
  margin: 0;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.dashboard-details__item {
  min-width: 0;
  padding: 16px 0;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.dashboard-details__item:nth-child(odd) {
  padding-right: 16px;
}

.dashboard-details__item:nth-child(even) {
  padding-left: 16px;
  border-left: 1px solid var(--el-border-color-lighter);
}

.dashboard-details__item--wide {
  grid-column: 1 / -1;
  border-bottom: 0;
}

.dashboard-details dt,
.dashboard-user__item dt {
  margin-bottom: 6px;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.dashboard-details dd,
.dashboard-user__item dd {
  margin: 0;
  overflow-wrap: anywhere;
  color: var(--el-text-color-primary);
  font-size: 15px;
  font-weight: 500;
}

.dashboard-user {
  display: flex;
  padding-bottom: 20px;
  align-items: center;
  gap: 12px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.dashboard-user__avatar {
  display: flex;
  width: 48px;
  height: 48px;
  flex: 0 0 48px;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: var(--el-color-success-light-9);
  color: var(--el-color-success);
}

.dashboard-user__name,
.dashboard-user__role {
  display: block;
}

.dashboard-user__name {
  color: var(--el-text-color-primary);
  font-size: 16px;
}

.dashboard-user__role {
  margin-top: 4px;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.dashboard-user__details {
  margin: 8px 0 0;
}

.dashboard-user__item {
  display: flex;
  padding: 12px 0;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.dashboard-user__item dt {
  margin: 0;
}

</style>
