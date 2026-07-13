<script setup lang="ts">
import { computed, nextTick, reactive, ref } from "vue";
import {
  NButton,
  NCard,
  NCheckbox,
  NDatePicker,
  NFlex,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NRadioButton,
  NRadioGroup,
  NTabPane,
  NTabs,
  useMessage,
  type FormInst,
  type FormRules,
} from "naive-ui";
import { createTask, type TaskRangeType } from "../api";

const telegramHosts = new Set(["t.me", "www.t.me", "telegram.me", "www.telegram.me"]);
const positiveInteger = /^[1-9]\d*$/;
const telegramUsername = /^[A-Za-z][A-Za-z0-9_]{0,31}$/;
const maxTelegramID = 2_147_483_647;

const message = useMessage();
const formRef = ref<FormInst | null>(null);
const isCreating = ref(false);

type TaskFormMode = "messages" | "chat" | "forward";

interface TaskForm {
  mode: TaskFormMode;
  sourceUrls: string;
  detectGroupedMedia: boolean;
  sourceUrl: string;
  rangeType: TaskRangeType;
  timeRange: [number, number] | null;
  rangeStart: number | null;
  rangeEnd: number | null;
  includeDiscussion: boolean;
  targetUrl: string;
  silent: boolean;
  dropAuthor: boolean;
  dropMediaCaptions: boolean;
}

function emptyForm(): TaskForm {
  return {
    mode: "messages",
    sourceUrls: "",
    detectGroupedMedia: false,
    sourceUrl: "",
    rangeType: "time",
    timeRange: null,
    rangeStart: null,
    rangeEnd: null,
    includeDiscussion: false,
    targetUrl: "",
    silent: false,
    dropAuthor: false,
    dropMediaCaptions: false,
  };
}

const form = reactive<TaskForm>(emptyForm());

function normalizedLinks(value: unknown): string[] {
  return [...new Set(String(value ?? "").split(/\r?\n/).map((line) => line.trim()).filter(Boolean))];
}

function isTelegramID(value: string): boolean {
  return positiveInteger.test(value) && Number(value) <= maxTelegramID;
}

function isTelegramChannelID(value: string): boolean {
  return positiveInteger.test(value) && Number.isSafeInteger(Number(value));
}

function isTelegramUsername(value: string): boolean {
  return telegramUsername.test(value) && !value.endsWith("_") && !value.includes("__");
}

function isTelegramMessageLink(raw: string): boolean {
  try {
    const url = new URL(raw);
    if (url.protocol !== "https:" || !telegramHosts.has(url.hostname.toLowerCase())) return false;
    if (url.searchParams.has("comment")) return false;

    let parts = url.pathname.split("/").filter(Boolean).map(decodeURIComponent);
    if (parts[0] === "s") parts = parts.slice(1);
    if (parts[0] === "c") {
      return (
        parts.length >= 3 &&
        parts.length <= 4 &&
        isTelegramChannelID(parts[1]) &&
        parts.slice(2).every(isTelegramID)
      );
    }
    return (
      parts.length >= 2 &&
      parts.length <= 3 &&
      isTelegramUsername(parts[0]) &&
      parts.slice(1).every(isTelegramID)
    );
  } catch {
    return false;
  }
}

function isTelegramChatLink(raw: string): boolean {
  try {
    const url = new URL(raw.trim());
    if (url.protocol !== "https:" || !telegramHosts.has(url.hostname.toLowerCase())) return false;
    if (url.searchParams.has("comment")) return false;

    let parts = url.pathname.split("/").filter(Boolean).map(decodeURIComponent);
    if (parts[0] === "s") parts = parts.slice(1);
    return parts[0] === "c"
      ? parts.length === 2 && isTelegramChannelID(parts[1])
      : parts.length === 1 && isTelegramUsername(parts[0]);
  } catch {
    return false;
  }
}

function isTelegramTarget(raw: string): boolean {
  const value = raw.trim();
  if (value.startsWith("@")) return isTelegramUsername(value.slice(1));
  return isTelegramUsername(value) || isTelegramChatLink(value);
}

const rules = computed<FormRules>(() => {
  if (form.mode === "messages" || form.mode === "forward") {
    const messageRules: FormRules = {
      sourceUrls: [
        { required: true, message: "请输入至少一条 Telegram 消息直链", trigger: "blur" },
        {
          validator: (_rule, value) => {
            const links = normalizedLinks(value);
            if (links.length === 0) return true;
            if (links.length > 100) return new Error("一次最多创建 100 条消息直链");
            if (links.some((link) => !isTelegramMessageLink(link))) {
              return new Error("每行必须是带消息 ID 的 Telegram 消息直链");
            }
            return true;
          },
          trigger: "blur",
        },
      ],
    };
    if (form.mode === "forward") {
      messageRules.targetUrl = [
        { required: true, message: "请输入转发目标", trigger: "blur" },
        {
          validator: (_rule, value) => {
            const target = String(value ?? "").trim();
            return !target || isTelegramTarget(target) || new Error("请输入目标链接或用户名");
          },
          trigger: "blur",
        },
      ];
    }
    return messageRules;
  }

  const chatRules: FormRules = {
    sourceUrl: [
      { required: true, message: "请输入目标群组或频道链接", trigger: "blur" },
      {
        validator: (_rule, value) => {
          const sourceUrl = String(value ?? "").trim();
          return (
            !sourceUrl ||
            isTelegramChatLink(sourceUrl) ||
            new Error("请输入不带消息 ID 的 Telegram 群组或频道链接")
          );
        },
        trigger: "blur",
      },
    ],
  };
  if (form.rangeType === "time") {
    chatRules.timeRange = {
      validator: (_rule, value) => {
        if (!Array.isArray(value) || value.length !== 2) {
          return new Error("请选择开始和结束时间");
        }
        const start = Math.floor(Number(value[0]) / 1000);
        const end = Math.floor(Number(value[1]) / 1000);
        if (start < 1 || end > maxTelegramID) {
          return new Error("时间范围超出 Telegram 支持范围");
        }
        return start <= end || new Error("结束时间不能早于开始时间");
      },
      trigger: ["blur", "change"],
    };
  } else {
    chatRules.rangeStart = {
      type: "integer",
      required: true,
      min: 1,
      max: maxTelegramID,
      message: "请输入有效的起始消息 ID",
      trigger: ["blur", "change"],
    };
    chatRules.rangeEnd = [
      {
        type: "integer",
        required: true,
        min: 1,
        max: maxTelegramID,
        message: "请输入有效的结束消息 ID",
        trigger: ["blur", "change"],
      },
      {
        validator: (_rule, value) =>
          Number(value) >= Number(form.rangeStart) ||
          new Error("结束消息 ID 不能小于起始消息 ID"),
        trigger: ["blur", "change"],
      },
    ];
  }
  return chatRules;
});

function handleModeChange(): void {
  void nextTick(() => formRef.value?.restoreValidation());
}

function resetForm(): void {
  Object.assign(form, emptyForm());
  formRef.value?.restoreValidation();
}

async function handleCreate(): Promise<void> {
  if (!formRef.value || isCreating.value) return;
  try {
    await formRef.value.validate();
  } catch {
    return;
  }

  isCreating.value = true;
  try {
    const created = await createTask(
      form.mode === "forward"
        ? {
            type: "forward",
            mode: "messages",
            sourceUrls: normalizedLinks(form.sourceUrls),
            targetUrl: form.targetUrl.trim(),
            detectGroupedMedia: form.detectGroupedMedia,
            silent: form.silent,
            dropAuthor: form.dropAuthor,
            dropMediaCaptions: form.dropMediaCaptions,
          }
        : form.mode === "messages"
        ? {
            type: "download",
            mode: "messages",
            sourceUrls: normalizedLinks(form.sourceUrls),
            detectGroupedMedia: form.detectGroupedMedia,
          }
        : {
            type: "download",
            mode: "chat",
            sourceUrl: form.sourceUrl.trim(),
            rangeType: form.rangeType,
            rangeStart:
              form.rangeType === "time"
                ? Math.floor((form.timeRange?.[0] ?? 0) / 1000)
                : (form.rangeStart ?? 0),
            rangeEnd:
              form.rangeType === "time"
                ? Math.floor((form.timeRange?.[1] ?? 0) / 1000)
                : (form.rangeEnd ?? 0),
            includeDiscussion: form.includeDiscussion,
          },
    );
    message.success(`已创建 ${created.length} 个任务`);
    resetForm();
  } catch (error) {
    message.error(error instanceof Error ? error.message : "任务创建失败");
  } finally {
    isCreating.value = false;
  }
}
</script>

<template>
  <div class="tasks-page">
    <NFlex vertical :size="16">
      <div class="n-layout-page-header">
        <NCard :bordered="false" title="任务中心" />
      </div>

      <NCard
        :bordered="false"
        :segmented="{ content: true }"
        size="small"
        title="新建任务"
        class="proCard"
      >
        <NForm
          ref="formRef"
          :model="form"
          :rules="rules"
          label-placement="top"
          @submit.prevent="handleCreate"
        >
          <NTabs v-model:value="form.mode" type="segment" @update:value="handleModeChange">
            <NTabPane name="messages" tab="消息直链" display-directive="if">
              <NFormItem label="Telegram 消息直链" path="sourceUrls">
                <NInput
                  v-model:value="form.sourceUrls"
                  type="textarea"
                  placeholder="每行一条消息直链，最多 100 条"
                  :autosize="{ minRows: 7, maxRows: 12 }"
                  clearable
                />
              </NFormItem>
              <NCheckbox v-model:checked="form.detectGroupedMedia">
                探测并下载完整媒体组
              </NCheckbox>
            </NTabPane>

            <NTabPane name="chat" tab="群组 / 频道" display-directive="if">
              <NFormItem label="目标群组或频道链接" path="sourceUrl">
                <NInput
                  v-model:value="form.sourceUrl"
                  placeholder="https://t.me/example_channel"
                  clearable
                />
              </NFormItem>

              <NFormItem label="下载范围">
                <NRadioGroup v-model:value="form.rangeType" @update:value="handleModeChange">
                  <NRadioButton value="time">时间范围（含首尾）</NRadioButton>
                  <NRadioButton value="message_id">消息 ID 范围（含首尾）</NRadioButton>
                </NRadioGroup>
              </NFormItem>

              <NFormItem
                v-if="form.rangeType === 'time'"
                label="开始与结束时间"
                path="timeRange"
              >
                <NDatePicker
                  v-model:value="form.timeRange"
                  type="datetimerange"
                  clearable
                  class="tasks-form__range"
                />
              </NFormItem>
              <NFlex v-else :size="16">
                <NFormItem label="起始消息 ID" path="rangeStart" class="tasks-form__id-field">
                  <NInputNumber
                    v-model:value="form.rangeStart"
                    :min="1"
                    :max="maxTelegramID"
                    :precision="0"
                    placeholder="起始 ID"
                  />
                </NFormItem>
                <NFormItem label="结束消息 ID" path="rangeEnd" class="tasks-form__id-field">
                  <NInputNumber
                    v-model:value="form.rangeEnd"
                    :min="1"
                    :max="maxTelegramID"
                    :precision="0"
                    placeholder="结束 ID"
                  />
                </NFormItem>
              </NFlex>

              <NCheckbox v-model:checked="form.includeDiscussion">
                抓取频道讨论组文件
              </NCheckbox>
            </NTabPane>

            <NTabPane name="forward" tab="文件转发" display-directive="if">
              <NFormItem label="来源消息直链" path="sourceUrls">
                <NInput
                  v-model:value="form.sourceUrls"
                  type="textarea"
                  placeholder="每行一条消息直链，最多 100 条"
                  :autosize="{ minRows: 5, maxRows: 10 }"
                  clearable
                />
              </NFormItem>
              <NFormItem label="转发目标" path="targetUrl">
                <NInput
                  v-model:value="form.targetUrl"
                  placeholder="https://t.me/example、@example 或 example"
                  clearable
                />
              </NFormItem>
              <NFlex :size="20" wrap class="tasks-form__options">
                <NCheckbox v-model:checked="form.detectGroupedMedia">
                  探测并转发完整媒体组
                </NCheckbox>
                <NCheckbox v-model:checked="form.silent">静默转发</NCheckbox>
                <NCheckbox v-model:checked="form.dropAuthor">隐藏原作者</NCheckbox>
                <NCheckbox v-model:checked="form.dropMediaCaptions">
                  移除媒体说明
                </NCheckbox>
              </NFlex>
            </NTabPane>
          </NTabs>
          <NFlex justify="end" class="tasks-form__actions">
            <NButton attr-type="submit" type="primary" :loading="isCreating">创建任务</NButton>
          </NFlex>
        </NForm>
      </NCard>
    </NFlex>
  </div>
</template>

<style scoped>
.tasks-page {
  width: 100%;
}

.tasks-form__range,
.tasks-form__id-field :deep(.n-input-number) {
  width: 100%;
}

.tasks-form__id-field {
  min-width: 0;
  flex: 1;
}

.tasks-form__actions {
  margin-top: 20px;
}

.tasks-form__options {
  min-height: 34px;
}
</style>
