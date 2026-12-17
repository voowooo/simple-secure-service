<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AlertMessage from '../AlertMessage.vue'
import { MAX_BIO_LENGTH, MAX_DISPLAY_NAME_LENGTH } from '../../composables/useProfile'
import type { ProfileDetailsInput } from '../../composables/useProfile'

const props = withDefaults(
  defineProps<{
    displayName: string
    bio: string
    spotifyTrackUrl: string
    saving?: boolean
    loading?: boolean
    error?: string
    success?: string
    onSave?: (input: ProfileDetailsInput) => Promise<boolean>
  }>(),
  {
    saving: false,
    loading: false,
    error: '',
    success: '',
  },
)

const nameDraft = ref(props.displayName)
const bioDraft = ref(props.bio)
const linkDraft = ref(props.spotifyTrackUrl)

const nameLength = computed(() => Array.from(nameDraft.value).length)
const bioLength = computed(() => Array.from(bioDraft.value).length)
const canSave = computed(
  () =>
    Boolean(props.onSave) &&
    !props.saving &&
    !props.loading &&
    bioLength.value <= MAX_BIO_LENGTH &&
    nameLength.value <= MAX_DISPLAY_NAME_LENGTH,
)

watch(
  () => props.displayName,
  (value) => {
    if (!props.saving) nameDraft.value = value
  },
)

watch(
  () => props.bio,
  (value) => {
    if (!props.saving) bioDraft.value = value
  },
)

watch(
  () => props.spotifyTrackUrl,
  (value) => {
    if (!props.saving) linkDraft.value = value
  },
)

async function submit() {
  if (!canSave.value || !props.onSave) return

  await props.onSave({
    displayName: nameDraft.value,
    bio: bioDraft.value,
    spotifyTrackUrl: linkDraft.value,
  })
}
</script>

<template>
  <section class="rounded-2xl bg-block p-6 shadow-sm" aria-labelledby="profile-details-title">
    <div>
      <h2 id="profile-details-title" class="text-xl font-bold text-text-primary">
        О себе
      </h2>
      <p class="mt-1 text-sm text-secondary">
        Имя, описание и ссылка на трек видны всем. Редактировать их можете только вы.
      </p>
    </div>

    <form class="mt-5 space-y-4" @submit.prevent="submit">
      <div>
        <label for="profile-name" class="text-sm font-medium text-text-primary">
          Отображаемое имя
        </label>
        <input
          id="profile-name"
          v-model="nameDraft"
          type="text"
          autocomplete="nickname"
          placeholder="Как вас показывать другим"
          :disabled="loading || saving"
          class="mt-2 w-full rounded-xl border border-white/10 bg-bg px-4 py-3 text-text-primary outline-none transition focus:border-white/30 focus:ring-2 focus:ring-white/10 disabled:cursor-not-allowed disabled:opacity-50"
        />
        <p
          class="mt-1 text-xs"
          :class="nameLength > MAX_DISPLAY_NAME_LENGTH ? 'text-red-300' : 'text-secondary'"
        >
          {{ nameLength }} / {{ MAX_DISPLAY_NAME_LENGTH }}. Имя выбираете вы — email и его часть никогда не показываются другим.
        </p>
      </div>

      <div>
        <label for="profile-bio" class="text-sm font-medium text-text-primary">
          Описание
        </label>
        <input
          id="profile-bio"
          v-model="bioDraft"
          type="text"
          autocomplete="off"
          placeholder="Пара слов о себе"
          :disabled="loading || saving"
          class="mt-2 w-full rounded-xl border border-white/10 bg-bg px-4 py-3 text-text-primary outline-none transition focus:border-white/30 focus:ring-2 focus:ring-white/10 disabled:cursor-not-allowed disabled:opacity-50"
        />
        <p
          class="mt-1 text-xs"
          :class="bioLength > MAX_BIO_LENGTH ? 'text-red-300' : 'text-secondary'"
        >
          {{ bioLength }} / {{ MAX_BIO_LENGTH }}
        </p>
      </div>

      <div>
        <label for="profile-spotify" class="text-sm font-medium text-text-primary">
          Трек в Spotify
        </label>
        <input
          id="profile-spotify"
          v-model="linkDraft"
          type="text"
          inputmode="url"
          autocomplete="off"
          placeholder="https://open.spotify.com/track/…"
          :disabled="loading || saving"
          class="mt-2 w-full rounded-xl border border-white/10 bg-bg px-4 py-3 text-text-primary outline-none transition focus:border-white/30 focus:ring-2 focus:ring-white/10 disabled:cursor-not-allowed disabled:opacity-50"
        />
        <p class="mt-1 text-xs text-secondary">
          Ссылка должна вести на один трек Spotify. Оставьте поле пустым, чтобы убрать трек.
        </p>
      </div>

      <div class="flex justify-end">
        <button
          type="submit"
          class="cursor-pointer rounded-lg bg-text-primary px-4 py-2 text-sm font-semibold text-bg transition hover:bg-white/90 disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="!canSave"
        >
          {{ saving ? 'Сохраняем…' : 'Сохранить' }}
        </button>
      </div>
    </form>

    <AlertMessage v-if="error" variant="error" class="mt-4">
      {{ error }}
    </AlertMessage>

    <AlertMessage v-if="success" variant="success" class="mt-4">
      {{ success }}
    </AlertMessage>
  </section>
</template>
