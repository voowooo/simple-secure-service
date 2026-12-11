import { createMemoryHistory, createRouter } from 'vue-router'
import HomeView from '../views/HomeView.vue'
import SignUpView from '../views/SignUpView.vue'


const routes = [
  { path: '/', component: HomeView },
  { path: '/signup', component: SignUpView },
]

export const router = createRouter({
  history: createMemoryHistory(),
  routes,
})