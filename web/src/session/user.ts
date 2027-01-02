// The JSON shapes of backend/internal/httpapi/session.go.

export type Role = 'marketer' | 'approver'

export interface User {
  username: string
  name: string
  role: Role
  /** What the role allows is decided by the backend, so ask this instead of the role. */
  can_approve: boolean
}

export interface Session {
  user: User
  /** When it ends if nothing else is asked, in the time of this computer. */
  endsAt: number
}
