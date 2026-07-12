<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue";
import {
  NButton,
  NCard,
  NEmpty,
  NGrid,
  NGridItem,
  NIcon,
  NResult,
  NSkeleton,
  NTag,
} from "naive-ui";
import { CircleCheck, CircleX, Gauge, ListChecks } from "lucide-vue-next";
import { getDashboardSummary, type DashboardSummary } from "../api";

const summary = ref<DashboardSummary | null>(null);
const isLoading = ref(true);
const errorMessage = ref("");
let refreshTimer: number | undefined;

function formatSpeed(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B/s";
  const units = ["B/s", "KB/s", "MB/s", "GB/s"];
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / 1024 ** index).toFixed(index === 0 ? 0 : 1)} ${units[index]}`;
}

async function fetchSummary(silent = false): Promise<void> {
  if (!silent) isLoading.value = true;
  if (!silent) errorMessage.value = "";
  try {
    summary.value = await getDashboardSummary();
    errorMessage.value = "";
  } catch (error) {
    if (!silent) {
      errorMessage.value = error instanceof Error ? error.message : "无法获取任务概览";
    }
  } finally {
    if (!silent) isLoading.value = false;
  }
}

onMounted(() => {
  void fetchSummary();
  refreshTimer = window.setInterval(() => {
    if (!isLoading.value) void fetchSummary(true);
  }, 5000);
});
onUnmounted(() => {
  if (refreshTimer !== undefined) window.clearInterval(refreshTimer);
});
</script>

<template>
  <div class="console">
    <NGrid
      v-if="isLoading"
      cols="2 960:4"
      responsive="self"
      :x-gap="12"
      :y-gap="8"
    >
      <NGridItem v-for="title in ['任务总数', '当前下载速度', '成功任务', '失败任务']" :key="title">
        <NCard
          :title="title"
          size="small"
          :bordered="false"
          :segmented="{ content: true, footer: true }"
        >
          <NSkeleton height="36px" width="58%" />
          <template #footer>
            <NSkeleton text width="46%" />
          </template>
        </NCard>
      </NGridItem>
    </NGrid>

    <NCard v-else-if="errorMessage" :bordered="false" size="small" class="proCard">
      <NResult status="error" title="概览获取失败" :description="errorMessage">
        <template #footer>
          <NButton type="primary" @click="fetchSummary()">重试</NButton>
        </template>
      </NResult>
    </NCard>

    <NGrid
      v-else-if="summary"
      cols="2 960:4"
      responsive="self"
      :x-gap="12"
      :y-gap="8"
    >
      <NGridItem>
        <NCard
          title="任务总数"
          size="small"
          :bordered="false"
          :segmented="{ content: true, footer: true }"
        >
          <template #header-extra>
            <NTag type="info" size="small">{{ summary.runningTasks }} 运行中</NTag>
          </template>
          <div class="console-stat console-stat--primary">
            <NIcon :size="28"><ListChecks aria-hidden="true" /></NIcon>
            <strong>{{ summary.totalTasks.toLocaleString() }}</strong>
          </div>
          <template #footer>
            <span class="console-stat__desc">全部下载与导出任务</span>
          </template>
        </NCard>
      </NGridItem>

      <NGridItem>
        <NCard
          title="当前下载速度"
          size="small"
          :bordered="false"
          :segmented="{ content: true, footer: true }"
        >
          <template #header-extra>
            <NTag type="warning" size="small">实时</NTag>
          </template>
          <div class="console-stat console-stat--speed">
            <NIcon :size="28"><Gauge aria-hidden="true" /></NIcon>
            <strong>{{ formatSpeed(summary.downloadSpeedBytes) }}</strong>
          </div>
          <template #footer>
            <span class="console-stat__desc">所有运行任务合计</span>
          </template>
        </NCard>
      </NGridItem>

      <NGridItem>
        <NCard
          title="成功任务"
          size="small"
          :bordered="false"
          :segmented="{ content: true, footer: true }"
        >
          <template #header-extra>
            <NTag type="success" size="small">已完成</NTag>
          </template>
          <div class="console-stat console-stat--success">
            <NIcon :size="28"><CircleCheck aria-hidden="true" /></NIcon>
            <strong>{{ summary.successTasks.toLocaleString() }}</strong>
          </div>
          <template #footer>
            <span class="console-stat__desc">已完成下载</span>
          </template>
        </NCard>
      </NGridItem>

      <NGridItem>
        <NCard
          title="失败任务"
          size="small"
          :bordered="false"
          :segmented="{ content: true, footer: true }"
        >
          <template #header-extra>
            <NTag type="error" size="small">异常</NTag>
          </template>
          <div class="console-stat console-stat--error">
            <NIcon :size="28"><CircleX aria-hidden="true" /></NIcon>
            <strong>{{ summary.failedTasks.toLocaleString() }}</strong>
          </div>
          <template #footer>
            <span class="console-stat__desc">需要检查任务日志</span>
          </template>
        </NCard>
      </NGridItem>
    </NGrid>

    <NCard v-else :bordered="false" size="small" class="proCard">
      <NEmpty description="暂无任务概览" />
    </NCard>
  </div>
</template>

<style scoped>
.console {
  width: 100%;
}

.console-stat {
  display: flex;
  min-height: 68px;
  padding: 8px 4px;
  align-items: center;
  gap: 16px;
}

.console-stat strong {
  min-width: 0;
  overflow-wrap: anywhere;
  color: #262626;
  font-size: 28px;
  font-weight: 500;
  line-height: 36px;
}

.console-stat--primary .n-icon {
  color: #69c0ff;
}

.console-stat--speed .n-icon {
  color: #ffd666;
}

.console-stat--success .n-icon {
  color: #5cdbd3;
}

.console-stat--error .n-icon {
  color: #ff9c6e;
}

.console-stat__desc {
  color: #8c8c8c;
  font-size: 13px;
}
</style>
