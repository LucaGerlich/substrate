// API types matching the Go backend JSON shapes from content.go and media.go.

export interface PageDetail {
  frontmatter: Record<string, unknown>
  content: string
}

export interface PageMeta {
  title: string
  slug: string
  section: string
  date: string
  permalink: string
  draft: boolean
}

export interface ContentPayload {
  path: string
  frontmatter: Record<string, unknown>
  content: string
}

export interface MediaUploadResult {
  url: string
  filename: string
}

export async function getPage(path: string): Promise<PageDetail> {
  const res = await fetch(`/api/content/${path}`)
  if (!res.ok) {
    throw new Error(`Failed to load page: ${res.status}`)
  }
  return res.json()
}

export async function savePage(path: string, data: Omit<ContentPayload, 'path'>): Promise<PageMeta> {
  const res = await fetch(`/api/content/${path}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
  if (!res.ok) {
    throw new Error(`Failed to save page: ${res.status}`)
  }
  return res.json()
}

export async function createPage(data: ContentPayload): Promise<PageMeta> {
  const res = await fetch('/api/content', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
  if (!res.ok) {
    throw new Error(`Failed to create page: ${res.status}`)
  }
  return res.json()
}

export async function uploadMedia(file: File): Promise<MediaUploadResult> {
  const form = new FormData()
  form.append('file', file)
  const res = await fetch('/api/media', { method: 'POST', body: form })
  if (!res.ok) {
    throw new Error(`Upload failed: ${res.status}`)
  }
  return res.json()
}

export async function listContent(): Promise<PageMeta[]> {
  const res = await fetch('/api/content')
  if (!res.ok) {
    throw new Error(`Failed to list content: ${res.status}`)
  }
  return res.json()
}
