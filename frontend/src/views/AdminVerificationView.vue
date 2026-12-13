<script setup lang="ts">
import { onMounted, watch } from 'vue'
import { RouterLink } from 'vue-router'
import AlertMessage from '../components/AlertMessage.vue'
import AppButton from '../components/AppButton.vue'
import { useAdminVerification } from '../composables/useAdminVerification'
import { useAuth } from '../composables/useAuth'
import type { VerificationRequest } from '../types/verification'

const { isAdmin, isReady } = useAuth()
const {
  requests,
  isLoading,
  decidingId,
  errorMessage,
  successMessage,
  loadRequests,
  decide,
} = useAdminVerification()

function formatDate(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'

  return date.toLocaleString('ru-RU', {
    dateStyle: 'medium',
    timeStyle: 'short',
  })
}

function decideRequest(request: VerificationRequest, approve: boolean) {
  void decide(request.id, approve)
}

function load() {
  if (isReady.value && isAdmin.value) {
    void loadRequests()
  }
}

onMounted(load)
watch([isReady, isAdmin], load)
</script>

<template>
  <div class="mx-auto flex max-w-center-content flex-col gap-4">
    <section class="rounded-2xl bg-block p-6 shadow-sm">
      <h1 class="text-2xl font-bold text-text-primary">Заявки на галочку</h1>
      <p class="mt-1 text-sm text-secondary">
        Одобрять и отклонять заявки может только администратор. Роли хранятся
        в защищённой таблице базы и не меняются через приложение.
      </p>
    </section>

    <p v-if="!isReady" class="rounded-2xl bg-block p-6 text-sm text-secondary">
      Проверяем права…
    </p>

    <p
      v-else-if="!isAdmin"
      class="rounded-2xl bg-block p-6 text-sm text-secondary"
    >
      Раздел доступен только администраторам.
    </p>

    <template v-else>
      <AlertMessage v-if="errorMessage" variant="error">
        {{ errorMessage }}
      </AlertMessage>

      <AlertMessage v-if="successMessage" variant="success">
        {{ successMessage }}
      </AlertMessage>

      <p
        v-if="isLoading && !requests.length"
        class="rounded-2xl bg-block p-6 text-sm text-secondary"
      >
        Загружаем заявки…
      </p>

      <p
        v-else-if="!requests.length"
        class="rounded-2xl bg-block p-6 text-sm text-secondary"
      >
        Новых заявок нет.
      </p>

      <section
        v-for="request in requests"
        :key="request.id"
        class="rounded-2xl bg-block p-6 shadow-sm"
      >
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="min-w-0">
            <p class="text-sm font-semibold text-text-primary">
              Заявка на подтверждение аккаунта
            </p>
            <p class="mt-1 text-xs text-secondary">
              Отправлена {{ formatDate(request.created_at) }}
            </p>
            <RouterLink
              :to="{ name: 'user-profile', params: { id: request.user_id } }"
              class="mt-2 block break-all font-mono text-xs text-secondary underline transition hover:text-text-primary"
            >
              {{ request.user_id }}
            </RouterLink>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <AppButton
              :block="false"
              :disabled="Boolean(decidingId)"
              @click="decideRequest(request, true)"
            >
              {{ decidingId === request.id ? 'Обрабатываем…' : 'Одобрить' }}
            </AppButton>
            <AppButton
              variant="outline"
              :block="false"
              :disabled="Boolean(decidingId)"
              @click="decideRequest(request, false)"
            >
              Отклонить
            </AppButton>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>
