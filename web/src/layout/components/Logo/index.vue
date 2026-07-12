<script setup lang="ts">
import { NIcon } from "naive-ui";
import { ShieldCheck } from "lucide-vue-next";
import { websiteConfig } from "../../../config/website.config";

defineProps<{ collapsed: boolean }>();
</script>

<template>
  <div class="logo">
    <n-icon :size="30" color="#fff" aria-hidden="true">
      <shield-check />
    </n-icon>
    <h2 v-show="!collapsed" class="title">{{ websiteConfig.title }}</h2>
  </div>
</template>

<style lang="less" scoped>
.logo {
  display: flex;
  height: 64px;
  align-items: center;
  justify-content: center;
  gap: 10px;
  overflow: hidden;
  color: #fff;
  line-height: 64px;
  white-space: nowrap;
}

.title {
  margin: 0;
  font-size: 18px;
  line-height: 1;
}
</style>
