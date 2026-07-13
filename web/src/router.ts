import { createRouter, createWebHistory } from "vue-router";
import Layout from "./layout/index.vue";
import { useAuthStore } from "./stores/auth";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: "/login",
      name: "login",
      component: () => import("./views/LoginView.vue"),
      meta: { public: true },
    },
    {
      path: "/",
      component: Layout,
      meta: { title: "首页" },
      children: [
        {
          path: "",
          name: "dashboard",
          component: () => import("./views/DashboardView.vue"),
          meta: { title: "仪表盘" },
        },
        {
          path: "tasks",
          name: "tasks",
          component: () => import("./views/TasksView.vue"),
          meta: { title: "任务中心" },
        },
        {
          path: "logs",
          name: "logs",
          component: () => import("./views/LogsView.vue"),
          meta: { title: "任务日志" },
        },
        {
          path: "settings",
          name: "settings",
          component: () => import("./views/SettingsView.vue"),
          meta: { title: "系统设置" },
        },
      ],
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});

router.beforeEach(async (to) => {
  const auth = useAuthStore();

  if (to.meta.public) return auth.token && to.name === "login" ? { name: "dashboard" } : true;
  if (!auth.token) return { name: "login", query: { redirect: to.fullPath } };

  if (!auth.user) {
    try {
      await auth.fetchCurrentUser();
    } catch {
      auth.logout();
      return { name: "login", query: { redirect: to.fullPath } };
    }
  }

  return true;
});

export default router;
