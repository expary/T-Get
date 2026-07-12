<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from "vue";
import {
  NAlert,
  NButton,
  NCard,
  NEmpty,
  NForm,
  NFormItem,
  NGrid,
  NGridItem,
  NIcon,
  NInput,
  NInputGroup,
  NInputNumber,
  NModal,
  NQrCode,
  NRadioButton,
  NRadioGroup,
  NResult,
  NSkeleton,
  NSpin,
  NTag,
  NThing,
  NTooltip,
  NTree,
  useDialog,
  useMessage,
  type FormInst,
  type FormRules,
  type TreeOption,
} from "naive-ui";
import {
  ArrowRight,
  ChevronRight,
  FolderTree,
  FolderUp,
  KeyRound,
  LogIn,
  LogOut,
  Network,
  Phone,
  RefreshCw,
  Save,
  Send,
  Settings2,
} from "lucide-vue-next";
import {
  getDirectoryListing,
  getSettings,
  getTelegramAuthStatus,
  logoutTelegramAuth,
  startTelegramQRAuth,
  startTelegramAuth,
  submitTelegramCode,
  submitTelegramPassword,
  updateGeneralSettings,
  updateTelegramAPISettings,
  type Settings,
  type DirectoryEntry,
  type DirectoryListing,
  type TelegramAuthState,
  type TelegramAuthStatus,
  type UpdateGeneralSettingsInput,
  type UpdateTelegramAPIInput,
} from "../api";

const message = useMessage();
const dialog = useDialog();
const generalFormRef = ref<FormInst | null>(null);
const apiFormRef = ref<FormInst | null>(null);
const phoneFormRef = ref<FormInst | null>(null);
const generalForm = reactive<UpdateGeneralSettingsInput>({
  downloadDir: "",
  proxyUrl: "",
  downloadConcurrency: 1,
  downloadSpeedLimit: 0,
});
const apiForm = reactive<UpdateTelegramAPIInput>({
  apiId: null,
  apiHash: "",
});
const phoneForm = reactive({ phone: "" });
const hasApiHash = ref(false);
const authStatus = ref<TelegramAuthStatus | null>(null);
const authMode = ref<"qr" | "phone">("qr");
const verificationCode = ref("");
const twoStepPassword = ref("");
const isLoading = ref(true);
const isGeneralSaving = ref(false);
const isAPISaving = ref(false);
const isAuthLoading = ref(false);
const pageError = ref("");
const authError = ref("");
const isDirectoryPickerVisible = ref(false);
const isDirectoryPickerLoading = ref(false);
const directoryListing = ref<DirectoryListing | null>(null);
const directoryPathInput = ref("");
const directoryTree = ref<DirectoryTreeOption[]>([]);
const selectedDirectoryKeys = ref<string[]>([]);
const expandedDirectoryKeys = ref<string[]>([]);
let qrPollTimer: number | undefined;
let isQrPolling = false;
let qrPollRevision = 0;
const activeSection = ref<"config" | "telegram">("config");
const settingSections = [
  { key: "config", name: "基础配置", desc: "下载、代理与 Telegram API" },
  { key: "telegram", name: "Telegram 登录", desc: "扫码、验证码与二步验证" },
] as const;
const activeSectionTitle = computed(
  () => settingSections.find((item) => item.key === activeSection.value)?.name ?? "系统设置",
);
const selectedDirectoryPath = computed(() => selectedDirectoryKeys.value[0] ?? "");
const downloadSpeedLimitMB = computed<number | null>({
  get: () => generalForm.downloadSpeedLimit / (1024 * 1024),
  set: (value) => {
    generalForm.downloadSpeedLimit = Math.round((value ?? 0) * 1024 * 1024);
  },
});

interface DirectoryTreeOption extends TreeOption {
  key: string;
  label: string;
  path: string;
  isLeaf: boolean;
  children?: DirectoryTreeOption[];
}

const authStatusMeta: Record<
  TelegramAuthState,
  { label: string; type: "success" | "warning" | "info" }
> = {
  logged_out: { label: "未登录", type: "info" },
  qr_required: { label: "等待扫码", type: "warning" },
  code_required: { label: "等待验证码", type: "warning" },
  password_required: { label: "等待二步密码", type: "warning" },
  authenticated: { label: "已登录", type: "success" },
};
const generalRules: FormRules = {
  downloadDir: { required: true, message: "请输入下载目录", trigger: "blur" },
  downloadConcurrency: {
    required: true,
    type: "number",
    min: 1,
    max: 8,
    message: "并发下载数必须在 1 到 8 之间",
    trigger: ["blur", "change"],
  },
  downloadSpeedLimit: {
    required: true,
    type: "number",
    min: 0,
    max: 1024 * 1024 * 1024,
    message: "下载限速必须在 0 到 1024 MB/s 之间",
    trigger: ["blur", "change"],
  },
  proxyUrl: {
    validator: (_rule, value) => {
      if (!value) return true;
      try {
        const url = new URL(String(value));
        if (
          ["http:", "https:", "socks5:", "socks5h:"].includes(url.protocol) &&
          url.hostname &&
          !url.username &&
          !url.password &&
          !url.search &&
          !url.hash &&
          ["", "/"].includes(url.pathname)
        ) {
          return true;
        }
      } catch {
        // Validation error is returned below.
      }
      return new Error("请输入不含账号密码的 HTTP、HTTPS、SOCKS5 或 SOCKS5H 代理地址");
    },
    trigger: "blur",
  },
};
const apiRules: FormRules = {
  apiId: {
    required: true,
    type: "number",
    message: "请输入 Telegram API ID",
    trigger: "blur",
  },
  apiHash: {
    validator: (_rule, value) =>
      hasApiHash.value || Boolean(String(value ?? "").trim()) || new Error("请输入 Telegram API Hash"),
    trigger: "blur",
  },
};
const phoneRules: FormRules = {
  phone: [
    { required: true, message: "请输入手机号", trigger: "blur" },
    {
      pattern: /^\+[1-9]\d{5,14}$/,
      message: "请输入带国家区号的手机号",
      trigger: "blur",
    },
  ],
};

async function validate(formRef: FormInst | null): Promise<boolean> {
  if (!formRef) return false;
  try {
    await formRef.validate();
    return true;
  } catch {
    return false;
  }
}

function toDirectoryOptions(entries: DirectoryEntry[]): DirectoryTreeOption[] {
  return entries.map((entry) => ({
    key: entry.path,
    label: entry.name,
    path: entry.path,
    isLeaf: false,
  }));
}

async function loadDirectoryRoot(path: string): Promise<void> {
  isDirectoryPickerLoading.value = true;
  directoryTree.value = [];
  selectedDirectoryKeys.value = [];
  expandedDirectoryKeys.value = [];
  try {
    const listing = await getDirectoryListing(path);
    const children = toDirectoryOptions(listing.directories);
    directoryListing.value = listing;
    directoryPathInput.value = listing.path;
    directoryTree.value = [
      {
        key: listing.path,
        label: listing.path,
        path: listing.path,
        isLeaf: children.length === 0,
        children,
      },
    ];
    selectedDirectoryKeys.value = [listing.path];
    expandedDirectoryKeys.value = [listing.path];
  } catch (error) {
    directoryListing.value = null;
    message.error(error instanceof Error ? error.message : "目录读取失败");
  } finally {
    isDirectoryPickerLoading.value = false;
  }
}

async function openDirectoryPicker(): Promise<void> {
  directoryPathInput.value = generalForm.downloadDir;
  isDirectoryPickerVisible.value = true;
  await loadDirectoryRoot(directoryPathInput.value);
}

async function openDirectoryPath(): Promise<void> {
  if (!directoryPathInput.value) {
    message.warning("请输入绝对目录路径");
    return;
  }
  await loadDirectoryRoot(directoryPathInput.value);
}

async function loadDirectoryChildren(node: TreeOption): Promise<unknown> {
  if (typeof node.path !== "string") return false;
  try {
    const listing = await getDirectoryListing(node.path);
    const children = toDirectoryOptions(listing.directories);
    node.children = children;
    if (children.length === 0) node.isLeaf = true;
    return true;
  } catch (error) {
    message.error(error instanceof Error ? error.message : "目录读取失败");
    return false;
  }
}

async function openParentDirectory(): Promise<void> {
  if (directoryListing.value?.parentPath) {
    await loadDirectoryRoot(directoryListing.value.parentPath);
  }
}

function selectDirectory(): void {
  if (!selectedDirectoryPath.value) return;
  generalForm.downloadDir = selectedDirectoryPath.value;
  isDirectoryPickerVisible.value = false;
}

function applyGeneralSettings(settings: Settings): void {
  generalForm.downloadDir = settings.downloadDir;
  generalForm.proxyUrl = settings.proxyUrl;
  generalForm.downloadConcurrency = settings.downloadConcurrency || 1;
  generalForm.downloadSpeedLimit = settings.downloadSpeedLimit || 0;
}

function applyTelegramAPISettings(settings: Settings): void {
  apiForm.apiId = settings.apiId;
  apiForm.apiHash = "";
  hasApiHash.value = settings.hasApiHash;
}

async function loadPage(): Promise<void> {
  isLoading.value = true;
  pageError.value = "";
  try {
    const [settings, status] = await Promise.all([getSettings(), getTelegramAuthStatus()]);
    applyGeneralSettings(settings);
    applyTelegramAPISettings(settings);
    authStatus.value = status;
    if (status.status === "qr_required") authMode.value = "qr";
    if (status.status === "code_required") authMode.value = "phone";
    phoneForm.phone = status.phone || settings.phone || "";
  } catch (error) {
    pageError.value = error instanceof Error ? error.message : "无法获取系统设置";
  } finally {
    isLoading.value = false;
  }
}

async function saveGeneralSettings(): Promise<void> {
  if (!(await validate(generalFormRef.value))) return;

  isGeneralSaving.value = true;
  try {
    const settings = await updateGeneralSettings({
      downloadDir: generalForm.downloadDir,
      proxyUrl: generalForm.proxyUrl.trim(),
      downloadConcurrency: generalForm.downloadConcurrency,
      downloadSpeedLimit: generalForm.downloadSpeedLimit,
    });
    applyGeneralSettings(settings);
    message.success("通用设置已保存");
  } catch (error) {
    message.error(error instanceof Error ? error.message : "通用设置保存失败");
  } finally {
    isGeneralSaving.value = false;
  }
}

async function saveTelegramAPI(): Promise<void> {
  if (!(await validate(apiFormRef.value))) return;

  isAPISaving.value = true;
  try {
    const settings = await updateTelegramAPISettings({
      apiId: apiForm.apiId,
      apiHash: apiForm.apiHash.trim(),
    });
    applyTelegramAPISettings(settings);
    message.success("Telegram API 已保存");
  } catch (error) {
    message.error(error instanceof Error ? error.message : "Telegram API 保存失败");
  } finally {
    isAPISaving.value = false;
  }
}

async function refreshAuthStatus(): Promise<void> {
  isAuthLoading.value = true;
  authError.value = "";
  try {
    authStatus.value = await getTelegramAuthStatus();
  } catch (error) {
    authError.value = error instanceof Error ? error.message : "无法获取 Telegram 登录状态";
  } finally {
    isAuthLoading.value = false;
  }
}

async function sendCode(): Promise<void> {
  if (!(await validate(phoneFormRef.value))) return;

  qrPollRevision += 1;
  isAuthLoading.value = true;
  authError.value = "";
  try {
    authStatus.value = await startTelegramAuth(phoneForm.phone.trim());
    message.success("验证码已发送");
  } catch (error) {
    authError.value = error instanceof Error ? error.message : "验证码发送失败";
  } finally {
    isAuthLoading.value = false;
  }
}

async function startQR(): Promise<void> {
  qrPollRevision += 1;
  isAuthLoading.value = true;
  authError.value = "";
  try {
    authStatus.value = await startTelegramQRAuth();
  } catch (error) {
    authError.value = error instanceof Error ? error.message : "二维码生成失败";
  } finally {
    isAuthLoading.value = false;
  }
}

function stopQrPolling(): void {
  if (qrPollTimer !== undefined) window.clearInterval(qrPollTimer);
  qrPollTimer = undefined;
  qrPollRevision += 1;
}

async function pollQrStatus(): Promise<void> {
  if (isQrPolling) return;
  isQrPolling = true;
  const revision = qrPollRevision;
  try {
    const status = await getTelegramAuthStatus();
    if (revision === qrPollRevision && authMode.value === "qr") authStatus.value = status;
  } catch {
    // QR polling is silent; the manual refresh action reports errors.
  } finally {
    isQrPolling = false;
  }
}

function startQrPolling(): void {
  if (qrPollTimer !== undefined) return;
  qrPollTimer = window.setInterval(() => void pollQrStatus(), 2_000);
}

function formatExpiry(value?: string): string {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : date.toLocaleTimeString("zh-CN", { hour12: false });
}

async function submitCode(): Promise<void> {
  const code = verificationCode.value.trim();
  if (!/^\d{3,8}$/.test(code)) {
    authError.value = "请输入 3-8 位验证码";
    return;
  }

  isAuthLoading.value = true;
  authError.value = "";
  try {
    authStatus.value = await submitTelegramCode(code);
    verificationCode.value = "";
    message.success("验证码已提交");
  } catch (error) {
    authError.value = error instanceof Error ? error.message : "验证码提交失败";
  } finally {
    isAuthLoading.value = false;
  }
}

async function submitPassword(): Promise<void> {
  if (!twoStepPassword.value) {
    authError.value = "请输入二步验证密码";
    return;
  }

  isAuthLoading.value = true;
  authError.value = "";
  try {
    authStatus.value = await submitTelegramPassword(twoStepPassword.value);
    twoStepPassword.value = "";
    message.success("Telegram 登录成功");
  } catch (error) {
    authError.value = error instanceof Error ? error.message : "二步密码提交失败";
  } finally {
    isAuthLoading.value = false;
  }
}

async function handleTelegramLogout(): Promise<void> {
  isAuthLoading.value = true;
  authError.value = "";
  try {
    authStatus.value = await logoutTelegramAuth();
    authMode.value = "qr";
    verificationCode.value = "";
    twoStepPassword.value = "";
    message.success("已退出 Telegram");
  } catch (error) {
    authError.value = error instanceof Error ? error.message : "Telegram 退出失败";
  } finally {
    isAuthLoading.value = false;
  }
}

function confirmTelegramLogout(): void {
  dialog.warning({
    title: "退出 Telegram",
    content: "退出后需要重新扫码或使用手机号登录，确定继续吗？",
    positiveText: "退出登录",
    negativeText: "取消",
    onPositiveClick: () => void handleTelegramLogout(),
  });
}

watch([authMode, () => authStatus.value?.status], ([mode, status]) => {
  if (mode === "qr" && status === "qr_required") startQrPolling();
  else stopQrPolling();
});
onBeforeUnmount(stopQrPolling);
void loadPage();
</script>

<template>
  <div class="settings-page">
    <NGrid v-if="isLoading" :cols="24" :x-gap="24">
      <NGridItem :span="6">
        <n-card :bordered="false" size="small" class="proCard">
          <n-skeleton text :repeat="4" />
        </n-card>
      </NGridItem>
      <NGridItem :span="18">
        <n-card :bordered="false" size="small" class="proCard">
          <n-skeleton text :repeat="8" />
        </n-card>
      </NGridItem>
    </NGrid>

    <n-card v-else-if="pageError" :bordered="false" size="small" class="proCard">
      <n-result status="error" title="设置获取失败" :description="pageError">
        <template #footer>
          <n-button type="primary" @click="loadPage">重试</n-button>
        </template>
      </n-result>
    </n-card>

    <NGrid v-else :cols="24" :x-gap="24">
      <NGridItem :span="6">
        <nav class="settings-nav" aria-label="系统设置分区">
          <div class="settings-nav__header">
            <span class="settings-nav__header-icon">
              <n-icon :size="18"><Settings2 /></n-icon>
            </span>
            <span>设置中心</span>
          </div>
          <button
            v-for="item in settingSections"
            :key="item.key"
            type="button"
            class="settings-nav__item"
            :class="{ 'is-active': activeSection === item.key }"
            :aria-current="activeSection === item.key ? 'page' : undefined"
            @click="activeSection = item.key"
          >
            <span class="settings-nav__icon">
              <n-icon :size="19">
                <Settings2 v-if="item.key === 'config'" />
                <LogIn v-else />
              </n-icon>
            </span>
            <span class="settings-nav__copy">
              <strong>{{ item.name }}</strong>
              <small>{{ item.desc }}</small>
            </span>
            <n-icon class="settings-nav__arrow" :size="16"><ChevronRight /></n-icon>
          </button>
        </nav>
      </NGridItem>

      <NGridItem :span="18">
        <n-card
          :bordered="false"
          size="small"
          class="proCard"
          :title="activeSectionTitle"
        >
          <template #header-extra>
            <div v-if="activeSection === 'telegram'" class="settings-auth__actions">
              <n-tag
                v-if="authStatus && authStatus.status !== 'authenticated'"
                :type="authStatusMeta[authStatus.status].type"
                size="small"
              >
                {{ authStatusMeta[authStatus.status].label }}
              </n-tag>
              <n-tooltip placement="bottom">
                <template #trigger>
                  <n-button
                    circle
                    quaternary
                    aria-label="刷新登录状态"
                    :disabled="isAuthLoading"
                    @click="refreshAuthStatus"
                  >
                    <template #icon>
                      <n-icon :size="17"><RefreshCw /></n-icon>
                    </template>
                  </n-button>
                </template>
                刷新登录状态
              </n-tooltip>
            </div>
          </template>

          <div v-show="activeSection === 'config'" class="settings-blocks">
            <section class="settings-block">
              <h3>通用设置</h3>
              <n-form
                ref="generalFormRef"
                :model="generalForm"
                :rules="generalRules"
                label-placement="top"
                @submit.prevent
              >
                <div class="settings-form">
                  <n-form-item label="下载目录" path="downloadDir" class="settings-form__wide">
                    <n-input v-model:value="generalForm.downloadDir" placeholder="/path/to/downloads">
                      <template #prefix>
                        <n-tooltip placement="bottom">
                          <template #trigger>
                            <n-button
                              text
                              aria-label="选择下载目录"
                              :loading="isDirectoryPickerLoading"
                              @click.stop="openDirectoryPicker"
                            >
                              <template #icon>
                                <n-icon :size="18"><FolderTree /></n-icon>
                              </template>
                            </n-button>
                          </template>
                          选择下载目录
                        </n-tooltip>
                      </template>
                    </n-input>
                  </n-form-item>
                  <n-form-item label="代理地址" path="proxyUrl" class="settings-form__wide">
                    <n-input
                      v-model:value="generalForm.proxyUrl"
                      placeholder="socks5://127.0.0.1:1080"
                      clearable
                    >
                      <template #prefix>
                        <n-icon :size="18"><Network /></n-icon>
                      </template>
                    </n-input>
                  </n-form-item>
                  <n-form-item label="同时下载任务数" path="downloadConcurrency">
                    <n-input-number
                      v-model:value="generalForm.downloadConcurrency"
                      :min="1"
                      :max="8"
                      :precision="0"
                      class="settings-form__number"
                    >
                      <template #suffix>个</template>
                    </n-input-number>
                  </n-form-item>
                  <n-form-item label="下载限速" path="downloadSpeedLimit">
                    <n-input-number
                      v-model:value="downloadSpeedLimitMB"
                      :min="0"
                      :max="1024"
                      :precision="2"
                      class="settings-form__number"
                    >
                      <template #suffix>MB/s</template>
                    </n-input-number>
                  </n-form-item>
                </div>
                <div class="settings-form__actions">
                  <n-button
                    type="primary"
                    :loading="isGeneralSaving"
                    @click="saveGeneralSettings"
                  >
                    <template #icon>
                      <n-icon><Save /></n-icon>
                    </template>
                    保存通用设置
                  </n-button>
                </div>
              </n-form>
            </section>

            <section class="settings-block">
              <h3>Telegram API</h3>
              <n-form
                ref="apiFormRef"
                :model="apiForm"
                :rules="apiRules"
                label-placement="top"
                @submit.prevent
              >
                <div class="settings-form">
                  <n-form-item label="Telegram API ID" path="apiId">
                    <n-input-number
                      v-model:value="apiForm.apiId"
                      :min="1"
                      :max="2147483647"
                      :show-button="false"
                      placeholder="API ID"
                      class="settings-form__number"
                    />
                  </n-form-item>
                  <n-form-item label="Telegram API Hash" path="apiHash">
                    <n-input
                      v-model:value="apiForm.apiHash"
                      type="password"
                      show-password-on="click"
                      autocomplete="off"
                      :placeholder="hasApiHash ? '已配置，留空保持不变' : 'API Hash'"
                    >
                      <template #prefix>
                        <n-icon :size="18"><KeyRound /></n-icon>
                      </template>
                    </n-input>
                  </n-form-item>
                </div>
                <div class="settings-form__actions">
                  <n-button type="primary" :loading="isAPISaving" @click="saveTelegramAPI">
                    <template #icon>
                      <n-icon><Save /></n-icon>
                    </template>
                    保存 Telegram API
                  </n-button>
                </div>
              </n-form>
            </section>
          </div>

          <n-spin
            v-show="activeSection === 'telegram'"
            :show="isAuthLoading"
            class="settings-auth__spin"
          >
            <n-alert
              v-if="authError"
              :title="authError"
              type="error"
              show-icon
              :bordered="false"
              class="settings-auth__error"
            />

            <n-empty v-if="!authStatus" description="暂无登录状态" />
            <n-thing v-else-if="authStatus.status === 'authenticated'">
              <template #header>
                {{ authStatus.displayName || authStatus.phone || "Telegram 账号" }}
              </template>
              <template #description>Telegram 账号已连接</template>
              <template #header-extra>
                <div class="settings-auth__actions">
                  <n-tag type="success" size="small">已登录</n-tag>
                  <n-button type="error" secondary size="small" @click="confirmTelegramLogout">
                    <template #icon>
                      <n-icon><LogOut /></n-icon>
                    </template>
                    退出登录
                  </n-button>
                </div>
              </template>
            </n-thing>
            <div v-else class="settings-auth__body">
              <n-radio-group v-model:value="authMode" name="telegram-auth-mode">
                <n-radio-button value="qr">扫码登录</n-radio-button>
                <n-radio-button value="phone">手机号登录</n-radio-button>
              </n-radio-group>

              <n-alert
                v-if="!apiForm.apiId || !hasApiHash"
                title="请先保存 Telegram API 凭据"
                type="warning"
                show-icon
                :bordered="false"
              />

              <n-form
                v-if="authStatus.status === 'password_required'"
                @submit.prevent
              >
                <n-form-item label="二步验证密码">
                  <n-input
                    v-model:value="twoStepPassword"
                    type="password"
                    show-password-on="click"
                    autocomplete="current-password"
                    placeholder="请输入二步验证密码"
                    @keyup.enter="submitPassword"
                  />
                </n-form-item>
                <n-button type="primary" @click="submitPassword">提交密码</n-button>
              </n-form>

              <div v-else-if="authMode === 'qr'" class="settings-auth__qr">
                <template v-if="authStatus.status === 'qr_required' && authStatus.qrUrl">
                  <n-qr-code :value="authStatus.qrUrl" :size="220" />
                  <span v-if="formatExpiry(authStatus.qrExpiresAt)" class="settings-auth__expiry">
                    有效期至 {{ formatExpiry(authStatus.qrExpiresAt) }}
                  </span>
                </template>
                <n-empty v-else description="尚未生成二维码" />
                <n-button
                  type="primary"
                  :disabled="!apiForm.apiId || !hasApiHash"
                  @click="startQR"
                >
                  {{ authStatus.status === "qr_required" ? "重新生成" : "生成二维码" }}
                </n-button>
              </div>

              <n-form
                v-else
                ref="phoneFormRef"
                :model="phoneForm"
                :rules="phoneRules"
                label-placement="top"
                @submit.prevent
              >
                <n-form-item label="手机号" path="phone">
                  <n-input v-model:value="phoneForm.phone" placeholder="+8613800000000">
                    <template #prefix>
                      <n-icon :size="18"><Phone /></n-icon>
                    </template>
                  </n-input>
                </n-form-item>

                <template v-if="authStatus.status === 'code_required'">
                  <n-form-item label="验证码">
                    <n-input
                      v-model:value="verificationCode"
                      :input-props="{ inputmode: 'numeric' }"
                      maxlength="8"
                      placeholder="请输入验证码"
                      @keyup.enter="submitCode"
                    />
                  </n-form-item>
                  <div class="settings-auth__code-actions">
                    <n-button type="primary" @click="submitCode">提交验证码</n-button>
                    <n-button @click="sendCode">重新发送</n-button>
                  </div>
                </template>
                <n-button
                  v-else
                  type="primary"
                  :disabled="!apiForm.apiId || !hasApiHash"
                  @click="sendCode"
                >
                  <template #icon>
                    <n-icon><Send /></n-icon>
                  </template>
                  发送验证码
                </n-button>
              </n-form>
            </div>
          </n-spin>
        </n-card>
      </NGridItem>
    </NGrid>

    <n-modal
      v-model:show="isDirectoryPickerVisible"
      preset="card"
      title="选择下载目录"
      :mask-closable="false"
      style="width: 640px"
    >
      <div class="directory-picker">
        <div class="directory-picker__toolbar">
          <n-button
            secondary
            :disabled="!directoryListing?.parentPath"
            :loading="isDirectoryPickerLoading"
            @click="openParentDirectory"
          >
            <template #icon>
              <n-icon><FolderUp /></n-icon>
            </template>
            上一级
          </n-button>
          <n-input-group class="directory-picker__address">
            <n-input
              v-model:value="directoryPathInput"
              aria-label="目录路径"
              placeholder="输入绝对目录路径"
              @keyup.enter="openDirectoryPath"
            >
              <template #prefix>
                <n-icon :size="17"><FolderTree /></n-icon>
              </template>
            </n-input>
            <n-tooltip placement="bottom">
              <template #trigger>
                <n-button
                  type="primary"
                  ghost
                  aria-label="打开目录路径"
                  :loading="isDirectoryPickerLoading"
                  @click="openDirectoryPath"
                >
                  <template #icon>
                    <n-icon><ArrowRight /></n-icon>
                  </template>
                </n-button>
              </template>
              打开目录路径
            </n-tooltip>
          </n-input-group>
        </div>
        <n-spin :show="isDirectoryPickerLoading">
          <div class="directory-picker__tree">
            <n-tree
              v-if="directoryTree.length"
              v-model:selected-keys="selectedDirectoryKeys"
              v-model:expanded-keys="expandedDirectoryKeys"
              :data="directoryTree"
              :on-load="loadDirectoryChildren"
              block-line
              show-line
              expand-on-click
            />
            <n-empty v-else-if="!isDirectoryPickerLoading" description="目录不可用" />
          </div>
        </n-spin>
      </div>
      <template #footer>
        <div class="directory-picker__actions">
          <span v-if="selectedDirectoryPath" class="directory-picker__selection">
            {{ selectedDirectoryPath }}
          </span>
          <n-button @click="isDirectoryPickerVisible = false">取消</n-button>
          <n-button type="primary" :disabled="!selectedDirectoryPath" @click="selectDirectory">
            选择此目录
          </n-button>
        </div>
      </template>
    </n-modal>
  </div>
</template>

<style scoped>
.settings-page {
  width: 100%;
}

.settings-nav {
  display: grid;
  gap: 6px;
  padding: 10px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-surface);
}

.settings-nav__header {
  display: flex;
  height: 42px;
  align-items: center;
  gap: 10px;
  padding: 0 10px 8px;
  border-bottom: 1px solid var(--app-border);
  color: var(--app-text-primary);
  font-size: 15px;
  font-weight: 600;
}

.settings-nav__header-icon,
.settings-nav__icon {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
}

.settings-nav__header-icon {
  color: var(--app-primary);
}

.settings-nav__item {
  display: grid;
  width: 100%;
  min-height: 76px;
  grid-template-columns: 36px minmax(0, 1fr) 16px;
  align-items: center;
  gap: 10px;
  padding: 10px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--app-text-primary);
  cursor: pointer;
  text-align: left;
}

.settings-nav__item:hover {
  background: var(--app-surface-muted);
}

.settings-nav__item:focus-visible {
  outline: 2px solid var(--app-primary);
  outline-offset: -2px;
}

.settings-nav__item.is-active {
  background: color-mix(in srgb, var(--app-primary) 12%, var(--app-surface));
  color: var(--app-primary);
}

.settings-nav__icon {
  width: 36px;
  height: 36px;
  border: 1px solid var(--app-border);
  border-radius: 5px;
  background: var(--app-surface);
  color: var(--app-text-secondary);
}

.settings-nav__item.is-active .settings-nav__icon {
  border-color: color-mix(in srgb, var(--app-primary) 35%, var(--app-border));
  color: var(--app-primary);
}

.settings-nav__copy {
  display: grid;
  min-width: 0;
  gap: 2px;
}

.settings-nav__copy strong {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.settings-nav__copy small {
  color: var(--app-text-secondary);
  font-size: 12px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.settings-nav__arrow {
  color: var(--app-text-secondary);
}

.settings-nav__item.is-active .settings-nav__arrow {
  color: var(--app-primary);
}

.settings-form {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 16px;
}

.settings-blocks,
.settings-auth__body,
.settings-auth__qr {
  display: grid;
}

.settings-blocks {
  gap: 24px;
}

.settings-block + .settings-block {
  padding-top: 24px;
  border-top: 1px solid var(--app-border);
}

.settings-block h3 {
  margin: 0 0 16px;
  font-size: 16px;
  line-height: 1.5;
}

.settings-form__wide {
  grid-column: 1 / -1;
}

.settings-form__number {
  width: 100%;
}

.settings-form__actions {
  display: flex;
  justify-content: flex-end;
}

.settings-auth__actions {
  display: flex;
  align-items: center;
}

.settings-auth__actions {
  gap: 8px;
}

.settings-auth__spin {
  min-height: 96px;
}

.settings-auth__error {
  margin-bottom: 16px;
}

.settings-auth__body {
  gap: 24px;
}

.settings-auth__qr {
  width: 100%;
  justify-items: center;
  gap: 12px;
}

.settings-auth__expiry {
  color: var(--app-text-secondary);
}

.settings-auth__code-actions {
  display: flex;
  gap: 8px;
}

.directory-picker {
  display: grid;
  gap: 12px;
}

.directory-picker__toolbar,
.directory-picker__actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.directory-picker__address {
  flex: 1;
  min-width: 0;
}

.directory-picker__selection {
  min-width: 0;
  margin-right: auto;
  color: var(--app-text-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.directory-picker__tree {
  min-height: 280px;
  max-height: 420px;
  padding: 8px;
  overflow: auto;
  border: 1px solid var(--app-border);
  border-radius: 4px;
}

.directory-picker__actions {
  justify-content: flex-end;
}
</style>
