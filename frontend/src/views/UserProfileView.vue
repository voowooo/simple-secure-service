<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import AlertMessage from '../components/AlertMessage.vue'
import AppButton from '../components/AppButton.vue'
import SupabaseConfigNotice from '../components/SupabaseConfigNotice.vue'
import PostFeed from '../components/posts/PostFeed.vue'
import ProfileHeader from '../components/profile/ProfileHeader.vue'
import { useAuth } from '../composables/useAuth'
import { usePosts } from '../composables/usePosts'
import { useProfile } from '../composables/useProfile'

const route = useRoute()
const { user } = useAuth()
const {
  profile,
  isLoading: isProfileLoading,
  errorMessage: profileError,
  loadProfile,
} = useProfile()
const {
  posts,
  isLoading: arePostsLoading,
  errorMessage: postsError,
  loadPosts,
} = usePosts()

const userId = computed(() =>
  typeof route.params.id === 'string' ? route.params.id : '',
)
const isOwnProfile = computed(
  () => Boolean(user.value?.id) && user.value?.id === userId.value,
)
const displayName = computed(
  () => posts.value[0]?.author_name || 'Пользователь',
)
const initials = computed(
  () => displayName.value.charAt(0).toUpperCase() || '?',
)

const memberSince = computed(() => {
  if (!profile.value?.created_at) return '—'

  const date = new Date(profile.value.created_at)
  if (Number.isNaN(date.getTime())) return '—'

  return date.toLocaleDateString('ru-RU', { dateStyle: 'long' })
})

async function load() {
  if (!userId.value) return

  await Promise.all([loadProfile(userId.value), loadPosts(userId.value)])
}

watch(() => route.params.id, load, { immediate: true })
</script>

<template>
  <div class="mx-auto flex max-w-center-content flex-col gap-4">
    <SupabaseConfigNotice />

    <p
      v-if="isProfileLoading && !profile"
      class="rounded-2xl bg-block p-6 text-sm text-secondary"
    >
      Загружаем профиль…
    </p>

    <template v-else>
      <div v-if="isOwnProfile" class="flex justify-end">
        <AppButton
          variant="outline"
          :block="false"
          :to="{ name: 'profile' }"
        >
          Редактировать профиль
        </AppButton>
      </div>

      <ProfileHeader
        :display-name="displayName"
        :user-id="userId"
        :member-since="memberSince"
        :initials="initials"
        :avatar="profile?.avatar"
        :bio="profile?.bio ?? ''"
        :spotify-track-url="profile?.spotify_track_url ?? ''"
        :verified="profile?.verified ?? false"
      />

      <AlertMessage v-if="profileError" variant="error">
        {{ profileError }}
      </AlertMessage>

      <PostFeed
        title="Посты"
        :posts="posts"
        :loading="arePostsLoading"
        :error="postsError"
        empty-text="У пользователя пока нет постов."
        @retry="load"
      />
    </template>
  </div>
</template>
