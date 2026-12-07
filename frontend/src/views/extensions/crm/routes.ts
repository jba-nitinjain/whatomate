import type { RouteRecordRaw } from 'vue-router'

export const crmRoutes: RouteRecordRaw[] = [
  {
    path: '/pipelines',
    name: 'crm-pipelines',
    component: () => import('./PipelinesView.vue'),
    meta: { requiresAuth: true },
  },
]
