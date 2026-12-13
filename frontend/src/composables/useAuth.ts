import { readonly, ref } from 'vue'
import type { Session, User } from '@supabase/supabase-js'
import { apiRequest } from '../lib/api'
import { supabase } from '../lib/supabase'

const session = ref<Session | null>(null)
const user = ref<User | null>(null)
const isAdmin = ref(false)
const isReady = ref(false)

let adminRequestId = 0

/**
 * The role comes from the API, which checks the private role table with the
 * caller's token. It is only a UI hint; every admin endpoint verifies it again.
 */
async function refreshAdminFlag() {
  const requestId = ++adminRequestId

  if (!session.value) {
    isAdmin.value = false
    return
  }

  try {
    const data = await apiRequest<{ is_admin?: boolean }>('/api/me')
    if (requestId === adminRequestId) {
      isAdmin.value = data.is_admin === true
    }
  } catch {
    if (requestId === adminRequestId) {
      isAdmin.value = false
    }
  }
}

function applySession(nextSession: Session | null) {
  session.value = nextSession
  user.value = nextSession?.user ?? null
  isReady.value = true
  void refreshAdminFlag()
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
    isAdmin: readonly(isAdmin),
    isReady: readonly(isReady),
    signOut,
    refreshAdminFlag,
  }
}
