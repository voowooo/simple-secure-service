<script setup lang="ts">
import { computed } from 'vue'
import AlertMessage from '../AlertMessage.vue'
import AppButton from '../AppButton.vue'
import VerifiedBadge from '../VerifiedBadge.vue'
import type { VerificationRequest } from '../../types/verification'

const props = withDefaults(
  defineProps<{
    request: VerificationRequest | null
    verified: boolean
    loading?: boolean
    submitting?: boolean
    error?: string
    success?: string
    onSubmit?: () => Promise<boolean>
    onCancel?: () => Promise<boolean>
  }>(),
  {
    loading: false,
    submitting: false,
    error: '',
    success: '',
  },
)

const requestedAt = computed(() => {
  const value = props.request?.created_at
  if (!value) return ''

  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''

  return date.toLocaleDateString('ru-RU', { dateStyle: 'long' })
})
</script>

<template>
  <section class="rounded-2xl bg-block p-6 shadow-sm" aria-labelledby="verification-title">
    <div class="flex items-center gap-2">
      <h2 id="verification-title" class="text-xl font-bold text-text-primary">Галочка</h2>
      <VerifiedBadge size="md" />
    </div>
    <p class="mt-1 text-sm text-secondary">
      Галочка подтверждает, что аккаунт настоящий. Заявку рассматривает администратор.
    </p>

    <p v-if="loading && !request" class="mt-4 text-sm text-secondary">
      Загружаем статус заявки…
    </p>

    <template v-else-if="verified">
      <p class="mt-4 flex items-center gap-2 text-sm font-medium text-emerald-300">
        <VerifiedBadge />
        Аккаунт подтверждён.
      </p>
    </template>

    <template v-else-if="request?.status === 'pending'">
      <p class="mt-4 text-sm text-text-primary">
        Заявка на рассмотрении{{ requestedAt ? ` с ${requestedAt}` : '' }}.
      </p>
      <p class="mt-1 text-xs text-secondary">
        Пока заявка открыта, новую отправить нельзя. Заявку можно отозвать.
      </p>
      <div class="mt-4">
        <AppButton variant="outline" :block="false" :disabled="submitting" @click="onCancel?.()">
          {{ submitting ? 'Отзываем…' : 'Отозвать заявку' }}
        </AppButton>
      </div>
    </template>

    <template v-else-if="request?.status === 'rejected'">
      <p class="mt-4 text-sm text-text-primary">Заявка отклонена.</p>
      <p class="mt-1 text-xs text-secondary">
        Можно отправить новую заявку позже.
      </p>
      <div class="mt-4">
        <AppButton :block="false" :disabled="submitting" @click="onSubmit?.()">
          {{ submitting ? 'Отправляем…' : 'Подать заявку снова' }}
        </AppButton>
      </div>
    </template>

    <template v-else-if="request?.status === 'approved'">
      <p class="mt-4 text-sm text-text-primary">Заявка одобрена.</p>
    </template>

    <template v-else>
      <div class="mt-4">
        <AppButton :block="false" :disabled="loading || submitting" @click="onSubmit?.()">
          {{ submitting ? 'Отправляем…' : 'Подать заявку на галочку' }}
        </AppButton>
      </div>
    </template>

    <AlertMessage v-if="error" variant="error" class="mt-4">
      {{ error }}
    </AlertMessage>

    <AlertMessage v-if="success" variant="success" class="mt-4">
      {{ success }}
    </AlertMessage>
  </section>
</template>
