import { useCallback, useEffect, useState } from 'react'
import { api } from './api'
import type { Tag } from './types'

export function useTags(): { tags: Tag[] | null; create: (name: string) => Promise<string> } {
  const [tags, setTags] = useState<Tag[] | null>(null)
  useEffect(() => {
    api
      .get<{ tags: Tag[] }>('/api/v1/tags')
      .then((r) => setTags(r.tags))
      .catch(() => setTags([]))
  }, [])
  const create = useCallback(async (name: string) => {
    const t = await api.post<Tag>('/api/v1/tags', { name })
    setTags((prev) => [...(prev ?? []), { ...t, artifacts: 0 }].sort((a, b) => a.name.localeCompare(b.name)))
    return t.name
  }, [])
  return { tags, create }
}
