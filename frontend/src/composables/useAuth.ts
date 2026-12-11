import { readonly, ref } from 'vue'
import type { Session, User } from '@supabase/supabase-js'
import { supabase } from '../lib/supabase'

const session = ref<Session | null>(null)
const user = ref<User | null>(null)
const isReady = ref(false)

function applySession(nextSession: Session | null) {
  session.value = nextSession
  user.value = nextSession?.user ?? null
  isReady.value = true
}

if (supabase) {
  supabase.auth
    .getSession()
    .then(({ data }) => applySession(data.session))
    .catch(() => {
      isReady.value = true
    })

  supabase.auth.onAuthStateChange((_event, nextSession) => {
    applySession(nextSession)
  })
} else {
  isReady.value = true
}

export function useAuth() {
  async function signOut() {
    if (!supabase) return

    const { error } = await supabase.auth.signOut()
    if (error) throw error
  }

  return {
    session: readonly(session),
    user: readonly(user),
    isReady: readonly(isReady),
    signOut,
  }
}
