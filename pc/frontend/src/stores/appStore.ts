import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/bridge'
import type {
  Book,
  BookMetadataUpdate,
  Bookmark,
  Collection,
  DeleteBookOptions,
  Highlight,
  LibraryGroupBy,
  LibrarySortBy,
  LibraryViewMode,
  OpenBookPayload,
  ReaderSettings,
  ReadingHistoryEntry,
} from '../types/models'

const defaultSettings: ReaderSettings = {
  theme: 'dark',
  fontFamily: 'inter',
  fontSize: 18,
  fontWeight: 400,
  lineHeight: 1.72,
  paragraphGap: 14,
  pageMarginX: 48,
  layoutMode: 'two-col',
  sidebarPinned: true,
  libraryView: 'grid',
  librarySort: 'activity',
  libraryGroupBy: 'none',
  ttsVoice: '',
  ttsRate: 1.0,
}

export const useAppStore = defineStore('app', () => {
  const mode = ref<'library' | 'reader'>('library')
  const books = ref<Book[]>([])
  const collections = ref<Collection[]>([])
  const settings = ref<ReaderSettings>({ ...defaultSettings })

  // Library filters
  const searchQuery = ref('')
  const activeCollectionId = ref('')
  const activeStatus = ref('')
  const sortDir = ref<'desc' | 'asc'>('desc')

  // Reader active state
  const activeBook = ref<OpenBookPayload | null>(null)
  const loadingBook = ref(false)
  const loadingBookPreview = ref<{ title: string; author: string; coverUrl: string } | null>(null)
  const toastMessage = ref('')
  let toastTimer: number | undefined

  function showToast(msg: string, ms = 2600) {
    toastMessage.value = msg
    if (toastTimer) window.clearTimeout(toastTimer)
    toastTimer = window.setTimeout(() => {
      toastMessage.value = ''
    }, ms)
  }

  async function init() {
    try {
      const cfg = await api.getReaderSettings()
      settings.value = { ...defaultSettings, ...cfg }
    } catch {
      // keep defaults
    }
    await Promise.all([refreshCollections(), refreshBooks()])
  }

  async function refreshBooks() {
    const list = await api.listBooks({
      query: searchQuery.value,
      collectionId: activeCollectionId.value,
      status: activeStatus.value,
      sortBy: settings.value.librarySort,
      sortDir: sortDir.value,
    })
    books.value = list ?? []
  }

  async function refreshCollections() {
    const list = await api.listCollections()
    collections.value = list ?? []
  }

  async function updateSettings(patch: Partial<ReaderSettings>) {
    settings.value = { ...settings.value, ...patch }
    try {
      await api.saveReaderSettings(settings.value)
    } catch {
      // ignore persistence error
    }
  }

  async function setLibraryView(view: LibraryViewMode) {
    await updateSettings({ libraryView: view })
  }

  async function setLibrarySort(sortBy: LibrarySortBy) {
    if (settings.value.librarySort === sortBy) {
      sortDir.value = sortDir.value === 'desc' ? 'asc' : 'desc'
    } else {
      sortDir.value = sortBy === 'title' || sortBy === 'author' ? 'asc' : 'desc'
      await updateSettings({ librarySort: sortBy })
    }
    await refreshBooks()
  }

  async function setLibraryGroupBy(groupBy: LibraryGroupBy) {
    await updateSettings({ libraryGroupBy: groupBy })
  }

  async function importBooksDialog() {
    try {
      const res = await api.selectAndImportBooks()
      if (!res) return
      handleImportSummary(res.imported.length, res.imported.filter((x) => x.alreadyExists).length, res.errors)
      if (res.imported.length > 0) {
        await Promise.all([refreshBooks(), refreshCollections()])
      }
    } catch (err) {
      showToast(`Lỗi import: ${String(err)}`, 3500)
    }
  }

  async function importBookPaths(paths: string[]) {
    const supportedExts = [
      '.epub', '.pdf', '.mobi', '.azw3', '.azw', '.prc',
      '.txt', '.md', '.markdown', '.docx', '.doc', '.cbz',
    ]
    const valid = paths.filter((p) => {
      const lower = p.toLowerCase()
      return supportedExts.some((ext) => lower.endsWith(ext))
    })
    if (valid.length === 0) {
      showToast('Hỗ trợ: EPUB, PDF, MOBI, AZW3, TXT, MD, DOCX, DOC, CBZ')
      return
    }
    const res = await api.importBookPaths(valid)
    handleImportSummary(res.imported.length, res.imported.filter((x) => x.alreadyExists).length, res.errors)
    await Promise.all([refreshBooks(), refreshCollections()])
  }

  function handleImportSummary(total: number, dupes: number, errors: string[]) {
    const added = total - dupes
    if (added > 0 && dupes > 0) {
      showToast(`Đã thêm ${added} cuốn (${dupes} cuốn đã có sẵn)`)
    } else if (added > 0) {
      showToast(`Đã thêm ${added} cuốn sách vào thư viện`)
    } else if (dupes > 0) {
      showToast(`Sách đã tồn tại trong thư viện (chống trùng lặp SHA-256)`)
    } else if (errors.length > 0) {
      showToast(errors[0], 3800)
    }
  }

  async function openBook(hash: string) {
    if (loadingBook.value) return
    const preview = books.value.find((b) => b.hash === hash)
    loadingBookPreview.value = preview
      ? { title: preview.title, author: preview.author, coverUrl: preview.hasCover ? preview.coverUrl : '' }
      : { title: 'Đang mở sách...', author: '', coverUrl: '' }
    loadingBook.value = true
    // Yield one frame so the waiting overlay paints immediately before IPC
    await new Promise((resolve) => window.requestAnimationFrame(() => resolve(undefined)))
    try {
      const payload = await api.openBook(hash)
      activeBook.value = payload
      mode.value = 'reader'
    } catch (err) {
      showToast(`Không mở được sách: ${String(err)}`, 3500)
    } finally {
      loadingBook.value = false
      loadingBookPreview.value = null
    }
  }

  async function closeReader() {
    mode.value = 'library'
    activeBook.value = null
    await refreshBooks()
  }

  async function deleteBooks(hashes: string[]) {
    if (!hashes.length) return
    await api.deleteBooks(hashes)
    showToast(`Đã xóa ${hashes.length} cuốn khỏi thư viện`)
    await Promise.all([refreshBooks(), refreshCollections()])
  }

  async function deleteBooksWithOptions(opts: DeleteBookOptions) {
    if (!opts.hashes.length) return
    await api.deleteBooksWithOptions(opts)
    const suffix = opts.deleteReadData ? ' kèm dữ liệu đọc' : ' (giữ lại ghi chú/bookmark)'
    const scopeLabel = opts.scope === 'local_and_cloud' ? ' trên máy & Cloud' : ' trên máy'
    showToast(`Đã xóa ${opts.hashes.length} cuốn${scopeLabel}${suffix}`)
    if (activeBook.value && opts.hashes.includes(activeBook.value.book.hash)) {
      mode.value = 'library'
      activeBook.value = null
    }
    await Promise.all([refreshBooks(), refreshCollections()])
  }

  async function updateBookMetadata(u: BookMetadataUpdate): Promise<Book> {
    const updated = await api.updateBookMetadata(u)
    if (activeBook.value && activeBook.value.book.hash === updated.hash) {
      activeBook.value.book = updated
    }
    await refreshBooks()
    showToast('Đã cập nhật siêu dữ liệu sách')
    return updated
  }

  async function createCollection(name: string) {
    const trimmed = name.trim()
    if (!trimmed) return
    await api.createCollection(trimmed)
    await refreshCollections()
  }

  async function deleteCollection(id: string) {
    await api.deleteCollection(id)
    if (activeCollectionId.value === id) activeCollectionId.value = ''
    await Promise.all([refreshCollections(), refreshBooks()])
  }

  async function setBookCollections(bookHash: string, collectionIds: string[]) {
    await api.setBookCollections(bookHash, collectionIds)
    await Promise.all([refreshCollections(), refreshBooks()])
  }

  function setBookmarks(list: Bookmark[]) {
    if (activeBook.value) activeBook.value.bookmarks = list
  }

  function setHighlights(list: Highlight[]) {
    if (activeBook.value) activeBook.value.highlights = list
  }

  function setHistory(list: ReadingHistoryEntry[]) {
    if (activeBook.value) activeBook.value.history = list
  }

  return {
    mode,
    books,
    collections,
    settings,
    searchQuery,
    activeCollectionId,
    activeStatus,
    sortDir,
    activeBook,
    loadingBook,
    loadingBookPreview,
    toastMessage,
    showToast,
    init,
    refreshBooks,
    refreshCollections,
    updateSettings,
    setLibraryView,
    setLibrarySort,
    setLibraryGroupBy,
    importBooksDialog,
    importBookPaths,
    openBook,
    closeReader,
    deleteBooks,
    deleteBooksWithOptions,
    updateBookMetadata,
    createCollection,
    deleteCollection,
    setBookCollections,
    setBookmarks,
    setHighlights,
    setHistory,
  }
})
