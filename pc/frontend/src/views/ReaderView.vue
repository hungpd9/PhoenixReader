<script setup lang="ts">
import {
  Bookmark as BookmarkIcon,
  ChevronLeft,
  ChevronRight,
  Headphones,
  History,
  Minus,
  PanelLeft,
  Redo2,
  SlidersHorizontal,
  Square,
  Undo2,
  X,
} from 'lucide-vue-next'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { api, windowControls } from '../api/bridge'
import BookDetailsModal from '../components/BookDetailsModal.vue'
import PdfReaderView from '../components/PdfReaderView.vue'
import ReaderSettingsPopover from '../components/ReaderSettingsPopover.vue'
import ReaderSidebar from '../components/ReaderSidebar.vue'
import SelectionPopover from '../components/SelectionPopover.vue'
import TtsPlayerBar from '../components/TtsPlayerBar.vue'
import {
  applyHighlightsToDOM,
  extractSelectionAnchor,
  findHighlightElement,
  type SelectionAnchor,
} from '../reader/highlightEngine'
import {
  clearTtsHighlight,
  extractSentencesFromProse,
  highlightTtsSentence,
  type ReadableSentence,
} from '../reader/ttsEngine'
import { VIVUT_VOICES, synthesizeViVutWavBlob } from '../reader/vivutEngine'
import { useAppStore } from '../stores/appStore'
import type {
  Bookmark,
  ChapterContent,
  Highlight,
  HighlightColor,
  HighlightStyle,
  ReadingHistoryEntry,
  SearchHit,
  TTSVoice,
} from '../types/models'

const store = useAppStore()

const payload = computed(() => store.activeBook!)
const isPdf = computed(() => payload.value.book.format === 'pdf')
const pdfTotalPages = ref(payload.value.metadata.totalPages || 1)
const chapter = ref<ChapterContent>(payload.value.chapter)
const chapterIndex = ref(payload.value.chapter.chapterIndex)
const sidebarOpen = ref(store.settings.sidebarPinned)
const settingsOpen = ref(false)
const historyOpen = ref(false)
const detailsOpen = ref(false)
const loadingChapter = ref(false)

// Forward stack for Redo after going back in 15-item history
interface NavSnapshot {
  chapterIndex: number
  chapterHref: string
  chapterTitle: string
  charOffset: number
  pageEstimate: number
  excerpt: string
}
const forwardStack = ref<NavSnapshot[]>([])
let burstOrigin: NavSnapshot | null = null
let burstSteps = 0
let burstTimer: number | undefined

// Pagination state
const viewportRef = ref<HTMLElement | null>(null)
const proseRef = ref<HTMLElement | null>(null)
const viewportWidth = ref(900)
const viewportHeight = ref(680)
const spreadIndex = ref(0)
const totalSpreads = ref(1)

// Selection Popover & Highlight state
interface PopoverState {
  open: boolean
  x: number
  y: number
  placement: 'above' | 'below'
  selectedText: string
  anchor: SelectionAnchor | null
  existingHighlightId: string | null
  style: HighlightStyle
  color: HighlightColor
  note: string
}

const lastUsedStyle = ref<HighlightStyle>('highlight')
const lastUsedColor = ref<HighlightColor>('yellow')
const popover = ref<PopoverState>({
  open: false,
  x: 0,
  y: 0,
  placement: 'above',
  selectedText: '',
  anchor: null,
  existingHighlightId: null,
  style: 'highlight',
  color: 'yellow',
  note: '',
})

const sidebarSearchQuery = ref('')
const sidebarSearchSeq = ref(0)

// Text-to-Speech (Edge Neural TTS + Offline Windows SAPI fallback)
const ttsOpen = ref(false)
const ttsPlaying = ref(false)
const ttsLoading = ref(false)
const ttsVoices = ref<TTSVoice[]>([])
const ttsVoiceId = ref(store.settings.ttsVoice || 'vi-VN-HoaiMyNeural')
const ttsRate = ref(store.settings.ttsRate > 0 ? store.settings.ttsRate : 1.0)
const ttsSentences = ref<ReadableSentence[]>([])
const ttsIndex = ref(0)
const ttsActiveEngine = ref<'vivut' | 'piper' | 'edge' | 'system'>('edge')
let ttsAudio: HTMLAudioElement | null = null
let ttsAudioBlobUrl: string | null = null
let ttsAudioLoadedIdx = -1
let ttsAudioLoadedKey = ''
let activeSystemUtterance: SpeechSynthesisUtterance | null = null
let ttsSessionId = 0
let ttsPrefetchTimer: number | undefined
const ttsPrefetchCache = new Map<string, Promise<string>>()
const vivutBlobCache = new Map<string, Promise<Blob>>()
const ttsLastOffsetMap = new Map<string, number>()

function ttsPosKey(bookHash: string, chapIdx: number): string {
  return `phoenix_tts_pos:${bookHash}:${chapIdx}`
}

function saveTtsPosition(bookHash: string, chapIdx: number, charOffset: number) {
  const key = ttsPosKey(bookHash, chapIdx)
  ttsLastOffsetMap.set(key, charOffset)
  try {
    localStorage.setItem(key, String(charOffset))
  } catch {
    // ignore storage quota errors
  }
}

function loadTtsPosition(bookHash: string, chapIdx: number): number | null {
  const key = ttsPosKey(bookHash, chapIdx)
  if (ttsLastOffsetMap.has(key)) return ttsLastOffsetMap.get(key) ?? null
  try {
    const raw = localStorage.getItem(key)
    if (raw !== null) {
      const n = Number(raw)
      if (Number.isFinite(n) && n >= 0) {
        ttsLastOffsetMap.set(key, n)
        return n
      }
    }
  } catch {
    // ignore
  }
  return null
}

const chapterHighlights = computed(() =>
  (payload.value.highlights ?? []).filter((h) => !h.deleted && h.chapterIndex === chapterIndex.value),
)

let resizeObserver: ResizeObserver | null = null
let progressTimer: number | undefined
let wheelLock = false

const isScrollMode = computed(() => store.settings.layoutMode === 'scroll')
const effectiveTwoCol = computed(
  () => store.settings.layoutMode === 'two-col' && viewportWidth.value >= 820,
)
const columnGap = computed(() => (effectiveTwoCol.value ? 64 : 40))

const columnWidth = computed(() => {
  if (effectiveTwoCol.value) {
    return Math.max(240, Math.floor((viewportWidth.value - columnGap.value) / 2))
  }
  return Math.max(280, viewportWidth.value)
})

const stepWidth = computed(() => {
  if (effectiveTwoCol.value) {
    return columnWidth.value * 2 + columnGap.value * 2
  }
  return columnWidth.value + columnGap.value
})

const fontFamilyCSS = computed(() => {
  switch (store.settings.fontFamily) {
    case 'be-vietnam':
      return '"Be Vietnam Pro", "Inter Variable", sans-serif'
    case 'system':
      return '"Segoe UI Variable", "Segoe UI", system-ui, sans-serif'
    default:
      return '"Inter Variable", "Inter", "Be Vietnam Pro", system-ui, sans-serif'
  }
})

const proseStyle = computed(() => {
  const base: Record<string, string> = {
    fontFamily: fontFamilyCSS.value,
    fontSize: `${store.settings.fontSize}px`,
    fontWeight: `${store.settings.fontWeight}`,
    lineHeight: `${store.settings.lineHeight}`,
    '--reader-paragraph-gap': `${store.settings.paragraphGap}px`,
  }
  if (!isScrollMode.value) {
    base.height = `${viewportHeight.value}px`
    base.columnWidth = `${columnWidth.value}px`
    base.columnGap = `${columnGap.value}px`
    base.columnFill = 'auto'
    base.transform = `translateX(-${spreadIndex.value * stepWidth.value}px)`
  }
  return base
})

const currentPage = computed(() => {
  if (isPdf.value) {
    return Math.min(pdfTotalPages.value, Math.max(1, chapterIndex.value + 1))
  }
  const ch = chapter.value
  if (totalSpreads.value <= 1) return ch.startPage
  const ratio = spreadIndex.value / Math.max(1, totalSpreads.value - 1)
  const offset = Math.round(ratio * Math.max(0, ch.pageCount - 1))
  return Math.min(ch.totalPages, ch.startPage + offset)
})

const effectiveTotalPages = computed(() =>
  isPdf.value ? pdfTotalPages.value : payload.value.metadata.totalPages,
)

const overallPercent = computed(() => {
  const total = Math.max(1, effectiveTotalPages.value)
  if (chapterIndex.value === 0 && spreadIndex.value === 0 && currentPage.value <= 1) {
    return payload.value.book.progressPercent > 0 ? payload.value.book.progressPercent : 0
  }
  const pct = (currentPage.value / total) * 100
  return Math.min(100, Math.max(0.1, Number(pct.toFixed(2))))
})

const formattedFooterPercent = computed(() => {
  const pct = overallPercent.value
  if (pct > 0 && pct < 1) return `${pct.toFixed(1)}%`
  return `${Math.round(pct)}%`
})

const historyList = computed(() => payload.value.history ?? [])

// Detect if current visible page/spread is already bookmarked
const currentPageBookmark = computed<Bookmark | null>(() => {
  const tol = effectiveTwoCol.value ? 1 : 0
  return (
    (payload.value.bookmarks ?? []).find(
      (b) =>
        !b.deleted &&
        b.chapterIndex === chapterIndex.value &&
        Math.abs(b.pageEstimate - currentPage.value) <= tol,
    ) ?? null
  )
})

function buildCurrentSnapshot(): NavSnapshot {
  const ch = chapter.value
  const approxOffset =
    totalSpreads.value > 1 ? Math.floor((spreadIndex.value / totalSpreads.value) * ch.charCount) : 0
  return {
    chapterIndex: ch.chapterIndex,
    chapterHref: ch.chapterHref,
    chapterTitle: ch.chapterTitle,
    charOffset: approxOffset,
    pageEstimate: currentPage.value,
    excerpt: ch.plainText.slice(approxOffset, approxOffset + 90).trim(),
  }
}

async function recordHistoryPoint(snap?: NavSnapshot) {
  const s = snap ?? buildCurrentSnapshot()
  try {
    const updated = await api.pushReadingHistory({
      bookHash: payload.value.book.hash,
      chapterIndex: s.chapterIndex,
      chapterHref: s.chapterHref,
      chapterTitle: s.chapterTitle,
      charOffset: s.charOffset,
      pageEstimate: s.pageEstimate,
      excerpt: s.excerpt,
    })
    store.setHistory(updated ?? [])
  } catch {
    // non-fatal
  }
}

function trackPageFlipBurst() {
  if (!burstOrigin) {
    burstOrigin = buildCurrentSnapshot()
  }
  burstSteps++
  if (burstTimer) window.clearTimeout(burstTimer)
  burstTimer = window.setTimeout(() => {
    if (burstSteps >= 3 && burstOrigin) {
      forwardStack.value = []
      void recordHistoryPoint(burstOrigin)
    }
    burstOrigin = null
    burstSteps = 0
  }, 2200)
}

async function navigateToPosition(
  targetChapterIndex: number,
  targetCharOffset: number,
  recordBeforeJump = true,
) {
  if (recordBeforeJump) {
    forwardStack.value = []
    await recordHistoryPoint()
  }
  if (targetChapterIndex !== chapterIndex.value) {
    await loadChapter(targetChapterIndex, false)
  } else {
    closePopover()
  }
  await nextTick()
  if (!isScrollMode.value && chapter.value.charCount > 0 && totalSpreads.value > 1) {
    const ratio = targetCharOffset / chapter.value.charCount
    spreadIndex.value = Math.min(totalSpreads.value - 1, Math.max(0, Math.floor(ratio * totalSpreads.value)))
    scheduleProgressSave()
  }
}

async function goBackHistory() {
  const list = historyList.value
  if (list.length === 0) return
  const cur = buildCurrentSnapshot()
  // Pick the newest history entry that differs from current location
  const targetIdx = list.findIndex(
    (h) => h.chapterIndex !== cur.chapterIndex || Math.abs(h.pageEstimate - cur.pageEstimate) > 0,
  )
  const target = targetIdx >= 0 ? list[targetIdx] : list[0]
  forwardStack.value.push(cur)
  // Rotate remaining history in UI until next push
  store.setHistory(list.filter((h) => h.id !== target.id))
  await navigateToPosition(target.chapterIndex, target.charOffset, false)
  store.showToast(`Đã quay lại ${target.chapterTitle} · Tr. ${target.pageEstimate}`)
}

async function goForwardHistory() {
  const next = forwardStack.value.pop()
  if (!next) return
  await recordHistoryPoint()
  await navigateToPosition(next.chapterIndex, next.charOffset, false)
}

async function jumpToHistoryEntry(entry: ReadingHistoryEntry) {
  historyOpen.value = false
  await navigateToPosition(entry.chapterIndex, entry.charOffset, true)
}

async function jumpToBookmark(bm: Bookmark) {
  await navigateToPosition(bm.chapterIndex, bm.charOffset, true)
}

async function handleSelectChapterFromTOC(targetIdx: number) {
  if (targetIdx === chapterIndex.value) return
  forwardStack.value = []
  await recordHistoryPoint()
  await loadChapter(targetIdx, false)
}

function formatHistoryTime(ts: number): string {
  if (!ts) return ''
  return new Date(ts).toLocaleTimeString('vi-VN', { hour: '2-digit', minute: '2-digit' })
}

async function recalcSpreads(jumpToLast = false) {
  await nextTick()
  if (!viewportRef.value || !proseRef.value || isScrollMode.value) return
  const rect = viewportRef.value.getBoundingClientRect()
  viewportWidth.value = Math.max(300, Math.floor(rect.width))
  viewportHeight.value = Math.max(240, Math.floor(rect.height))

  await nextTick()
  const sw = proseRef.value.scrollWidth
  const step = Math.max(1, stepWidth.value)
  const count = Math.max(1, Math.ceil((sw + columnGap.value - 4) / step))
  totalSpreads.value = count
  if (jumpToLast) {
    spreadIndex.value = count - 1
  } else if (spreadIndex.value >= count) {
    spreadIndex.value = count - 1
  }
}

async function loadChapter(idx: number, jumpToEnd = false, keepTts = false) {
  const maxIdx = (isPdf.value ? pdfTotalPages.value : payload.value.metadata.chapterCount) - 1
  if (idx < 0 || idx > maxIdx || loadingChapter.value) return
  closePopover()
  if (!keepTts && ttsOpen.value) {
    closeTts()
  }
  if (isPdf.value) {
    chapterIndex.value = idx
    chapter.value = {
      ...chapter.value,
      chapterIndex: idx,
      chapterHref: `page-${idx + 1}`,
      chapterTitle: `Trang ${idx + 1}`,
      startPage: idx + 1,
      totalPages: pdfTotalPages.value,
    }
    scheduleProgressSave()
    return
  }
  loadingChapter.value = true
  try {
    const ch = await api.getChapter(payload.value.book.hash, idx)
    chapter.value = ch
    chapterIndex.value = idx
    spreadIndex.value = 0
    await nextTick()
    renderChapterHighlights()
    if (isScrollMode.value && viewportRef.value) {
      viewportRef.value.scrollTop = 0
    } else {
      await recalcSpreads(jumpToEnd)
    }
    scheduleProgressSave()
    if (!store.settings.sidebarPinned) {
      sidebarOpen.value = false
    }
  } finally {
    loadingChapter.value = false
  }
}

function renderChapterHighlights() {
  if (!proseRef.value) return
  applyHighlightsToDOM(proseRef.value, chapterHighlights.value)
}

function closePopover() {
  popover.value.open = false
}

function computePopoverCoords(rect: DOMRect): { x: number; y: number; placement: 'above' | 'below' } {
  const centerX = rect.left + rect.width / 2
  const clampedX = Math.min(window.innerWidth - 180, Math.max(180, centerX))
  if (rect.top > 150) {
    return { x: clampedX, y: rect.top - 10, placement: 'above' }
  }
  return { x: clampedX, y: rect.bottom + 10, placement: 'below' }
}

function handleProseMouseUp(e: MouseEvent) {
  // Let the browser finalize selection before reading it
  window.setTimeout(() => {
    if (!proseRef.value) return
    const sel = window.getSelection()
    if (sel && !sel.isCollapsed && sel.toString().trim().length > 0) {
      const anchor = extractSelectionAnchor(proseRef.value, sel)
      if (anchor) {
        const pos = computePopoverCoords(anchor.rect)
        popover.value = {
          open: true,
          x: pos.x,
          y: pos.y,
          placement: pos.placement,
          selectedText: anchor.textQuote.exact,
          anchor,
          existingHighlightId: null,
          style: lastUsedStyle.value,
          color: lastUsedColor.value,
          note: '',
        }
        return
      }
    }

    // Check if user clicked an existing highlight mark
    const target = e.target as HTMLElement | null
    const markEl = target?.closest('mark[data-highlight-id]') as HTMLElement | null
    if (markEl?.dataset.highlightId) {
      const hl = payload.value.highlights.find((h) => h.id === markEl.dataset.highlightId)
      if (hl) {
        const rect = markEl.getBoundingClientRect()
        const pos = computePopoverCoords(rect)
        popover.value = {
          open: true,
          x: pos.x,
          y: pos.y,
          placement: pos.placement,
          selectedText: hl.textQuote.exact,
          anchor: {
            startOffset: hl.startOffset,
            endOffset: hl.endOffset,
            textQuote: hl.textQuote,
            rect,
          },
          existingHighlightId: hl.id,
          style: hl.style,
          color: hl.color,
          note: hl.note ?? '',
        }
        return
      }
    }

    closePopover()
  }, 10)
}

async function handleCopySelection() {
  const text = popover.value.selectedText
  if (!text) return
  await navigator.clipboard.writeText(text)
  store.showToast('Đã sao chép đoạn văn bản')
  window.getSelection()?.removeAllRanges()
  closePopover()
}

async function handleApplyHighlight(opts: {
  style: HighlightStyle
  color: HighlightColor
  note?: string
}) {
  lastUsedStyle.value = opts.style
  lastUsedColor.value = opts.color

  const existingId = popover.value.existingHighlightId
  const existing = existingId
    ? payload.value.highlights.find((h) => h.id === existingId)
    : undefined
  const anchor = popover.value.anchor
  if (!existing && !anchor) return

  const saved = await api.saveHighlight({
    id: existing?.id ?? '',
    bookHash: payload.value.book.hash,
    chapterHref: existing?.chapterHref ?? chapter.value.chapterHref,
    chapterIndex: existing?.chapterIndex ?? chapterIndex.value,
    startOffset: existing?.startOffset ?? anchor!.startOffset,
    endOffset: existing?.endOffset ?? anchor!.endOffset,
    textQuote: existing?.textQuote ?? anchor!.textQuote,
    style: opts.style,
    color: opts.color,
    note: opts.note !== undefined ? opts.note : (existing?.note ?? ''),
  })

  const nextList = existing
    ? payload.value.highlights.map((h) => (h.id === saved.id ? saved : h))
    : [...payload.value.highlights, saved]
  store.setHighlights(nextList)
  popover.value.existingHighlightId = saved.id
  popover.value.style = saved.style
  popover.value.color = saved.color
  popover.value.note = saved.note ?? ''

  window.getSelection()?.removeAllRanges()
  await nextTick()
  renderChapterHighlights()
}

async function handleSaveNote(opts: { style: HighlightStyle; color: HighlightColor; note: string }) {
  await handleApplyHighlight(opts)
  store.showToast(opts.note ? 'Đã lưu ghi chú' : 'Đã cập nhật highlight')
  closePopover()
}

async function handleDeleteActiveHighlight() {
  const id = popover.value.existingHighlightId
  if (!id) return
  await removeHighlight(id)
  closePopover()
  store.showToast('Đã xóa highlight')
}

function handleSearchSelection(query: string) {
  closePopover()
  window.getSelection()?.removeAllRanges()
  sidebarOpen.value = true
  sidebarSearchQuery.value = query.slice(0, 80)
  sidebarSearchSeq.value++
}

function pickDefaultVoiceForBook(voices: TTSVoice[], lang: string): string {
  const norm = (lang || 'vi').toLowerCase().split('-')[0]
  const match = voices.find((v) => v.engine === 'edge' && v.language === norm)
  return match?.id || voices[0]?.id || 'vi-VN-HoaiMyNeural'
}

function dataUriToBlobUrl(dataUri: string): string {
  const comma = dataUri.indexOf(',')
  if (comma < 0) return dataUri
  const header = dataUri.slice(0, comma)
  const mimeMatch = header.match(/data:([^;]+);/)
  const mime = mimeMatch ? mimeMatch[1] : 'audio/mpeg'
  const b64 = dataUri.slice(comma + 1)
  const bin = atob(b64)
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) {
    bytes[i] = bin.charCodeAt(i)
  }
  return URL.createObjectURL(new Blob([bytes], { type: mime }))
}

function disposeTtsAudio() {
  if (ttsAudio) {
    ttsAudio.onended = null
    ttsAudio.onerror = null
    ttsAudio.pause()
    ttsAudio = null
  }
  if (ttsAudioBlobUrl) {
    URL.revokeObjectURL(ttsAudioBlobUrl)
    ttsAudioBlobUrl = null
  }
  ttsAudioLoadedIdx = -1
  ttsAudioLoadedKey = ''
}

function stopTtsAudioOnly() {
  ttsSessionId++
  if (ttsPrefetchTimer) {
    window.clearTimeout(ttsPrefetchTimer)
    ttsPrefetchTimer = undefined
  }
  disposeTtsAudio()
  activeSystemUtterance = null
  window.speechSynthesis?.cancel()
}

function closeTts() {
  stopTtsAudioOnly()
  ttsOpen.value = false
  ttsPlaying.value = false
  ttsLoading.value = false
  if (proseRef.value) clearTtsHighlight(proseRef.value)
}

function getOrSynthesizeAudioUrl(text: string, voiceId: string, rate: number): Promise<string> {
  const key = `${voiceId}|${rate}|${text}`
  if (voiceId.startsWith('vivut:')) {
    let blobPromise = vivutBlobCache.get(key)
    if (!blobPromise) {
      blobPromise = synthesizeViVutWavBlob(text, voiceId, rate)
      if (vivutBlobCache.size > 20) vivutBlobCache.clear()
      vivutBlobCache.set(key, blobPromise)
      blobPromise.catch(() => {
        vivutBlobCache.delete(key)
      })
    }
    return blobPromise.then((blob) => URL.createObjectURL(blob))
  }
  const existing = ttsPrefetchCache.get(key)
  if (existing) return existing.then((uri) => dataUriToBlobUrl(uri))
  const promise = api.synthesizeTTS(text, voiceId, rate).then((r) => r.audioDataUri)
  if (ttsPrefetchCache.size > 30) ttsPrefetchCache.clear()
  ttsPrefetchCache.set(key, promise)
  promise.catch(() => {
    ttsPrefetchCache.delete(key)
  })
  return promise.then((uri) => dataUriToBlobUrl(uri))
}

function prefetchAudioSegment(text: string, voiceId: string, rate: number): Promise<unknown> {
  const key = `${voiceId}|${rate}|${text}`
  if (voiceId.startsWith('vivut:')) {
    if (vivutBlobCache.has(key)) return vivutBlobCache.get(key)!
    const p = synthesizeViVutWavBlob(text, voiceId, rate)
    if (vivutBlobCache.size > 20) vivutBlobCache.clear()
    vivutBlobCache.set(key, p)
    p.catch(() => vivutBlobCache.delete(key))
    return p
  }
  if (ttsPrefetchCache.has(key)) return ttsPrefetchCache.get(key)!
  const p = api.synthesizeTTS(text, voiceId, rate).then((r) => r.audioDataUri)
  if (ttsPrefetchCache.size > 30) ttsPrefetchCache.clear()
  ttsPrefetchCache.set(key, p)
  p.catch(() => ttsPrefetchCache.delete(key))
  return p
}

function scrollToTtsSpan(span: HTMLElement | null) {
  if (!span || !proseRef.value) return
  if (isScrollMode.value) {
    span.scrollIntoView({ block: 'center', behavior: 'smooth' })
  } else {
    const spanRect = span.getBoundingClientRect()
    const proseRect = proseRef.value.getBoundingClientRect()
    const relLeft = spanRect.left - proseRect.left
    const targetSpread = Math.floor(Math.max(0, relLeft) / Math.max(1, stepWidth.value))
    const clamped = Math.min(totalSpreads.value - 1, Math.max(0, targetSpread))
    if (clamped !== spreadIndex.value) {
      spreadIndex.value = clamped
      scheduleProgressSave()
    }
  }
}

async function advanceTtsSentence() {
  if (!ttsOpen.value || !ttsPlaying.value) return
  if (ttsIndex.value + 1 < ttsSentences.value.length) {
    await playTtsAt(ttsIndex.value + 1)
    return
  }
  if (chapterIndex.value + 1 < payload.value.metadata.chapterCount) {
    await loadChapter(chapterIndex.value + 1, false, true)
    await nextTick()
    if (!proseRef.value || !ttsOpen.value) return
    ttsSentences.value = extractSentencesFromProse(proseRef.value)
    if (ttsSentences.value.length > 0) {
      await playTtsAt(0)
      return
    }
  }
  ttsPlaying.value = false
  store.showToast('Đã đọc hết sách')
}

function splitForSystemTts(text: string, maxLen = 170): string[] {
  const parts: string[] = []
  const rawSentences = text.match(/[^.!?\u2026;]+(?:[.!?\u2026;]+["”’)\]]*|$)/g) ?? [text]
  for (const s of rawSentences) {
    const trimmed = s.trim()
    if (!trimmed) continue
    if (trimmed.length <= maxLen) {
      parts.push(trimmed)
      continue
    }
    // Split overly long sentences on commas/spaces so WebView2 SAPI never truncates mid-utterance
    let rest = trimmed
    while (rest.length > maxLen) {
      let cut = rest.lastIndexOf(',', maxLen)
      if (cut < maxLen * 0.4) cut = rest.lastIndexOf(' ', maxLen)
      if (cut <= 0) cut = maxLen
      parts.push(rest.slice(0, cut + 1).trim())
      rest = rest.slice(cut + 1).trim()
    }
    if (rest) parts.push(rest)
  }
  return parts.length > 0 ? parts : [text]
}

function speakWithSystemTTS(text: string, session: number) {
  if (!window.speechSynthesis) {
    ttsPlaying.value = false
    store.showToast('Thiết bị không hỗ trợ giọng đọc Offline')
    return
  }
  ttsActiveEngine.value = 'system'
  ttsLoading.value = false
  window.speechSynthesis.cancel()

  const segments = splitForSystemTts(text)
  const lang = payload.value.book.language?.startsWith('en') ? 'en-US' : 'vi-VN'
  let segIdx = 0

  const speakNextSegment = () => {
    if (session !== ttsSessionId || !ttsPlaying.value) return
    if (segIdx >= segments.length) {
      activeSystemUtterance = null
      void advanceTtsSentence()
      return
    }
    const utter = new SpeechSynthesisUtterance(segments[segIdx])
    utter.rate = ttsRate.value
    utter.lang = lang
    activeSystemUtterance = utter // Keep strong reference to prevent Chromium/WebView2 GC mid-speech
    utter.onend = () => {
      if (session !== ttsSessionId || !ttsPlaying.value) return
      segIdx++
      speakNextSegment()
    }
    utter.onerror = (ev) => {
      if (session !== ttsSessionId) return
      if (ev.error === 'canceled' || ev.error === 'interrupted') return
      activeSystemUtterance = null
      ttsPlaying.value = false
    }
    window.speechSynthesis.speak(utter)
  }

  speakNextSegment()
}

async function playTtsAt(idx: number) {
  if (!proseRef.value || idx < 0 || idx >= ttsSentences.value.length) return
  stopTtsAudioOnly()
  const session = ttsSessionId
  ttsIndex.value = idx
  ttsPlaying.value = true

  const sentence = ttsSentences.value[idx]
  saveTtsPosition(payload.value.book.hash, chapterIndex.value, sentence.startOffset)
  const span = highlightTtsSentence(proseRef.value, sentence.startOffset, sentence.endOffset)
  scrollToTtsSpan(span)

  // Sticky Engine Mode: only use Windows Offline when user explicitly selects "system"
  if (ttsVoiceId.value === 'system') {
    speakWithSystemTTS(sentence.text, session)
    return
  }

  ttsLoading.value = true
  try {
    const voiceAtStart = ttsVoiceId.value
    const rateAtStart = ttsRate.value
    const blobUrl = await getOrSynthesizeAudioUrl(sentence.text, voiceAtStart, rateAtStart)
    if (session !== ttsSessionId || !ttsPlaying.value) {
      URL.revokeObjectURL(blobUrl)
      return
    }

    ttsActiveEngine.value = voiceAtStart.startsWith('vivut:')
      ? 'vivut'
      : voiceAtStart.startsWith('piper:')
        ? 'piper'
        : 'edge'
    ttsLoading.value = false

    const audio = new Audio(blobUrl)
    ttsAudio = audio
    ttsAudioBlobUrl = blobUrl
    ttsAudioLoadedIdx = idx
    ttsAudioLoadedKey = `${voiceAtStart}|${rateAtStart}`

    audio.onended = () => {
      if (session !== ttsSessionId || !ttsPlaying.value) return
      void advanceTtsSentence()
    }
    audio.onerror = () => {
      if (session !== ttsSessionId || !ttsPlaying.value) return
      ttsPlaying.value = false
      store.showToast('Lỗi phát file âm thanh — bấm Play để phát lại')
    }
    await audio.play()

    // Lookahead pre-buffer: sequentially cache next 3 segments (~90s audio cushion)
    ttsPrefetchTimer = window.setTimeout(async () => {
      for (const offset of [1, 2, 3]) {
        if (session !== ttsSessionId || !ttsPlaying.value) return
        const nextIdx = idx + offset
        if (nextIdx >= ttsSentences.value.length) break
        const nextText = ttsSentences.value[nextIdx].text
        try {
          await prefetchAudioSegment(nextText, voiceAtStart, rateAtStart)
        } catch {
          // ignore background prefetch error; foreground play will retry cleanly
        }
      }
    }, 300)
  } catch {
    if (session !== ttsSessionId || !ttsPlaying.value) return
    // One automatic silent retry before pausing, to absorb brief network blips without stopping playback
    try {
      await new Promise((r) => window.setTimeout(r, 400))
      if (session !== ttsSessionId || !ttsPlaying.value) return
      const blobUrl = await getOrSynthesizeAudioUrl(sentence.text, ttsVoiceId.value, ttsRate.value)
      if (session !== ttsSessionId || !ttsPlaying.value) {
        URL.revokeObjectURL(blobUrl)
        return
      }
      ttsActiveEngine.value = ttsVoiceId.value.startsWith('vivut:')
        ? 'vivut'
        : ttsVoiceId.value.startsWith('piper:')
          ? 'piper'
          : 'edge'
      ttsLoading.value = false
      const audio = new Audio(blobUrl)
      ttsAudio = audio
      ttsAudioBlobUrl = blobUrl
      ttsAudioLoadedIdx = idx
      ttsAudioLoadedKey = `${ttsVoiceId.value}|${ttsRate.value}`
      audio.onended = () => {
        if (session !== ttsSessionId || !ttsPlaying.value) return
        void advanceTtsSentence()
      }
      await audio.play()
      return
    } catch {
      if (session !== ttsSessionId || !ttsPlaying.value) return
      ttsLoading.value = false
      ttsPlaying.value = false
      store.showToast('Lỗi tổng hợp giọng đọc — bấm Play để thử lại hoặc chọn giọng khác', 4500)
    }
  }
}

async function startTts(startCharOffset?: number) {
  if (isPdf.value || !proseRef.value) {
    store.showToast('TTS hiện hỗ trợ các định dạng văn bản (EPUB, TXT, MD, DOCX, MOBI/AZW3)')
    return
  }
  const list = extractSentencesFromProse(proseRef.value)
  if (list.length === 0) {
    store.showToast('Chương này không có văn bản để đọc')
    return
  }
  ttsSentences.value = list
  ttsOpen.value = true

  let startIdx = 0
  if (startCharOffset !== undefined) {
    const found = list.findIndex((s) => s.endOffset > startCharOffset)
    if (found >= 0) startIdx = found
  } else {
    const savedOffset = loadTtsPosition(payload.value.book.hash, chapterIndex.value)
    if (savedOffset !== null) {
      const found = list.findIndex((s) => s.endOffset > savedOffset)
      if (found >= 0) startIdx = found
    } else if (totalSpreads.value > 1 && chapter.value.charCount > 0) {
      const approx = Math.floor((spreadIndex.value / totalSpreads.value) * chapter.value.charCount)
      const found = list.findIndex((s) => s.endOffset >= approx)
      if (found >= 0) startIdx = found
    }
  }
  await playTtsAt(startIdx)
}

function toggleTtsPlay() {
  if (!ttsOpen.value) {
    void startTts()
    return
  }
  if (ttsPlaying.value) {
    ttsPlaying.value = false
    if ((ttsActiveEngine.value === 'vivut' || ttsActiveEngine.value === 'edge' || ttsActiveEngine.value === 'piper') && ttsAudio && !ttsAudio.ended) {
      // Instant pause: keep loaded audio & exact playback position
      ttsAudio.pause()
      return
    }
    if (ttsActiveEngine.value === 'system' && window.speechSynthesis?.speaking) {
      window.speechSynthesis.pause()
      return
    }
    stopTtsAudioOnly()
  } else {
    const currentKey = `${ttsVoiceId.value}|${ttsRate.value}`
    if (
      ttsVoiceId.value !== 'system' &&
      ttsAudio &&
      !ttsAudio.ended &&
      ttsAudioLoadedIdx === ttsIndex.value &&
      ttsAudioLoadedKey === currentKey
    ) {
      // Instant resume (0ms) from exact paused millisecond
      ttsPlaying.value = true
      void ttsAudio.play().catch(() => {
        void playTtsAt(ttsIndex.value)
      })
      return
    }
    if (ttsVoiceId.value === 'system' && window.speechSynthesis?.paused) {
      ttsPlaying.value = true
      window.speechSynthesis.resume()
      return
    }
    void playTtsAt(ttsIndex.value)
  }
}

function handleTtsChangeVoice(voiceId: string) {
  ttsVoiceId.value = voiceId
  ttsPrefetchCache.clear()
  void store.updateSettings({ ttsVoice: voiceId })
  if (ttsPlaying.value) {
    void playTtsAt(ttsIndex.value)
  }
}

function handleTtsChangeRate(rate: number) {
  ttsRate.value = rate
  ttsPrefetchCache.clear()
  void store.updateSettings({ ttsRate: rate })
  if (ttsPlaying.value) {
    void playTtsAt(ttsIndex.value)
  }
}

function handleSpeakSelection() {
  const startOff = popover.value.anchor?.startOffset
  closePopover()
  window.getSelection()?.removeAllRanges()
  void startTts(startOff)
}

async function jumpToHighlight(hl: Highlight) {
  forwardStack.value = []
  await recordHistoryPoint()
  if (hl.chapterIndex !== chapterIndex.value) {
    await loadChapter(hl.chapterIndex, false)
  } else {
    closePopover()
  }
  await nextTick()
  renderChapterHighlights()
  if (!proseRef.value || !viewportRef.value) return
  const markEl = findHighlightElement(proseRef.value, hl.id)
  if (!markEl) return

  if (isScrollMode.value) {
    markEl.scrollIntoView({ block: 'center', behavior: 'smooth' })
  } else {
    // Compute which horizontal spread contains this highlight mark
    const markRect = markEl.getBoundingClientRect()
    const proseRect = proseRef.value.getBoundingClientRect()
    const relativeLeft = markRect.left - proseRect.left
    const targetSpread = Math.floor(Math.max(0, relativeLeft) / Math.max(1, stepWidth.value))
    spreadIndex.value = Math.min(totalSpreads.value - 1, Math.max(0, targetSpread))
    scheduleProgressSave()
  }
  markEl.classList.add('eb-hl-pulse')
  window.setTimeout(() => markEl.classList.remove('eb-hl-pulse'), 1300)
}

async function jumpToSearchHit(hit: SearchHit) {
  await navigateToPosition(hit.chapterIndex, hit.charOffset, true)
}

async function nextPage() {
  closePopover()
  if (isPdf.value) {
    const step = store.settings.layoutMode === 'two-col' ? 2 : 1
    const nextIdx = Math.min(pdfTotalPages.value - 1, chapterIndex.value + step)
    if (nextIdx !== chapterIndex.value) {
      trackPageFlipBurst()
      await loadChapter(nextIdx, false)
    }
    return
  }
  if (isScrollMode.value) {
    forwardStack.value = []
    await recordHistoryPoint()
    await loadChapter(chapterIndex.value + 1)
    return
  }
  if (spreadIndex.value < totalSpreads.value - 1) {
    trackPageFlipBurst()
    spreadIndex.value++
    scheduleProgressSave()
  } else if (chapterIndex.value < payload.value.metadata.chapterCount - 1) {
    forwardStack.value = []
    await recordHistoryPoint()
    await loadChapter(chapterIndex.value + 1, false)
  }
}

async function prevPage() {
  closePopover()
  if (isPdf.value) {
    const step = store.settings.layoutMode === 'two-col' ? 2 : 1
    const prevIdx = Math.max(0, chapterIndex.value - step)
    if (prevIdx !== chapterIndex.value) {
      trackPageFlipBurst()
      await loadChapter(prevIdx, false)
    }
    return
  }
  if (isScrollMode.value) {
    forwardStack.value = []
    await recordHistoryPoint()
    await loadChapter(chapterIndex.value - 1)
    return
  }
  if (spreadIndex.value > 0) {
    trackPageFlipBurst()
    spreadIndex.value--
    scheduleProgressSave()
  } else if (chapterIndex.value > 0) {
    forwardStack.value = []
    await recordHistoryPoint()
    await loadChapter(chapterIndex.value - 1, true)
  }
}

function scheduleProgressSave(immediate = false): Promise<void> {
  if (progressTimer) window.clearTimeout(progressTimer)
  const commit = async () => {
    const active = store.activeBook
    if (!active) return
    const ch = chapter.value
    const approxOffset =
      totalSpreads.value > 1
        ? Math.floor((spreadIndex.value / totalSpreads.value) * ch.charCount)
        : 0
    const excerpt = ch.plainText.slice(approxOffset, approxOffset + 40)
    const pct = overallPercent.value
    active.book.progressPercent = pct
    active.book.currentChapter = ch.chapterIndex
    active.book.currentCharOffset = approxOffset
    try {
      await api.saveProgress({
        bookHash: active.book.hash,
        chapterIndex: ch.chapterIndex,
        chapterHref: ch.chapterHref,
        chapterTitle: ch.chapterTitle,
        charOffset: approxOffset,
        progressPercent: pct,
        textQuote: {
          prefix: ch.plainText.slice(Math.max(0, approxOffset - 24), approxOffset),
          exact: excerpt,
          suffix: ch.plainText.slice(approxOffset + 40, approxOffset + 64),
        },
      })
    } catch {
      // silent background save
    }
  }
  if (immediate) {
    return commit()
  }
  progressTimer = window.setTimeout(() => {
    void commit()
  }, 500)
  return Promise.resolve()
}

function handleScrollProgress() {
  if (!isScrollMode.value || !viewportRef.value) return
  const el = viewportRef.value
  const maxScroll = Math.max(1, el.scrollHeight - el.clientHeight)
  const ratio = Math.min(1, Math.max(0, el.scrollTop / maxScroll))
  totalSpreads.value = Math.max(2, chapter.value.pageCount)
  spreadIndex.value = Math.round(ratio * (totalSpreads.value - 1))
  void scheduleProgressSave()
}

async function toggleCurrentBookmark() {
  const existing = currentPageBookmark.value
  if (existing) {
    await removeBookmark(existing.id)
    store.showToast(`Đã bỏ đánh dấu trang ${existing.pageEstimate}`)
    return
  }
  const ch = chapter.value
  const approxOffset =
    totalSpreads.value > 1 ? Math.floor((spreadIndex.value / totalSpreads.value) * ch.charCount) : 0
  const excerpt = ch.plainText.slice(approxOffset, approxOffset + 120).trim()
  const bm = await api.addBookmark({
    bookHash: payload.value.book.hash,
    chapterHref: ch.chapterHref,
    chapterIndex: ch.chapterIndex,
    chapterTitle: ch.chapterTitle,
    charOffset: approxOffset,
    pageEstimate: currentPage.value,
    excerpt,
  })
  store.setBookmarks([bm, ...payload.value.bookmarks])
  store.showToast(`Đã đánh dấu trang ${currentPage.value}`)
}

async function removeBookmark(id: string) {
  await api.deleteBookmark(payload.value.book.hash, id)
  store.setBookmarks(payload.value.bookmarks.filter((b) => b.id !== id))
}

async function removeHighlight(id: string) {
  await api.deleteHighlight(payload.value.book.hash, id)
  store.setHighlights(payload.value.highlights.filter((h) => h.id !== id))
  await nextTick()
  renderChapterHighlights()
}

function handleKeydown(e: KeyboardEvent) {
  const tag = (e.target as HTMLElement | null)?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA') return
  if (e.altKey && e.key === 'ArrowLeft') {
    e.preventDefault()
    void goBackHistory()
    return
  }
  if (e.altKey && e.key === 'ArrowRight') {
    e.preventDefault()
    void goForwardHistory()
    return
  }
  if (e.key === 'ArrowRight' || e.key === 'PageDown' || e.key === ' ') {
    e.preventDefault()
    void nextPage()
  } else if (e.key === 'ArrowLeft' || e.key === 'PageUp') {
    e.preventDefault()
    void prevPage()
  } else if (e.key === 'Escape') {
    settingsOpen.value = false
    historyOpen.value = false
    detailsOpen.value = false
    closePopover()
  }
}

function handleWheel(e: WheelEvent) {
  if (isScrollMode.value) return
  if (wheelLock || Math.abs(e.deltaY) < 12) return
  wheelLock = true
  if (e.deltaY > 0) void nextPage()
  else void prevPage()
  window.setTimeout(() => {
    wheelLock = false
  }, 180)
}

async function handleBackToLibrary() {
  await scheduleProgressSave(true)
  await store.closeReader()
}

function togglePin() {
  const next = !store.settings.sidebarPinned
  void store.updateSettings({ sidebarPinned: next })
  if (next) sidebarOpen.value = true
}

// Recalculate spreads whenever typography or layout changes
watch(
  () => [
    store.settings.fontSize,
    store.settings.lineHeight,
    store.settings.fontFamily,
    store.settings.layoutMode,
    store.settings.paragraphGap,
    sidebarOpen.value,
  ],
  () => {
    void recalcSpreads(false)
  },
)

onMounted(async () => {
  window.addEventListener('keydown', handleKeydown)
  api.listTTSVoices().then((voices) => {
    ttsVoices.value = [...VIVUT_VOICES, ...(voices ?? [])]
    const savedVoice = store.settings.ttsVoice
    if (savedVoice && ttsVoices.value.some((v) => v.id === savedVoice)) {
      ttsVoiceId.value = savedVoice
    } else {
      ttsVoiceId.value = pickDefaultVoiceForBook(ttsVoices.value, payload.value.book.language)
    }
    if (store.settings.ttsRate > 0) {
      ttsRate.value = store.settings.ttsRate
    }
  }).catch(() => {
    ttsVoices.value = [...VIVUT_VOICES]
  })
  if (viewportRef.value) {
    resizeObserver = new ResizeObserver(() => {
      void recalcSpreads(false)
    })
    resizeObserver.observe(viewportRef.value)
  }
  await nextTick()
  renderChapterHighlights()
  await recalcSpreads(false)
  // Restore approximate spread within chapter from saved charOffset
  if (payload.value.book.currentCharOffset > 0 && chapter.value.charCount > 0 && totalSpreads.value > 1) {
    const ratio = payload.value.book.currentCharOffset / chapter.value.charCount
    spreadIndex.value = Math.min(totalSpreads.value - 1, Math.max(0, Math.floor(ratio * totalSpreads.value)))
  }
})

onBeforeUnmount(() => {
  closeTts()
  window.removeEventListener('keydown', handleKeydown)
  resizeObserver?.disconnect()
  scheduleProgressSave(true)
})
</script>

<template>
  <div
    class="relative flex h-full w-full overflow-hidden transition-colors duration-200"
    :class="`reader-theme-${store.settings.theme}`"
    style="background-color: var(--reader-bg); color: var(--reader-text)"
    @mousedown="closePopover()"
    @click="settingsOpen = false; historyOpen = false"
  >
    <!-- Left Sidebar (Pinned inline or Floating overlay) -->
    <div
      v-if="sidebarOpen"
      :class="
        store.settings.sidebarPinned
          ? 'relative z-20 h-full shrink-0'
          : 'absolute inset-y-0 left-0 z-30 h-full shadow-2xl'
      "
    >
      <ReaderSidebar
        :book="payload.book"
        :metadata="payload.metadata"
        :current-chapter-index="chapterIndex"
        :current-page="currentPage"
        :bookmarks="payload.bookmarks"
        :highlights="payload.highlights"
        :pinned="store.settings.sidebarPinned"
        :is-current-page-bookmarked="Boolean(currentPageBookmark)"
        :external-search-query="sidebarSearchQuery"
        :external-search-seq="sidebarSearchSeq"
        @back-to-library="handleBackToLibrary"
        @toggle-sidebar="sidebarOpen = false"
        @toggle-pin="togglePin"
        @toggle-settings="settingsOpen = !settingsOpen"
        @open-book-details="detailsOpen = true"
        @select-chapter="handleSelectChapterFromTOC"
        @select-bookmark="jumpToBookmark"
        @select-highlight="jumpToHighlight"
        @select-search-hit="jumpToSearchHit"
        @toggle-bookmark="toggleCurrentBookmark"
        @delete-bookmark="removeBookmark"
        @delete-highlight="removeHighlight"
      />
    </div>

    <!-- Main Reading Surface -->
    <div class="relative flex min-w-0 flex-1 flex-col">
      <!-- Subtle Minimal Header (matching Image 1) -->
      <header class="drag-region flex h-11 shrink-0 items-center justify-between px-5">
        <div class="no-drag flex min-w-0 items-center gap-2.5">
          <button
            v-if="!sidebarOpen"
            class="flex h-7 w-7 items-center justify-center rounded-md opacity-70 transition hover:bg-white/10 hover:opacity-100"
            title="Mở thanh bên"
            @click="sidebarOpen = true"
          >
            <PanelLeft class="h-4 w-4" />
          </button>
          <span class="truncate text-[12px]" style="color: var(--reader-muted)">
            {{ chapter.chapterTitle }}
          </span>
        </div>

        <div class="no-drag relative flex items-center gap-1">
          <!-- Back / Forward / 15-item Jump History -->
          <button
            class="flex h-7 w-7 items-center justify-center rounded-md transition hover:bg-white/10 disabled:opacity-25"
            :class="historyList.length > 0 ? 'opacity-75 hover:opacity-100' : ''"
            :disabled="historyList.length === 0"
            title="Quay lại vị trí trước (Alt+←)"
            @click="goBackHistory"
          >
            <Undo2 class="h-3.5 w-3.5" />
          </button>

          <button
            v-if="forwardStack.length > 0"
            class="flex h-7 w-7 items-center justify-center rounded-md opacity-75 transition hover:bg-white/10 hover:opacity-100"
            title="Tiến tới vị trí vừa quay lại (Alt+→)"
            @click="goForwardHistory"
          >
            <Redo2 class="h-3.5 w-3.5" />
          </button>

          <button
            class="flex h-7 items-center gap-1 rounded-md px-1.5 transition hover:bg-white/10"
            :class="historyOpen ? 'bg-white/12 opacity-100' : 'opacity-65 hover:opacity-100'"
            title="Lịch sử vị trí đọc (15 mốc gần nhất)"
            @click.stop="historyOpen = !historyOpen; settingsOpen = false"
          >
            <History class="h-3.5 w-3.5" />
            <span v-if="historyList.length > 0" class="text-[10.5px] tabular-nums opacity-80">
              {{ historyList.length }}
            </span>
          </button>

          <!-- TTS Read Aloud Toggle -->
          <button
            v-if="!isPdf"
            class="flex h-7 w-7 items-center justify-center rounded-md transition hover:bg-white/10"
            :class="ttsOpen ? 'bg-blue-500/20 text-blue-400 opacity-100' : 'opacity-65 hover:opacity-100'"
            title="Đọc thành tiếng (Text-to-Speech)"
            @click="ttsOpen ? closeTts() : startTts()"
          >
            <Headphones class="h-3.5 w-3.5" />
          </button>

          <!-- Bookmark Toggle (Turns Filled Amber when Current Page is Bookmarked) -->
          <button
            class="flex h-7 w-7 items-center justify-center rounded-md transition hover:bg-white/10"
            :class="
              currentPageBookmark
                ? 'bg-amber-400/15 text-amber-400 opacity-100'
                : 'opacity-60 hover:opacity-100'
            "
            :title="currentPageBookmark ? 'Bỏ đánh dấu trang hiện tại' : 'Đánh dấu trang hiện tại'"
            @click="toggleCurrentBookmark"
          >
            <BookmarkIcon
              class="h-3.5 w-3.5 transition-colors"
              :class="currentPageBookmark ? 'fill-amber-400 text-amber-400' : ''"
            />
          </button>
          <button
            v-if="!sidebarOpen"
            class="flex h-7 w-7 items-center justify-center rounded-md opacity-60 transition hover:bg-white/10 hover:opacity-100"
            title="Tùy chỉnh Font & Giao diện"
            @click.stop="settingsOpen = !settingsOpen; historyOpen = false"
          >
            <SlidersHorizontal class="h-3.5 w-3.5" />
          </button>

          <!-- Jump History Popover (Last 15 Positions) -->
          <div
            v-if="historyOpen"
            class="absolute top-9 right-24 z-40 w-76 rounded-xl border p-2 shadow-2xl backdrop-blur-md select-none"
            style="background-color: var(--reader-sidebar); border-color: var(--reader-border); color: var(--reader-text)"
            @click.stop
          >
            <div class="flex items-center justify-between px-2 py-1">
              <span class="text-[12px] font-semibold">Lịch sử vị trí đọc (tối đa 15)</span>
              <button class="rounded p-0.5 opacity-60 hover:opacity-100" @click="historyOpen = false">
                <X class="h-3.5 w-3.5" />
              </button>
            </div>
            <div class="mt-1 max-h-72 space-y-1 overflow-y-auto">
              <p
                v-if="historyList.length === 0"
                class="py-6 text-center text-[11.5px]"
                style="color: var(--reader-muted)"
              >
                Chưa có mốc lịch sử nào. Mốc cũ sẽ tự động lưu khi bạn chuyển chương hoặc nhảy trang.
              </p>
              <button
                v-for="entry in historyList"
                :key="entry.id"
                class="block w-full rounded-lg px-2.5 py-2 text-left transition hover:bg-white/[0.08]"
                style="background-color: var(--reader-surface)"
                @click="jumpToHistoryEntry(entry)"
              >
                <div class="flex items-center justify-between gap-2 text-[11.5px] font-medium">
                  <span class="truncate">{{ entry.chapterTitle }}</span>
                  <span class="shrink-0 text-[10.5px] tabular-nums" style="color: var(--reader-muted)">
                    Tr. {{ entry.pageEstimate }} · {{ formatHistoryTime(entry.createdAt) }}
                  </span>
                </div>
                <p v-if="entry.excerpt" class="mt-0.5 line-clamp-1 text-[11px]" style="color: var(--reader-muted)">
                  {{ entry.excerpt }}
                </p>
              </button>
            </div>
          </div>

          <div class="mx-1.5 h-3.5 w-px opacity-15" style="background-color: var(--reader-text)" />

          <button
            class="flex h-7 w-7 items-center justify-center rounded-md opacity-60 hover:bg-white/10 hover:opacity-100"
            title="Thu nhỏ"
            @click="windowControls.minimise()"
          >
            <Minus class="h-3.5 w-3.5" />
          </button>
          <button
            class="flex h-7 w-7 items-center justify-center rounded-md opacity-60 hover:bg-white/10 hover:opacity-100"
            title="Phóng to"
            @click="windowControls.toggleMaximise()"
          >
            <Square class="h-3 w-3" />
          </button>
          <button
            class="flex h-7 w-7 items-center justify-center rounded-md opacity-60 hover:bg-red-500/80 hover:text-white hover:opacity-100"
            title="Đóng"
            @click="windowControls.quit()"
          >
            <X class="h-3.5 w-3.5" />
          </button>
        </div>
      </header>

      <!-- Settings Floating Popover -->
      <div v-if="settingsOpen" class="absolute top-12 right-5 z-40">
        <ReaderSettingsPopover
          :settings="store.settings"
          @update="store.updateSettings($event)"
          @close="settingsOpen = false"
        />
      </div>

      <!-- Reading Viewport -->
      <div
        class="group relative flex-1 overflow-hidden"
        :style="{ paddingLeft: `${store.settings.pageMarginX}px`, paddingRight: `${store.settings.pageMarginX}px` }"
        @wheel="handleWheel"
      >
        <!-- Left/Right Hover Page Buttons -->
        <button
          v-if="!isScrollMode && (spreadIndex > 0 || chapterIndex > 0)"
          class="absolute top-1/2 left-1.5 z-10 flex h-12 w-8 -translate-y-1/2 items-center justify-center rounded-xl opacity-0 transition hover:bg-white/10 group-hover:opacity-60 hover:!opacity-100"
          title="Trang trước (←)"
          @click="prevPage"
        >
          <ChevronLeft class="h-5 w-5" />
        </button>

        <button
          v-if="!isScrollMode && (spreadIndex < totalSpreads - 1 || chapterIndex < payload.metadata.chapterCount - 1)"
          class="absolute top-1/2 right-1.5 z-10 flex h-12 w-8 -translate-y-1/2 items-center justify-center rounded-xl opacity-0 transition hover:bg-white/10 group-hover:opacity-60 hover:!opacity-100"
          title="Trang sau (→)"
          @click="nextPage"
        >
          <ChevronRight class="h-5 w-5" />
        </button>

        <!-- PDF Reader Viewport -->
        <PdfReaderView
          v-if="isPdf"
          :book-hash="payload.book.hash"
          :page="currentPage"
          :two-col="store.settings.layoutMode === 'two-col'"
          @loaded="pdfTotalPages = $event"
          @update-two-col="store.updateSettings({ layoutMode: $event ? 'two-col' : 'one-col' })"
        />

        <!-- Paginated or Scroll Viewport (EPUB / TXT / MD / DOCX / DOC / CBZ / MOBI / AZW3) -->
        <div
          v-else
          ref="viewportRef"
          class="h-full w-full"
          :class="isScrollMode ? 'overflow-y-auto py-4' : 'overflow-hidden'"
          @scroll.passive="handleScrollProgress"
        >
          <article
            ref="proseRef"
            class="reader-prose"
            :class="
              isScrollMode
                ? 'mx-auto max-w-3xl pb-20'
                : 'transition-transform duration-200 ease-out will-change-transform'
            "
            :style="proseStyle"
            @mouseup="handleProseMouseUp"
            v-html="chapter.bodyHtml"
          />

          <!-- Chapter nav buttons in Scroll mode -->
          <div
            v-if="isScrollMode"
            class="mx-auto mt-8 mb-14 flex max-w-3xl items-center justify-between border-t pt-4"
            style="border-color: var(--reader-border)"
          >
            <button
              class="rounded-lg px-4 py-2 text-[13px] font-medium disabled:opacity-35"
              style="background-color: var(--reader-surface)"
              :disabled="chapterIndex <= 0"
              @click="loadChapter(chapterIndex - 1)"
            >
              ← Chương trước
            </button>
            <button
              class="rounded-lg px-4 py-2 text-[13px] font-medium disabled:opacity-35"
              style="background-color: var(--reader-surface)"
              :disabled="chapterIndex >= payload.metadata.chapterCount - 1"
              @click="loadChapter(chapterIndex + 1)"
            >
              Chương tiếp →
            </button>
          </div>
        </div>
      </div>

      <!-- Subtle Minimal Footer (matching Image 1: `359 / 5484`) -->
      <footer
        class="flex h-9 shrink-0 items-center justify-between px-6 text-[11.5px] tabular-nums"
        style="color: var(--reader-muted)"
      >
        <span>{{ formattedFooterPercent }}</span>
        <span>{{ currentPage }} / {{ effectiveTotalPages }}</span>
      </footer>
    </div>

    <!-- Floating 2-Row Selection Popover (Copy, Highlight, Note, Search, Translate, TTS) -->
    <SelectionPopover
      v-if="popover.open"
      :x="popover.x"
      :y="popover.y"
      :placement="popover.placement"
      :selected-text="popover.selectedText"
      :existing-highlight-id="popover.existingHighlightId"
      :active-style="popover.style"
      :active-color="popover.color"
      :initial-note="popover.note"
      @copy="handleCopySelection"
      @apply-highlight="handleApplyHighlight"
      @save-note="handleSaveNote"
      @delete-highlight="handleDeleteActiveHighlight"
      @search-in-book="handleSearchSelection"
      @speak-from-here="handleSpeakSelection"
      @close="closePopover"
    />

    <!-- Floating TTS Player Bar -->
    <TtsPlayerBar
      v-if="ttsOpen"
      :playing="ttsPlaying"
      :loading="ttsLoading"
      :voices="ttsVoices"
      :selected-voice-id="ttsVoiceId"
      :rate="ttsRate"
      :current-index="ttsIndex"
      :total-sentences="ttsSentences.length"
      :active-engine="ttsActiveEngine"
      @toggle-play="toggleTtsPlay"
      @prev="playTtsAt(Math.max(0, ttsIndex - 1))"
      @next="playTtsAt(Math.min(ttsSentences.length - 1, ttsIndex + 1))"
      @change-voice="handleTtsChangeVoice"
      @change-rate="handleTtsChangeRate"
      @close="closeTts"
    />

    <!-- Book Details & Edit Metadata Modal (from Sidebar Info button) -->
    <BookDetailsModal
      v-if="detailsOpen"
      :book-hash="payload.book.hash"
      @close="detailsOpen = false"
    />
  </div>
</template>
