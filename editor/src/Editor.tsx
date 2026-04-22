import { useEditor, EditorContent } from '@tiptap/react'
import StarterKit from '@tiptap/starter-kit'
import Link from '@tiptap/extension-link'
import Image from '@tiptap/extension-image'
import { Markdown } from 'tiptap-markdown'
import { useEffect, useState, useCallback, useRef } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { getPage, savePage, createPage, uploadMedia } from './api'
import type { PageDetail } from './api'
import { Toolbar } from './Toolbar'

type SaveStatus = 'idle' | 'unsaved' | 'saving' | 'saved' | 'error'

interface CreateForm {
  title: string
  section: string
}

export function Editor() {
  const location = useLocation()
  const navigate = useNavigate()
  const [pageData, setPageData] = useState<PageDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle')
  const [createForm, setCreateForm] = useState<CreateForm>({ title: '', section: '' })
  const fileInputRef = useRef<HTMLInputElement>(null)

  // Derive page path from URL. Everything after /admin/editor/ is the path.
  const pagePath = location.pathname.replace(/^\/+/, '')
  const isNew = pagePath === 'new'

  const editor = useEditor({
    extensions: [
      StarterKit.configure({
        codeBlock: false,
      }),
      Link.configure({
        openOnClick: false,
        HTMLAttributes: {
          rel: 'noopener noreferrer',
        },
      }),
      Image.configure({
        inline: false,
        allowBase64: false,
      }),
      Markdown.configure({
        html: true,
        transformPastedText: true,
        transformCopiedText: true,
      }),
    ],
    onUpdate: () => {
      setSaveStatus('unsaved')
    },
  })

  // Load page content when path changes.
  useEffect(() => {
    if (isNew || !editor) {
      setLoading(false)
      return
    }

    setLoading(true)
    setError(null)

    getPage(pagePath)
      .then((data) => {
        setPageData(data)
        editor.commands.setContent(data.content)
        setSaveStatus('idle')
      })
      .catch((err: Error) => {
        setError(err.message)
      })
      .finally(() => {
        setLoading(false)
      })
  }, [pagePath, isNew, editor])

  const handleSave = useCallback(async () => {
    if (!editor || !pageData) return

    setSaveStatus('saving')

    const markdown = editor.storage.markdown.getMarkdown()

    try {
      await savePage(pagePath, {
        frontmatter: pageData.frontmatter,
        content: markdown,
      })
      setSaveStatus('saved')
    } catch (err) {
      setSaveStatus('error')
      console.error('Save failed:', err)
    }
  }, [editor, pageData, pagePath])

  const handleCreate = useCallback(async () => {
    if (!editor) return

    const title = createForm.title.trim()
    if (!title) return

    const slug = title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
    const section = createForm.section.trim()
    const path = section ? `${section}/${slug}` : slug

    setSaveStatus('saving')

    const markdown = editor.storage.markdown.getMarkdown()

    try {
      await createPage({
        path,
        frontmatter: {
          title,
          date: new Date().toISOString().split('T')[0],
          draft: true,
        },
        content: markdown,
      })
      setSaveStatus('saved')
      navigate(`/${path}`, { replace: true })
    } catch (err) {
      setSaveStatus('error')
      console.error('Create failed:', err)
    }
  }, [editor, createForm, navigate])

  const handleImageUpload = useCallback(() => {
    fileInputRef.current?.click()
  }, [])

  const handleFileChange = useCallback(async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file || !editor) return

    try {
      const result = await uploadMedia(file)
      editor.chain().focus().setImage({ src: result.url }).run()
    } catch (err) {
      console.error('Upload failed:', err)
    }

    // Reset the input so the same file can be re-selected.
    e.target.value = ''
  }, [editor])

  const handleAddLink = useCallback(() => {
    if (!editor) return

    const previousUrl = editor.getAttributes('link').href as string | undefined
    const url = window.prompt('URL', previousUrl ?? 'https://')

    if (url === null) return

    if (url === '') {
      editor.chain().focus().extendMarkRange('link').unsetLink().run()
      return
    }

    editor.chain().focus().extendMarkRange('link').setLink({ href: url }).run()
  }, [editor])

  // Keyboard shortcut for save.
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 's') {
        e.preventDefault()
        if (isNew) {
          handleCreate()
        } else {
          handleSave()
        }
      }
    }

    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [handleSave, handleCreate, isNew])

  if (loading) {
    return (
      <div className="editor-container">
        <div className="editor-loading">Loading...</div>
      </div>
    )
  }

  if (error) {
    return (
      <div className="editor-container">
        <div className="editor-error">
          <h2>Error</h2>
          <p>{error}</p>
          <a href="/admin/content">Back to content</a>
        </div>
      </div>
    )
  }

  return (
    <div className="editor-container">
      <header className="editor-header">
        <a href="/admin/content" className="editor-back">
          &larr; Back
        </a>

        {isNew && (
          <div className="create-form">
            <input
              type="text"
              placeholder="Page title"
              value={createForm.title}
              onChange={(e) => setCreateForm((prev) => ({ ...prev, title: e.target.value }))}
              className="create-input"
            />
            <input
              type="text"
              placeholder="Section (e.g. posts)"
              value={createForm.section}
              onChange={(e) => setCreateForm((prev) => ({ ...prev, section: e.target.value }))}
              className="create-input create-input-section"
            />
          </div>
        )}

        {!isNew && pageData && (
          <div className="editor-title">
            {(pageData.frontmatter.title as string) ?? pagePath}
          </div>
        )}

        <div className="editor-actions">
          <span className={`save-status save-status-${saveStatus}`}>
            {saveStatus === 'unsaved' && 'Unsaved changes'}
            {saveStatus === 'saving' && 'Saving...'}
            {saveStatus === 'saved' && 'Saved'}
            {saveStatus === 'error' && 'Save failed'}
          </span>

          {isNew ? (
            <button
              onClick={handleCreate}
              disabled={!createForm.title.trim() || saveStatus === 'saving'}
              className="btn btn-primary"
            >
              Create
            </button>
          ) : (
            <button
              onClick={handleSave}
              disabled={saveStatus === 'saving' || saveStatus === 'idle'}
              className="btn btn-primary"
            >
              Save
            </button>
          )}
        </div>
      </header>

      <Toolbar
        editor={editor}
        onImageUpload={handleImageUpload}
        onAddLink={handleAddLink}
      />

      <div className="editor-content">
        <EditorContent editor={editor} />
      </div>

      <input
        ref={fileInputRef}
        type="file"
        accept="image/*"
        onChange={handleFileChange}
        style={{ display: 'none' }}
      />
    </div>
  )
}
