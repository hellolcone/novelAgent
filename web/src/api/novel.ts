import { http } from '@/api/client'
import type { ListNovelsParams, ListNovelsResp, Novel, NovelBody } from '@/types/novel'

export const novelApi = {
  list(
    params: ListNovelsParams = { page: 1, page_size: 20 },
    silentError = false,
  ): Promise<ListNovelsResp> {
    return http.get<ListNovelsResp>('/api/novels', { params, silentError })
  },

  get(id: number): Promise<Novel> {
    return http.get<Novel>(`/api/novels/${id}`)
  },

  create(data: NovelBody): Promise<Novel> {
    return http.post<Novel>('/api/novels', data)
  },

  update(id: number, data: NovelBody): Promise<Novel> {
    return http.put<Novel>(`/api/novels/${id}`, data)
  },

  remove(id: number): Promise<Record<string, never>> {
    return http.delete<Record<string, never>>(`/api/novels/${id}`)
  },
}
