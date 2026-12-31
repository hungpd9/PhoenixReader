import type {
  BatchImportResponse,
  Book,
  BookMetadataUpdate,
  Bookmark,
  ChapterContent,
  Collection,
  DeleteBookOptions,
  Highlight,
  ListBooksFilter,
  OpenBookPayload,
  PairingQRResult,
  PiperVoiceStatus,
  ProgressUpdate,
  ReaderSettings,
  ReadingHistoryEntry,
  SearchHit,
  ShareLinkResult,
  StorageInfo,
  SyncReport,
  SyncStatus,
  TTSSynthesizeResult,
  TTSVoice,
  TranslateResult,
} from '../types/models'

interface WailsAppBindings {
  SelectAndImportBooks(): Promise<BatchImportResponse>
  ImportBookPaths(paths: string[]): Promise<BatchImportResponse>
  ListBooks(filter: ListBooksFilter): Promise<Book[]>
  DeleteBooks(hashes: string[]): Promise<void>
  DeleteBooksWithOptions(opts: DeleteBookOptions): Promise<void>
  GetBookDetails(hash: string): Promise<Book>
  UpdateBookMetadata(u: BookMetadataUpdate): Promise<Book>
  ExportBookDialog(hash: string): Promise<string>
  ExportNotesMarkdownDialog(hash: string): Promise<string>
  OpenBook(hash: string): Promise<OpenBookPayload>
  GetChapter(hash: string, chapterIndex: number): Promise<ChapterContent>
  SaveProgress(p: ProgressUpdate): Promise<void>
  SearchInBook(hash: string, query: string): Promise<SearchHit[]>
  ListReadingHistory(hash: string): Promise<ReadingHistoryEntry[]>
  PushReadingHistory(entry: Partial<ReadingHistoryEntry>): Promise<ReadingHistoryEntry[]>
  ListCollections(): Promise<Collection[]>
  CreateCollection(name: string): Promise<Collection>
  RenameCollection(id: string, name: string): Promise<void>
  DeleteCollection(id: string): Promise<void>
  SetBookCollections(bookHash: string, collectionIds: string[]): Promise<void>
  AddBookmark(bm: Partial<Bookmark>): Promise<Bookmark>
  DeleteBookmark(bookHash: string, id: string): Promise<void>
  SaveHighlight(h: Partial<Highlight>): Promise<Highlight>
  DeleteHighlight(bookHash: string, id: string): Promise<void>
  Translate(text: string, provider: string, targetLang: string): Promise<TranslateResult>
  GetReaderSettings(): Promise<ReaderSettings>
  SaveReaderSettings(cfg: ReaderSettings): Promise<void>
  GetStorageInfo(): Promise<StorageInfo>
  OpenStorageFolder(): Promise<void>
  ChooseAndChangeStorageDir(moveExisting: boolean): Promise<StorageInfo | null>
  TogglePortableMode(enable: boolean, moveExisting: boolean): Promise<StorageInfo>
  GetCloudSyncStatus(): Promise<SyncStatus>
  ConnectCloudProvider(provider: string, clientId: string, clientSecret: string): Promise<SyncStatus>
  DisconnectCloudProvider(): Promise<void>
  SyncCloudNow(): Promise<SyncReport>
  UploadBookToCloud(hash: string): Promise<boolean>
  DownloadBookFromCloud(hash: string): Promise<void>
  CreateBookShareLink(hash: string, ttlHours: number): Promise<ShareLinkResult>
  GeneratePairingQR(includeToken: boolean): Promise<PairingQRResult>
  ListTTSVoices(): Promise<TTSVoice[]>
  SynthesizeTTS(text: string, voiceId: string, rate: number): Promise<TTSSynthesizeResult>
  ListPiperVoices(): Promise<PiperVoiceStatus[]>
  DownloadPiperVoice(voiceId: string): Promise<void>
  DeletePiperVoice(voiceId: string): Promise<void>
}

interface WailsRuntime {
  WindowMinimise(): void
  WindowToggleMaximise(): void
  Quit(): void
  OnFileDrop(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void
}

declare global {
  interface Window {
    go?: { main?: { App?: WailsAppBindings } }
    runtime?: WailsRuntime
  }
}

function getApp(): WailsAppBindings {
  const app = window.go?.main?.App
  if (!app) {
    throw new Error('Wails backend is not ready')
  }
  return app
}

export const api = {
  selectAndImportBooks: () => getApp().SelectAndImportBooks(),
  importBookPaths: (paths: string[]) => getApp().ImportBookPaths(paths),
  listBooks: (filter: ListBooksFilter) => getApp().ListBooks(filter),
  deleteBooks: (hashes: string[]) => getApp().DeleteBooks(hashes),
  deleteBooksWithOptions: (opts: DeleteBookOptions) => getApp().DeleteBooksWithOptions(opts),
  getBookDetails: (hash: string) => getApp().GetBookDetails(hash),
  updateBookMetadata: (u: BookMetadataUpdate) => getApp().UpdateBookMetadata(u),
  exportBookDialog: (hash: string) => getApp().ExportBookDialog(hash),
  exportNotesMarkdownDialog: (hash: string) => getApp().ExportNotesMarkdownDialog(hash),
  openBook: (hash: string) => getApp().OpenBook(hash),
  getChapter: (hash: string, chapterIndex: number) => getApp().GetChapter(hash, chapterIndex),
  saveProgress: (p: ProgressUpdate) => getApp().SaveProgress(p),
  searchInBook: (hash: string, query: string) => getApp().SearchInBook(hash, query),
  listReadingHistory: (hash: string) => getApp().ListReadingHistory(hash),
  pushReadingHistory: (entry: Partial<ReadingHistoryEntry>) => getApp().PushReadingHistory(entry),
  listCollections: () => getApp().ListCollections(),
  createCollection: (name: string) => getApp().CreateCollection(name),
  renameCollection: (id: string, name: string) => getApp().RenameCollection(id, name),
  deleteCollection: (id: string) => getApp().DeleteCollection(id),
  setBookCollections: (bookHash: string, collectionIds: string[]) =>
    getApp().SetBookCollections(bookHash, collectionIds),
  addBookmark: (bm: Partial<Bookmark>) => getApp().AddBookmark(bm),
  deleteBookmark: (bookHash: string, id: string) => getApp().DeleteBookmark(bookHash, id),
  saveHighlight: (h: Partial<Highlight>) => getApp().SaveHighlight(h),
  deleteHighlight: (bookHash: string, id: string) => getApp().DeleteHighlight(bookHash, id),
  translate: (text: string, provider: string, targetLang: string) =>
    getApp().Translate(text, provider, targetLang),
  getReaderSettings: () => getApp().GetReaderSettings(),
  saveReaderSettings: (cfg: ReaderSettings) => getApp().SaveReaderSettings(cfg),
  getStorageInfo: () => getApp().GetStorageInfo(),
  openStorageFolder: () => getApp().OpenStorageFolder(),
  chooseAndChangeStorageDir: (moveExisting: boolean) =>
    getApp().ChooseAndChangeStorageDir(moveExisting),
  togglePortableMode: (enable: boolean, moveExisting: boolean) =>
    getApp().TogglePortableMode(enable, moveExisting),
  getCloudSyncStatus: () => getApp().GetCloudSyncStatus(),
  connectCloudProvider: (provider: string, clientId: string, clientSecret: string) =>
    getApp().ConnectCloudProvider(provider, clientId, clientSecret),
  disconnectCloudProvider: () => getApp().DisconnectCloudProvider(),
  syncCloudNow: () => getApp().SyncCloudNow(),
  uploadBookToCloud: (hash: string) => getApp().UploadBookToCloud(hash),
  downloadBookFromCloud: (hash: string) => getApp().DownloadBookFromCloud(hash),
  createBookShareLink: (hash: string, ttlHours: number) =>
    getApp().CreateBookShareLink(hash, ttlHours),
  generatePairingQR: (includeToken: boolean) => getApp().GeneratePairingQR(includeToken),
  listTTSVoices: () => getApp().ListTTSVoices(),
  synthesizeTTS: (text: string, voiceId: string, rate: number) =>
    getApp().SynthesizeTTS(text, voiceId, rate),
  listPiperVoices: () => getApp().ListPiperVoices(),
  downloadPiperVoice: (voiceId: string) => getApp().DownloadPiperVoice(voiceId),
  deletePiperVoice: (voiceId: string) => getApp().DeletePiperVoice(voiceId),
}

export const windowControls = {
  minimise: () => window.runtime?.WindowMinimise(),
  toggleMaximise: () => window.runtime?.WindowToggleMaximise(),
  quit: () => window.runtime?.Quit(),
  onFileDrop: (cb: (paths: string[]) => void) => {
    window.runtime?.OnFileDrop((_x, _y, paths) => {
      if (paths?.length) cb(paths)
    }, false)
  },
}
