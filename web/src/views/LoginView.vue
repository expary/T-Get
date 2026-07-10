<script setup lang="ts">
import { reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import type { FormInstance, FormRules } from "element-plus";
import { ElMessage } from "element-plus";
import { LockKeyhole, LogIn, ShieldCheck, UserRound } from "lucide-vue-next";
import { useAuthStore } from "../stores/auth";
import type { LoginCredentials } from "../api";

const route = useRoute();
const router = useRouter();
const auth = useAuthStore();
const formRef = ref<FormInstance>();
const isLoading = ref(false);
const form = reactive<LoginCredentials>({ username: "", password: "" });
const rules: FormRules<LoginCredentials> = {
  username: [{ required: true, message: "请输入用户名", trigger: "blur" }],
  password: [{ required: true, message: "请输入密码", trigger: "blur" }],
};

async function handleSubmit(): Promise<void> {
  if (!(await formRef.value?.validate().catch(() => false))) return;

  isLoading.value = true;
  try {
    await auth.login(form);
    const redirect = route.query.redirect;
    await router.replace(typeof redirect === "string" && redirect.startsWith("/") ? redirect : "/");
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : "登录失败");
  } finally {
    isLoading.value = false;
  }
}
</script>

<template>
  <main class="login-view">
    <section class="login-view__identity" aria-label="T-Get 管理控制台">
      <div class="login-brand">
        <ShieldCheck :size="34" stroke-width="1.7" aria-hidden="true" />
        <div>
          <strong class="login-brand__title">T-Get</strong>
          <span class="login-brand__desc">管理控制台</span>
        </div>
      </div>
      <div class="login-view__identity-footer">安全、清晰、专注</div>
    </section>

    <section class="login-view__form-panel">
      <div class="login-form">
        <header class="login-form__header">
          <h1 class="login-form__title">管理员登录</h1>
        </header>
        <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent>
          <el-form-item label="用户名" prop="username">
            <el-input
              v-model.trim="form.username"
              size="large"
              autocomplete="username"
              placeholder="请输入用户名"
              :prefix-icon="UserRound"
              @keyup.enter="handleSubmit"
            />
          </el-form-item>
          <el-form-item label="密码" prop="password">
            <el-input
              v-model="form.password"
              size="large"
              type="password"
              autocomplete="current-password"
              placeholder="请输入密码"
              show-password
              :prefix-icon="LockKeyhole"
              @keyup.enter="handleSubmit"
            />
          </el-form-item>
          <el-button
            class="login-form__action"
            type="primary"
            size="large"
            native-type="submit"
            :loading="isLoading"
            @click="handleSubmit"
          >
            <LogIn v-if="!isLoading" :size="18" aria-hidden="true" />
            登录
          </el-button>
        </el-form>
      </div>
    </section>
  </main>
</template>

<style scoped>
.login-view {
  display: grid;
  min-height: 100vh;
  grid-template-columns: minmax(300px, 38%) 1fr;
  background: var(--el-bg-color);
}

.login-view__identity {
  display: flex;
  padding: 48px;
  flex-direction: column;
  justify-content: space-between;
  background: var(--menu-background);
  color: var(--menu-active-text);
}

.login-brand {
  display: flex;
  align-items: center;
  gap: 16px;
}

.login-brand__title,
.login-brand__desc {
  display: block;
}

.login-brand__title {
  font-size: 26px;
  line-height: 32px;
}

.login-brand__desc,
.login-view__identity-footer {
  color: var(--menu-text);
  font-size: 14px;
}

.login-view__form-panel {
  display: flex;
  padding: 40px;
  align-items: center;
  justify-content: center;
}

.login-form {
  width: min(100%, 400px);
}

.login-form__header {
  margin-bottom: 32px;
}

.login-form__title {
  margin: 0;
  color: var(--el-text-color-primary);
  font-size: 28px;
  line-height: 36px;
}

.login-form__action {
  width: 100%;
  margin-top: 8px;
}
</style>
