<script setup lang="ts">
import AlertMessage from '../AlertMessage.vue'

const props = withDefaults(
  defineProps<{
    currentAvatar: string
    avatars: string[]
    loading?: boolean
    saving?: boolean
    error?: string
    success?: string
    onSave?: (avatar: string) => Promise<boolean>
  }>(),
  {
    loading: false,
    saving: false,
    error: '',
    success: '',
  },
)

async function selectAvatar(avatar: string) {
  if (!props.onSave || props.saving) return

  await props.onSave(avatar)
}
</script>

<template>
  <section class="rounded-2xl bg-block p-6 shadow-sm" aria-labelledby="avatar-picker-title">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div>
        <h2 id="avatar-picker-title" class="text-xl font-bold text-text-primary">Аватар</h2>
        <p class="mt-1 text-sm text-secondary">
          Выберите один из доступных эмодзи. Список вариантов задаёт сервер.
        </p>
      </div>

      <div
        class="flex size-16 shrink-0 items-center justify-center rounded-full bg-bg text-4xl leading-none"
        aria-hidden="true"
      >
        {{ currentAvatar }}
      </div>
    </div>

    <p v-if="loading" class="mt-4 text-sm text-secondary">Загружаем аватар…</p>

    <p v-else-if="avatars.length === 0" class="mt-4 text-sm text-secondary">
      Список аватаров временно недоступен.
    </p>

    <div v-else class="mt-5 grid grid-cols-8 gap-2 sm:grid-cols-12">
      <button
        v-for="avatar in avatars"
        :key="avatar"
        type="button"
        :aria-label="`Выбрать аватар ${avatar}`"
        :aria-pressed="avatar === currentAvatar"
        :disabled="saving || !onSave"
        class="flex aspect-square cursor-pointer items-center justify-center rounded-xl bg-bg text-2xl leading-none transition hover:bg-white/10 disabled:cursor-not-allowed disabled:opacity-50"
        :class="
          avatar === currentAvatar
            ? 'ring-2 ring-text-primary'
            : 'ring-1 ring-white/10'
        "
        @click="selectAvatar(avatar)"
      >
        {{ avatar }}
      </button>
    </div>

    <AlertMessage v-if="error" variant="error" class="mt-4">
      {{ error }}
    </AlertMessage>

    <AlertMessage v-if="success" variant="success" class="mt-4">
      {{ success }}
    </AlertMessage>
  </section>
</template>
