<script setup lang="ts">
import {
  Headphones,
  Loader2,
  Pause,
  Play,
  SkipBack,
  SkipForward,
  X,
} from 'lucide-vue-next'
import type { TTSVoice } from '../types/models'

defineProps<{
  playing: boolean
  loading: boolean
  voices: TTSVoice[]
  selectedVoiceId: string
  rate: number
  currentIndex: number
  totalSentences: number
  activeEngine: 'vivut' | 'piper' | 'edge' | 'system'
}>()

const emit = defineEmits<{
  togglePlay: []
  prev: []
  next: []
  changeVoice: [voiceId: string]
  changeRate: [rate: number]
  close: []
}>()

const speeds = [0.8, 1.0, 1.15, 1.3, 1.5, 1.75, 2.0]
</script>

<template>
  <div
    class="fixed bottom-11 left-1/2 z-40 flex -translate-x-1/2 items-center gap-2 rounded-2xl border border-white/12 bg-[#232327]/95 px-3.5 py-2 text-[#e8e8ea] shadow-[0_14px_40px_rgba(0,0,0,0.6)] backdrop-blur-md select-none"
    @mousedown.stop
    @click.stop
  >
    <Headphones class="h-4 w-4 shrink-0 text-blue-400" />

    <!-- Playback controls -->
    <div class="flex items-center gap-0.5">
      <button
        class="flex h-7 w-7 items-center justify-center rounded-lg text-zinc-300 hover:bg-white/10 hover:text-white disabled:opacity-35"
        :disabled="currentIndex <= 0"
        title="Câu trước"
        @click="emit('prev')"
      >
        <SkipBack class="h-3.5 w-3.5" />
      </button>

      <button
        class="flex h-8 w-8 items-center justify-center rounded-xl bg-blue-600 text-white transition hover:bg-blue-500"
        :title="playing ? 'Tạm dừng' : 'Tiếp tục đọc'"
        @click="emit('togglePlay')"
      >
        <Loader2 v-if="loading" class="h-4 w-4 animate-spin" />
        <Pause v-else-if="playing" class="h-4 w-4" />
        <Play v-else class="h-4 w-4 translate-x-0.5" />
      </button>

      <button
        class="flex h-7 w-7 items-center justify-center rounded-lg text-zinc-300 hover:bg-white/10 hover:text-white disabled:opacity-35"
        :disabled="currentIndex >= totalSentences - 1"
        title="Câu tiếp theo"
        @click="emit('next')"
      >
        <SkipForward class="h-3.5 w-3.5" />
      </button>
    </div>

    <div class="h-4 w-px bg-white/12" />

    <!-- Voice Picker -->
    <select
      :value="selectedVoiceId"
      class="max-w-48 rounded-lg bg-[#1a1a1d] px-2 py-1 text-[11.5px] text-zinc-200 outline-none ring-1 ring-white/10"
      title="Chọn giọng đọc"
      @change="emit('changeVoice', ($event.target as HTMLSelectElement).value)"
    >
      <option v-for="v in voices" :key="v.id" :value="v.id">
        {{ v.name }}
      </option>
    </select>

    <!-- Speed Picker -->
    <select
      :value="rate"
      class="rounded-lg bg-[#1a1a1d] px-2 py-1 text-[11.5px] tabular-nums text-zinc-200 outline-none ring-1 ring-white/10"
      title="Tốc độ đọc"
      @change="emit('changeRate', Number(($event.target as HTMLSelectElement).value))"
    >
      <option v-for="s in speeds" :key="s" :value="s">
        {{ s }}x
      </option>
    </select>

    <!-- Progress & Engine Badge -->
    <div class="hidden items-center gap-1.5 text-[11px] text-zinc-400 sm:flex">
      <span class="tabular-nums">{{ Math.min(totalSentences, currentIndex + 1) }}/{{ totalSentences }}</span>
      <span
        class="rounded-full px-1.5 py-0.5 text-[10px]"
        :class="
          activeEngine === 'vivut'
            ? 'bg-amber-500/20 text-amber-300'
            : activeEngine === 'piper'
              ? 'bg-emerald-500/20 text-emerald-300'
              : activeEngine === 'edge'
                ? 'bg-blue-500/20 text-blue-300'
                : 'bg-white/10 text-zinc-300'
        "
      >
        {{
          activeEngine === 'vivut'
            ? 'ViVút AI'
            : activeEngine === 'piper'
              ? 'Offline AI'
              : activeEngine === 'edge'
                ? 'Neural'
                : 'Offline'
        }}
      </span>
    </div>

    <button
      class="ml-0.5 flex h-7 w-7 items-center justify-center rounded-lg text-zinc-400 hover:bg-white/10 hover:text-white"
      title="Đóng TTS"
      @click="emit('close')"
    >
      <X class="h-3.5 w-3.5" />
    </button>
  </div>
</template>
