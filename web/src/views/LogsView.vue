<script setup lang="ts">
import { computed, h, nextTick, onMounted, onUnmounted, ref } from "vue";
import {
  NAlert,
  NButton,
  NCard,
  NDataTable,
  NEmpty,
  NFlex,
  NIcon,
  NPagination,
  NProgress,
  NResult,
  NRadioButton,
  NRadioGroup,
  NSelect,
  NSkeleton,
  NSpin,
  NTag,
  NText,
  NTooltip,
  type DataTableColumns,
  type PaginationInfo,
} from "naive-ui";
import { useRoute } from "vue-router";
import { RefreshCw, Terminal } from "lucide-vue-next";
import {
  getTask,
  getTaskLogs,
  getTasks,
  streamTaskLogs,
  type Task,
  type TaskLog,
  type TaskStatus,
} from "../api";

type TaskLogStatus = Exclude<TaskStatus, "cancelled">;

const route = useRoute();
const tasks = ref<Task[]>([]);
const listTasks = ref<Task[]>([]);
const listTotal = ref(0);
const listPage = ref(1);
const listPageSize = ref(20);
const activeStatus = ref<TaskLogStatus>("running");
const selectedTaskId = ref<number | null>(null);
const logs = ref<TaskLog[]>([]);
const consoleRef = ref<HTMLElement>();
const isLoadingTasks = ref(true);
const isRefreshingTasks = ref(false);
const isLoadingList = ref(true);
const isLoadingLogs = ref(false);
const isStreaming = ref(false);
const tasksError = ref("");
const listError = ref("");
const logsError = ref("");
const streamError = ref("");
let activeController: AbortController | null = null;
let refreshTimer: number | undefined;
let latestListFetchId = 0;

const taskStatusMeta: Record<
  TaskStatus,
  { label: string; type: "success" | "warning" | "error" | "info" }
> = {
  pending: { label: "等待中", type: "info" },
  running: { label: "进行中", type: "warning" },
  succeeded: { label: "已成功", type: "success" },
  failed: { label: "失败", type: "error" },
  cancelled: { label: "已取消", type: "info" },
};
const taskStatusOptions: ReadonlyArray<{
  value: TaskLogStatus;
  label: string;
  empty: string;
}> = [
  { value: "running", label: "进行中", empty: "暂无进行中的任务" },
  { value: "pending", label: "等待中", empty: "暂无等待中的任务" },
  { value: "succeeded", label: "已完成", empty: "暂无已完成的任务" },
  { value: "failed", label: "错误", empty: "暂无错误任务" },
];
const visibleTasks = computed(() =>
  tasks.value.filter((task) => logStatus(task.status) === activeStatus.value),
);
const statusCounts = computed<Record<TaskLogStatus, number>>(() => {
  const counts = { running: 0, pending: 0, succeeded: 0, failed: 0 };
  for (const task of tasks.value) counts[logStatus(task.status)] += 1;
  return counts;
});
const activeStatusOption = computed(
  () =>
    taskStatusOptions.find((option) => option.value === activeStatus.value) ??
    taskStatusOptions[0],
);
function taskActionLabel(task: Task): string {
  if (task.type === "forward") return "转发";
  if (task.type === "chat_export") return "聊天导出";
  return "下载";
}

const taskOptions = computed(() =>
  visibleTasks.value.map((task) => ({
    label: `#${task.id} · ${taskActionLabel(task)} · ${task.sourceUrl}${task.targetUrl ? ` → ${task.targetUrl}` : ""}`,
    value: task.id,
  })),
);

function logStatus(status: TaskStatus): TaskLogStatus {
  return status === "cancelled" ? "failed" : status;
}

function formatDate(value: string): string {
  return new Date(value).toLocaleString("zh-CN");
}

function formatUnixDate(value: number): string {
  return new Date(value * 1000).toLocaleString("zh-CN");
}

function formatTime(value: string): string {
  return new Date(value).toLocaleTimeString("zh-CN", { hour12: false });
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / 1024 ** index).toFixed(index === 0 ? 0 : 1)} ${units[index]}`;
}

function progressStatus(status: TaskStatus): "success" | "error" | "warning" | "default" {
  if (status === "succeeded") return "success";
  if (status === "failed") return "error";
  if (status === "cancelled") return "warning";
  return "default";
}

function logLevel(log: TaskLog): string {
  return log.level.toUpperCase();
}

function targetHref(target: string): string {
  const value = target.trim();
  return value.startsWith("https://") ? value : `https://t.me/${value.replace(/^@/, "")}`;
}

const columns: DataTableColumns<Task> = [
  { title: "ID", key: "id", width: 72 },
  {
    title: "来源 / 目标",
    key: "sourceUrl",
    minWidth: 300,
    ellipsis: { tooltip: true },
    render: (row) =>
      h("div", { class: "task-source" }, [
        h("div", { class: "task-source__line" }, [
          h(
            NText,
            {
              type: "primary",
              tag: "a",
              href: row.sourceUrl,
              target: "_blank",
              rel: "noopener noreferrer",
            },
            { default: () => row.sourceUrl },
          ),
        ]),
        row.targetUrl
          ? h("div", { class: "task-source__line task-source__target" }, [
              h("span", null, "→ "),
              h(
                NText,
                {
                  depth: 3,
                  tag: "a",
                  href: targetHref(row.targetUrl),
                  target: "_blank",
                  rel: "noopener noreferrer",
                },
                { default: () => row.targetUrl },
              ),
            ])
          : null,
      ]),
  },
  {
    title: "范围",
    key: "rangeType",
    width: 160,
    render: (row) => {
      const isForward = row.type === "forward";
      const label = row.type === "chat_export"
        ? "聊天导出"
        : isForward
        ? row.detectGroupedMedia
          ? "转发 · 媒体组"
          : "文件转发"
        : row.mode === "chat"
          ? row.rangeType === "time"
            ? "时间范围"
            : "ID 范围"
          : row.detectGroupedMedia
            ? "媒体组"
            : "消息直链";
      const detail =
        row.mode !== "chat"
          ? ""
          : row.rangeType === "time"
            ? `${formatUnixDate(row.rangeStart)} 至 ${formatUnixDate(row.rangeEnd)}`
            : `消息 ${row.rangeStart} 至 ${row.rangeEnd}`;
      const tag = h(
        NTag,
        {
          size: "small",
          bordered: false,
          type: isForward ? "warning" : row.mode === "chat" ? "info" : "success",
        },
        { default: () => label },
      );
      return detail
        ? h(NTooltip, { placement: "top" }, { trigger: () => tag, default: () => detail })
        : tag;
    },
  },
  {
    title: "状态",
    key: "status",
    width: 108,
    render: (row) => {
      const meta = taskStatusMeta[row.status];
      const tag = h(
        NTag,
        { type: meta.type, size: "small", bordered: false },
        { default: () => meta.label },
      );
      return row.errorMessage
        ? h(
            NTooltip,
            { placement: "top" },
            { trigger: () => tag, default: () => row.errorMessage },
          )
        : tag;
    },
  },
  {
    title: "进度",
    key: "progress",
    width: 180,
    render: (row) =>
      h(NProgress, {
        type: "line",
        percentage: Math.min(100, Math.max(0, row.progress)),
        status: progressStatus(row.status),
        processing: row.status === "running",
      }),
  },
  {
    title: "数据量",
    key: "bytesDownloaded",
    width: 120,
    render: (row) => (row.type === "forward" ? "-" : formatBytes(row.bytesDownloaded)),
  },
  {
    title: "创建时间",
    key: "createdAt",
    width: 180,
    render: (row) => formatDate(row.createdAt),
  },
  {
    title: "操作",
    key: "actions",
    width: 92,
    fixed: "right",
    render: (row) =>
      h(
        NButton,
        { text: true, type: "primary", onClick: () => showTaskLogs(row) },
        {
          icon: () => h(NIcon, { size: 16 }, { default: () => h(Terminal) }),
          default: () => "日志",
        },
      ),
  },
];

function appendLog(log: TaskLog): void {
  if (log.id > 0 && logs.value.some((item) => item.id === log.id)) return;
  logs.value.push(log);
  void nextTick(() => {
    if (consoleRef.value) consoleRef.value.scrollTop = consoleRef.value.scrollHeight;
  });
}

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === "AbortError";
}

async function loadTaskOptions(pinnedTaskId: number | null): Promise<Task[]> {
  // ponytail: keep the picker to the newest 100; retain a selected older task separately.
  const result = await getTasks(1, 100);
  let pinnedTask = result.items.find((task) => task.id === pinnedTaskId);
  if (!pinnedTask && pinnedTaskId) {
    try {
      pinnedTask = await getTask(pinnedTaskId);
    } catch {
      pinnedTask = tasks.value.find((task) => task.id === pinnedTaskId);
    }
  }
  return pinnedTask
    ? [pinnedTask, ...result.items.filter((task) => task.id !== pinnedTaskId)]
    : result.items;
}

async function openLogs(taskId: number): Promise<void> {
  activeController?.abort();
  const controller = new AbortController();
  activeController = controller;
  logs.value = [];
  logsError.value = "";
  streamError.value = "";
  isLoadingLogs.value = true;
  isStreaming.value = false;

  try {
    const history = await getTaskLogs(taskId, controller.signal);
    if (controller.signal.aborted || activeController !== controller) return;
    logs.value = history;
  } catch (error) {
    if (!controller.signal.aborted && activeController === controller) {
      logsError.value = error instanceof Error ? error.message : "无法获取任务日志";
    }
    return;
  } finally {
    if (activeController === controller) isLoadingLogs.value = false;
  }

  if (controller.signal.aborted || activeController !== controller) return;
  isStreaming.value = true;
  const lastEventId = logs.value.reduce((max, log) => Math.max(max, log.id), 0);
  try {
    await streamTaskLogs(
      taskId,
      (log) => {
        if (activeController === controller) appendLog(log);
      },
      controller.signal,
      lastEventId,
    );
  } catch (error) {
    if (!isAbortError(error)) {
      streamError.value = error instanceof Error ? error.message : "实时日志连接失败";
    }
  } finally {
    if (activeController === controller) isStreaming.value = false;
  }
}

async function fetchTaskOptions(): Promise<void> {
  isLoadingTasks.value = true;
  tasksError.value = "";
  try {
    const requestedId = Number(route.query.taskId);
    const pinnedTaskId = Number.isSafeInteger(requestedId) && requestedId > 0 ? requestedId : null;
    tasks.value = await loadTaskOptions(pinnedTaskId);
    const requestedTask = tasks.value.find((task) => task.id === pinnedTaskId);
    const initialTask =
      requestedTask ??
      tasks.value.find((task) => task.status === "running") ??
      tasks.value.find((task) => task.status === "pending") ??
      tasks.value[0];
    activeStatus.value = initialTask ? logStatus(initialTask.status) : "running";
    selectedTaskId.value = initialTask?.id ?? null;
    if (selectedTaskId.value) void openLogs(selectedTaskId.value);
  } catch (error) {
    tasks.value = [];
    tasksError.value = error instanceof Error ? error.message : "无法获取任务列表";
  } finally {
    isLoadingTasks.value = false;
  }
}

async function refreshTaskOptions(reconnectLogs = false): Promise<void> {
  if (isLoadingTasks.value || isRefreshingTasks.value) return;
  isRefreshingTasks.value = true;
  const currentTaskId = selectedTaskId.value;
  const currentStatus = activeStatus.value;
  try {
    const nextTasks = await loadTaskOptions(currentTaskId);
    if (selectedTaskId.value !== currentTaskId || activeStatus.value !== currentStatus) return;
    tasks.value = nextTasks;
    tasksError.value = "";

    const currentTask = nextTasks.find((task) => task.id === currentTaskId);
    if (currentTask) {
      activeStatus.value = logStatus(currentTask.status);
      if (reconnectLogs && !isStreaming.value && !isLoadingLogs.value) {
        void openLogs(currentTask.id);
      }
      return;
    }

    const replacement = nextTasks.find(
      (task) => logStatus(task.status) === activeStatus.value,
    );
    if (replacement) {
      selectedTaskId.value = replacement.id;
      void openLogs(replacement.id);
    } else if (currentTaskId !== null) {
      activeController?.abort();
      activeController = null;
      selectedTaskId.value = null;
      logs.value = [];
      isStreaming.value = false;
    }
  } catch {
    // A background refresh must not replace the last usable task list.
  } finally {
    isRefreshingTasks.value = false;
  }
}

async function fetchTaskList(silent = false): Promise<void> {
  const fetchId = ++latestListFetchId;
  if (!silent) isLoadingList.value = true;
  if (!silent) listError.value = "";
  try {
    const result = await getTasks(listPage.value, listPageSize.value);
    if (fetchId !== latestListFetchId) return;
    listTasks.value = result.items;
    listTotal.value = result.total;
    listError.value = "";
  } catch (error) {
    if (fetchId !== latestListFetchId || silent) return;
    listTasks.value = [];
    listTotal.value = 0;
    listError.value = error instanceof Error ? error.message : "无法获取任务列表";
  } finally {
    if (!silent && fetchId === latestListFetchId) isLoadingList.value = false;
  }
}

function showTaskLogs(task: Task): void {
  if (!tasks.value.some((item) => item.id === task.id)) tasks.value = [task, ...tasks.value];
  activeStatus.value = logStatus(task.status);
  selectedTaskId.value = task.id;
  void openLogs(task.id);
}

function handlePageChange(nextPage: number): void {
  listPage.value = nextPage;
  void fetchTaskList();
}

function handlePageSizeChange(nextPageSize: number): void {
  listPageSize.value = nextPageSize;
  listPage.value = 1;
  void fetchTaskList();
}

function renderPaginationPrefix({ itemCount }: PaginationInfo): string {
  return `共 ${itemCount ?? 0} 项`;
}

async function refreshAll(): Promise<void> {
  await Promise.all([refreshTaskOptions(true), fetchTaskList()]);
}

function handleTaskChange(taskId: string | number | null): void {
  if (typeof taskId === "number") void openLogs(taskId);
}

function handleStatusChange(value: string | number | boolean): void {
  const status = value as TaskLogStatus;
  activeStatus.value = status;
  const task = tasks.value.find((item) => logStatus(item.status) === status);
  if (task) {
    selectedTaskId.value = task.id;
    void openLogs(task.id);
    return;
  }

  activeController?.abort();
  activeController = null;
  selectedTaskId.value = null;
  logs.value = [];
  logsError.value = "";
  streamError.value = "";
  isLoadingLogs.value = false;
  isStreaming.value = false;
}

onMounted(() => {
  void fetchTaskOptions();
  void fetchTaskList();
  refreshTimer = window.setInterval(() => {
    void refreshTaskOptions();
    if (!isLoadingList.value) void fetchTaskList(true);
  }, 5000);
});
onUnmounted(() => {
  if (refreshTimer !== undefined) window.clearInterval(refreshTimer);
  activeController?.abort();
});
</script>

<template>
  <div class="logs-page">
    <NFlex vertical :size="16">
      <div class="n-layout-page-header">
        <NCard :bordered="false" title="任务日志">
          <NText :depth="3">查看任务历史输出与实时日志</NText>
          <template #header-extra>
            <NTooltip placement="bottom">
              <template #trigger>
                <NButton
                  quaternary
                  circle
                  aria-label="刷新任务状态"
                  :loading="isLoadingTasks || isRefreshingTasks || isLoadingList || isLoadingLogs"
                  @click="refreshAll"
                >
                  <template
                    v-if="!isLoadingTasks && !isRefreshingTasks && !isLoadingList && !isLoadingLogs"
                    #icon
                  >
                    <NIcon :size="18"><RefreshCw aria-hidden="true" /></NIcon>
                  </template>
                </NButton>
              </template>
              刷新任务状态
            </NTooltip>
          </template>
        </NCard>
      </div>

      <NCard
        :bordered="false"
        :segmented="{ content: true }"
        size="small"
        title="任务列表"
        class="proCard"
      >
        <template #header-extra>
          <NTooltip placement="bottom">
            <template #trigger>
              <NButton
                quaternary
                circle
                aria-label="刷新任务列表"
                :loading="isLoadingList"
                @click="fetchTaskList()"
              >
                <template v-if="!isLoadingList" #icon>
                  <NIcon :size="18"><RefreshCw aria-hidden="true" /></NIcon>
                </template>
              </NButton>
            </template>
            刷新任务列表
          </NTooltip>
        </template>

        <NAlert
          v-if="listError"
          :title="listError"
          type="error"
          show-icon
          class="tasks-list__error"
        />
        <NDataTable
          :columns="columns"
          :data="listTasks"
          :loading="isLoadingList"
          :scroll-x="1156"
          table-layout="fixed"
        >
          <template #empty><NEmpty description="暂无任务" /></template>
        </NDataTable>

        <NPagination
          v-if="listTotal > listPageSize"
          class="tasks-list__pagination"
          :page="listPage"
          :page-size="listPageSize"
          :page-sizes="[20, 50, 100]"
          :item-count="listTotal"
          :page-slot="7"
          :prefix="renderPaginationPrefix"
          show-size-picker
          @update:page="handlePageChange"
          @update:page-size="handlePageSizeChange"
        />
      </NCard>

      <NCard
        :bordered="false"
        :segmented="{ content: true }"
        size="small"
        class="logs-panel proCard"
      >
        <template #header>
          <div class="logs-panel__title">
            <NIcon :size="18"><Terminal aria-hidden="true" /></NIcon>
            输出
          </div>
        </template>
        <template #header-extra>
          <NTag
            v-if="selectedTaskId"
            :type="isStreaming ? 'success' : 'info'"
            :bordered="false"
          >
            {{ isStreaming ? "实时连接" : "未连接" }}
          </NTag>
        </template>

        <div v-if="isLoadingTasks" class="logs-panel__skeleton">
          <NSkeleton v-for="row in 8" :key="row" text />
        </div>
        <NResult
          v-else-if="tasksError"
          status="error"
          title="任务获取失败"
          :description="tasksError"
        >
          <template #footer>
            <NButton type="primary" @click="fetchTaskOptions">重试</NButton>
          </template>
        </NResult>
        <NEmpty v-else-if="tasks.length === 0" description="暂无可查看的任务" />

        <template v-else>
          <div class="logs-panel__filters">
            <NRadioGroup
              v-model:value="activeStatus"
              name="task-log-status"
              @update:value="handleStatusChange"
            >
              <NRadioButton
                v-for="option in taskStatusOptions"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
                <span class="logs-panel__filter-count">{{ statusCounts[option.value] }}</span>
              </NRadioButton>
            </NRadioGroup>
          </div>

          <NEmpty
            v-if="visibleTasks.length === 0"
            :description="activeStatusOption.empty"
            class="logs-panel__empty"
          />

          <template v-else>
            <div class="logs-panel__toolbar">
              <NSelect
                v-model:value="selectedTaskId"
                :options="taskOptions"
                filterable
                :consistent-menu-width="false"
                placeholder="选择任务"
                class="logs-panel__select"
                @update:value="handleTaskChange"
              />
            </div>

            <NAlert
              v-if="logsError || streamError"
              :title="logsError || streamError"
              type="error"
              show-icon
              class="logs-panel__error"
            />

            <NSpin :show="isLoadingLogs" size="large">
              <div
                ref="consoleRef"
                class="logs-console"
                role="log"
                aria-live="polite"
                :aria-busy="isLoadingLogs"
              >
                <NEmpty
                  v-if="!isLoadingLogs && logs.length === 0"
                  description="该任务暂无日志"
                />
                <div
                  v-for="(log, index) in logs"
                  :key="`${log.id}-${index}`"
                  class="logs-console__line"
                  :class="`logs-console__line--${log.level}`"
                >
                  <time class="logs-console__time">{{ formatTime(log.createdAt) }}</time>
                  <span class="logs-console__level">{{ logLevel(log) }}</span>
                  <span class="logs-console__message">{{ log.message }}</span>
                </div>
              </div>
            </NSpin>
          </template>
        </template>
      </NCard>
    </NFlex>
  </div>
</template>

<style scoped>
.logs-page {
  width: 100%;
}

.tasks-list__error {
  margin-bottom: 16px;
}

.tasks-list__pagination {
  margin-top: 16px;
  justify-content: flex-end;
}

.task-source {
  min-width: 0;
}

.task-source__line {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.task-source__target {
  margin-top: 3px;
  opacity: 0.85;
}

.logs-panel__title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
}

.logs-panel__toolbar {
  display: flex;
  margin-bottom: 16px;
  align-items: center;
  gap: 16px;
}

.logs-panel__filters {
  margin-bottom: 16px;
  overflow-x: auto;
}

.logs-panel__filter-count {
  margin-left: 6px;
  opacity: 0.65;
  font-variant-numeric: tabular-nums;
}

.logs-panel__empty {
  padding: 96px 0;
}

.logs-panel__select {
  width: min(100%, 680px);
}

.logs-panel__skeleton {
  display: grid;
  gap: 16px;
}

.logs-panel__error {
  margin-bottom: 16px;
}

.logs-console {
  height: 560px;
  padding: 16px;
  overflow: auto;
  border: 1px solid #2b3038;
  border-radius: 3px;
  background: #171b22;
  color: #d7dce2;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 13px;
  line-height: 20px;
}

.logs-console__line {
  display: grid;
  grid-template-columns: 84px 56px minmax(0, 1fr);
  gap: 8px;
}

.logs-console__time {
  color: #8e98a7;
}

.logs-console__level {
  color: #75a7ff;
  font-weight: 600;
}

.logs-console__line--warn .logs-console__level {
  color: #e6a23c;
}

.logs-console__line--error .logs-console__level {
  color: #f56c6c;
}

.logs-console__line--debug .logs-console__level {
  color: #9b91c8;
}

.logs-console__message {
  min-width: 0;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
</style>
