import axios from 'axios'
import type { AxiosInstance, AxiosRequestConfig, InternalAxiosRequestConfig } from 'axios'
import { ElMessage } from 'element-plus'
import { ApiError } from '@/types/api'
import type { ApiEnvelope, RequestExtraConfig } from '@/types/api'
import { clearStoredAuth } from '@/utils/tokenStorage'

export type AppRequestConfig = AxiosRequestConfig & RequestExtraConfig
type InternalAppRequestConfig = InternalAxiosRequestConfig & RequestExtraConfig

export const CSRF_HEADER_NAME = 'X-Requested-With'
export const CSRF_HEADER_VALUE = 'XMLHttpRequest'

const rawHttp: AxiosInstance = axios.create({
  baseURL: '',
  timeout: 30000,
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
    [CSRF_HEADER_NAME]: CSRF_HEADER_VALUE,
  },
})

let unauthorizedHandler: (() => void) | null = null

export function setUnauthorizedHandler(handler: () => void): void {
  unauthorizedHandler = handler
}

export function triggerUnauthorized(): void {
  clearStoredAuth()
  unauthorizedHandler?.()
}

function isEnvelope(val: unknown): val is ApiEnvelope<unknown> {
  return (
    typeof val === 'object' &&
    val !== null &&
    'code' in val &&
    typeof (val as Record<string, unknown>).code === 'number' &&
    'msg' in val
  )
}

rawHttp.interceptors.response.use(
  (response) => response,
  async (error: unknown) => {
    // 主动取消的请求（AbortController）直接透传，不包装为 500 也不弹错误提示
    if (axios.isCancel(error)) {
      return Promise.reject(error)
    }
    if (axios.isAxiosError(error)) {
      const originalConfig = error.config as InternalAppRequestConfig | undefined
      const status = error.response?.status

      if (status === 401 && !originalConfig?.skipAuth) {
        triggerUnauthorized()
      }

      const data = error.response?.data as unknown
      const msg =
        (isEnvelope(data) && data.msg) ||
        error.message ||
        '网络请求异常，请检查后端网关服务是否已启动'
      const code = (isEnvelope(data) && data.code) || status || 500
      const apiErr = new ApiError(code, msg, status)

      // 已鉴权接口 401 走会话过期/异地踢下线跳转静默处理；登录等 skipAuth 接口返回的 401（如密码错误）正常弹错
      if (!originalConfig?.silentError && (status !== 401 || originalConfig?.skipAuth)) {
        ElMessage.error(apiErr.message)
      }
      return Promise.reject(apiErr)
    }

    const fallback = error instanceof Error ? error : new Error('未知请求错误')
    return Promise.reject(fallback)
  },
)

export async function request<T>(config: AppRequestConfig): Promise<T> {
  const response = await rawHttp.request<ApiEnvelope<T> | T>(config)
  const body = response.data
  if (isEnvelope(body)) {
    if (body.code !== 0) {
      const err = new ApiError(body.code, body.msg || '业务处理失败', response.status)
      if (!config.silentError) {
        ElMessage.error(err.message)
      }
      throw err
    }
    return (body.data ?? ({} as T)) as T
  }
  return body as T
}

export const http = {
  get<T>(url: string, config?: AppRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'GET', url })
  },
  post<T>(url: string, data?: unknown, config?: AppRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'POST', url, data })
  },
  put<T>(url: string, data?: unknown, config?: AppRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'PUT', url, data })
  },
  delete<T>(url: string, config?: AppRequestConfig): Promise<T> {
    return request<T>({ ...config, method: 'DELETE', url })
  },
}
