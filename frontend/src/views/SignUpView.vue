<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import AlertMessage from '../components/AlertMessage.vue'
import AppButton from '../components/AppButton.vue'
import AuthCard from '../components/AuthCard.vue'
import FormInput from '../components/FormInput.vue'
import SupabaseConfigNotice from '../components/SupabaseConfigNotice.vue'
import { getAuthErrorMessage } from '../lib/auth-errors'
import { supabase } from '../lib/supabase'

const router = useRouter()

const form = reactive({
  email: '',
  password: '',
  confirmPassword: '',
})

const isSubmitting = ref(false)
const errorMessage = ref('')
const successMessage = ref('')

const MIN_PASSWORD_LENGTH = 8

const canSubmit = computed(
  () =>
    form.email.trim().length > 0 &&
    form.password.length >= MIN_PASSWORD_LENGTH &&
    form.confirmPassword.length > 0 &&
    !isSubmitting.value,
)

async function handleSubmit() {
  errorMessage.value = ''
  successMessage.value = ''

  const email = form.email.trim()

  if (!email.includes('@')) {
    errorMessage.value = 'Введите корректный email.'
    return
  }

  if (form.password.length < MIN_PASSWORD_LENGTH) {
    errorMessage.value = `Пароль должен содержать минимум ${MIN_PASSWORD_LENGTH} символов.`
    return
  }

  if (!/[A-Za-z]/.test(form.password) || !/[0-9]/.test(form.password)) {
    errorMessage.value = 'Пароль должен содержать буквы и цифры.'
    return
  }

  if (form.password !== form.confirmPassword) {
    errorMessage.value = 'Пароли не совпадают.'
    return
  }

  if (!supabase) {
    errorMessage.value =
      'Supabase не настроен. Добавьте VITE_SUPABASE_URL и VITE_SUPABASE_PUBLISHABLE_KEY в frontend/.env.'
    return
  }

  isSubmitting.value = true

  try {
    const { data, error } = await supabase.auth.signUp({
      email,
      password: form.password,
      options: {
        emailRedirectTo: `${window.location.origin}/`,
      },
    })

    if (error) {
      errorMessage.value = getAuthErrorMessage(
        error.code,
        error.message,
        'Не удалось создать аккаунт. Попробуйте ещё раз.',
      )
      return
    }

    form.password = ''
    form.confirmPassword = ''
    form.email = ''

    if (data.session) {
      await router.replace({ name: 'profile' })
      return
    }

    successMessage.value = `Аккаунт создан. Мы отправили письмо на ${email} — подтвердите адрес, чтобы войти.`
  } catch {
    errorMessage.value = 'Не удалось связаться с Supabase. Проверьте подключение к интернету.'
  } finally {
    isSubmitting.value = false
  }
}
</script>

<template>
  <AuthCard title="Регистрация" subtitle="Создайте аккаунт, чтобы пользоваться сервисом." @submit="handleSubmit">
    <SupabaseConfigNotice />

    <FormInput
      id="signup-email"
      v-model="form.email"
      label="Email"
      type="email"
      name="email"
      autocomplete="email"
      placeholder="you@example.com"
      required
    />

    <FormInput
      id="signup-password"
      v-model="form.password"
      label="Пароль"
      type="password"
      name="password"
      autocomplete="new-password"
      placeholder="Минимум 8 символов, буквы и цифры"
      :minlength="MIN_PASSWORD_LENGTH"
      required
    />

    <FormInput
      id="signup-password-confirm"
      v-model="form.confirmPassword"
      label="Повторите пароль"
      type="password"
      name="password-confirm"
      autocomplete="new-password"
      placeholder="Ещё раз пароль"
      :minlength="MIN_PASSWORD_LENGTH"
      required
    />

    <AlertMessage v-if="errorMessage" variant="error">
      {{ errorMessage }}
    </AlertMessage>

    <AlertMessage v-if="successMessage" variant="success">
      {{ successMessage }}
    </AlertMessage>

    <AppButton type="submit" :disabled="!canSubmit">
      {{ isSubmitting ? 'Создаём аккаунт…' : 'Зарегистрироваться' }}
    </AppButton>

    <template #footer>
      <p class="text-center text-sm text-secondary">
        Уже есть аккаунт?
        <RouterLink
          :to="{ name: 'login' }"
          class="font-semibold text-text-primary underline hover:no-underline"
        >
          Войти
        </RouterLink>
      </p>
    </template>
  </AuthCard>
</template>
