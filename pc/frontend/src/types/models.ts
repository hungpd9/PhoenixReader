export interface TextQuote {
  prefix: string
  exact: string
  suffix: string
}

export interface Book {
  hash: string
  title: string
  author: string
  language: string
  description: string
  publisher: string
  publishedAt: string
  identifier: string
  subjects: string[]
  tags: string[]
  series: string
  seriesIndex: string
  format: string
  fileSize: number
  chapterCount: number
  totalPages: number
  localPath: string
  coverUrl: string
  hasCover: boolean
  hasLocalFile: boolean
  cloudSynced: boolean
  addedAt: number
  lastReadAt: number
  progressPercent: number
  currentChapter: number
  currentCharOffset: number
  currentChapterHref: string
  currentChapterTitle: string
  updatedAt: number
  deleted: boolean
  collectionIds: string[]
}

export type LibrarySortBy = 'activity' | 'last_read' | 'added_at' | 'title' | 'author' | 'progress'
export type LibraryGroupBy = 'none' | 'status' | 'author'
export type LibraryViewMode = 'grid' | 'list'
export type ReadingTheme = 'dark' | 'light' | 'sepia' | 'oled'
export type ReaderLayoutMode = 'two-col' | 'one-col' | 'scroll'
export type ReaderFontFamily = 'inter' | 'be-vietnam' | 'system'

export interface ListBooksFilter {
  query: string
  collectionId: string
  status: string
  sortBy: LibrarySortBy
  sortDir: 'desc' | 'asc'
}

export interface Collection {
  id: string
  name: string
  sortOrder: number
  bookCount: number
  createdAt: number
  updatedAt: number
  deleted: boolean
}

export interface TOCItem {
  id: string
  title: string
  href: string
  anchor?: string
  level: number
  chapterIndex: number
  startPage: number
  children?: TOCItem[]
}

export interface SpineItem {
  index: number
  id: string
  href: string
  title: string
  charCount: number
  startPage: number
  pageCount: number
}

export interface BookMetadata {
  hash: string
  title: string
  author: string
  language: string
  description: string
  publisher: string
  fileSize: number
  chapterCount: number
  totalPages: number
  totalChars: number
  opfDir: string
  spine: SpineItem[]
  toc: TOCItem[]
}

export interface ChapterContent {
  bookHash: string
  chapterIndex: number
  chapterHref: string
  chapterTitle: string
  basePath: string
  bodyHtml: string
  plainText: string
  charCount: number
  startPage: number
  pageCount: number
  totalPages: number
}

export interface Bookmark {
  id: string
  bookHash: string
  chapterHref: string
  chapterIndex: number
  chapterTitle: string
  charOffset: number
  pageEstimate: number
  excerpt: string
  createdAt: number
  updatedAt: number
  deleted: boolean
}

export type HighlightStyle = 'highlight' | 'underline' | 'squiggly'
export type HighlightColor = 'red' | 'yellow' | 'green' | 'blue' | 'purple'

export interface Highlight {
  id: string
  bookHash: string
  chapterHref: string
  chapterIndex: number
  startOffset: number
  endOffset: number
  textQuote: TextQuote
  style: HighlightStyle
  color: HighlightColor
  note: string
  createdAt: number
  updatedAt: number
  deleted: boolean
}

export interface TranslateResult {
  translatedText: string
  detectedLang: string
  providerUsed: 'google' | 'microsoft'
  fallback: boolean
}

export interface OpenBookPayload {
  book: Book
  metadata: BookMetadata
  chapter: ChapterContent
  bookmarks: Bookmark[]
  highlights: Highlight[]
  history: ReadingHistoryEntry[]
}

export interface BookMetadataUpdate {
  hash: string
  title: string
  author: string
  publisher: string
  publishedAt: string
  language: string
  identifier: string
  description: string
  subjects: string[]
  tags: string[]
  series: string
  seriesIndex: string
}

export interface DeleteBookOptions {
  hashes: string[]
  scope: 'local' | 'local_and_cloud'
  deleteReadData: boolean
}

export interface ReadingHistoryEntry {
  id: number
  bookHash: string
  chapterIndex: number
  chapterHref: string
  chapterTitle: string
  charOffset: number
  pageEstimate: number
  excerpt: string
  createdAt: number
}

export interface SearchHit {
  chapterIndex: number
  chapterHref: string
  chapterTitle: string
  charOffset: number
  prefix: string
  match: string
  suffix: string
  pageEstimate: number
}

export interface ProgressUpdate {
  bookHash: string
  chapterIndex: number
  chapterHref: string
  chapterTitle: string
  charOffset: number
  progressPercent: number
  textQuote: TextQuote
}

export interface ImportResult {
  book: Book
  alreadyExists: boolean
}

export interface BatchImportResponse {
  imported: ImportResult[]
  errors: string[]
}

export interface ReaderSettings {
  theme: ReadingTheme
  fontFamily: ReaderFontFamily
  fontSize: number
  fontWeight: number
  lineHeight: number
  paragraphGap: number
  pageMarginX: number
  layoutMode: ReaderLayoutMode
  sidebarPinned: boolean
  libraryView: LibraryViewMode
  librarySort: LibrarySortBy
  libraryGroupBy: LibraryGroupBy
  ttsVoice: string
  ttsRate: number
}

export interface StorageInfo {
  dataDir: string
  mode: 'default' | 'custom' | 'portable'
  exeDir: string
  defaultDir: string
  booksBytes: number
  booksCount: number
  coversBytes: number
  coversCount: number
  databaseBytes: number
  totalBytes: number
}

export interface SyncStatus {
  connected: boolean
  provider: '' | 'gdrive' | 'box'
  accountEmail: string
  syncing: boolean
  lastSyncAt: number
  lastError: string
  pendingQueue: number
  redirectUri: string
  clientId: string
  hasClientSecret: boolean
}

export interface SyncReport {
  uploadedBooks: number
  downloadedMeta: number
  syncedStates: number
  deletedRemote: number
  completedAt: number
}

export interface ShareLinkResult {
  url: string
  expiresAt: number
  provider: string
  fileId: string
  note?: string
}

export interface PairingQRResult {
  pngDataUri: string
  deepLink: string
  provider: string
  accountEmail: string
  includeToken: boolean
}

export interface TTSVoice {
  id: string
  name: string
  language: string
  gender: string
  engine: 'vivut' | 'piper' | 'edge' | 'system'
}

export interface TTSSynthesizeResult {
  audioDataUri: string
  voiceId: string
  engine: string
}

export interface PiperVoiceStatus {
  id: string
  name: string
  description: string
  language: string
  gender: string
  approxSizeMb: number
  installed: boolean
  downloading: boolean
  progress: number
  stage: string
  error: string
}
