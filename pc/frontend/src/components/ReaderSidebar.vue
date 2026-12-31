<script setup lang="ts">
import {
  ArrowLeft,
  Bookmark as BookmarkIcon,
  BookOpen,
  Info,
  List,
  PanelLeft,
  Pin,
  Search,
  SlidersHorizontal,
  SquarePen,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, nextTick, ref, watch } from 'vue'
import { api } from '../api/bridge'
import type { Book, BookMetadata, Bookmark, Highlight, SearchHit, TOCItem } from '../types/models'

const props = defineProps<{
  book: Book
  metadata: BookMetadata
  currentChapterIndex: number
  currentPage: number
  bookmarks: Bookmark[]
  highlights: Highlight[]
  pinned: boolean
  isCurrentPageBookmarked: boolean
  externalSearchQuery?: string
  externalSearchSeq?: number
}>()

const emit = defineEmits<{
  backToLibrary: []
  toggleSidebar: []
  togglePin: []
  toggleSettings: []
  openBookDetails: []
  selectChapter: [chapterIndex: number]
  selectBookmark: [bookmark: Bookmark]
  selectHighlight: [highlight: Highlight]
  selectSearchHit: [hit: SearchHit]
  toggleBookmark: []
  deleteBookmark: [id: string]
  deleteHighlight: [id: string]
}>()

type SidebarTab = 'toc' | 'notes' | 'bookmarks' | 'search'

const activeTab = ref<SidebarTab>('toc')
const searchQuery = ref('')
const searchLoading = ref(false)
const searchHits = ref<SearchHit[]>([])
const tocContainerRef = ref<HTMLElement | null>(null)

// Flatten nested TOC into an indented list for fast scrolling and clean rendering
const flatTOC = computed(() => {
  const out: TOCItem[] = []
  const walk = (items: TOCItem[]) => {
    for (const it of items) {
      out.push(it)
      if (it.children?.length) walk(it.children)
    }
  }
  walk(props.metadata.toc ?? [])
  return out
})

// Scroll active TOC item into center when chapter changes or TOC tab opens
watch(
  [() => props.currentChapterIndex, activeTab],
  async () => {
    if (activeTab.value !== 'toc') return
    await nextTick()
    const el = tocContainerRef.value?.querySelector('[data-active-toc="true"]') as HTMLElement | null
    el?.scrollIntoView({ block: 'center', behavior: 'smooth' })
  },
  { immediate: true },
)

async function runSearch() {
  const q = searchQuery.value.trim()
  if (!q) {
    searchHits.value = []
    return
  }
  searchLoading.value = true
  try {
    searchHits.value = (await api.searchInBook(props.book.hash, q)) ?? []
  } finally {
    searchLoading.value = false
  }
}

function toggleSearchTab() {
  activeTab.value = activeTab.value === 'search' ? 'toc' : 'search'
}

watch(
  () => props.externalSearchSeq,
  () => {
    const q = props.externalSearchQuery?.trim()
    if (!q) return
    activeTab.value = 'search'
    searchQuery.value = q
    void runSearch()
  },
)

const colorDotMap: Record<string, string> = {
  red: 'bg-rose-400',
  yellow: 'bg-amber-300',
  green: 'bg-emerald-400',
  blue: 'bg-sky-400',
  purple: 'bg-violet-400',
}
</script>

<template>
  <aside
    class="flex h-full w-[268px] shrink-0 flex-col border-r select-none"
    style="background-color: var(--reader-sidebar); border-color: var(--reader-border); color: var(--reader-text)"
  >
    <!-- Top Control Bar (matching Image 1) -->
    <div class="drag-region flex h-11 shrink-0 items-center justify-between px-2.5">
      <div class="no-drag flex items-center gap-1">
        <button
          class="flex h-7 w-7 items-center justify-center rounded-md opacity-70 transition hover:bg-white/10 hover:opacity-100"
          title="Quay lại thư viện"
          @click="emit('backToLibrary')"
        >
          <ArrowLeft class="h-4 w-4" />
        </button>
        <button
          class="flex h-7 w-7 items-center justify-center rounded-md opacity-70 transition hover:bg-white/10 hover:opacity-100"
          title="Ẩn thanh bên"
          @click="emit('toggleSidebar')"
        >
          <PanelLeft class="h-4 w-4" />
        </button>
      </div>

      <div class="no-drag flex items-center gap-0.5">
        <button
          class="flex h-7 w-7 items-center justify-center rounded-md transition hover:bg-white/10"
          :class="activeTab === 'search' ? 'bg-white/12 opacity-100' : 'opacity-70 hover:opacity-100'"
          title="Tìm kiếm trong sách"
          @click="toggleSearchTab"
        >
          <Search class="h-4 w-4" />
        </button>
        <button
          class="flex h-7 w-7 items-center justify-center rounded-md opacity-70 transition hover:bg-white/10 hover:opacity-100"
          title="Tùy chỉnh giao diện đọc & Font chữ"
          @click="emit('toggleSettings')"
        >
          <SlidersHorizontal class="h-4 w-4" />
        </button>
        <button
          class="flex h-7 w-7 items-center justify-center rounded-md transition hover:bg-white/10"
          :class="pinned ? 'bg-white/12 opacity-100' : 'opacity-65 hover:opacity-100'"
          :title="pinned ? 'Bỏ ghim thanh bên' : 'Ghim thanh bên'"
          @click="emit('togglePin')"
        >
          <Pin class="h-3.5 w-3.5" :class="pinned ? 'rotate-45' : ''" />
        </button>
      </div>
    </div>

    <!-- Book Header Block -->
    <div
      class="flex shrink-0 items-center gap-2.5 border-b px-3 py-2.5"
      style="border-color: var(--reader-border)"
    >
      <div class="h-12 w-8.5 shrink-0 overflow-hidden rounded bg-black/25 ring-1 ring-white/10">
        <img
          v-if="book.hasCover && book.coverUrl"
          :src="book.coverUrl"
          :alt="book.title"
          class="h-full w-full object-cover"
        />
        <div v-else class="flex h-full w-full items-center justify-center text-[9px] opacity-50">
          EPUB
        </div>
      </div>

      <div class="min-w-0 flex-1">
        <p class="line-clamp-2 text-[12.5px] font-semibold leading-snug">
          {{ book.title }}
        </p>
        <p class="mt-0.5 truncate text-[11px]" style="color: var(--reader-muted)">
          {{ book.author }}
        </p>
      </div>

      <button
        class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full opacity-60 hover:bg-white/10 hover:opacity-100"
        title="Chi tiết & Sửa thông tin sách"
        @click="emit('openBookDetails')"
      >
        <Info class="h-3.5 w-3.5" />
      </button>
    </div>

    <!-- TAB 1: TOC -->
    <div v-if="activeTab === 'toc'" ref="tocContainerRef" class="flex-1 overflow-y-auto px-2 py-2">
      <template v-for="item in flatTOC" :key="item.id + '-' + item.chapterIndex">
        <button
          class="flex w-full items-start justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-[12.5px] leading-snug transition-colors hover:bg-white/[0.06]"
          :style="{ paddingLeft: `${10 + item.level * 12}px` }"
          :class="item.chapterIndex === currentChapterIndex ? 'font-semibold' : 'opacity-85'"
          :data-active-toc="item.chapterIndex === currentChapterIndex ? 'true' : undefined"
          @click="item.chapterIndex >= 0 && emit('selectChapter', item.chapterIndex)"
        >
          <span class="line-clamp-2 flex-1">{{ item.title }}</span>
          <span class="shrink-0 pt-0.5 text-[11px] tabular-nums" style="color: var(--reader-muted)">
            {{ item.startPage }}
          </span>
        </button>

        <!-- "Vị trí hiện tại" pill right under active chapter (matching Image 1) -->
        <div
          v-if="item.chapterIndex === currentChapterIndex"
          class="my-1 flex items-center justify-between rounded-lg px-2.5 py-1.5 text-[12px] font-medium"
          style="background-color: var(--reader-surface)"
        >
          <span class="flex items-center gap-1.5">
            <BookOpen class="h-3.5 w-3.5 opacity-80" />
            <span>Vị trí hiện tại</span>
          </span>
          <span class="text-[11px] tabular-nums" style="color: var(--reader-muted)">
            {{ currentPage }}
          </span>
        </div>
      </template>
    </div>

    <!-- TAB 2: HIGHLIGHTS & NOTES -->
    <div v-else-if="activeTab === 'notes'" class="flex-1 overflow-y-auto p-2.5 space-y-2">
      <div
        v-if="highlights.length === 0"
        class="flex h-full flex-col items-center justify-center px-4 text-center text-[12px]"
        style="color: var(--reader-muted)"
      >
        <SquarePen class="mb-2 h-6 w-6 opacity-50" />
        <p>Chưa có highlight hay ghi chú nào.</p>
        <p class="mt-1 text-[11px] opacity-75">Bôi đen bất kỳ đoạn chữ nào trong sách để đánh dấu, ghi chú hoặc dịch.</p>
      </div>

      <div
        v-for="hl in highlights"
        :key="hl.id"
        class="group rounded-lg p-2.5 text-[12px] transition hover:bg-white/[0.06] cursor-pointer"
        style="background-color: var(--reader-surface)"
        @click="emit('selectHighlight', hl)"
      >
        <div class="flex items-start gap-2">
          <span class="mt-1 h-2.5 w-2.5 shrink-0 rounded-full" :class="colorDotMap[hl.color] || 'bg-amber-300'" />
          <p class="line-clamp-3 flex-1 leading-relaxed">{{ hl.textQuote.exact }}</p>
          <button
            class="opacity-0 hover:text-red-400 group-hover:opacity-100"
            title="Xóa"
            @click.stop="emit('deleteHighlight', hl.id)"
          >
            <Trash2 class="h-3.5 w-3.5" />
          </button>
        </div>
        <p v-if="hl.note" class="mt-1.5 pl-4.5 text-[11.5px] italic" style="color: var(--reader-muted)">
          {{ hl.note }}
        </p>
      </div>
    </div>

    <!-- TAB 3: BOOKMARKS -->
    <div v-else-if="activeTab === 'bookmarks'" class="flex flex-1 flex-col overflow-hidden">
      <div class="p-2.5">
        <button
          class="flex w-full items-center justify-center gap-1.5 rounded-lg py-1.5 text-[12px] font-medium transition hover:brightness-110"
          :class="isCurrentPageBookmarked ? 'text-amber-400 ring-1 ring-amber-400/35' : ''"
          style="background-color: var(--reader-surface)"
          @click="emit('toggleBookmark')"
        >
          <BookmarkIcon
            class="h-3.5 w-3.5"
            :class="isCurrentPageBookmarked ? 'fill-amber-400 text-amber-400' : ''"
          />
          <span>{{ isCurrentPageBookmarked ? 'Bỏ đánh dấu trang hiện tại' : 'Đánh dấu trang hiện tại' }}</span>
        </button>
      </div>

      <div class="flex-1 overflow-y-auto px-2.5 pb-2.5 space-y-1.5">
        <div
          v-if="bookmarks.length === 0"
          class="py-10 text-center text-[12px]"
          style="color: var(--reader-muted)"
        >
          Chưa có bookmark nào.
        </div>

        <div
          v-for="bm in bookmarks"
          :key="bm.id"
          class="group rounded-lg p-2.5 transition hover:bg-white/[0.06] cursor-pointer"
          style="background-color: var(--reader-surface)"
          @click="emit('selectBookmark', bm)"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="truncate text-[12px] font-medium">{{ bm.chapterTitle }}</span>
            <div class="flex items-center gap-1.5">
              <span class="text-[11px] tabular-nums" style="color: var(--reader-muted)">
                Tr. {{ bm.pageEstimate }}
              </span>
              <button
                class="opacity-0 hover:text-red-400 group-hover:opacity-100"
                title="Xóa bookmark"
                @click.stop="emit('deleteBookmark', bm.id)"
              >
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
          <p v-if="bm.excerpt" class="mt-1 line-clamp-2 text-[11.5px]" style="color: var(--reader-muted)">
            {{ bm.excerpt }}
          </p>
        </div>
      </div>
    </div>

    <!-- TAB 4: FULL-TEXT SEARCH -->
    <div v-else class="flex flex-1 flex-col overflow-hidden">
      <div class="p-2.5">
        <div
          class="flex items-center rounded-lg px-2.5 py-1.5"
          style="background-color: var(--reader-surface)"
        >
          <Search class="h-3.5 w-3.5 opacity-60" />
          <input
            v-model="searchQuery"
            type="text"
            placeholder="Tìm trong toàn bộ sách..."
            class="ml-2 w-full bg-transparent text-[12.5px] outline-none"
            @keyup.enter="runSearch"
          />
          <button v-if="searchQuery" class="opacity-60 hover:opacity-100" @click="searchQuery = ''; searchHits = []">
            <X class="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div class="flex-1 overflow-y-auto px-2.5 pb-2.5 space-y-1.5">
        <p v-if="searchLoading" class="py-6 text-center text-[12px]" style="color: var(--reader-muted)">
          Đang tìm kiếm...
        </p>
        <p
          v-else-if="searchQuery && searchHits.length === 0"
          class="py-6 text-center text-[12px]"
          style="color: var(--reader-muted)"
        >
          Nhấn Enter để tìm hoặc không có kết quả.
        </p>
        <button
          v-for="(hit, idx) in searchHits"
          :key="idx"
          class="block w-full rounded-lg p-2.5 text-left transition hover:bg-white/[0.06]"
          style="background-color: var(--reader-surface)"
          @click="emit('selectSearchHit', hit)"
        >
          <div class="flex items-center justify-between text-[11px]" style="color: var(--reader-muted)">
            <span class="truncate">{{ hit.chapterTitle }}</span>
            <span class="ml-2 shrink-0 tabular-nums">{{ hit.pageEstimate }}</span>
          </div>
          <p class="mt-1 line-clamp-3 text-[12px] leading-relaxed">
            <span>{{ hit.prefix }}</span>
            <mark class="rounded bg-blue-500/35 px-0.5 text-inherit">{{ hit.match }}</mark>
            <span>{{ hit.suffix }}</span>
          </p>
        </button>
      </div>
    </div>

    <!-- Bottom 3-Tab Switcher (matching Image 1) -->
    <div
      class="flex h-11 shrink-0 items-center justify-around border-t px-2"
      style="border-color: var(--reader-border)"
    >
      <button
        class="flex h-8 w-12 items-center justify-center rounded-lg transition-colors"
        :class="activeTab === 'toc' ? 'bg-white/12 opacity-100' : 'opacity-55 hover:opacity-100'"
        title="Mục lục"
        @click="activeTab = 'toc'"
      >
        <List class="h-4 w-4" />
      </button>
      <button
        class="flex h-8 w-12 items-center justify-center rounded-lg transition-colors"
        :class="activeTab === 'notes' ? 'bg-white/12 opacity-100' : 'opacity-55 hover:opacity-100'"
        title="Highlights & Ghi chú"
        @click="activeTab = 'notes'"
      >
        <SquarePen class="h-4 w-4" />
      </button>
      <button
        class="flex h-8 w-12 items-center justify-center rounded-lg transition-colors"
        :class="activeTab === 'bookmarks' ? 'bg-white/12 opacity-100' : 'opacity-55 hover:opacity-100'"
        title="Bookmarks"
        @click="activeTab = 'bookmarks'"
      >
        <BookmarkIcon class="h-4 w-4" />
      </button>
    </div>
  </aside>
</template>
