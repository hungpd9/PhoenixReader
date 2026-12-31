<script setup lang="ts">
import { Check, CloudDownload, FolderPlus, Info, MoreHorizontal, Trash2 } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import type { Book } from '../types/models'

const props = defineProps<{
  book: Book
  view: 'grid' | 'list'
  selectMode: boolean
  selected: boolean
}>()

const emit = defineEmits<{
  open: [book: Book]
  toggleSelect: [hash: string]
  openDetails: [book: Book]
  assignCollection: [book: Book]
  deleteBook: [book: Book]
}>()

const menuOpen = ref(false)

const progressText = computed(() => {
  const pct = props.book.progressPercent
  if (pct <= 0 && props.book.lastReadAt <= 0) return ''
  if (pct > 0 && pct < 1) return `${pct.toFixed(1)}%`
  return `${Math.round(pct)}%`
})

const formattedSize = computed(() => {
  const bytes = props.book.fileSize
  if (!bytes) return ''
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
})

const formattedDate = computed(() => {
  const ts = props.book.lastReadAt || props.book.addedAt
  if (!ts) return ''
  return new Date(ts).toLocaleDateString('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric' })
})

// Deterministic subtle cover gradient when book has no embedded cover
const fallbackGradient = computed(() => {
  const palettes = [
    'from-[#2c3440] to-[#1a1f28]',
    'from-[#352b3f] to-[#1d1824]',
    'from-[#243835] to-[#152220]',
    'from-[#3d3126] to-[#211a14]',
    'from-[#2a3347] to-[#171c28]',
  ]
  const idx = parseInt(props.book.hash.slice(0, 2), 16) % palettes.length
  return palettes[idx]
})

function handleClick() {
  if (props.selectMode) {
    emit('toggleSelect', props.book.hash)
  } else {
    emit('open', props.book)
  }
}

function toggleMenu(e: MouseEvent) {
  e.stopPropagation()
  menuOpen.value = !menuOpen.value
}
</script>

<template>
  <!-- GRID CARD -->
  <div
    v-if="view === 'grid'"
    class="group relative flex flex-col cursor-pointer"
    @click="handleClick"
    @contextmenu.prevent="emit('openDetails', book)"
    @mouseleave="menuOpen = false"
  >
    <div
      class="relative aspect-[2/3] w-full overflow-hidden rounded-lg bg-[#252529] shadow-[0_6px_18px_rgba(0,0,0,0.38)] ring-1 transition-all duration-150 group-hover:-translate-y-0.5 group-hover:shadow-[0_10px_24px_rgba(0,0,0,0.5)]"
      :class="selected ? 'ring-2 ring-blue-500' : 'ring-white/[0.08]'"
    >
      <img
        v-if="book.hasCover && book.coverUrl"
        :src="book.coverUrl"
        :alt="book.title"
        loading="lazy"
        class="h-full w-full object-cover"
      />
      <div
        v-else
        class="flex h-full w-full flex-col justify-between bg-gradient-to-br p-3"
        :class="fallbackGradient"
      >
        <span class="text-[10px] font-medium tracking-wider uppercase text-white/45">{{ book.format || 'EPUB' }}</span>
        <div>
          <p class="line-clamp-4 text-[13px] font-semibold leading-snug text-white/90">
            {{ book.title }}
          </p>
          <p class="mt-1.5 line-clamp-1 text-[11px] text-white/55">
            {{ book.author }}
          </p>
        </div>
      </div>

      <!-- Selection overlay checkbox -->
      <div
        v-if="selectMode"
        class="absolute top-2 left-2 flex h-5 w-5 items-center justify-center rounded-md border transition-colors"
        :class="
          selected
            ? 'border-blue-500 bg-blue-500 text-white'
            : 'border-white/50 bg-black/50 text-transparent'
        "
      >
        <Check class="h-3.5 w-3.5" />
      </div>

      <!-- Hover quick menu button -->
      <button
        v-if="!selectMode"
        class="absolute top-1.5 right-1.5 flex h-6 w-6 items-center justify-center rounded-md bg-black/65 text-white/80 opacity-0 backdrop-blur-sm transition-opacity hover:bg-black/85 hover:text-white group-hover:opacity-100"
        title="Tùy chọn"
        @click="toggleMenu"
      >
        <MoreHorizontal class="h-3.5 w-3.5" />
      </button>

      <!-- Context dropdown -->
      <div
        v-if="menuOpen"
        class="absolute top-8 right-1.5 z-30 w-44 rounded-lg border border-white/10 bg-[#28282c]/95 p-1 shadow-xl backdrop-blur-md"
        @click.stop
      >
        <button
          class="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-[12px] text-[#e5e5e7] hover:bg-white/10"
          @click="menuOpen = false; emit('openDetails', book)"
        >
          <Info class="h-3.5 w-3.5 text-zinc-400" />
          <span>Chi tiết & Sửa</span>
        </button>
        <button
          class="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-[12px] text-[#e5e5e7] hover:bg-white/10"
          @click="menuOpen = false; emit('assignCollection', book)"
        >
          <FolderPlus class="h-3.5 w-3.5 text-zinc-400" />
          <span>Gắn vào kệ sách</span>
        </button>
        <button
          class="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-[12px] text-red-400 hover:bg-red-500/15"
          @click="menuOpen = false; emit('deleteBook', book)"
        >
          <Trash2 class="h-3.5 w-3.5" />
          <span>Xóa khỏi thư viện</span>
        </button>
      </div>
    </div>

    <!-- Title & progress row (matching Readest style) -->
    <p
      class="mt-2 truncate text-[12.5px] font-medium leading-tight text-[#e6e6e8]"
      :title="book.title"
    >
      {{ book.title }}
    </p>
    <div class="mt-0.5 flex h-4 items-center justify-between text-[11px] text-[#8e8e96]">
      <span>{{ progressText }}</span>
      <CloudDownload
        v-if="!book.hasLocalFile"
        class="h-3.5 w-3.5 text-[#8e8e96]"
        title="Sách trên Cloud — bấm để tải về"
      />
    </div>
  </div>

  <!-- LIST ROW -->
  <div
    v-else
    class="group flex items-center gap-3.5 rounded-xl px-3 py-2 transition-colors hover:bg-white/[0.05] cursor-pointer"
    :class="selected ? 'bg-blue-500/15 ring-1 ring-blue-500/40' : ''"
    @click="handleClick"
    @contextmenu.prevent="emit('openDetails', book)"
  >
    <div
      v-if="selectMode"
      class="flex h-5 w-5 shrink-0 items-center justify-center rounded-md border transition-colors"
      :class="
        selected
          ? 'border-blue-500 bg-blue-500 text-white'
          : 'border-white/30 bg-transparent text-transparent'
      "
    >
      <Check class="h-3.5 w-3.5" />
    </div>

    <div class="h-12 w-8 shrink-0 overflow-hidden rounded bg-[#252529] ring-1 ring-white/10">
      <img
        v-if="book.hasCover && book.coverUrl"
        :src="book.coverUrl"
        :alt="book.title"
        loading="lazy"
        class="h-full w-full object-cover"
      />
      <div
        v-else
        class="flex h-full w-full items-center justify-center bg-gradient-to-br text-[9px] font-semibold uppercase text-white/60"
        :class="fallbackGradient"
      >
        {{ book.format || 'EPUB' }}
      </div>
    </div>

    <div class="min-w-0 flex-1">
      <p class="truncate text-[13.5px] font-medium text-[#e8e8ea]">{{ book.title }}</p>
      <p class="truncate text-[12px] text-[#8e8e96]">
        {{ book.author }}
        <span v-if="book.chapterCount" class="mx-1.5 opacity-40">·</span>
        <span v-if="book.chapterCount">{{ book.chapterCount }} chương</span>
      </p>
    </div>

    <div class="hidden w-28 items-center gap-2 sm:flex">
      <div class="h-1.5 flex-1 overflow-hidden rounded-full bg-white/10">
        <div
          class="h-full rounded-full bg-blue-400/80 transition-all"
          :style="{ width: `${Math.min(100, Math.round(book.progressPercent))}%` }"
        />
      </div>
      <span class="w-10 text-right text-[11px] tabular-nums text-[#9898a0]">
        {{ book.progressPercent > 0 && book.progressPercent < 1 ? book.progressPercent.toFixed(1) : Math.round(book.progressPercent) }}%
      </span>
    </div>

    <div class="hidden w-20 text-right text-[11.5px] text-[#7c7c85] md:block">
      {{ formattedSize }}
    </div>

    <div class="hidden w-24 text-right text-[11.5px] text-[#7c7c85] lg:block">
      {{ formattedDate }}
    </div>

    <div class="flex items-center gap-1 opacity-0 transition-opacity group-hover:opacity-100" @click.stop>
      <button
        class="rounded-md p-1.5 text-zinc-400 hover:bg-white/10 hover:text-white"
        title="Chi tiết & Sửa thông tin"
        @click="emit('openDetails', book)"
      >
        <Info class="h-3.5 w-3.5" />
      </button>
      <button
        class="rounded-md p-1.5 text-zinc-400 hover:bg-white/10 hover:text-white"
        title="Gắn vào kệ sách"
        @click="emit('assignCollection', book)"
      >
        <FolderPlus class="h-3.5 w-3.5" />
      </button>
      <button
        class="rounded-md p-1.5 text-zinc-400 hover:bg-red-500/15 hover:text-red-400"
        title="Xóa"
        @click="emit('deleteBook', book)"
      >
        <Trash2 class="h-3.5 w-3.5" />
      </button>
    </div>
  </div>
</template>
