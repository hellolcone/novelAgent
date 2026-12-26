export interface SessionToken {
  token: string
  /** Unix timestamp in seconds */
  idle_expires_at: number
  /** Unix timestamp in seconds */
  max_expires_at: number
}

export interface UserInfo {
  id: number
  email: string
  username: string
  /** Unix timestamp in seconds */
  created_at: number
}

export interface CaptchaResp {
  captcha_id: string
  image_base64: string
  /** Valid duration in seconds */
  expires_in: number
}

export interface RegisterReq {
  email: string
  password: string
  username?: string
  captcha_id: string
  captcha_code: string
}

export interface LoginReq {
  email: string
  password: string
  device?: string
  captcha_id?: string
  captcha_code?: string
}

export interface AuthResp {
  user: UserInfo
  session: SessionToken
}

export interface UpdateProfileReq {
  username: string
}

export interface ChangePasswordReq {
  old_password: string
  new_password: string
}
