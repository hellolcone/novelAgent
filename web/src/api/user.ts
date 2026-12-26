import { http } from '@/api/client'
import type { ChangePasswordReq, UpdateProfileReq, UserInfo } from '@/types/auth'

export const userApi = {
  updateProfile(data: UpdateProfileReq): Promise<UserInfo> {
    return http.put<UserInfo>('/api/user/me', data)
  },

  changePassword(data: ChangePasswordReq): Promise<Record<string, never>> {
    return http.put<Record<string, never>>('/api/user/password', data)
  },
}
