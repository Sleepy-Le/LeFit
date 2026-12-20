import { createRouter, createWebHistory } from 'vue-router'

import AdminLayout from '@/layouts/AdminLayout.vue'
import UserLayout from '@/layouts/UserLayout.vue'
import { useAuthStore } from '@/stores/auth'
import AdminDashboardView from '@/views/admin/AdminDashboardView.vue'
import AdminEquipmentCategoriesView from '@/views/admin/AdminEquipmentCategoriesView.vue'
import AdminEquipmentEditView from '@/views/admin/AdminEquipmentEditView.vue'
import AdminEquipmentView from '@/views/admin/AdminEquipmentView.vue'
import AdminKnowledgeDetailView from '@/views/admin/AdminKnowledgeDetailView.vue'
import AdminKnowledgeView from '@/views/admin/AdminKnowledgeView.vue'
import AdminPoseRulesView from '@/views/admin/AdminPoseRulesView.vue'
import AdminUsersView from '@/views/admin/AdminUsersView.vue'
import GuestView from '@/views/auth/GuestView.vue'
import ForbiddenView from '@/views/error/ForbiddenView.vue'
import NotFoundView from '@/views/error/NotFoundView.vue'
import ChatView from '@/views/user/ChatView.vue'
import CheckinConfirmView from '@/views/user/CheckinConfirmView.vue'
import CheckinView from '@/views/user/CheckinView.vue'
import EquipmentDetailView from '@/views/user/EquipmentDetailView.vue'
import EquipmentListView from '@/views/user/EquipmentListView.vue'
import HomeView from '@/views/user/HomeView.vue'
import ProfileEditView from '@/views/user/ProfileEditView.vue'
import PoseHomeView from '@/views/user/PoseHomeView.vue'
import PoseReportView from '@/views/user/PoseReportView.vue'
import PoseSessionView from '@/views/user/PoseSessionView.vue'
import ProfileView from '@/views/user/ProfileView.vue'

import { authGuard } from './guards'

const router = createRouter({
  history: createWebHistory(),
  scrollBehavior(to, from, saved) {
    if (to.meta.guestOnly && from.meta.guestOnly) return false
    if (to.meta.guestOnly || from.meta.guestOnly) return { top: 0 }
    if (to.meta.requiresAuth && to.meta.roles?.includes('USER') && !to.hash) {
      if (to.name === 'checkin' && (to.query.section === 'food' || to.query.section === 'journal')) {
        // First render and day changes wait for CheckinView's async content.
        if (from.fullPath !== to.fullPath) return false
        const target = document.getElementById(to.query.section === 'food' ? 'food-records' : 'journal-editor')
        target?.scrollIntoView({ block: 'start' })
        return false
      }
      if (saved) return saved
      if (to.path !== from.path) return { top: 0 }
    }
    return false
  },
  routes: [
    { path: '/', name: 'guest', component: GuestView, meta: { guestOnly: true } },
    { path:'/legal/:doc?/:version?',name:'legal',component:()=>import('@/views/LegalView.vue') },
    {
      path: '/',
      component: UserLayout,
      meta: { requiresAuth: true, roles: ['USER'] },
      children: [
        { path: 'home', name: 'home', component: HomeView },
        { path: 'privacy', name: 'privacy', component: () => import('@/views/user/PrivacyView.vue') },
        { path: 'memories', name: 'memories', component: () => import('@/views/user/MemoryView.vue') },
        { path: 'cycles', name: 'cycles', component: () => import('@/views/user/CycleView.vue') },
        { path: 'workout/:id?', name: 'workout', component: () => import('@/views/user/WorkoutView.vue') },
        { path: 'chat/:sessionId?', name: 'chat', component: ChatView },
        { path: 'checkin/:date?', name: 'checkin', component: CheckinView },
        {
          path: 'checkin/confirm/:fileId',
          name: 'checkin-confirm',
          component: CheckinConfirmView,
        },
        { path: 'profile', name: 'profile', component: ProfileView },
        { path: 'profile/edit', name: 'profile-edit', component: ProfileEditView },
        { path: 'pose', name: 'pose-home', component: PoseHomeView },
        { path: 'pose/session/:id', name: 'pose-session', component: PoseSessionView },
        { path: 'pose/reports/:id', name: 'pose-report', component: PoseReportView },
        { path: 'equipment', name: 'equipment-list', component: EquipmentListView },
        { path: 'equipment/:id', name: 'equipment-detail', component: EquipmentDetailView },
      ],
    },
    {
      path: '/admin',
      component: AdminLayout,
      meta: { requiresAuth: true, roles: ['ADMIN'] },
      children: [
        { path: '', name: 'admin-dashboard', component: AdminDashboardView },
        { path: 'users', name: 'admin-users', component: AdminUsersView },
        { path: 'exercises', name: 'admin-exercises', component: () => import('@/views/admin/AdminExercises.vue') },
        { path: 'equipment', name: 'admin-equipment', component: AdminEquipmentView },
        { path: 'knowledge', name: 'admin-knowledge', component: AdminKnowledgeView },
        { path: 'pose-rules', name: 'admin-pose-rules', component: AdminPoseRulesView },
        {
          path: 'knowledge/:id',
          name: 'admin-knowledge-detail',
          component: AdminKnowledgeDetailView,
        },
        {
          path: 'equipment/categories',
          name: 'admin-equipment-categories',
          component: AdminEquipmentCategoriesView,
        },
        { path: 'equipment/new', name: 'admin-equipment-new', component: AdminEquipmentEditView },
        {
          path: 'equipment/:id/edit',
          name: 'admin-equipment-edit',
          component: AdminEquipmentEditView,
        },
      ],
    },
    { path: '/login', name: 'login', component: GuestView, meta: { guestOnly: true } },
    { path: '/register', name: 'register', component: GuestView, meta: { guestOnly: true } },
    { path: '/403', name: 'forbidden', component: ForbiddenView },
    { path: '/:pathMatch(.*)*', name: 'not-found', component: NotFoundView },
  ],
})

router.beforeEach((to) => authGuard(useAuthStore())(to))

export default router
