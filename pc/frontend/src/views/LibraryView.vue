<script setup lang="ts">
import {
  ArrowUpDown,
  BookOpen,
  Check,
  CheckSquare,
  Cloud,
  FolderPlus,
  LayoutGrid,
  List,
  Menu,
  Minus,
  MoreHorizontal,
  Plus,
  Search,
  Settings,
  Square,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { api, windowControls } from '../api/bridge'
import BookCard from '../components/BookCard.vue'
import BookDetailsModal from '../components/BookDetailsModal.vue'
import DeleteBookDialog from '../components/DeleteBookDialog.vue'
import SettingsModal from '../components/SettingsModal.vue'
import { useAppStore } from '../stores/appStore'
import type { Book, DeleteBookOptions, LibraryGroupBy, LibrarySortBy } from '../types/models'

const store = useAppStore()

const selectMode = ref(false)
const selectedHashes = ref<Set<string>>(new Set())
const viewMenuOpen = ref(false)
const shelfModalBook = ref<Book | null>(null)
const detailsBookHash = ref<string | null>(null)
const pendingDelete = ref<{ hashes: string[]; title?: string } | null>(null)
const settingsModalOpen = ref(false)
const settingsInitialTab = ref<'storage' | 'cloud'>('storage')
const syncingCloud = ref(false)
const newCollectionName = ref('')
const creatingCollection = ref(false)
const shelfBarOpen = ref(false)

let searchDebounce: number | undefined
watch(
  () => store.searchQuery,
  () => {
    if (searchDebounce) window.clearTimeout(searchDebounce)
    searchDebounce = window.setTimeout(() => {
      store.refreshBooks()
    }, 140)
  },
)

const sortOptions: { value: LibrarySortBy; label: string }[] = [
  { value: 'activity', label: 'Đọc & Thêm gần nhất' },
  { value: 'last_read', label: 'Đọc gần nhất' },
  { value: 'added_at', label: 'Mới thêm gần nhất' },
  { value: 'title', label: 'Tên sách (A–Z)' },
  { value: 'author', label: 'Tác giả' },
  { value: 'progress', label: 'Tiến độ đọc (%)' },
]

const groupOptions: { value: LibraryGroupBy; label: string }[] = [
  { value: 'none', label: 'Không gom nhóm' },
  { value: 'status', label: 'Theo trạng thái đọc' },
  { value: 'author', label: 'Theo tác giả' },
]

const groupedBooks = computed(() => {
  const by = store.settings.libraryGroupBy
  if (by === 'none') {
    return [{ key: 'all', title: '', books: store.books }]
  }
  if (by === 'status') {
    const reading: Book[] = []
    const unread: Book[] = []
    const finished: Book[] = []
    for (const b of store.books) {
      if (b.progressPercent >= 99.5) finished.push(b)
      else if (b.lastReadAt > 0 || b.progressPercent > 0) reading.push(b)
      else unread.push(b)
    }
    return [
      { key: 'reading', title: 'Đang đọc', books: reading },
      { key: 'unread', title: 'Chưa đọc', books: unread },
      { key: 'finished', title: 'Đã đọc xong', books: finished },
    ].filter((g) => g.books.length > 0)
  }
  // Group by author
  const map = new Map<string, Book[]>()
  for (const b of store.books) {
    const key = b.author || 'Không rõ tác giả'
    const arr = map.get(key) ?? []
    arr.push(b)
    map.set(key, arr)
  }
  return Array.from(map.entries())
    .sort((a, b) => a[0].localeCompare(b[0], 'vi'))
    .map(([author, list]) => ({ key: author, title: author, books: list }))
})

function toggleSelectMode() {
  selectMode.value = !selectMode.value
  selectedHashes.value = new Set()
}

function toggleSelectBook(hash: string) {
  const next = new Set(selectedHashes.value)
  if (next.has(hash)) next.delete(hash)
  else next.add(hash)
  selectedHashes.value = next
}

function requestDeleteSelected() {
  const hashes = Array.from(selectedHashes.value)
  if (!hashes.length) return
  pendingDelete.value = { hashes }
}

async function confirmGranularDelete(opts: DeleteBookOptions) {
  pendingDelete.value = null
  await store.deleteBooksWithOptions(opts)
  if (selectMode.value) {
    selectMode.value = false
    selectedHashes.value = new Set()
  }
}

async function selectCollection(id: string) {
  store.activeCollectionId = store.activeCollectionId === id ? '' : id
  await store.refreshBooks()
}

async function submitNewCollection() {
  if (!newCollectionName.value.trim()) return
  await store.createCollection(newCollectionName.value)
  newCollectionName.value = ''
  creatingCollection.value = false
}

async function handleCloudHeaderClick() {
  if (syncingCloud.value) return
  try {
    const st = await api.getCloudSyncStatus()
    if (!st.connected) {
      settingsInitialTab.value = 'cloud'
      settingsModalOpen.value = true
      return
    }
    syncingCloud.value = true
    const rep = await api.syncCloudNow()
    await Promise.all([store.refreshCollections(), store.refreshBooks()])
    store.showToast(
      `Đồng bộ xong: ↑${rep.uploadedBooks} sách · ↓${rep.downloadedMeta} sách mới · ${rep.syncedStates} trạng thái`,
      3500,
    )
  } catch (err) {
    store.showToast(`Lỗi đồng bộ Cloud: ${String(err)}`, 4000)
  } finally {
    syncingCloud.value = false
  }
}

async function toggleBookInCollection(book: Book, colId: string) {
  const set = new Set(book.collectionIds ?? [])
  if (set.has(colId)) set.delete(colId)
  else set.add(colId)
  const next = Array.from(set)
  book.collectionIds = next
  await store.setBookCollections(book.hash, next)
}
</script>

<template>
  <div class="flex h-full w-full flex-col bg-[#1c1c1e] text-[#e5e5e7]" @click="viewMenuOpen = false">
    <!-- Top Frameless Titlebar (inspired by Readest library screenshot) -->
    <header class="drag-region flex h-13 shrink-0 items-center gap-3 px-4 pt-1">
      <!-- Search Pill + Import (+) + Multi-select -->
      <div
        class="no-drag flex h-9 flex-1 max-w-4xl items-center rounded-xl bg-[#27272b] px-3 ring-1 ring-white/[0.06] focus-within:ring-white/20 transition-all"
      >
        <Search class="h-4 w-4 shrink-0 text-[#8a8a93]" />
        <input
          v-model="store.searchQuery"
          type="text"
          :placeholder="`Tìm kiếm trong ${store.books.length} cuốn sách...`"
          class="ml-2.5 w-full bg-transparent text-[13px] text-[#e8e8ea] placeholder-[#7c7c85] outline-none"
        />
        <button
          v-if="store.searchQuery"
          class="mr-1 rounded p-0.5 text-zinc-400 hover:text-white"
          @click="store.searchQuery = ''"
        >
          <X class="h-3.5 w-3.5" />
        </button>

        <div class="mx-2 h-4 w-px bg-white/10" />

        <button
          class="flex h-7 w-7 items-center justify-center rounded-lg text-[#b4b4bc] transition-colors hover:bg-white/10 hover:text-white"
          title="Thêm sách EPUB"
          @click="store.importBooksDialog()"
        >
          <Plus class="h-4 w-4" />
        </button>

        <button
          class="ml-0.5 flex h-7 w-7 items-center justify-center rounded-lg transition-colors"
          :class="
            selectMode
              ? 'bg-blue-500/20 text-blue-400'
              : 'text-[#b4b4bc] hover:bg-white/10 hover:text-white'
          "
          title="Chọn nhiều sách"
          @click="toggleSelectMode"
        >
          <CheckSquare class="h-4 w-4" />
        </button>
      </div>

      <div class="flex-1" />

      <!-- Right Controls: View/Sort/Group (...), Shelves toggle, Cloud status, Window buttons -->
      <div class="no-drag relative flex items-center gap-1">
        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg transition-colors"
          :class="viewMenuOpen ? 'bg-white/12 text-white' : 'text-[#b4b4bc] hover:bg-white/10 hover:text-white'"
          title="Hiển thị, Sắp xếp & Nhóm"
          @click.stop="viewMenuOpen = !viewMenuOpen"
        >
          <MoreHorizontal class="h-4 w-4" />
        </button>

        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg transition-colors"
          :class="
            shelfBarOpen || store.activeCollectionId
              ? 'bg-white/12 text-white'
              : 'text-[#b4b4bc] hover:bg-white/10 hover:text-white'
          "
          title="Kệ sách / Nhóm"
          @click="shelfBarOpen = !shelfBarOpen"
        >
          <Menu class="h-4 w-4" />
        </button>

        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg text-[#8e8e96] hover:bg-white/10 hover:text-white"
          title="Cài đặt Lưu trữ & Cloud Sync"
          @click="settingsInitialTab = 'storage'; settingsModalOpen = true"
        >
          <Settings class="h-4 w-4" />
        </button>

        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-white/10 hover:text-white"
          :class="syncingCloud ? 'animate-pulse text-blue-400' : 'text-[#8e8e96]'"
          title="Đồng bộ Cloud ngay (Google Drive / Box)"
          @click="handleCloudHeaderClick"
        >
          <Cloud class="h-4 w-4" />
        </button>

        <div class="mx-1.5 h-4 w-px bg-white/10" />

        <!-- Window Controls -->
        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg text-[#b4b4bc] hover:bg-white/10 hover:text-white"
          title="Thu nhỏ"
          @click="windowControls.minimise()"
        >
          <Minus class="h-3.5 w-3.5" />
        </button>
        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg text-[#b4b4bc] hover:bg-white/10 hover:text-white"
          title="Phóng to / Khôi phục"
          @click="windowControls.toggleMaximise()"
        >
          <Square class="h-3 w-3" />
        </button>
        <button
          class="flex h-8 w-8 items-center justify-center rounded-lg text-[#b4b4bc] hover:bg-red-500/80 hover:text-white"
          title="Đóng"
          @click="windowControls.quit()"
        >
          <X class="h-4 w-4" />
        </button>

        <!-- Dropdown Menu: View / Sort / Group -->
        <div
          v-if="viewMenuOpen"
          class="absolute top-10 right-24 z-40 w-60 rounded-xl border border-white/10 bg-[#252529]/95 p-2 shadow-2xl backdrop-blur-md"
          @click.stop
        >
          <!-- Grid / List toggle -->
          <div class="mb-2 flex items-center gap-1 rounded-lg bg-black/25 p-1">
            <button
              class="flex flex-1 items-center justify-center gap-1.5 rounded-md py-1.5 text-[12px] font-medium transition-colors"
              :class="
                store.settings.libraryView === 'grid'
                  ? 'bg-white/15 text-white'
                  : 'text-zinc-400 hover:text-white'
              "
              @click="store.setLibraryView('grid')"
            >
              <LayoutGrid class="h-3.5 w-3.5" />
              <span>Lưới</span>
            </button>
            <button
              class="flex flex-1 items-center justify-center gap-1.5 rounded-md py-1.5 text-[12px] font-medium transition-colors"
              :class="
                store.settings.libraryView === 'list'
                  ? 'bg-white/15 text-white'
                  : 'text-zinc-400 hover:text-white'
              "
              @click="store.setLibraryView('list')"
            >
              <List class="h-3.5 w-3.5" />
              <span>Danh sách</span>
            </button>
          </div>

          <p class="px-2 py-1 text-[10.5px] font-semibold tracking-wider uppercase text-zinc-500">
            Sắp xếp
          </p>
          <button
            v-for="opt in sortOptions"
            :key="opt.value"
            class="flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-[12.5px] text-zinc-200 hover:bg-white/10"
            @click="store.setLibrarySort(opt.value)"
          >
            <span>{{ opt.label }}</span>
            <span v-if="store.settings.librarySort === opt.value" class="flex items-center gap-1 text-blue-400">
              <ArrowUpDown class="h-3 w-3" />
              <Check class="h-3.5 w-3.5" />
            </span>
          </button>

          <div class="my-1.5 h-px bg-white/10" />

          <p class="px-2 py-1 text-[10.5px] font-semibold tracking-wider uppercase text-zinc-500">
            Nhóm sách
          </p>
          <button
            v-for="opt in groupOptions"
            :key="opt.value"
            class="flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-[12.5px] text-zinc-200 hover:bg-white/10"
            @click="store.setLibraryGroupBy(opt.value)"
          >
            <span>{{ opt.label }}</span>
            <Check v-if="store.settings.libraryGroupBy === opt.value" class="h-3.5 w-3.5 text-blue-400" />
          </button>
        </div>
      </div>
    </header>

    <!-- Optional Shelves / Collections bar -->
    <div
      v-if="shelfBarOpen || store.collections.length > 0"
      class="flex shrink-0 items-center gap-1.5 overflow-x-auto px-4 pt-2 pb-1"
    >
      <button
        class="shrink-0 rounded-full px-3 py-1 text-[12px] font-medium transition-colors"
        :class="
          !store.activeCollectionId
            ? 'bg-white/15 text-white'
            : 'bg-white/[0.04] text-zinc-400 hover:bg-white/10 hover:text-zinc-200'
        "
        @click="selectCollection('')"
      >
        Tất cả
      </button>

      <div
        v-for="col in store.collections"
        :key="col.id"
        class="group flex shrink-0 items-center rounded-full text-[12px] font-medium transition-colors"
        :class="
          store.activeCollectionId === col.id
            ? 'bg-blue-500/25 text-blue-300 ring-1 ring-blue-400/30'
            : 'bg-white/[0.04] text-zinc-400 hover:bg-white/10 hover:text-zinc-200'
        "
      >
        <button class="py-1 pl-3 pr-2" @click="selectCollection(col.id)">
          {{ col.name }}
          <span class="ml-1 text-[11px] opacity-60">{{ col.bookCount }}</span>
        </button>
        <button
          class="mr-1.5 rounded-full p-0.5 opacity-0 hover:bg-white/15 group-hover:opacity-100"
          title="Xóa kệ"
          @click.stop="store.deleteCollection(col.id)"
        >
          <X class="h-3 w-3" />
        </button>
      </div>

      <div v-if="creatingCollection" class="flex shrink-0 items-center gap-1">
        <input
          v-model="newCollectionName"
          type="text"
          placeholder="Tên kệ..."
          class="h-7 w-32 rounded-full bg-[#27272b] px-3 text-[12px] text-white outline-none ring-1 ring-blue-500/60"
          @keyup.enter="submitNewCollection"
          @keyup.esc="creatingCollection = false"
        />
        <button
          class="rounded-full bg-blue-500 px-2.5 py-1 text-[11.5px] font-medium text-white hover:bg-blue-400"
          @click="submitNewCollection"
        >
          Lưu
        </button>
      </div>
      <button
        v-else
        class="flex shrink-0 items-center gap-1 rounded-full border border-dashed border-white/15 px-2.5 py-1 text-[11.5px] text-zinc-400 hover:border-white/30 hover:text-white"
        @click="creatingCollection = true"
      >
        <FolderPlus class="h-3 w-3" />
        <span>Kệ mới</span>
      </button>
    </div>

    <!-- Multi-select action bar -->
    <div
      v-if="selectMode"
      class="mx-4 mt-2 flex items-center justify-between rounded-xl bg-blue-500/15 px-4 py-2 text-[12.5px] ring-1 ring-blue-500/30"
    >
      <span>Đã chọn <strong>{{ selectedHashes.size }}</strong> cuốn sách</span>
      <div class="flex items-center gap-2">
        <button
          class="flex items-center gap-1.5 rounded-lg bg-red-500/80 px-3 py-1 text-[12px] font-medium text-white hover:bg-red-500 disabled:opacity-40"
          :disabled="selectedHashes.size === 0"
          @click="requestDeleteSelected"
        >
          <Trash2 class="h-3.5 w-3.5" />
          <span>Xóa đã chọn</span>
        </button>
        <button
          class="rounded-lg bg-white/10 px-3 py-1 text-[12px] text-zinc-200 hover:bg-white/15"
          @click="toggleSelectMode"
        >
          Xong
        </button>
      </div>
    </div>

    <!-- Library Main Content -->
    <main class="flex-1 overflow-y-auto px-5 py-4">
      <!-- Empty state -->
      <div
        v-if="store.books.length === 0"
        class="flex h-full flex-col items-center justify-center text-center"
      >
        <div class="flex h-16 w-16 items-center justify-center rounded-2xl bg-white/[0.05] text-zinc-400">
          <BookOpen class="h-8 w-8" />
        </div>
        <h2 class="mt-4 text-[16px] font-semibold text-zinc-200">
          {{ store.searchQuery ? 'Không tìm thấy sách phù hợp' : 'Thư viện của bạn đang trống' }}
        </h2>
        <p class="mt-1.5 max-w-sm text-[13px] text-zinc-500">
          Kéo thả file <strong>EPUB, PDF, MOBI, AZW3, TXT, MD, DOCX, CBZ</strong> vào cửa sổ này hoặc bấm nút bên dưới.
        </p>
        <button
          v-if="!store.searchQuery"
          class="mt-5 flex items-center gap-2 rounded-xl bg-blue-600 px-4 py-2 text-[13px] font-medium text-white shadow-lg shadow-blue-600/20 hover:bg-blue-500 transition-colors"
          @click="store.importBooksDialog()"
        >
          <Plus class="h-4 w-4" />
          <span>Thêm sách vào thư viện</span>
        </button>
      </div>

      <!-- Grouped or Flat Book Grid / List -->
      <div v-else class="space-y-6">
        <section v-for="group in groupedBooks" :key="group.key">
          <div v-if="group.title" class="mb-3 flex items-center gap-2">
            <h3 class="text-[13px] font-semibold text-zinc-300">{{ group.title }}</h3>
            <span class="rounded-full bg-white/[0.07] px-2 py-0.5 text-[11px] text-zinc-400">
              {{ group.books.length }}
            </span>
          </div>

          <div
            v-if="store.settings.libraryView === 'grid'"
            class="grid gap-x-5 gap-y-6"
            style="grid-template-columns: repeat(auto-fill, minmax(132px, 1fr))"
          >
            <BookCard
              v-for="book in group.books"
              :key="book.hash"
              :book="book"
              view="grid"
              :select-mode="selectMode"
              :selected="selectedHashes.has(book.hash)"
              @open="store.openBook(book.hash)"
              @toggle-select="toggleSelectBook"
              @open-details="detailsBookHash = $event.hash"
              @assign-collection="shelfModalBook = $event"
              @delete-book="pendingDelete = { hashes: [$event.hash], title: $event.title }"
            />
          </div>

          <div v-else class="flex flex-col gap-1">
            <BookCard
              v-for="book in group.books"
              :key="book.hash"
              :book="book"
              view="list"
              :select-mode="selectMode"
              :selected="selectedHashes.has(book.hash)"
              @open="store.openBook(book.hash)"
              @toggle-select="toggleSelectBook"
              @open-details="detailsBookHash = $event.hash"
              @assign-collection="shelfModalBook = $event"
              @delete-book="pendingDelete = { hashes: [$event.hash], title: $event.title }"
            />
          </div>
        </section>
      </div>
    </main>

    <!-- Assign Collection Modal -->
    <div
      v-if="shelfModalBook"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-xs"
      @click="shelfModalBook = null"
    >
      <div
        class="w-80 rounded-2xl border border-white/10 bg-[#242428] p-4 shadow-2xl"
        @click.stop
      >
        <div class="flex items-center justify-between">
          <h3 class="text-[14px] font-semibold text-white">Gắn vào kệ sách</h3>
          <button class="rounded-md p-1 text-zinc-400 hover:text-white" @click="shelfModalBook = null">
            <X class="h-4 w-4" />
          </button>
        </div>
        <p class="mt-1 truncate text-[12px] text-zinc-400">{{ shelfModalBook.title }}</p>

        <div class="mt-3 max-h-52 space-y-1 overflow-y-auto">
          <button
            v-for="col in store.collections"
            :key="col.id"
            class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-[13px] text-zinc-200 hover:bg-white/10"
            @click="toggleBookInCollection(shelfModalBook, col.id)"
          >
            <span>{{ col.name }}</span>
            <Check
              v-if="shelfModalBook.collectionIds?.includes(col.id)"
              class="h-4 w-4 text-blue-400"
            />
          </button>
          <p v-if="store.collections.length === 0" class="py-3 text-center text-[12px] text-zinc-500">
            Chưa có kệ sách nào. Tạo kệ mới bên dưới.
          </p>
        </div>

        <div class="mt-3 flex gap-1.5">
          <input
            v-model="newCollectionName"
            type="text"
            placeholder="Tạo kệ mới..."
            class="flex-1 rounded-lg bg-[#1c1c1e] px-3 py-1.5 text-[12.5px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
            @keyup.enter="submitNewCollection"
          />
          <button
            class="rounded-lg bg-blue-600 px-3 py-1.5 text-[12.5px] font-medium text-white hover:bg-blue-500"
            @click="submitNewCollection"
          >
            Thêm
          </button>
        </div>
      </div>
    </div>

    <!-- Book Details & Edit Metadata Modal -->
    <BookDetailsModal
      v-if="detailsBookHash"
      :book-hash="detailsBookHash"
      @close="detailsBookHash = null"
    />

    <!-- Granular Delete Dialog -->
    <DeleteBookDialog
      v-if="pendingDelete"
      :hashes="pendingDelete.hashes"
      :book-title="pendingDelete.title"
      @confirm="confirmGranularDelete"
      @close="pendingDelete = null"
    />

    <!-- Storage & Cloud Settings Modal -->
    <SettingsModal
      v-if="settingsModalOpen"
      :initial-tab="settingsInitialTab"
      @close="settingsModalOpen = false"
    />
  </div>
</template>
