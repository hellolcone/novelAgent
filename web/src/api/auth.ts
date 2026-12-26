import { http } from '@/api/client'
import type { AuthResp, CaptchaResp, LoginReq, RegisterReq, UserInfo } from '@/types/auth'

/** 后端在登录连续失败触发按需人机验证时返回的独立业务码（对应 errx.CodeCaptchaRequired） */
export const CODE_CAPTCHA_REQUIRED = 10428

export const authApi = {
  captcha(): Promise<CaptchaResp> {
    return http.get<CaptchaResp>('/api/auth/captcha', { skipAuth: true })
  },

  register(data: RegisterReq): Promise<AuthResp> {
    return http.post<AuthResp>('/api/auth/register', data, { skipAuth: true })
  },

  login(data: LoginReq): Promise<AuthResp> {
    return http.post<AuthResp>('/api/auth/login', data, { skipAuth: true })
  },

  logout(): Promise<Record<string, never>> {
    return http.post<Record<string, never>>(
      '/api/auth/logout',
      {},
      {
        skipAuth: true,
        silentError: true,
      },
    )
  },

  me(silentError = false): Promise<UserInfo> {
    return http.get<UserInfo>('/api/user/me', { silentError })
  },
}
