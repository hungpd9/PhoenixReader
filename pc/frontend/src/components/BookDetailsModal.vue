<script setup lang="ts">
import {
  Check,
  ChevronDown,
  ChevronUp,
  CloudDownload,
  CloudUpload,
  Copy,
  Download,
  FileText,
  Loader2,
  Menu,
  Pencil,
  Save,
  Share2,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/bridge'
import { useAppStore } from '../stores/appStore'
import type { Book, DeleteBookOptions, ShareLinkResult } from '../types/models'
import DeleteBookDialog from './DeleteBookDialog.vue'

const props = defineProps<{
  bookHash: string
}>()

const emit = defineEmits<{
  close: []
  deleted: []
}>()

const store = useAppStore()
const book = ref<Book | null>(null)
const loading = ref(true)
const editing = ref(false)
const saving = ref(false)
const metaExpanded = ref(true)
const seriesExpanded = ref(true)
const extraMenuOpen = ref(false)
const deleteDialogOpen = ref(false)
const cloudBusy = ref(false)
const shareModalOpen = ref(false)
const shareTtlHours = ref(24)
const shareResult = ref<ShareLinkResult | null>(null)
const copiedShareUrl = ref(false)

// Editable form state
const form = ref({
  title: '',
  author: '',
  publisher: '',
  publishedAt: '',
  language: 'vi',
  identifier: '',
  description: '',
  subjectsText: '',
  tagsText: '',
  series: '',
  seriesIndex: '',
})

const languageNames: Record<string, string> = {
  vi: 'Tiếng Việt',
  en: 'English',
  zh: 'Tiếng Trung',
  'zh-cn': 'Tiếng Trung (Giản thể)',
  'zh-tw': 'Tiếng Trung (Phồn thể)',
  ja: 'Tiếng Nhật',
  ko: 'Tiếng Hàn',
  fr: 'Tiếng Pháp',
  de: 'Tiếng Đức',
  es: 'Tiếng Tây Ban Nha',
}

const displayLanguage = computed(() => {
  const code = (book.value?.language || '').trim().toLowerCase()
  if (!code) return 'Không xác định'
  return languageNames[code] || languageNames[code.split('-')[0]] || book.value?.language || 'Không xác định'
})

function formatFileSize(bytes: number): string {
  if (!bytes) return 'Không xác định'
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function formatDateMillis(ts: number): string {
  if (!ts) return 'Không xác định'
  return new Date(ts).toLocaleDateString('vi-VN', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  })
}

function formatPublishedDate(raw: string): string {
  if (!raw) return 'Không xác định'
  const d = new Date(raw)
  if (!Number.isNaN(d.getTime())) {
    return d.toLocaleDateString('vi-VN', { day: 'numeric', month: 'long', year: 'numeric' })
  }
  return raw
}

function populateForm(b: Book) {
  form.value = {
    title: b.title || '',
    author: b.author || '',
    publisher: b.publisher || '',
    publishedAt: b.publishedAt || '',
    language: b.language || 'vi',
    identifier: b.identifier || '',
    description: b.description || '',
    subjectsText: (b.subjects ?? []).join(', '),
    tagsText: (b.tags ?? []).join(', '),
    series: b.series || '',
    seriesIndex: b.seriesIndex || '',
  }
}

onMounted(async () => {
  try {
    const b = await api.getBookDetails(props.bookHash)
    book.value = b
    populateForm(b)
  } catch (err) {
    store.showToast(`Không tải được thông tin sách: ${String(err)}`, 3200)
    emit('close')
  } finally {
    loading.value = false
  }
})

function splitCSV(text: string): string[] {
  return text
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

async function saveEdits() {
  if (!book.value || !form.value.title.trim()) {
    store.showToast('Tiêu đề sách không được để trống')
    return
  }
  saving.value = true
  try {
    const updated = await store.updateBookMetadata({
      hash: book.value.hash,
      title: form.value.title,
      author: form.value.author,
      publisher: form.value.publisher,
      publishedAt: form.value.publishedAt,
      language: form.value.language,
      identifier: form.value.identifier,
      description: form.value.description,
      subjects: splitCSV(form.value.subjectsText),
      tags: splitCSV(form.value.tagsText),
      series: form.value.series,
      seriesIndex: form.value.seriesIndex,
    })
    book.value = updated
    populateForm(updated)
    editing.value = false
  } catch (err) {
    store.showToast(`Lỗi lưu siêu dữ liệu: ${String(err)}`, 3500)
  } finally {
    saving.value = false
  }
}

async function handleExportEPUB() {
  if (!book.value) return
  extraMenuOpen.value = false
  try {
    const dest = await api.exportBookDialog(book.value.hash)
    if (dest) store.showToast(`Đã xuất file sách thành công`)
  } catch (err) {
    store.showToast(`Lỗi xuất sách: ${String(err)}`, 3500)
  }
}

async function handleExportNotes() {
  if (!book.value) return
  extraMenuOpen.value = false
  try {
    const dest = await api.exportNotesMarkdownDialog(book.value.hash)
    if (dest) store.showToast(`Đã xuất Highlights & Ghi chú (.md)`)
  } catch (err) {
    store.showToast(`Lỗi xuất ghi chú: ${String(err)}`, 3500)
  }
}

async function handleConfirmDelete(opts: DeleteBookOptions) {
  deleteDialogOpen.value = false
  await store.deleteBooksWithOptions(opts)
  emit('deleted')
  emit('close')
}

async function handleCloudUpload() {
  if (!book.value || cloudBusy.value) return
  cloudBusy.value = true
  try {
    const uploaded = await api.uploadBookToCloud(book.value.hash)
    book.value = await api.getBookDetails(book.value.hash)
    await store.refreshBooks()
    store.showToast(uploaded ? 'Đã tải sách lên Cloud thành công' : 'Sách đã có sẵn trên Cloud')
  } catch (err) {
    store.showToast(`Lỗi tải lên Cloud: ${String(err)}`, 4000)
  } finally {
    cloudBusy.value = false
  }
}

async function handleCloudDownload() {
  if (!book.value || cloudBusy.value) return
  cloudBusy.value = true
  try {
    await api.downloadBookFromCloud(book.value.hash)
    book.value = await api.getBookDetails(book.value.hash)
    await store.refreshBooks()
    store.showToast('Đã tải sách từ Cloud về máy thành công')
  } catch (err) {
    store.showToast(`Lỗi tải từ Cloud: ${String(err)}`, 4000)
  } finally {
    cloudBusy.value = false
  }
}

async function generateShareLink() {
  if (!book.value || cloudBusy.value) return
  cloudBusy.value = true
  try {
    shareResult.value = await api.createBookShareLink(book.value.hash, shareTtlHours.value)
  } catch (err) {
    store.showToast(`Không tạo được link chia sẻ: ${String(err)}`, 4200)
  } finally {
    cloudBusy.value = false
  }
}

async function copyShareUrl() {
  if (!shareResult.value?.url) return
  await navigator.clipboard.writeText(shareResult.value.url)
  copiedShareUrl.value = true
  window.setTimeout(() => {
    copiedShareUrl.value = false
  }, 1500)
}
</script>

<template>
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-xs select-none"
    @click="extraMenuOpen = false; emit('close')"
  >
    <div
      class="flex max-h-[86vh] w-full max-w-[660px] flex-col overflow-hidden rounded-2xl border border-white/10 bg-[#222226] text-[#e8e8ea] shadow-[0_24px_60px_rgba(0,0,0,0.65)]"
      @click.stop="extraMenuOpen = false"
    >
      <!-- Modal Header -->
      <div class="relative flex h-12 shrink-0 items-center justify-center border-b border-white/[0.07] px-4">
        <h2 class="text-[14px] font-semibold tracking-tight">Chi tiết sách</h2>
        <button
          class="absolute right-3 flex h-7 w-7 items-center justify-center rounded-full bg-white/[0.06] text-zinc-400 transition hover:bg-white/15 hover:text-white"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Body -->
      <div v-if="loading || !book" class="py-16 text-center text-[13px] text-zinc-400">
        Đang tải thông tin sách...
      </div>

      <div v-else class="flex-1 overflow-y-auto px-6 py-5 space-y-5">
        <!-- Top Hero: Cover + Title + Action Toolbar (matching Image 4) -->
        <div class="flex gap-5">
          <div class="h-36 w-24 shrink-0 overflow-hidden rounded-lg bg-[#1a1a1d] shadow-lg ring-1 ring-white/10">
            <img
              v-if="book.hasCover && book.coverUrl"
              :src="book.coverUrl"
              :alt="book.title"
              class="h-full w-full object-cover"
            />
            <div v-else class="flex h-full w-full items-center justify-center text-[11px] font-semibold text-zinc-500">
              EPUB
            </div>
          </div>

          <div class="flex min-w-0 flex-1 flex-col justify-between py-0.5">
            <div>
              <h3 class="text-[18px] font-semibold leading-snug text-white">
                {{ book.title }}
              </h3>
              <p class="mt-1 text-[13.5px] text-zinc-400">
                {{ book.author || 'Không rõ tác giả' }}
              </p>
            </div>

            <!-- Action Toolbar (Edit, Cloud Download, Cloud Upload, Delete, Extra Menu) -->
            <div class="relative mt-4 flex items-center gap-1.5">
              <button
                class="flex h-8 w-8 items-center justify-center rounded-lg transition"
                :class="editing ? 'bg-blue-500/25 text-blue-300 ring-1 ring-blue-500/40' : 'text-zinc-300 hover:bg-white/10 hover:text-white'"
                :title="editing ? 'Hủy chỉnh sửa' : 'Chỉnh sửa siêu dữ liệu'"
                @click="editing = !editing; if (editing && book) populateForm(book)"
              >
                <Pencil class="h-4 w-4" />
              </button>

              <button
                class="flex h-8 w-8 items-center justify-center rounded-lg text-zinc-300 transition hover:bg-white/10 hover:text-white disabled:opacity-40"
                :disabled="cloudBusy"
                title="Tải xuống từ Cloud"
                @click="handleCloudDownload"
              >
                <Loader2 v-if="cloudBusy" class="h-4 w-4 animate-spin" />
                <CloudDownload v-else class="h-4 w-4" />
              </button>

              <button
                class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-white/10 disabled:opacity-40"
                :class="book.cloudSynced ? 'text-emerald-400' : 'text-zinc-300 hover:text-white'"
                :disabled="cloudBusy"
                :title="book.cloudSynced ? 'Đã đồng bộ trên Cloud (bấm để kiểm tra/đẩy lại)' : 'Tải lên Cloud'"
                @click="handleCloudUpload"
              >
                <CloudUpload class="h-4 w-4" />
              </button>

              <button
                class="flex h-8 w-8 items-center justify-center rounded-lg text-rose-400 transition hover:bg-rose-500/15"
                title="Xóa sách & dữ liệu liên quan"
                @click="deleteDialogOpen = true"
              >
                <Trash2 class="h-4 w-4" />
              </button>

              <button
                class="flex h-8 w-8 items-center justify-center rounded-lg text-zinc-300 transition hover:bg-white/10 hover:text-white"
                title="Xuất sách & Chia sẻ"
                @click.stop="extraMenuOpen = !extraMenuOpen"
              >
                <Menu class="h-4 w-4" />
              </button>

              <!-- Extended Actions Dropdown -->
              <div
                v-if="extraMenuOpen"
                class="absolute top-9 left-28 z-30 w-56 rounded-xl border border-white/10 bg-[#2a2a30] p-1.5 shadow-2xl"
                @click.stop
              >
                <button
                  class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[12.5px] text-zinc-200 hover:bg-white/10"
                  @click="handleExportEPUB"
                >
                  <Download class="h-3.5 w-3.5 text-zinc-400" />
                  <span>Xuất file sách (.epub)</span>
                </button>
                <button
                  class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[12.5px] text-zinc-200 hover:bg-white/10"
                  @click="handleExportNotes"
                >
                  <FileText class="h-3.5 w-3.5 text-zinc-400" />
                  <span>Xuất Ghi chú & Highlights (.md)</span>
                </button>
                <div class="my-1 h-px bg-white/10" />
                <button
                  class="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-[12.5px] text-zinc-200 hover:bg-white/10"
                  @click="extraMenuOpen = false; shareResult = null; shareModalOpen = true"
                >
                  <Share2 class="h-3.5 w-3.5 text-blue-400" />
                  <span>Chia sẻ link có thời hạn</span>
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- EDIT MODE FORM -->
        <div v-if="editing" class="space-y-3 rounded-xl border border-white/10 bg-[#1c1c1f] p-4 select-text">
          <div class="grid grid-cols-2 gap-3">
            <div class="col-span-2">
              <label class="mb-1 block text-[11.5px] text-zinc-400">Tiêu đề sách</label>
              <input
                v-model="form.title"
                type="text"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Tác giả</label>
              <input
                v-model="form.author"
                type="text"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Ngôn ngữ (mã ISO)</label>
              <select
                v-model="form.language"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              >
                <option value="vi">Tiếng Việt (vi)</option>
                <option value="en">English (en)</option>
                <option value="zh">Tiếng Trung (zh)</option>
                <option value="ja">Tiếng Nhật (ja)</option>
                <option value="ko">Tiếng Hàn (ko)</option>
                <option value="fr">Tiếng Pháp (fr)</option>
                <option value="de">Tiếng Đức (de)</option>
                <option value="es">Tiếng Tây Ban Nha (es)</option>
              </select>
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Nhà xuất bản</label>
              <input
                v-model="form.publisher"
                type="text"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Ngày xuất bản (YYYY-MM-DD)</label>
              <input
                v-model="form.publishedAt"
                type="text"
                placeholder="2022-07-24"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Định danh (ISBN / UUID)</label>
              <input
                v-model="form.identifier"
                type="text"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Chủ đề (phân tách bằng dấu phẩy)</label>
              <input
                v-model="form.subjectsText"
                type="text"
                placeholder="full, tiên hiệp, khoa huyễn"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Thẻ (phân tách bằng dấu phẩy)</label>
              <input
                v-model="form.tagsText"
                type="text"
                placeholder="yêu thích, hay"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Bộ sách (Series)</label>
              <input
                v-model="form.series"
                type="text"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[11.5px] text-zinc-400">Số thứ tự trong bộ</label>
              <input
                v-model="form.seriesIndex"
                type="text"
                placeholder="1"
                class="w-full rounded-lg bg-[#26262a] px-3 py-1.5 text-[13px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div class="col-span-2">
              <label class="mb-1 block text-[11.5px] text-zinc-400">Mô tả</label>
              <textarea
                v-model="form.description"
                rows="3"
                class="w-full resize-none rounded-lg bg-[#26262a] px-3 py-2 text-[12.5px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>
          </div>

          <div class="flex justify-end gap-2 pt-1">
            <button
              class="rounded-xl bg-white/8 px-3.5 py-1.5 text-[12.5px] text-zinc-300 hover:bg-white/15"
              @click="editing = false"
            >
              Hủy
            </button>
            <button
              class="flex items-center gap-1.5 rounded-xl bg-blue-600 px-4 py-1.5 text-[12.5px] font-medium text-white hover:bg-blue-500 disabled:opacity-50"
              :disabled="saving"
              @click="saveEdits"
            >
              <Save class="h-3.5 w-3.5" />
              <span>{{ saving ? 'Đang lưu...' : 'Lưu thay đổi' }}</span>
            </button>
          </div>
        </div>

        <!-- READ-ONLY METADATA VIEW (matching Image 4 layout) -->
        <template v-else>
          <!-- Section 1: Siêu dữ liệu -->
          <section class="border-t border-white/[0.07] pt-4">
            <button
              class="flex w-full items-center justify-between text-left text-[14px] font-semibold text-zinc-200"
              @click="metaExpanded = !metaExpanded"
            >
              <span>Siêu dữ liệu</span>
              <ChevronUp v-if="metaExpanded" class="h-4 w-4 text-zinc-400" />
              <ChevronDown v-else class="h-4 w-4 text-zinc-400" />
            </button>

            <div v-if="metaExpanded" class="mt-4 space-y-4 select-text">
              <div class="grid grid-cols-3 gap-x-4 gap-y-4 text-[12.5px]">
                <div>
                  <p class="font-semibold text-zinc-300">Nhà xuất bản</p>
                  <p class="mt-0.5 truncate text-zinc-400" :title="book.publisher">
                    {{ book.publisher || 'Không xác định' }}
                  </p>
                </div>
                <div>
                  <p class="font-semibold text-zinc-300">Xuất bản</p>
                  <p class="mt-0.5 text-zinc-400">{{ formatPublishedDate(book.publishedAt) }}</p>
                </div>
                <div>
                  <p class="font-semibold text-zinc-300">Cập nhật</p>
                  <p class="mt-0.5 text-zinc-400">{{ formatDateMillis(book.updatedAt) }}</p>
                </div>

                <div>
                  <p class="font-semibold text-zinc-300">Đã thêm</p>
                  <p class="mt-0.5 text-zinc-400">{{ formatDateMillis(book.addedAt) }}</p>
                </div>
                <div>
                  <p class="font-semibold text-zinc-300">Ngôn ngữ</p>
                  <p class="mt-0.5 text-zinc-400">{{ displayLanguage }}</p>
                </div>
                <div>
                  <p class="font-semibold text-zinc-300">Định dạng</p>
                  <p class="mt-0.5 uppercase text-zinc-400">{{ book.format || 'EPUB' }}</p>
                </div>

                <div>
                  <p class="font-semibold text-zinc-300">Kích thước tệp</p>
                  <p class="mt-0.5 text-zinc-400">{{ formatFileSize(book.fileSize) }}</p>
                </div>
                <div>
                  <p class="font-semibold text-zinc-300">Số trang</p>
                  <p class="mt-0.5 tabular-nums text-zinc-400">{{ book.totalPages }}</p>
                </div>
                <div>
                  <p class="font-semibold text-zinc-300">Định danh</p>
                  <p class="mt-0.5 truncate font-mono text-[11.5px] text-zinc-400" :title="book.identifier || book.hash">
                    {{ book.identifier || book.hash.slice(0, 18) + '…' }}
                  </p>
                </div>
              </div>

              <!-- Subjects -->
              <div class="text-[12.5px]">
                <p class="font-semibold text-zinc-300">Chủ đề</p>
                <div v-if="book.subjects?.length" class="mt-1.5 flex flex-wrap gap-1.5">
                  <span
                    v-for="s in book.subjects"
                    :key="s"
                    class="rounded-full border border-white/15 bg-white/[0.04] px-2.5 py-0.5 text-[11.5px] text-zinc-300"
                  >
                    {{ s }}
                  </span>
                </div>
                <p v-else class="mt-0.5 text-zinc-500">Không xác định</p>
              </div>

              <!-- Tags -->
              <div class="text-[12.5px]">
                <p class="font-semibold text-zinc-300">Thẻ</p>
                <div v-if="book.tags?.length" class="mt-1.5 flex flex-wrap gap-1.5">
                  <span
                    v-for="t in book.tags"
                    :key="t"
                    class="rounded-full border border-blue-400/25 bg-blue-500/10 px-2.5 py-0.5 text-[11.5px] text-blue-300"
                  >
                    #{{ t }}
                  </span>
                </div>
                <p v-else class="mt-0.5 text-zinc-500">Không xác định</p>
              </div>

              <!-- Description if available -->
              <div v-if="book.description" class="text-[12.5px]">
                <p class="font-semibold text-zinc-300">Mô tả</p>
                <p class="mt-1 whitespace-pre-line leading-relaxed text-zinc-400">
                  {{ book.description }}
                </p>
              </div>
            </div>
          </section>

          <!-- Section 2: Bộ sách (Series) -->
          <section class="border-t border-white/[0.07] pt-4">
            <button
              class="flex w-full items-center justify-between text-left text-[14px] font-semibold text-zinc-200"
              @click="seriesExpanded = !seriesExpanded"
            >
              <span>Bộ sách</span>
              <ChevronUp v-if="seriesExpanded" class="h-4 w-4 text-zinc-400" />
              <ChevronDown v-else class="h-4 w-4 text-zinc-400" />
            </button>

            <div v-if="seriesExpanded" class="mt-3 grid grid-cols-2 gap-4 text-[12.5px]">
              <div>
                <p class="font-semibold text-zinc-300">Bộ sách</p>
                <p class="mt-0.5 text-zinc-400">{{ book.series || 'Không xác định' }}</p>
              </div>
              <div>
                <p class="font-semibold text-zinc-300">Số thứ tự trong bộ</p>
                <p class="mt-0.5 text-zinc-400">{{ book.seriesIndex || 'Không xác định' }}</p>
              </div>
            </div>
          </section>
        </template>
      </div>
    </div>

    <!-- Granular Delete Dialog -->
    <DeleteBookDialog
      v-if="deleteDialogOpen && book"
      :hashes="[book.hash]"
      :book-title="book.title"
      @confirm="handleConfirmDelete"
      @close="deleteDialogOpen = false"
    />

    <!-- Expiring Cloud Share Link Modal -->
    <div
      v-if="shareModalOpen && book"
      class="fixed inset-0 z-[60] flex items-center justify-center bg-black/65 p-4 backdrop-blur-xs"
      @click="shareModalOpen = false"
    >
      <div
        class="w-full max-w-md rounded-2xl border border-white/10 bg-[#232327] p-5 text-[#e8e8ea] shadow-2xl"
        @click.stop
      >
        <div class="flex items-center justify-between">
          <h3 class="text-[14.5px] font-semibold">Chia sẻ sách qua Cloud</h3>
          <button class="rounded-md p-1 text-zinc-400 hover:text-white" @click="shareModalOpen = false">
            <X class="h-4 w-4" />
          </button>
        </div>
        <p class="mt-1 truncate text-[12px] text-zinc-400">{{ book.title }}</p>

        <div class="mt-4">
          <label class="mb-1.5 block text-[12px] text-zinc-300">Thời hạn link chia sẻ</label>
          <div class="grid grid-cols-3 gap-2">
            <button
              v-for="opt in [
                { h: 24, label: '24 giờ' },
                { h: 168, label: '7 ngày' },
                { h: 720, label: '30 ngày' },
              ]"
              :key="opt.h"
              class="rounded-xl py-2 text-[12.5px] font-medium transition"
              :class="shareTtlHours === opt.h ? 'bg-blue-600 text-white' : 'bg-white/8 text-zinc-300 hover:bg-white/14'"
              @click="shareTtlHours = opt.h"
            >
              {{ opt.label }}
            </button>
          </div>
        </div>

        <button
          class="mt-4 flex w-full items-center justify-center gap-2 rounded-xl bg-blue-600 py-2 text-[13px] font-medium text-white hover:bg-blue-500 disabled:opacity-50"
          :disabled="cloudBusy"
          @click="generateShareLink"
        >
          <Loader2 v-if="cloudBusy" class="h-4 w-4 animate-spin" />
          <Share2 v-else class="h-4 w-4" />
          <span>{{ cloudBusy ? 'Đang tạo link trên Cloud...' : 'Tạo link chia sẻ' }}</span>
        </button>

        <div v-if="shareResult" class="mt-4 space-y-2 rounded-xl border border-emerald-500/25 bg-black/30 p-3 select-text">
          <div class="flex items-center justify-between gap-2">
            <span class="text-[11.5px] font-medium text-emerald-300">Link chia sẻ đã sẵn sàng</span>
            <button
              class="flex items-center gap-1 rounded-md bg-white/10 px-2 py-1 text-[11.5px] text-white hover:bg-white/15"
              @click="copyShareUrl"
            >
              <Check v-if="copiedShareUrl" class="h-3 w-3 text-emerald-400" />
              <Copy v-else class="h-3 w-3" />
              <span>{{ copiedShareUrl ? 'Đã chép' : 'Sao chép' }}</span>
            </button>
          </div>
          <p class="break-all font-mono text-[11.5px] text-blue-300">{{ shareResult.url }}</p>
          <p v-if="shareResult.note" class="text-[11px] text-zinc-400">{{ shareResult.note }}</p>
        </div>
      </div>
    </div>
  </div>
</template>
