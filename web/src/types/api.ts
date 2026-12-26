export interface ApiEnvelope<T = unknown> {
  code: number
  msg: string
  data?: T
}

export class ApiError extends Error {
  readonly code: number
  readonly status?: number

  constructor(code: number, message: string, status?: number) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

export interface RequestExtraConfig {
  /** Skip attaching Authorization header (for login/register/refresh) */
  skipAuth?: boolean
  /** Suppress automatic error toast notification */
  silentError?: boolean
  /** Internal flag marking a request already retried after token refresh */
  _retried?: boolean
}
