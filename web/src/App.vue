<script setup lang="ts">
import type { GlobalThemeOverrides } from "naive-ui";
import { dateZhCN, NConfigProvider, zhCN } from "naive-ui";
import { AppProvider } from "./components/Application";

const themeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: "#2d8cf0",
    primaryColorHover: "#57a3f3",
    primaryColorPressed: "#2b85e4",
    primaryColorSuppl: "#2d8cf0",
  },
  LoadingBar: {
    colorLoading: "#2d8cf0",
  },
};
</script>

<template>
  <n-config-provider
    :locale="zhCN"
    :date-locale="dateZhCN"
    :theme-overrides="themeOverrides"
  >
    <app-provider>
      <router-view />
    </app-provider>
  </n-config-provider>
</template>
