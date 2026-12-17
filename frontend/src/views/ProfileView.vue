<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import AlertMessage from '../components/AlertMessage.vue'
import SupabaseConfigNotice from '../components/SupabaseConfigNotice.vue'
import PostFeed from '../components/posts/PostFeed.vue'
import AvatarPicker from '../components/profile/AvatarPicker.vue'
import ProfileDetailsForm from '../components/profile/ProfileDetailsForm.vue'
import ProfileHeader from '../components/profile/ProfileHeader.vue'
import VerificationRequestCard from '../components/profile/VerificationRequestCard.vue'
import { useAuth } from '../composables/useAuth'
import { useAvatar } from '../composables/useAvatar'
import { usePosts } from '../composables/usePosts'
import { useProfile } from '../composables/useProfile'
import { useVerification } from '../composables/useVerification'

const router = useRouter()
const { user, isReady, signOut } = useAuth()
const {
  avatar,
  avatars,
  isLoading: isAvatarLoading,
  isSaving: isAvatarSaving,
  errorMessage: avatarError,
  successMessage: avatarSuccess,
  loadAvatar,
  loadAvatars,
  saveAvatar,
} = useAvatar()
const {
  posts: userPosts,
  isLoading: arePostsLoading,
  isSubmitting: isPostSubmitting,
  errorMessage: postsError,
  loadPosts,
  createPost,
  updatePost,
  deletePost,
  replaceImage,
  removeImage,
} = usePosts()
const {
  profile,
  isLoading: isProfileLoading,
  isSaving: isProfileSaving,
  errorMessage: profileError,
  successMessage: profileSuccess,
  loadProfile,
  saveProfile,
} = useProfile()
const {
  request: verificationRequest,
  isLoading: isVerificationLoading,
  isSubmitting: isVerificationSubmitting,
  errorMessage: verificationError,
  successMessage: verificationSuccess,
  loadRequest: loadVerification,
  submitRequest: submitVerification,
  cancelRequest: cancelVerification,
} = useVerification()

const isSigningOut = ref(false)
const signOutError = ref('')

const displayName = computed(
  () => profile.value?.display_name || 'Пользователь',
)
const initials = computed(
  () => displayName.value.charAt(0).toUpperCase() || '?',
)

const memberSince = computed(() => {
  if (!user.value?.created_at) return '—'

  return new Date(user.value.created_at).toLocaleDateString('ru-RU', {
    dateStyle: 'long',
  })
})

onMounted(() => {
  void loadAvatars()
})

watch(
  () => [isReady.value, user.value?.id] as const,
  ([ready, userId]) => {
    if (ready && userId) {
      void loadPosts(userId)
      void loadAvatar(userId)
      void loadProfile(userId)
      void loadVerification()
    }
  },
  { immediate: true },
)

function reloadOwnPosts() {
  if (user.value) {
    void loadPosts(user.value.id)
  }
}

async function handleSignOut() {
  if (isSigningOut.value) return

  isSigningOut.value = true
  signOutError.value = ''

  try {
    await signOut()
    await router.push({ name: 'home' })
  } catch {
    signOutError.value = 'Не удалось выйти из аккаунта.'
  } finally {
    isSigningOut.value = false
  }
}
</script>

<template>
  <div class="mx-auto flex max-w-center-content flex-col gap-4">
    <SupabaseConfigNotice />

    <p v-if="!isReady" class="rounded-2xl bg-block p-6 text-sm text-secondary">
      Загружаем профиль…
    </p>

    <template v-else-if="user">
      <ProfileHeader
        :display-name="displayName"
        :email="user.email"
        :user-id="user.id"
        :member-since="memberSince"
        :initials="initials"
        :avatar="avatar"
        :bio="profile?.bio ?? ''"
        :spotify-track-url="profile?.spotify_track_url ?? ''"
        :verified="profile?.verified ?? false"
        :is-signing-out="isSigningOut"
        is-owner
        @sign-out="handleSignOut"
      />

      <VerificationRequestCard
        :request="verificationRequest"
        :verified="profile?.verified ?? false"
        :loading="isVerificationLoading"
        :submitting="isVerificationSubmitting"
        :error="verificationError"
        :success="verificationSuccess"
        :on-submit="submitVerification"
        :on-cancel="cancelVerification"
      />

      <ProfileDetailsForm
        :display-name="profile?.display_name ?? ''"
        :bio="profile?.bio ?? ''"
        :spotify-track-url="profile?.spotify_track_url ?? ''"
        :saving="isProfileSaving"
        :loading="isProfileLoading"
        :error="profileError"
        :success="profileSuccess"
        :on-save="saveProfile"
      />

      <AvatarPicker
        :current-avatar="avatar"
        :avatars="avatars"
        :loading="isAvatarLoading"
        :saving="isAvatarSaving"
        :error="avatarError"
        :success="avatarSuccess"
        :on-save="saveAvatar"
      />

      <AlertMessage v-if="signOutError" variant="error">
        {{ signOutError }}
      </AlertMessage>

      <PostFeed
        title="Мои посты"
        :posts="userPosts"
        :current-user-id="user.id"
        :current-user-avatar="avatar"
        :loading="arePostsLoading"
        :submitting="isPostSubmitting"
        :error="postsError"
        can-publish
        empty-text="У вас пока нет постов. Опубликуйте первую запись."
        composer-placeholder="Напишите что-нибудь для своего профиля…"
        :on-create="createPost"
        :on-save="updatePost"
        :on-delete="deletePost"
        :on-replace-image="replaceImage"
        :on-remove-image="removeImage"
        @retry="reloadOwnPosts"
      />
    </template>

    <p v-else class="rounded-2xl bg-block p-6 text-sm text-secondary">
      Не удалось загрузить профиль. Попробуйте войти снова.
    </p>
  </div>
</template>
