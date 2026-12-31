<script setup lang="ts">
import {
  Check,
  Cloud,
  CloudOff,
  Copy,
  Database,
  Download,
  ExternalLink,
  FolderOpen,
  FolderSync,
  HardDrive,
  Headphones,
  Image as ImageIcon,
  Loader2,
  Package,
  QrCode,
  RefreshCw,
  ShieldAlert,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api } from '../api/bridge'
import { useAppStore } from '../stores/appStore'
import type { PairingQRResult, PiperVoiceStatus, StorageInfo, SyncStatus } from '../types/models'

const props = defineProps<{
  initialTab?: 'storage' | 'cloud' | 'tts'
}>()

const emit = defineEmits<{
  close: []
}>()

const store = useAppStore()
const activeTab = ref<'storage' | 'cloud' | 'tts'>(props.initialTab || 'storage')
const info = ref<StorageInfo | null>(null)
const loading = ref(true)
const migrating = ref(false)
const moveExisting = ref(true)

// Cloud Sync state
const syncStatus = ref<SyncStatus | null>(null)
const selectedProvider = ref<'gdrive' | 'box'>('gdrive')
const clientIdInput = ref('')
const clientSecretInput = ref('')
const connectingCloud = ref(false)
const syncingNow = ref(false)
const copiedRedirect = ref(false)

// QR Sync Pairing state (PC -> Android)
const qrModalOpen = ref(false)
const qrIncludeToken = ref(true)
const qrResult = ref<PairingQRResult | null>(null)
const qrSecondsLeft = ref(60)
let qrTimer: number | undefined

// Offline Piper AI TTS voices state
const piperVoices = ref<PiperVoiceStatus[]>([])
let piperPollTimer: number | undefined

async function refreshPiperVoices() {
  try {
    piperVoices.value = (await api.listPiperVoices()) ?? []
  } catch {
    // ignore
  }
}

function startPiperPolling() {
  if (piperPollTimer) return
  piperPollTimer = window.setInterval(async () => {
    await refreshPiperVoices()
    if (!piperVoices.value.some((v) => v.downloading)) {
      stopPiperPolling()
    }
  }, 400)
}

function stopPiperPolling() {
  if (piperPollTimer) {
    window.clearInterval(piperPollTimer)
    piperPollTimer = undefined
  }
}

async function downloadPiper(voice: PiperVoiceStatus) {
  startPiperPolling()
  try {
    await api.downloadPiperVoice(voice.id)
    await refreshPiperVoices()
    store.showToast(`Đã tải xong giọng Offline AI: ${voice.name}`, 3200)
  } catch (err) {
    await refreshPiperVoices()
    store.showToast(`Tải giọng thất bại: ${String(err)}`, 4000)
  } finally {
    stopPiperPolling()
  }
}

async function deletePiper(voice: PiperVoiceStatus) {
  try {
    await api.deletePiperVoice(voice.id)
    if (store.settings.ttsVoice === voice.id) {
      await store.updateSettings({ ttsVoice: '' })
    }
    await refreshPiperVoices()
    store.showToast(`Đã xóa giọng ${voice.name}`)
  } catch (err) {
    store.showToast(`Không xóa được giọng: ${String(err)}`, 3200)
  }
}

async function selectDefaultPiper(voice: PiperVoiceStatus) {
  await store.updateSettings({ ttsVoice: voice.id })
  store.showToast(`Đã đặt "${voice.name}" làm giọng đọc mặc định`)
}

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

async function refreshSyncStatus() {
  try {
    const st = await api.getCloudSyncStatus()
    syncStatus.value = st
    if (st.provider === 'box' || st.provider === 'gdrive') {
      selectedProvider.value = st.provider
    }
    if (st.clientId && !clientIdInput.value) {
      clientIdInput.value = st.clientId
    }
  } catch {
    // ignore
  }
}

async function connectCloud() {
  if (!clientIdInput.value.trim()) {
    store.showToast('Vui lòng nhập OAuth Client ID')
    return
  }
  connectingCloud.value = true
  try {
    const st = await api.connectCloudProvider(
      selectedProvider.value,
      clientIdInput.value.trim(),
      clientSecretInput.value.trim(),
    )
    syncStatus.value = st
    store.showToast(`Đã kết nối ${selectedProvider.value === 'box' ? 'Box.com' : 'Google Drive'} thành công!`)
    await runSyncNow()
  } catch (err) {
    store.showToast(`Kết nối thất bại: ${String(err)}`, 4500)
    await refreshSyncStatus()
  } finally {
    connectingCloud.value = false
  }
}

async function disconnectCloud() {
  await api.disconnectCloudProvider()
  await refreshSyncStatus()
  store.showToast('Đã ngắt kết nối tài khoản Cloud')
}

async function runSyncNow() {
  syncingNow.value = true
  try {
    const rep = await api.syncCloudNow()
    await Promise.all([refreshSyncStatus(), store.refreshCollections(), store.refreshBooks()])
    store.showToast(
      `Đồng bộ xong: ↑${rep.uploadedBooks} sách · ↓${rep.downloadedMeta} sách mới · ${rep.syncedStates} trạng thái`,
      3600,
    )
  } catch (err) {
    store.showToast(`Lỗi đồng bộ: ${String(err)}`, 4200)
    await refreshSyncStatus()
  } finally {
    syncingNow.value = false
  }
}

async function copyRedirectUri() {
  if (!syncStatus.value?.redirectUri) return
  await navigator.clipboard.writeText(syncStatus.value.redirectUri)
  copiedRedirect.value = true
  window.setTimeout(() => {
    copiedRedirect.value = false
  }, 1500)
}

function formatSyncTime(ts: number): string {
  if (!ts) return 'Chưa đồng bộ lần nào'
  return new Date(ts).toLocaleString('vi-VN')
}

function stopQrTimer() {
  if (qrTimer) {
    window.clearInterval(qrTimer)
    qrTimer = undefined
  }
}

function closeQrModal() {
  stopQrTimer()
  qrModalOpen.value = false
  qrResult.value = null
}

async function openQrPairing() {
  try {
    qrResult.value = await api.generatePairingQR(qrIncludeToken.value)
    qrModalOpen.value = true
    qrSecondsLeft.value = 60
    stopQrTimer()
    qrTimer = window.setInterval(() => {
      qrSecondsLeft.value--
      if (qrSecondsLeft.value <= 0) {
        closeQrModal()
      }
    }, 1000)
  } catch (err) {
    store.showToast(`Không tạo được mã QR: ${String(err)}`, 3600)
  }
}

async function toggleQrIncludeToken() {
  qrIncludeToken.value = !qrIncludeToken.value
  if (qrModalOpen.value) {
    await openQrPairing()
  }
}

onMounted(() => {
  void Promise.all([refreshInfo(), refreshSyncStatus(), refreshPiperVoices()])
})

onBeforeUnmount(() => {
  stopQrTimer()
  stopPiperPolling()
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
          <button
            class="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-[12.5px] font-medium transition"
            :class="activeTab === 'tts' ? 'bg-white/12 text-white' : 'text-zinc-400 hover:text-zinc-200'"
            @click="activeTab = 'tts'"
          >
            <Headphones class="h-3.5 w-3.5" />
            <span>Giọng đọc Offline</span>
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

      <!-- TAB 2: CLOUD SYNC (Google Drive & Box.com) -->
      <div v-else class="flex-1 overflow-y-auto p-5 space-y-4">
        <!-- Connected State -->
        <div
          v-if="syncStatus?.connected"
          class="rounded-xl border border-emerald-500/25 bg-emerald-500/[0.06] p-4 space-y-3"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2.5">
              <div class="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-500/20 text-emerald-300">
                <Cloud class="h-4.5 w-4.5" />
              </div>
              <div>
                <p class="text-[13.5px] font-semibold text-white">
                  {{ syncStatus.provider === 'box' ? 'Box.com' : 'Google Drive' }}
                  <span class="ml-1.5 rounded-full bg-emerald-500/20 px-2 py-0.5 text-[10.5px] text-emerald-300">
                    Đã kết nối
                  </span>
                </p>
                <p class="text-[12px] text-zinc-400">
                  {{ syncStatus.accountEmail || 'Tài khoản đã xác thực OAuth 2.0' }}
                </p>
              </div>
            </div>

            <button
              class="flex items-center gap-1.5 rounded-lg bg-white/8 px-2.5 py-1.5 text-[12px] text-rose-300 hover:bg-rose-500/15"
              @click="disconnectCloud"
            >
              <CloudOff class="h-3.5 w-3.5" />
              <span>Ngắt kết nối</span>
            </button>
          </div>

          <div class="grid grid-cols-2 gap-2.5 text-[12px]">
            <div class="rounded-lg bg-black/25 px-3 py-2">
              <span class="text-zinc-400">Lần đồng bộ gần nhất</span>
              <p class="mt-0.5 font-medium text-zinc-200">{{ formatSyncTime(syncStatus.lastSyncAt) }}</p>
            </div>
            <div class="rounded-lg bg-black/25 px-3 py-2">
              <span class="text-zinc-400">Hàng đợi chờ đẩy</span>
              <p class="mt-0.5 font-medium text-zinc-200">{{ syncStatus.pendingQueue }} tác vụ</p>
            </div>
          </div>

          <p v-if="syncStatus.lastError" class="rounded-lg bg-rose-500/10 px-3 py-2 text-[11.5px] text-rose-300">
            Lỗi gần nhất: {{ syncStatus.lastError }}
          </p>

          <div class="grid grid-cols-2 gap-2.5">
            <button
              class="flex items-center justify-center gap-2 rounded-xl bg-blue-600 py-2.5 text-[13px] font-medium text-white transition hover:bg-blue-500 disabled:opacity-50"
              :disabled="syncingNow"
              @click="runSyncNow"
            >
              <Loader2 v-if="syncingNow" class="h-4 w-4 animate-spin" />
              <RefreshCw v-else class="h-4 w-4" />
              <span>{{ syncingNow ? 'Đang đồng bộ...' : 'Đồng bộ ngay' }}</span>
            </button>

            <button
              class="flex items-center justify-center gap-2 rounded-xl bg-white/10 py-2.5 text-[13px] font-medium text-white transition hover:bg-white/16"
              @click="openQrPairing"
            >
              <QrCode class="h-4 w-4 text-amber-300" />
              <span>Ghép nối Android (QR)</span>
            </button>
          </div>
        </div>

        <!-- Disconnected: OAuth 2.0 PKCE Setup Form -->
        <div v-else class="space-y-4">
          <div class="flex gap-2 rounded-xl bg-[#1b1b1e] p-1 ring-1 ring-white/10">
            <button
              class="flex-1 rounded-lg py-2 text-[12.5px] font-medium transition"
              :class="selectedProvider === 'gdrive' ? 'bg-blue-600 text-white' : 'text-zinc-400 hover:text-white'"
              @click="selectedProvider = 'gdrive'"
            >
              Google Drive (15GB Free)
            </button>
            <button
              class="flex-1 rounded-lg py-2 text-[12.5px] font-medium transition"
              :class="selectedProvider === 'box' ? 'bg-blue-600 text-white' : 'text-zinc-400 hover:text-white'"
              @click="selectedProvider = 'box'"
            >
              Box.com (10GB Free + Expiring Link)
            </button>
          </div>

          <div class="space-y-3 rounded-xl border border-white/10 bg-[#1b1b1e] p-4 select-text">
            <div>
              <label class="mb-1 block text-[12px] text-zinc-300">OAuth Client ID</label>
              <input
                v-model="clientIdInput"
                type="text"
                :placeholder="selectedProvider === 'gdrive' ? 'xxxx.apps.googleusercontent.com' : 'Box Client ID'"
                class="w-full rounded-lg bg-[#26262a] px-3 py-2 text-[12.5px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div>
              <label class="mb-1 block text-[12px] text-zinc-300">
                Client Secret
                <span class="text-zinc-500">
                  ({{ selectedProvider === 'box' ? 'Bắt buộc cho Box OAuth' : 'Tùy chọn cho Desktop App' }})
                </span>
              </label>
              <input
                v-model="clientSecretInput"
                type="password"
                placeholder="Client Secret"
                class="w-full rounded-lg bg-[#26262a] px-3 py-2 text-[12.5px] text-white outline-none ring-1 ring-white/10 focus:ring-blue-500/60"
              />
            </div>

            <div class="rounded-lg bg-black/30 p-3 text-[11.5px] text-zinc-400">
              <div class="flex items-center justify-between gap-2">
                <span>Redirect URI cấu hình trên {{ selectedProvider === 'box' ? 'Box Developer Console' : 'Google Cloud Console' }}:</span>
                <button
                  class="flex items-center gap-1 rounded px-2 py-0.5 text-zinc-200 hover:bg-white/10"
                  @click="copyRedirectUri"
                >
                  <Check v-if="copiedRedirect" class="h-3 w-3 text-emerald-400" />
                  <Copy v-else class="h-3 w-3" />
                  <span>{{ copiedRedirect ? 'Đã chép' : 'Chép' }}</span>
                </button>
              </div>
              <p class="mt-1 font-mono text-[11.5px] text-blue-300">
                {{ syncStatus?.redirectUri || 'http://localhost:43821/oauth/callback' }}
              </p>
            </div>

            <button
              class="flex w-full items-center justify-center gap-2 rounded-xl bg-blue-600 py-2.5 text-[13px] font-medium text-white transition hover:bg-blue-500 disabled:opacity-50"
              :disabled="connectingCloud"
              @click="connectCloud"
            >
              <Loader2 v-if="connectingCloud" class="h-4 w-4 animate-spin" />
              <ExternalLink v-else class="h-4 w-4" />
              <span>
                {{
                  connectingCloud
                    ? 'Đang chờ đăng nhập trên trình duyệt...'
                    : `Kết nối ${selectedProvider === 'box' ? 'Box.com' : 'Google Drive'}`
                }}
              </span>
            </button>
          </div>

          <p class="text-[11.5px] leading-relaxed text-zinc-500">
            Dữ liệu đồng bộ trực tiếp vào thư mục <code class="text-zinc-300">/PhoenixReader/</code> trên Cloud cá nhân của bạn — không qua bất kỳ máy chủ trung gian nào. Khi import hoặc mở sách, app tự kiểm tra và đẩy sách chưa có lên Cloud theo SHA-256.
          </p>
        </div>
      </div>

      <!-- TAB 3: OFFLINE AI TTS -->
      <div v-if="activeTab === 'tts'" class="flex-1 overflow-y-auto p-5 space-y-4">
        <div class="rounded-xl border border-amber-500/20 bg-amber-500/[0.06] p-4">
          <div class="flex items-center gap-2 text-[13px] font-semibold text-amber-300">
            <Headphones class="h-4 w-4" />
            <span>ViVút AI (4 giọng tích hợp sẵn · 100% Offline)</span>
          </div>
          <p class="mt-1.5 text-[12px] leading-relaxed text-zinc-300">
            Bốn giọng đọc truyện Bắc–Nam (<strong class="text-white">Mai Anh, Đức Trí, Kim Thành, Adam</strong>) đã tích hợp sẵn trong ứng dụng — chọn nghe ngay không cần tải thêm.
          </p>
        </div>

        <div class="rounded-xl border border-emerald-500/20 bg-emerald-500/[0.06] p-4">
          <div class="flex items-center gap-2 text-[13px] font-semibold text-emerald-300">
            <Headphones class="h-4 w-4" />
            <span>VietTiny AI (Tải 1 lần 6.2 MB mở khóa 6 giọng Offline)</span>
          </div>
          <p class="mt-1.5 text-[12px] leading-relaxed text-zinc-300">
            Chạy trực tiếp trên CPU qua Sherpa-ONNX (~0.07 giây/đoạn), hỗ trợ đọc xen kẽ tiếng Việt & tiếng Anh. Lần tải đầu tiên sẽ tự tải kèm runtime Sherpa-ONNX (~8 MB).
          </p>
        </div>

        <div class="space-y-3">
          <div
            v-for="v in piperVoices"
            :key="v.id"
            class="rounded-xl border border-white/10 bg-[#1b1b1e] p-4"
          >
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <span class="text-[13.5px] font-semibold text-white">{{ v.name }}</span>
                  <span
                    v-if="store.settings.ttsVoice === v.id"
                    class="rounded-full bg-blue-500/20 px-2 py-0.5 text-[10.5px] font-medium text-blue-300"
                  >
                    Mặc định
                  </span>
                  <span
                    v-else-if="v.installed"
                    class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10.5px] font-medium text-emerald-300"
                  >
                    Đã tải
                  </span>
                </div>
                <p class="mt-1 text-[12px] text-zinc-400">{{ v.description }}</p>
                <p class="mt-1 text-[11px] text-zinc-500">Dung lượng model: ~{{ v.approxSizeMb }} MB</p>
              </div>

              <div class="flex shrink-0 items-center gap-1.5">
                <template v-if="v.installed">
                  <button
                    v-if="store.settings.ttsVoice !== v.id"
                    class="rounded-lg bg-blue-600 px-3 py-1.5 text-[12px] font-medium text-white transition hover:bg-blue-500"
                    @click="selectDefaultPiper(v)"
                  >
                    Chọn mặc định
                  </button>
                  <button
                    class="flex h-8 w-8 items-center justify-center rounded-lg bg-white/[0.06] text-zinc-400 transition hover:bg-red-500/20 hover:text-red-300"
                    title="Xóa model giọng này"
                    @click="deletePiper(v)"
                  >
                    <Trash2 class="h-3.5 w-3.5" />
                  </button>
                </template>
                <button
                  v-else
                  class="flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-1.5 text-[12px] font-medium text-white transition hover:bg-emerald-500 disabled:opacity-50"
                  :disabled="v.downloading"
                  @click="downloadPiper(v)"
                >
                  <Loader2 v-if="v.downloading" class="h-3.5 w-3.5 animate-spin" />
                  <Download v-else class="h-3.5 w-3.5" />
                  <span>{{ v.downloading ? `${v.progress}%` : 'Tải giọng' }}</span>
                </button>
              </div>
            </div>

            <!-- Live Download Progress Bar -->
            <div v-if="v.downloading" class="mt-3 space-y-1.5">
              <div class="flex items-center justify-between text-[11px] text-zinc-400">
                <span>{{ v.stage || 'Đang tải...' }}</span>
                <span class="tabular-nums">{{ v.progress }}%</span>
              </div>
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-white/10">
                <div
                  class="h-full rounded-full bg-emerald-500 transition-all duration-200"
                  :style="{ width: `${v.progress}%` }"
                />
              </div>
            </div>

            <p v-if="v.error" class="mt-2 text-[11.5px] text-red-400">
              Lỗi: {{ v.error }}
            </p>
          </div>
        </div>
      </div>
    </div>

    <!-- QR Sync Pairing Modal (PC -> Android) -->
    <div
      v-if="qrModalOpen && qrResult"
      class="fixed inset-0 z-[60] flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs"
      @click="closeQrModal"
    >
      <div
        class="w-full max-w-sm rounded-2xl border border-white/10 bg-[#232327] p-5 text-center text-[#e8e8ea] shadow-2xl"
        @click.stop
      >
        <div class="flex items-center justify-between">
          <h3 class="text-[14.5px] font-semibold">Ghép nối Android bằng mã QR</h3>
          <button class="rounded-md p-1 text-zinc-400 hover:text-white" @click="closeQrModal">
            <X class="h-4 w-4" />
          </button>
        </div>

        <p class="mt-1 text-[12px] text-zinc-400">
          Mở PhoenixReader trên Android → quét mã này để nhận cấu hình Cloud tự động.
        </p>

        <div class="mx-auto mt-4 inline-block rounded-2xl bg-white p-3 shadow-lg">
          <img :src="qrResult.pngDataUri" alt="PhoenixReader QR Sync" class="h-56 w-56" />
        </div>

        <p class="mt-2.5 text-[11.5px] tabular-nums text-amber-300">
          Tự động ẩn sau {{ qrSecondsLeft }}s để bảo vệ tài khoản
        </p>

        <label class="mt-3 flex cursor-pointer items-center justify-center gap-2 text-[12px] text-zinc-300">
          <input
            type="checkbox"
            :checked="qrIncludeToken"
            class="accent-blue-500"
            @change="toggleQrIncludeToken"
          />
          <span>Kèm Refresh Token (đăng nhập tức thì, không cần bấm lại Google)</span>
        </label>

        <div class="mt-3 flex items-start gap-2 rounded-xl bg-amber-500/10 p-2.5 text-left text-[11px] text-amber-200/90">
          <ShieldAlert class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-400" />
          <span>Mã QR được tạo hoàn toàn offline trên máy bạn. Không chia sẻ ảnh chụp mã QR này cho người khác.</span>
        </div>
      </div>
    </div>
  </div>
</template>
