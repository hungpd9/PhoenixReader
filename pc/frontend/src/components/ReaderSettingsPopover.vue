<script setup lang="ts">
import { Columns2, Minus, Plus, Rows3, Square, X } from 'lucide-vue-next'
import type {
  ReaderFontFamily,
  ReaderLayoutMode,
  ReaderSettings,
  ReadingTheme,
} from '../types/models'

const props = defineProps<{
  settings: ReaderSettings
}>()

const emit = defineEmits<{
  update: [patch: Partial<ReaderSettings>]
  close: []
}>()

const themes: { id: ReadingTheme; label: string; bg: string; text: string }[] = [
  { id: 'dark', label: 'Tối', bg: '#1c1c1e', text: '#e5e5e7' },
  { id: 'oled', label: 'OLED', bg: '#000000', text: '#e4e4e7' },
  { id: 'sepia', label: 'Giấy', bg: '#f4ecd8', text: '#3b2f21' },
  { id: 'light', label: 'Sáng', bg: '#fafafa', text: '#1c1c1e' },
]

const fonts: { id: ReaderFontFamily; label: string }[] = [
  { id: 'inter', label: 'Inter' },
  { id: 'be-vietnam', label: 'Be Vietnam Pro' },
  { id: 'system', label: 'Hệ thống' },
]

const layouts: { id: ReaderLayoutMode; label: string }[] = [
  { id: 'two-col', label: '2 Cột' },
  { id: 'one-col', label: '1 Cột' },
  { id: 'scroll', label: 'Cuộn dọc' },
]

function stepFontSize(delta: number) {
  const next = Math.min(28, Math.max(14, props.settings.fontSize + delta))
  emit('update', { fontSize: next })
}

function stepLineHeight(delta: number) {
  const next = Math.min(2.2, Math.max(1.35, Number((props.settings.lineHeight + delta).toFixed(2))))
  emit('update', { lineHeight: next })
}
</script>

<template>
  <div
    class="w-76 rounded-2xl border p-4 shadow-2xl backdrop-blur-md select-none"
    style="background-color: var(--reader-sidebar); border-color: var(--reader-border); color: var(--reader-text)"
    @click.stop
  >
    <div class="flex items-center justify-between">
      <h3 class="text-[13px] font-semibold">Giao diện & Font chữ</h3>
      <button class="rounded-md p-1 opacity-65 hover:bg-white/10 hover:opacity-100" @click="emit('close')">
        <X class="h-3.5 w-3.5" />
      </button>
    </div>

    <!-- Theme selector -->
    <div class="mt-3">
      <p class="mb-1.5 text-[11px] font-medium opacity-60">Màu nền</p>
      <div class="grid grid-cols-4 gap-1.5">
        <button
          v-for="t in themes"
          :key="t.id"
          class="flex flex-col items-center rounded-lg border py-1.5 text-[11.5px] font-medium transition"
          :style="{ backgroundColor: t.bg, color: t.text }"
          :class="settings.theme === t.id ? 'border-blue-500 ring-2 ring-blue-500/40' : 'border-white/15'"
          @click="emit('update', { theme: t.id })"
        >
          {{ t.label }}
        </button>
      </div>
    </div>

    <!-- Layout mode -->
    <div class="mt-3.5">
      <p class="mb-1.5 text-[11px] font-medium opacity-60">Bố cục trang</p>
      <div class="grid grid-cols-3 gap-1.5">
        <button
          v-for="l in layouts"
          :key="l.id"
          class="flex items-center justify-center gap-1.5 rounded-lg py-1.5 text-[12px] font-medium transition"
          :style="{ backgroundColor: settings.layoutMode === l.id ? 'rgba(59,130,246,0.22)' : 'var(--reader-surface)' }"
          :class="settings.layoutMode === l.id ? 'text-blue-400 ring-1 ring-blue-500/40' : 'opacity-80 hover:opacity-100'"
          @click="emit('update', { layoutMode: l.id })"
        >
          <Columns2 v-if="l.id === 'two-col'" class="h-3.5 w-3.5" />
          <Square v-else-if="l.id === 'one-col'" class="h-3.5 w-3.5" />
          <Rows3 v-else class="h-3.5 w-3.5" />
          <span>{{ l.label }}</span>
        </button>
      </div>
    </div>

    <!-- Font family -->
    <div class="mt-3.5">
      <p class="mb-1.5 text-[11px] font-medium opacity-60">Font chữ không chân</p>
      <div class="grid grid-cols-3 gap-1.5">
        <button
          v-for="f in fonts"
          :key="f.id"
          class="rounded-lg py-1.5 text-[11.5px] font-medium transition"
          :style="{ backgroundColor: settings.fontFamily === f.id ? 'rgba(59,130,246,0.22)' : 'var(--reader-surface)' }"
          :class="settings.fontFamily === f.id ? 'text-blue-400 ring-1 ring-blue-500/40' : 'opacity-80 hover:opacity-100'"
          @click="emit('update', { fontFamily: f.id })"
        >
          {{ f.label }}
        </button>
      </div>
    </div>

    <!-- Font size & Line height -->
    <div class="mt-3.5 space-y-2.5">
      <div class="flex items-center justify-between">
        <span class="text-[12px] opacity-75">Cỡ chữ</span>
        <div class="flex items-center gap-2">
          <button
            class="flex h-7 w-7 items-center justify-center rounded-lg hover:brightness-110"
            style="background-color: var(--reader-surface)"
            @click="stepFontSize(-1)"
          >
            <Minus class="h-3.5 w-3.5" />
          </button>
          <span class="w-10 text-center text-[12.5px] font-medium tabular-nums">
            {{ settings.fontSize }}px
          </span>
          <button
            class="flex h-7 w-7 items-center justify-center rounded-lg hover:brightness-110"
            style="background-color: var(--reader-surface)"
            @click="stepFontSize(1)"
          >
            <Plus class="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div class="flex items-center justify-between">
        <span class="text-[12px] opacity-75">Giãn dòng</span>
        <div class="flex items-center gap-2">
          <button
            class="flex h-7 w-7 items-center justify-center rounded-lg hover:brightness-110"
            style="background-color: var(--reader-surface)"
            @click="stepLineHeight(-0.08)"
          >
            <Minus class="h-3.5 w-3.5" />
          </button>
          <span class="w-10 text-center text-[12.5px] font-medium tabular-nums">
            {{ settings.lineHeight.toFixed(2) }}
          </span>
          <button
            class="flex h-7 w-7 items-center justify-center rounded-lg hover:brightness-110"
            style="background-color: var(--reader-surface)"
            @click="stepLineHeight(0.08)"
          >
            <Plus class="h-3.5 w-3.5" />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
