<script setup lang="ts">
import { ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { NTab, NTabs } from "naive-ui";

interface TabItem {
  path: string;
  title: string;
}

const route = useRoute();
const router = useRouter();
const tabs = ref<TabItem[]>([{ path: "/", title: "仪表盘" }]);

watch(
  () => route.fullPath,
  (path) => {
    if (route.name === "login") return;
    const title = typeof route.meta.title === "string" ? route.meta.title : "管理页";
    if (!tabs.value.some((item) => item.path === path)) tabs.value.push({ path, title });
  },
  { immediate: true },
);

function changeTab(path: string | number): void {
  void router.push(String(path));
}

function closeTab(path: string | number): void {
  const target = String(path);
  if (target === "/") return;
  const index = tabs.value.findIndex((item) => item.path === target);
  if (index < 0) return;

  tabs.value.splice(index, 1);
  if (route.fullPath === target) {
    const next = tabs.value[Math.max(0, index - 1)] ?? tabs.value[0];
    void router.push(next.path);
  }
}
</script>

<template>
  <div class="tabs-view tabs-view-default-background">
    <n-tabs
      type="card"
      size="small"
      closable
      :value="route.fullPath"
      :tabs-padding="10"
      @update:value="changeTab"
      @close="closeTab"
    >
      <n-tab
        v-for="item in tabs"
        :key="item.path"
        :name="item.path"
        :tab="item.title"
        :closable="item.path !== '/'"
      />
    </n-tabs>
  </div>
</template>

<style lang="less" scoped>
.tabs-view {
  position: sticky;
  top: 64px;
  z-index: 10;
  height: 44px;
  padding-top: 6px;
  box-shadow: 0 1px 4px rgb(0 21 41 / 6%);
}

.tabs-view-default-background {
  background: #f5f7f9;
}
</style>
