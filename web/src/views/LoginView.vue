<script setup lang="ts">
import { reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import {
  NButton,
  NForm,
  NFormItem,
  NIcon,
  NInput,
  useMessage,
  type FormInst,
  type FormRules,
} from "naive-ui";
import { LockKeyhole, ShieldCheck, UserRound } from "lucide-vue-next";
import { useAuthStore } from "../stores/auth";
import type { LoginCredentials } from "../api";

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const message = useMessage();
const formRef = ref<FormInst | null>(null);
const isLoading = ref(false);
const form = reactive<LoginCredentials>({ username: "", password: "" });
const rules: FormRules = {
  username: { required: true, message: "请输入用户名", trigger: "blur" },
  password: { required: true, message: "请输入密码", trigger: "blur" },
};

async function handleSubmit(): Promise<void> {
  if (!formRef.value || isLoading.value) return;

  form.username = form.username.trim();
  try {
    await formRef.value.validate();
  } catch {
    return;
  }

  isLoading.value = true;
  try {
    await auth.login(form);
    const redirect = route.query.redirect;
    await router.replace(typeof redirect === "string" && redirect.startsWith("/") ? redirect : "/");
  } catch (error) {
    message.error(error instanceof Error ? error.message : "登录失败");
  } finally {
    isLoading.value = false;
  }
}
</script>

<template>
  <main class="view-account">
    <div class="view-account-header" />
    <div class="view-account-background" aria-hidden="true">
      <div class="line line-1" />
      <div class="line line-2" />
      <div class="line line-3" />
      <div class="square square-1" />
      <div class="square square-2" />
      <div class="triangle" />
      <div class="wave wave-1" />
      <div class="wave wave-2" />
      <div class="wave wave-3" />
    </div>

    <section class="view-account-container" aria-labelledby="login-title">
      <div class="view-account-top">
        <div class="view-account-top-logo" aria-hidden="true">
          <span class="view-account-logo-mark">
            <ShieldCheck :size="34" stroke-width="1.8" />
          </span>
          <strong>T-Get</strong>
        </div>
        <div class="view-account-top-desc">Telegram 下载管理控制台</div>
      </div>

      <div class="view-account-form">
        <h1 id="login-title" class="view-account-title">账号登录</h1>
        <p class="login-welcome">欢迎回来，请登录管理员账号</p>
        <NForm
          ref="formRef"
          class="login-form"
          size="large"
          label-placement="left"
          :model="form"
          :rules="rules"
          @submit.prevent="handleSubmit"
        >
          <NFormItem path="username" class="username-item">
            <NInput
              v-model:value="form.username"
              class="login-input"
              placeholder="请输入用户名"
              autofocus
              :input-props="{ autocomplete: 'username', 'aria-label': '用户名' }"
            >
              <template #prefix>
                <NIcon :size="18" color="#808695">
                  <UserRound />
                </NIcon>
              </template>
            </NInput>
          </NFormItem>

          <NFormItem path="password" class="password-item">
            <NInput
              v-model:value="form.password"
              class="login-input"
              type="password"
              show-password-on="click"
              placeholder="请输入密码"
              :input-props="{ autocomplete: 'current-password', 'aria-label': '密码' }"
            >
              <template #prefix>
                <NIcon :size="18" color="#808695">
                  <LockKeyhole />
                </NIcon>
              </template>
            </NInput>
          </NFormItem>

          <NFormItem class="login-action-item">
            <NButton
              class="login-button"
              type="primary"
              size="large"
              attr-type="submit"
              block
              :loading="isLoading"
            >
              登录
            </NButton>
          </NFormItem>
        </NForm>
      </div>
    </section>
  </main>
</template>

<style scoped>
.view-account {
  position: relative;
  display: flex;
  min-height: 100vh;
  overflow: auto;
  flex-direction: column;
  background-color: #f0f2f5;
  background-image: url("../assets/images/login.svg");
  background-repeat: no-repeat;
  background-position: 50%;
  background-size: cover;
}

.view-account-header {
  height: 1px;
}

.view-account-background {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

.line,
.square,
.triangle,
.wave {
  position: absolute;
}

.line {
  height: 2px;
  background: linear-gradient(90deg, rgb(45 140 240 / 20%), rgb(0 129 255 / 4%));
}

.line-1 {
  top: 15%;
  right: 5%;
  width: 300px;
  transform: rotate(-30deg);
}

.line-2 {
  bottom: 20%;
  left: 10%;
  width: 200px;
  transform: rotate(45deg);
}

.line-3 {
  top: 40%;
  left: 5%;
  width: 150px;
  transform: rotate(-15deg);
}

.square-1 {
  top: 10%;
  left: 15%;
  width: 80px;
  height: 80px;
  background: rgb(45 140 240 / 7%);
  transform: rotate(30deg);
}

.square-2 {
  right: 10%;
  bottom: 15%;
  width: 60px;
  height: 60px;
  border: 2px solid rgb(45 140 240 / 10%);
  transform: rotate(18deg);
}

.triangle {
  right: 20%;
  bottom: 28%;
  width: 0;
  height: 0;
  border-right: 50px solid transparent;
  border-bottom: 80px solid rgb(45 140 240 / 7%);
  border-left: 50px solid transparent;
}

.wave {
  right: -5%;
  bottom: -70px;
  left: -5%;
  height: 150px;
  border-top: 2px solid rgb(45 140 240 / 12%);
  transform: rotate(-2deg);
}

.wave-2 {
  bottom: -92px;
  border-color: rgb(45 140 240 / 9%);
  transform: rotate(1deg);
}

.wave-3 {
  bottom: -112px;
  border-color: rgb(45 140 240 / 6%);
  transform: rotate(-1deg);
}

.view-account-container {
  position: relative;
  z-index: 1;
  width: min(580px, calc(100% - 80px));
  max-width: 580px;
  min-width: 460px;
  margin: 15vh auto 0;
  padding: 32px 40px 20px;
  border: 1px solid rgb(255 255 255 / 55%);
  border-radius: 8px;
  background: rgb(255 255 255 / 95%);
  box-shadow: 0 15px 35px rgb(0 0 0 / 10%);
}

.view-account-top {
  padding: 10px 0;
  text-align: center;
}

.view-account-top-logo {
  display: flex;
  margin-bottom: 8px;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: #262626;
  font-size: 26px;
}

.view-account-logo-mark {
  display: inline-flex;
  width: 48px;
  height: 48px;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: var(--app-primary);
  color: #fff;
}

.view-account-top-desc,
.login-welcome {
  color: #606266;
  font-size: 14px;
}

.view-account-title {
  position: relative;
  margin: 22px 0 0;
  color: #333;
  font-size: 22px;
  font-weight: 500;
  line-height: 30px;
  text-align: center;
}

.view-account-title::after {
  position: absolute;
  bottom: -10px;
  left: 50%;
  width: 40px;
  height: 2px;
  border-radius: 2px;
  background: var(--app-primary);
  content: "";
  transform: translateX(-50%);
}

.login-welcome {
  margin: 20px 0 30px;
  text-align: center;
}

.login-form {
  padding: 0;
}

.login-form :deep(.n-form-item-feedback-wrapper) {
  min-height: 18px;
}

.login-form :deep(.n-input) {
  border-radius: 4px;
}

.username-item,
.password-item {
  margin-bottom: 20px;
}

.login-action-item {
  margin-bottom: 0;
}

.login-button {
  height: 42px;
  margin-top: 6px;
  border-radius: 4px;
  font-size: 16px;
}
</style>
