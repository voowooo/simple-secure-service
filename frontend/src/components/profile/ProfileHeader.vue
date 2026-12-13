<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '../AppButton.vue'
import VerifiedBadge from '../VerifiedBadge.vue'

const props = withDefaults(
  defineProps<{
    displayName: string
    email?: string
    userId: string
    memberSince: string
    initials: string
    avatar?: string
    bio?: string
    spotifyTrackUrl?: string
    verified?: boolean
    isSigningOut?: boolean
    isOwner?: boolean
  }>(),
  {
    email: '',
    avatar: '',
    bio: '',
    spotifyTrackUrl: '',
    verified: false,
    isSigningOut: false,
    isOwner: false,
  },
)

defineEmits<{
  signOut: []
}>()

const spotifyEmbedUrl = computed(() => {
  const match = props.spotifyTrackUrl.match(
    /^https:\/\/open\.spotify\.com\/track\/([0-9A-Za-z]{22})(?:\?si=[0-9A-Za-z]{1,64})?$/,
  )

  return match
    ? `https://open.spotify.com/embed/track/${match[1]}?utm_source=generator`
    : ''
})
</script>

<template>
  <section class="rounded-2xl bg-block p-6 shadow-sm">
    <div class="flex flex-wrap flex-col items-start justify-between gap-4">
      <div class="flex flex-col w-full min-w-0 items-start gap-4">
        <div class="flex w-full min-w-0 items-start gap-4">
          <div class="flex size-14 shrink-0 items-center justify-center rounded-full bg-bg text-text-primary"
            :class="avatar ? 'text-3xl leading-none' : 'text-xl font-bold'" aria-hidden="true">
            {{ avatar || initials }}
          </div>

          <div class="flex w-full min-w-0 flex-col">
            <div class="flex min-w-0 items-center gap-2">
              <h1 class="truncate text-2xl font-bold text-text-primary">{{ displayName }}</h1>
              <VerifiedBadge v-if="verified" size="md" />
            </div>
            <p v-if="isOwner && email" class="mt-1 break-all text-sm text-secondary">{{ email }}</p>
            <p class="mt-2 text-xs text-secondary">На сайте с {{ memberSince }}</p>

            <p v-if="bio" class="mt-4 max-w-prose whitespace-pre-line break-words text-sm text-text-primary">
              {{ bio }}
            </p>
          </div>
        </div>
        <iframe v-if="spotifyEmbedUrl" :src="spotifyEmbedUrl" title="Плеер Spotify" class="mt-4 w-full" height="80"
          frameborder="0" style="border-radius: 12px"
          allow="autoplay; clipboard-write; encrypted-media; fullscreen; picture-in-picture" loading="lazy" />
      </div>

      <div v-if="isOwner" class="flex flex-wrap items-center gap-2">
        <AppButton variant="outline" :block="false" :to="{ name: 'user-profile', params: { id: userId } }">
          Публичный профиль
        </AppButton>
        <AppButton variant="outline" :block="false" :disabled="isSigningOut" @click="$emit('signOut')">
          {{ isSigningOut ? 'Выходим…' : 'Выйти' }}
        </AppButton>
      </div>
    </div>

    <dl v-if="isOwner" class="mt-6 grid gap-3 text-sm sm:grid-cols-2">
      <div class="rounded-xl bg-bg p-4">
        <dt class="text-secondary">ID пользователя</dt>
        <dd class="mt-1 break-all font-mono text-xs text-text-primary">{{ userId }}</dd>
      </div>
      <div class="rounded-xl bg-bg p-4">
        <dt class="text-secondary">Email</dt>
        <dd class="mt-1 break-all font-medium text-text-primary">{{ email }}</dd>
      </div>
    </dl>
  </section>
</template>
