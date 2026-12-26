import { http } from '@/api/client'
import type { Character, CharacterBody, ListCharactersResp } from '@/types/novel'

export const characterApi = {
  listByNovel(novelId: number): Promise<ListCharactersResp> {
    return http.get<ListCharactersResp>(`/api/novels/${novelId}/characters`)
  },

  create(novelId: number, data: CharacterBody): Promise<Character> {
    return http.post<Character>(`/api/novels/${novelId}/characters`, data)
  },

  update(characterId: number, data: CharacterBody): Promise<Character> {
    return http.put<Character>(`/api/characters/${characterId}`, data)
  },

  remove(characterId: number): Promise<Record<string, never>> {
    return http.delete<Record<string, never>>(`/api/characters/${characterId}`)
  },
}
