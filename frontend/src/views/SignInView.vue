<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import AlertMessage from '../components/AlertMessage.vue'
import AppButton from '../components/AppButton.vue'
import AuthCard from '../components/AuthCard.vue'
import FormInput from '../components/FormInput.vue'
import SupabaseConfigNotice from '../components/SupabaseConfigNotice.vue'
import { getAuthErrorMessage } from '../lib/auth-errors'
import { supabase } from '../lib/supabase'

const router = useRouter()
const route = useRoute()

const form = reactive({
  email: '',
  password: '',
})

const isSubmitting = ref(false)
const errorMessage = ref('')

const canSubmit = computed(
  () => form.email.trim().length > 0 && form.password.length > 0 && !isSubmitting.value,
)

const redirectPath = computed(() => {
  const redirect = route.query.redirect

  return typeof redirect === 'string' &&
    redirect.startsWith('/') &&
    !redirect.startsWith('//')
    ? redirect
    : null
})

async function handleSubmit() {
  errorMessage.value = ''

  const email = form.email.trim()

  if (!email.includes('@')) {
    errorMessage.value = 'Введите корректный email.'
    return
  }

  if (!form.password) {
    errorMessage.value = 'Введите пароль.'
    return
  }

  if (!supabase) {
    errorMessage.value =
      'Supabase не настроен. Добавьте VITE_SUPABASE_URL и VITE_SUPABASE_PUBLISHABLE_KEY в frontend/.env.'
    return
  }

  isSubmitting.value = true

  try {
    const { data, error } = await supabase.auth.signInWithPassword({
      email,
      password: form.password,
    })

    if (error) {
      errorMessage.value = getAuthErrorMessage(
        error.code,
        error.message,
        'Не удалось войти. Проверьте email и пароль.',
      )
      return
    }

    if (!data.session) {
      errorMessage.value = 'Не удалось войти. Попробуйте ещё раз.'
      return
    }

    await router.replace(redirectPath.value ?? { name: 'profile' })
  } catch {
    errorMessage.value = 'Не удалось связаться с Supabase. Проверьте подключение к интернету.'
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <AuthCard title="Вход" subtitle="Войдите в свой аккаунт." @submit="handleSubmit">
    <SupabaseConfigNotice />

    <FormInput
      id="signin-email"
      v-model="form.email"
      label="Email"
      type="email"
      name="email"
      autocomplete="email"
      placeholder="you@example.com"
      required
    />

    <FormInput
      id="signin-password"
      v-model="form.password"
      label="Пароль"
      type="password"
      name="password"
      autocomplete="current-password"
      placeholder="Ваш пароль"
      required
    />

    <AlertMessage v-if="errorMessage" variant="error">
      {{ errorMessage }}
    </AlertMessage>

    <AppButton type="submit" :disabled="!canSubmit">
      {{ isSubmitting ? 'Входим…' : 'Войти' }}
    </AppButton>

    <template #footer>
      <p class="text-center text-sm text-secondary">
        Нет аккаунта?
        <RouterLink
          :to="{ name: 'signup' }"
          class="font-semibold text-text-primary underline hover:no-underline"
        >
          Зарегистрироваться
        </RouterLink>
      </p>
    </template>
  </AuthCard>
</template>
