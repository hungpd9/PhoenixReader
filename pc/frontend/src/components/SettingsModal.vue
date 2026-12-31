<script setup lang="ts">
import {
  Cloud,
  Database,
  FolderOpen,
  FolderSync,
  HardDrive,
  Image as ImageIcon,
  Loader2,
  Package,
  RefreshCw,
  X,
} from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/bridge'
import { useAppStore } from '../stores/appStore'
import type { StorageInfo } from '../types/models'

const emit = defineEmits<{
  close: []
}>()

const store = useAppStore()
const activeTab = ref<'storage' | 'cloud'>('storage')
const info = ref<StorageInfo | null>(null)
const loading = ref(true)
const migrating = ref(false)
const moveExisting = ref(true)

const modeBadge = computed(() => {
  switch (info.value?.mode) {
    case 'portable':
      return { label: 'Chế độ Portable', cls: 'bg-emerald-500/15 text-emerald-300 ring-emerald-500/30' }
    case 'custom':
      return { label: 'Thư mục tùy chỉnh', cls: 'bg-blue-500/15 text-blue-300 ring-blue-500/30' }
    default:
      return { label: 'Mặc định (AppData)', cls: 'bg-white/10 text-zinc-300 ring-white/15' }
  }
})

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

async function refreshInfo() {
  loading.value = true
  try {
    info.value = await api.getStorageInfo()
  } finally {
    loading.value = false
  }
}

async function openFolder() {
  try {
    await api.openStorageFolder()
  } catch (err) {
    store.showToast(`Không mở được thư mục: ${String(err)}`, 3200)
  }
}

async function changeDirectory() {
  migrating.value = true
  try {
    const updated = await api.chooseAndChangeStorageDir(moveExisting.value)
    if (updated) {
      info.value = updated
      await Promise.all([store.refreshCollections(), store.refreshBooks()])
      store.showToast(
        moveExisting.value
          ? 'Đã chuyển toàn bộ sách & dữ liệu sang thư mục mới'
          : 'Đã đổi sang thư mục lưu trữ mới',
      )
    }
  } catch (err) {
    store.showToast(`Lỗi đổi thư mục: ${String(err)}`, 4000)
  } finally {
    migrating.value = false
  }
}

async function togglePortable() {
  if (!info.value) return
  const enable = info.value.mode !== 'portable'
  migrating.value = true
  try {
    const updated = await api.togglePortableMode(enable, moveExisting.value)
    info.value = updated
    await Promise.all([store.refreshCollections(), store.refreshBooks()])
    store.showToast(
      enable
        ? 'Đã bật chế độ Portable (lưu dữ liệu ngay cạnh PhoenixReader.exe)'
        : 'Đã chuyển về thư mục mặc định AppData',
    )
  } catch (err) {
    store.showToast(`Lỗi chuyển chế độ Portable: ${String(err)}`, 4000)
  } finally {
    migrating.value = false
  }
}

onMounted(() => {
  void refreshInfo()
})
</script>

<template>
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/65 p-4 backdrop-blur-xs select-none"
    @click="emit('close')"
  >
    <div
      class="flex max-h-[85vh] w-full max-w-[620px] flex-col overflow-hidden rounded-2xl border border-white/10 bg-[#222226] text-[#e8e8ea] shadow-[0_24px_60px_rgba(0,0,0,0.65)]"
      @click.stop
    >
      <!-- Header -->
      <div class="relative flex h-12 shrink-0 items-center justify-between border-b border-white/[0.07] px-5">
        <div class="flex items-center gap-2">
          <button
            class="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[12.5px] font-medium transition"
            :class="activeTab === 'storage' ? 'bg-white/12 text-white' : 'text-zinc-400 hover:text-zinc-200'"
            @click="activeTab = 'storage'"
          >
            <HardDrive class="h-3.5 w-3.5" />
            <span>Lưu trữ</span>
          </button>
          <button
            class="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[12.5px] font-medium transition"
            :class="activeTab === 'cloud' ? 'bg-white/12 text-white' : 'text-zinc-400 hover:text-zinc-200'"
            @click="activeTab = 'cloud'"
          >
            <Cloud class="h-3.5 w-3.5" />
            <span>Cloud Sync</span>
          </button>
        </div>

        <button
          class="flex h-7 w-7 items-center justify-center rounded-full bg-white/[0.06] text-zinc-400 transition hover:bg-white/15 hover:text-white"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- TAB 1: STORAGE -->
      <div v-if="activeTab === 'storage'" class="flex-1 overflow-y-auto p-5 space-y-5">
        <div v-if="loading || !info" class="py-12 text-center text-[13px] text-zinc-400">
          Đang kiểm tra dung lượng lưu trữ...
        </div>

        <template v-else>
          <!-- Current Directory Card -->
          <div class="rounded-xl border border-white/10 bg-[#1b1b1e] p-4">
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <span class="text-[13px] font-semibold text-white">Thư mục lưu trữ hiện tại</span>
                <span
                  class="rounded-full px-2.5 py-0.5 text-[11px] font-medium ring-1"
                  :class="modeBadge.cls"
                >
                  {{ modeBadge.label }}
                </span>
              </div>
              <button
                class="flex items-center gap-1 rounded-lg px-2 py-1 text-[11.5px] text-zinc-400 hover:bg-white/10 hover:text-white"
                title="Làm mới thống kê"
                @click="refreshInfo"
              >
                <RefreshCw class="h-3 w-3" />
              </button>
            </div>

            <p class="mt-2 break-all rounded-lg bg-black/30 px-3 py-2 font-mono text-[12px] text-zinc-300 select-text">
              {{ info.dataDir }}
            </p>

            <!-- Disk Breakdown -->
            <div class="mt-3.5 grid grid-cols-3 gap-2.5 text-[12px]">
              <div class="rounded-lg bg-white/[0.04] p-2.5">
                <div class="flex items-center gap-1.5 text-zinc-400">
                  <HardDrive class="h-3.5 w-3.5 text-blue-400" />
                  <span>Sách ({{ info.booksCount }})</span>
                </div>
                <p class="mt-1 text-[13.5px] font-semibold tabular-nums text-white">
                  {{ formatBytes(info.booksBytes) }}
                </p>
              </div>
              <div class="rounded-lg bg-white/[0.04] p-2.5">
                <div class="flex items-center gap-1.5 text-zinc-400">
                  <ImageIcon class="h-3.5 w-3.5 text-emerald-400" />
                  <span>Ảnh bìa ({{ info.coversCount }})</span>
                </div>
                <p class="mt-1 text-[13.5px] font-semibold tabular-nums text-white">
                  {{ formatBytes(info.coversBytes) }}
                </p>
              </div>
              <div class="rounded-lg bg-white/[0.04] p-2.5">
                <div class="flex items-center gap-1.5 text-zinc-400">
                  <Database class="h-3.5 w-3.5 text-amber-400" />
                  <span>Cơ sở dữ liệu</span>
                </div>
                <p class="mt-1 text-[13.5px] font-semibold tabular-nums text-white">
                  {{ formatBytes(info.databaseBytes) }}
                </p>
              </div>
            </div>

            <div class="mt-3 flex items-center justify-between border-t border-white/[0.06] pt-3 text-[12px]">
              <span class="text-zinc-400">
                Tổng dung lượng: <strong class="text-white">{{ formatBytes(info.totalBytes) }}</strong>
              </span>
              <button
                class="flex items-center gap-1.5 rounded-lg bg-white/10 px-3 py-1.5 text-[12px] font-medium text-white transition hover:bg-white/16"
                @click="openFolder"
              >
                <FolderOpen class="h-3.5 w-3.5" />
                <span>Mở trong Explorer</span>
              </button>
            </div>
          </div>

          <!-- Move Option Checkbox -->
          <label class="flex cursor-pointer items-start gap-2.5 rounded-xl border border-white/[0.08] bg-white/[0.02] p-3">
            <input v-model="moveExisting" type="checkbox" class="mt-0.5 accent-blue-500" />
            <div class="text-[12.5px]">
              <p class="font-medium text-zinc-200">
                Tự động di chuyển toàn bộ sách & dữ liệu hiện tại khi đổi thư mục
              </p>
              <p class="mt-0.5 text-[11.5px] text-zinc-400">
                Sao chép an toàn SQLite, file EPUB và ảnh bìa sang nơi mới rồi dọn gọn thư mục cũ.
              </p>
            </div>
          </label>

          <!-- Actions: Custom Folder & Portable Mode -->
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div class="flex flex-col justify-between rounded-xl border border-white/10 bg-[#1b1b1e] p-4">
              <div>
                <div class="flex items-center gap-2 text-[13px] font-semibold text-white">
                  <FolderSync class="h-4 w-4 text-blue-400" />
                  <span>Chọn thư mục riêng</span>
                </div>
                <p class="mt-1.5 text-[11.5px] leading-relaxed text-zinc-400">
                  Đặt kho sách sang ổ D:/E: để tránh đầy ổ C: và dễ dàng kiểm soát dung lượng.
                </p>
              </div>
              <button
                class="mt-4 flex w-full items-center justify-center gap-1.5 rounded-xl bg-blue-600 py-2 text-[12.5px] font-medium text-white transition hover:bg-blue-500 disabled:opacity-50"
                :disabled="migrating"
                @click="changeDirectory"
              >
                <Loader2 v-if="migrating" class="h-3.5 w-3.5 animate-spin" />
                <span>Đổi thư mục lưu trữ...</span>
              </button>
            </div>

            <div class="flex flex-col justify-between rounded-xl border border-white/10 bg-[#1b1b1e] p-4">
              <div>
                <div class="flex items-center gap-2 text-[13px] font-semibold text-white">
                  <Package class="h-4 w-4 text-emerald-400" />
                  <span>Chế độ Portable</span>
                </div>
                <p class="mt-1.5 text-[11.5px] leading-relaxed text-zinc-400">
                  Lưu tất cả vào <code class="text-zinc-300">PhoenixReaderData\</code> ngay cạnh file
                  <code class="text-zinc-300">PhoenixReader.exe</code>. Xóa thư mục app là sạch 100%, không rác AppData.
                </p>
              </div>
              <button
                class="mt-4 flex w-full items-center justify-center gap-1.5 rounded-xl py-2 text-[12.5px] font-medium transition disabled:opacity-50"
                :class="
                  info.mode === 'portable'
                    ? 'bg-white/10 text-zinc-200 hover:bg-white/16'
                    : 'bg-emerald-600/90 text-white hover:bg-emerald-500'
                "
                :disabled="migrating"
                @click="togglePortable"
              >
                <Loader2 v-if="migrating" class="h-3.5 w-3.5 animate-spin" />
                <span>
                  {{ info.mode === 'portable' ? 'Chuyển về AppData mặc định' : 'Bật chế độ Portable' }}
                </span>
              </button>
            </div>
          </div>
        </template>
      </div>

      <!-- TAB 2: CLOUD SYNC (Phase 3 preview) -->
      <div v-else class="flex-1 p-6 text-center">
        <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-blue-500/15 text-blue-400">
          <Cloud class="h-6 w-6" />
        </div>
        <h3 class="mt-3 text-[15px] font-semibold text-white">Đồng bộ Google Drive & Box.com</h3>
        <p class="mx-auto mt-1.5 max-w-md text-[12.5px] leading-relaxed text-zinc-400">
          Sắp triển khai ở <strong>Phase 3</strong>: kết nối OAuth 2.0 không cần server riêng, tự kiểm tra &amp; đẩy sách chưa có trên Cloud theo SHA-256, đồng bộ tiến độ/highlight/note/bookmark với Android, và chia sẻ link có thời hạn.
        </p>
      </div>
    </div>
  </div>
</template>
