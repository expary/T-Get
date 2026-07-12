<script setup lang="ts">
import { ref } from "vue";
import {
  NBackTop,
  NLayout,
  NLayoutContent,
  NLayoutHeader,
  NLayoutSider,
} from "naive-ui";
import { Logo } from "./components/Logo";
import { AsideMenu } from "./components/Menu";
import { PageHeader } from "./components/Header";
import { MainView } from "./components/Main";
import { TabsView } from "./components/TagsView";

const collapsed = ref(false);
</script>

<template>
  <n-layout class="layout" position="absolute" has-sider>
    <n-layout-sider
      collapse-mode="width"
      :collapsed="collapsed"
      :collapsed-width="64"
      :width="200"
      :native-scrollbar="false"
      inverted
      class="layout-sider"
    >
      <logo :collapsed="collapsed" />
      <aside-menu :collapsed="collapsed" inverted />
    </n-layout-sider>

    <n-layout>
      <n-layout-header position="absolute" class="layout-header-shell">
        <page-header v-model:collapsed="collapsed" />
      </n-layout-header>

      <n-layout-content class="layout-content layout-default-background">
        <div class="layout-content-main">
          <tabs-view />
          <main class="main-view">
            <main-view />
          </main>
        </div>
      </n-layout-content>
      <n-back-top :right="100" />
    </n-layout>
  </n-layout>
</template>

<style lang="less" scoped>
.layout {
  display: flex;
  flex: auto;
  flex-direction: row;

  &-default-background {
    background: #f5f7f9;
  }

  &-sider {
    min-height: 100vh;
    box-shadow: 2px 0 8px 0 rgb(29 35 41 / 5%);
    transition: all 0.2s ease-in-out;
    z-index: 13;
  }

  &-header-shell {
    z-index: 11;
  }

  &-content {
    min-height: 100vh;
  }

  &-content-main {
    position: relative;
    min-width: 0;
    margin: 0 10px 10px;
    padding-top: 64px;
  }
}

.main-view {
  min-width: 0;
  margin-top: 12px;
}
</style>
