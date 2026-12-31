<script setup lang="ts">
import { BookOpen, Loader2 } from 'lucide-vue-next'
import { onMounted } from 'vue'
import { windowControls } from './api/bridge'
import { useAppStore } from './stores/appStore'
import LibraryView from './views/LibraryView.vue'
import ReaderView from './views/ReaderView.vue'

const store = useAppStore()

onMounted(async () => {
  windowControls.onFileDrop((paths) => {
    void store.importBookPaths(paths)
  })
  await store.init()
})
</script>

<template>
  <div class="relative h-full w-full overflow-hidden bg-[#1c1c1e]">
    <LibraryView v-if="store.mode === 'library'" />
    <ReaderView v-else-if="store.activeBook" />

    <!-- Sleek Book Opening Loading Overlay -->
    <Transition name="overlay-fade">
      <div
        v-if="store.loadingBook"
        class="fixed inset-0 z-[70] flex items-center justify-center bg-[#141416]/75 backdrop-blur-md select-none"
      >
        <div class="flex w-72 flex-col items-center rounded-2xl border border-white/10 bg-[#232327]/95 px-6 py-6 text-center shadow-2xl">
          <div class="relative h-24 w-16 overflow-hidden rounded-lg bg-[#1a1a1d] shadow-lg ring-1 ring-white/10">
            <img
              v-if="store.loadingBookPreview?.coverUrl"
              :src="store.loadingBookPreview.coverUrl"
              :alt="store.loadingBookPreview.title"
              class="h-full w-full object-cover opacity-90"
            />
            <div v-else class="flex h-full w-full items-center justify-center text-zinc-500">
              <BookOpen class="h-6 w-6" />
            </div>
            <div class="absolute inset-0 flex items-center justify-center bg-black/35">
              <Loader2 class="h-6 w-6 animate-spin text-blue-400" />
            </div>
          </div>

          <p class="mt-4 line-clamp-2 text-[13.5px] font-semibold text-white">
            {{ store.loadingBookPreview?.title || 'Đang mở sách...' }}
          </p>
          <p v-if="store.loadingBookPreview?.author" class="mt-0.5 truncate max-w-full text-[11.5px] text-zinc-400">
            {{ store.loadingBookPreview.author }}
          </p>

          <div class="mt-4 h-1 w-full overflow-hidden rounded-full bg-white/10">
            <div class="loading-bar h-full w-1/2 rounded-full bg-blue-400" />
          </div>
          <span class="mt-2 text-[11px] text-zinc-400">Đang chuẩn bị trang đọc...</span>
        </div>
      </div>
    </Transition>

    <!-- Subtle Toast Notification -->
    <Transition name="fade">
      <div
        v-if="store.toastMessage"
        class="pointer-events-none fixed bottom-5 left-1/2 z-50 -translate-x-1/2 rounded-xl border border-white/10 bg-[#27272c]/95 px-4 py-2 text-[12.5px] font-medium text-white shadow-2xl backdrop-blur-md"
      >
        {{ store.toastMessage }}
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translate(-50%, 6px);
}

.overlay-fade-enter-active,
.overlay-fade-leave-active {
  transition: opacity 0.16s ease;
}
.overlay-fade-enter-from,
.overlay-fade-leave-to {
  opacity: 0;
}

.loading-bar {
  animation: indeterminate-slide 1.1s ease-in-out infinite;
}
@keyframes indeterminate-slide {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(220%); }
}
</style>
