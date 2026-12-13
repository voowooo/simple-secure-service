export type VerificationStatus = 'pending' | 'approved' | 'rejected'

export interface VerificationRequest {
  id: string
  user_id: string
  status: VerificationStatus
  created_at: string
  updated_at: string
  decided_at: string | null
  decided_by: string | null
}
