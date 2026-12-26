import { http } from '@/api/client'
import type {
  Chapter,
  CreateChapterBody,
  ExtractMemoryResp,
  ListChaptersResp,
  UpdateChapterBody,
} from '@/types/novel'

export const chapterApi = {
  listByNovel(novelId: number): Promise<ListChaptersResp> {
    return http.get<ListChaptersResp>(`/api/novels/${novelId}/chapters`)
  },

  get(chapterId: number): Promise<Chapter> {
    return http.get<Chapter>(`/api/chapters/${chapterId}`)
  },

  create(novelId: number, data: CreateChapterBody): Promise<Chapter> {
    return http.post<Chapter>(`/api/novels/${novelId}/chapters`, data)
  },

  update(chapterId: number, data: UpdateChapterBody): Promise<Chapter> {
    return http.put<Chapter>(`/api/chapters/${chapterId}`, data)
  },

  remove(chapterId: number): Promise<Record<string, never>> {
    return http.delete<Record<string, never>>(`/api/chapters/${chapterId}`)
  },

  extractMemory(chapterId: number): Promise<ExtractMemoryResp> {
    return http.post<ExtractMemoryResp>(`/api/chapters/${chapterId}/extract-memory`, {})
  },
}
