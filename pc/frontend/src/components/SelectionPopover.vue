<script setup lang="ts">
import {
  Check,
  Copy,
  Headphones,
  Highlighter,
  Languages,
  Loader2,
  Search,
  SquarePen,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { api } from '../api/bridge'
import type { HighlightColor, HighlightStyle, TranslateResult } from '../types/models'

const props = defineProps<{
  x: number
  y: number
  placement: 'above' | 'below'
  selectedText: string
  existingHighlightId: string | null
  activeStyle: HighlightStyle
  activeColor: HighlightColor
  initialNote: string
}>()

const emit = defineEmits<{
  copy: []
  applyHighlight: [payload: { style: HighlightStyle; color: HighlightColor; note?: string }]
  saveNote: [payload: { style: HighlightStyle; color: HighlightColor; note: string }]
  deleteHighlight: []
  searchInBook: [query: string]
  speakFromHere: [text: string]
  close: []
}>()

const currentStyle = ref<HighlightStyle>(props.activeStyle)
const currentColor = ref<HighlightColor>(props.activeColor)
const panel = ref<'none' | 'note' | 'translate'>('none')
const noteText = ref(props.initialNote)

// Translation state
const translateProvider = ref<'google' | 'microsoft'>('google')
const targetLang = ref('vi')
const translating = ref(false)
const translateError = ref('')
const translateResult = ref<TranslateResult | null>(null)
const copiedTranslation = ref(false)

watch(
  () => [props.existingHighlightId, props.activeStyle, props.activeColor, props.initialNote, props.selectedText],
  () => {
    currentStyle.value = props.activeStyle
    currentColor.value = props.activeColor
    noteText.value = props.initialNote
    panel.value = 'none'
    translateResult.value = null
    translateError.value = ''
  },
)

const colors: { id: HighlightColor; hex: string; label: string }[] = [
  { id: 'red', hex: '#f87171', label: 'Đỏ' },
  { id: 'yellow', hex: '#facc15', label: 'Vàng' },
  { id: 'green', hex: '#4ade80', label: 'Xanh lá' },
  { id: 'blue', hex: '#60a5fa', label: 'Xanh dương' },
  { id: 'purple', hex: '#c084fc', label: 'Tím' },
]

const targetLanguages = [
  { code: 'vi', label: 'Tiếng Việt' },
  { code: 'en', label: 'English' },
  { code: 'zh-CN', label: '中文' },
  { code: 'ja', label: '日本語' },
  { code: 'ko', label: '한국어' },
  { code: 'fr', label: 'Français' },
]

const popoverStyle = computed(() => {
  const tx = props.placement === 'above' ? 'translate(-50%, -100%)' : 'translate(-50%, 0)'
  return {
    left: `${props.x}px`,
    top: `${props.y}px`,
    transform: tx,
  }
})

function pickStyle(style: HighlightStyle) {
  currentStyle.value = style
  emit('applyHighlight', { style, color: currentColor.value, note: noteText.value })
}

function pickColor(color: HighlightColor) {
  currentColor.value = color
  emit('applyHighlight', { style: currentStyle.value, color, note: noteText.value })
}

function quickHighlight() {
  emit('applyHighlight', { style: currentStyle.value, color: currentColor.value, note: noteText.value })
}

function toggleNotePanel() {
  panel.value = panel.value === 'note' ? 'none' : 'note'
}

function submitNote() {
  emit('saveNote', {
    style: currentStyle.value,
    color: currentColor.value,
    note: noteText.value.trim(),
  })
  panel.value = 'none'
}

async function openTranslatePanel() {
  if (panel.value === 'translate') {
    panel.value = 'none'
    return
  }
  panel.value = 'translate'
  await runTranslate()
}

async function runTranslate() {
  if (!props.selectedText.trim()) return
  translating.value = true
  translateError.value = ''
  try {
    translateResult.value = await api.translate(
      props.selectedText,
      translateProvider.value,
      targetLang.value,
    )
  } catch (err) {
    translateError.value = String(err)
  } finally {
    translating.value = false
  }
}

async function switchProvider(p: 'google' | 'microsoft') {
  if (translateProvider.value === p && translateResult.value) return
  translateProvider.value = p
  await runTranslate()
}

async function copyTranslatedText() {
  if (!translateResult.value?.translatedText) return
  await navigator.clipboard.writeText(translateResult.value.translatedText)
  copiedTranslation.value = true
  window.setTimeout(() => {
    copiedTranslation.value = false
  }, 1500)
}
</script>

<template>
  <div
    class="fixed z-50 rounded-xl border border-white/12 bg-[#232327]/95 text-[#e8e8ea] shadow-[0_12px_36px_rgba(0,0,0,0.6)] backdrop-blur-md select-none"
    :style="popoverStyle"
    @mousedown.stop
    @click.stop
  >
    <!-- Row 1: Action Icons (matching Image 1) -->
    <div class="flex items-center justify-center gap-0.5 px-2 pt-1.5 pb-1">
      <button
        class="flex h-8 w-8 items-center justify-center rounded-lg text-zinc-200 transition hover:bg-white/12 hover:text-white"
        title="Sao chép (Copy)"
        @click="emit('copy')"
      >
        <Copy class="h-4 w-4" />
      </button>

      <button
        class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-white/12"
        :class="existingHighlightId ? 'bg-white/12 text-amber-300' : 'text-zinc-200 hover:text-white'"
        title="Đánh dấu (Highlight)"
        @click="quickHighlight"
      >
        <Highlighter class="h-4 w-4" />
      </button>

      <button
        class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-white/12"
        :class="panel === 'note' || initialNote ? 'bg-white/12 text-blue-400' : 'text-zinc-200 hover:text-white'"
        title="Ghi chú (Note)"
        @click="toggleNotePanel"
      >
        <SquarePen class="h-4 w-4" />
      </button>

      <button
        class="flex h-8 w-8 items-center justify-center rounded-lg text-zinc-200 transition hover:bg-white/12 hover:text-white"
        title="Tìm trong sách"
        @click="emit('searchInBook', selectedText)"
      >
        <Search class="h-4 w-4" />
      </button>

      <button
        class="flex h-8 w-8 items-center justify-center rounded-lg transition hover:bg-white/12"
        :class="panel === 'translate' ? 'bg-white/12 text-emerald-400' : 'text-zinc-200 hover:text-white'"
        title="Dịch (Google & Microsoft Free)"
        @click="openTranslatePanel"
      >
        <Languages class="h-4 w-4" />
      </button>

      <button
        class="flex h-8 w-8 items-center justify-center rounded-lg text-zinc-200 transition hover:bg-white/12 hover:text-white"
        title="Đọc thành tiếng từ đây (TTS)"
        @click="emit('speakFromHere', selectedText)"
      >
        <Headphones class="h-4 w-4" />
      </button>

      <button
        v-if="existingHighlightId"
        class="ml-0.5 flex h-8 w-8 items-center justify-center rounded-lg text-rose-400 transition hover:bg-rose-500/20"
        title="Xóa highlight"
        @click="emit('deleteHighlight')"
      >
        <Trash2 class="h-4 w-4" />
      </button>
    </div>

    <!-- Row 2: 3 Highlight Styles + 5 Color Circles (matching Image 1) -->
    <div class="flex items-center justify-center gap-1.5 border-t border-white/[0.08] px-2.5 py-1.5">
      <!-- Style 1: Filled Highlight -->
      <button
        class="flex h-6.5 w-6.5 items-center justify-center rounded-md text-[12px] font-bold transition"
        :class="
          currentStyle === 'highlight'
            ? 'ring-1.5 ring-white/80 text-zinc-950'
            : 'opacity-75 hover:opacity-100 text-zinc-950'
        "
        :style="{ backgroundColor: colors.find((c) => c.id === currentColor)?.hex || '#facc15' }"
        title="Tô nền"
        @click="pickStyle('highlight')"
      >
        A
      </button>

      <!-- Style 2: Solid Underline -->
      <button
        class="flex h-6.5 w-6.5 items-center justify-center rounded-md text-[12px] font-semibold transition hover:bg-white/10"
        :class="currentStyle === 'underline' ? 'bg-white/15 ring-1 ring-white/50' : 'opacity-75 hover:opacity-100'"
        title="Gạch chân"
        @click="pickStyle('underline')"
      >
        <span
          class="leading-none underline decoration-2 underline-offset-2"
          :style="{ textDecorationColor: colors.find((c) => c.id === currentColor)?.hex || '#4ade80' }"
        >
          A
        </span>
      </button>

      <!-- Style 3: Squiggly Underline -->
      <button
        class="flex h-6.5 w-6.5 items-center justify-center rounded-md text-[12px] font-semibold transition hover:bg-white/10"
        :class="currentStyle === 'squiggly' ? 'bg-white/15 ring-1 ring-white/50' : 'opacity-75 hover:opacity-100'"
        title="Gạch sóng"
        @click="pickStyle('squiggly')"
      >
        <span
          class="leading-none underline decoration-wavy underline-offset-2"
          :style="{ textDecorationColor: colors.find((c) => c.id === currentColor)?.hex || '#60a5fa' }"
        >
          A
        </span>
      </button>

      <div class="mx-1 h-4 w-px bg-white/12" />

      <!-- 5 Colors -->
      <button
        v-for="c in colors"
        :key="c.id"
        class="flex h-5 w-5 items-center justify-center rounded-full transition-transform hover:scale-110"
        :style="{ backgroundColor: c.hex }"
        :class="currentColor === c.id ? 'ring-2 ring-white ring-offset-1 ring-offset-[#232327]' : ''"
        :title="c.label"
        @click="pickColor(c.id)"
      >
        <Check v-if="currentColor === c.id" class="h-3 w-3 stroke-[3] text-zinc-950" />
      </button>
    </div>

    <!-- Expandable Panel A: Note Editor -->
    <div v-if="panel === 'note'" class="w-80 border-t border-white/10 p-3">
      <div class="mb-1.5 flex items-center justify-between text-[11.5px] text-zinc-400">
        <span>Ghi chú cho đoạn đã chọn</span>
        <button class="hover:text-white" @click="panel = 'none'">
          <X class="h-3.5 w-3.5" />
        </button>
      </div>
      <textarea
        v-model="noteText"
        rows="3"
        placeholder="Nhập ghi chú của bạn..."
        class="w-full resize-none rounded-lg bg-[#1a1a1d] p-2.5 text-[12.5px] leading-relaxed text-zinc-100 placeholder-zinc-500 outline-none ring-1 ring-white/10 focus:ring-blue-500/60 select-text"
        @keydown.ctrl.enter="submitNote"
      />
      <div class="mt-2 flex items-center justify-between">
        <span class="text-[10.5px] text-zinc-500">Ctrl+Enter để lưu</span>
        <div class="flex gap-1.5">
          <button
            class="rounded-lg bg-white/8 px-2.5 py-1 text-[12px] text-zinc-300 hover:bg-white/14"
            @click="panel = 'none'"
          >
            Hủy
          </button>
          <button
            class="rounded-lg bg-blue-600 px-3 py-1 text-[12px] font-medium text-white hover:bg-blue-500"
            @click="submitNote"
          >
            Lưu ghi chú
          </button>
        </div>
      </div>
    </div>

    <!-- Expandable Panel B: Free Translate (Google + Microsoft) -->
    <div v-if="panel === 'translate'" class="w-88 border-t border-white/10 p-3">
      <div class="flex items-center justify-between gap-2">
        <!-- Provider Switcher -->
        <div class="flex items-center rounded-lg bg-black/30 p-0.5 text-[11.5px]">
          <button
            class="rounded-md px-2.5 py-1 font-medium transition"
            :class="
              translateProvider === 'google'
                ? 'bg-white/15 text-white'
                : 'text-zinc-400 hover:text-zinc-200'
            "
            @click="switchProvider('google')"
          >
            Google
          </button>
          <button
            class="rounded-md px-2.5 py-1 font-medium transition"
            :class="
              translateProvider === 'microsoft'
                ? 'bg-white/15 text-white'
                : 'text-zinc-400 hover:text-zinc-200'
            "
            @click="switchProvider('microsoft')"
          >
            Microsoft
          </button>
        </div>

        <!-- Target Language Selector -->
        <div class="flex items-center gap-1.5">
          <select
            v-model="targetLang"
            class="rounded-lg bg-[#1a1a1d] px-2 py-1 text-[11.5px] text-zinc-200 outline-none ring-1 ring-white/10"
            @change="runTranslate"
          >
            <option v-for="lang in targetLanguages" :key="lang.code" :value="lang.code">
              {{ lang.label }}
            </option>
          </select>
          <button class="rounded p-1 text-zinc-400 hover:text-white" @click="panel = 'none'">
            <X class="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <!-- Translation Output -->
      <div class="mt-2.5 max-h-44 overflow-y-auto rounded-lg bg-[#1a1a1d] p-2.5 text-[13px] leading-relaxed select-text">
        <div v-if="translating" class="flex items-center gap-2 py-2 text-[12px] text-zinc-400">
          <Loader2 class="h-4 w-4 animate-spin" />
          <span>Đang dịch bằng {{ translateProvider === 'google' ? 'Google' : 'Microsoft' }}...</span>
        </div>

        <p v-else-if="translateError" class="text-[12px] text-rose-400">
          {{ translateError }}
        </p>

        <template v-else-if="translateResult">
          <p class="whitespace-pre-wrap text-zinc-100">{{ translateResult.translatedText }}</p>
          <div class="mt-2 flex items-center justify-between border-t border-white/[0.06] pt-1.5 text-[10.5px] text-zinc-500">
            <span>
              {{ translateResult.providerUsed === 'google' ? 'Google Translate' : 'Microsoft Translate' }}
              <span v-if="translateResult.detectedLang"> · từ {{ translateResult.detectedLang }}</span>
              <span v-if="translateResult.fallback" class="text-amber-400"> (dự phòng)</span>
            </span>
            <button
              class="flex items-center gap-1 rounded px-1.5 py-0.5 text-zinc-300 hover:bg-white/10"
              @click="copyTranslatedText"
            >
              <Check v-if="copiedTranslation" class="h-3 w-3 text-emerald-400" />
              <Copy v-else class="h-3 w-3" />
              <span>{{ copiedTranslation ? 'Đã chép' : 'Chép' }}</span>
            </button>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>
