<script setup lang="ts">
import { Columns2, Loader2, Square, ZoomIn, ZoomOut } from 'lucide-vue-next'
import * as pdfjsLib from 'pdfjs-dist'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

pdfjsLib.GlobalWorkerOptions.workerSrc = new URL(
  'pdfjs-dist/build/pdf.worker.min.mjs',
  import.meta.url,
).toString()

const props = defineProps<{
  bookHash: string
  page: number // 1-based page number
  twoCol: boolean
}>()

const emit = defineEmits<{
  loaded: [totalPages: number]
  updateTwoCol: [val: boolean]
}>()

const containerRef = ref<HTMLElement | null>(null)
const canvasLeftRef = ref<HTMLCanvasElement | null>(null)
const canvasRightRef = ref<HTMLCanvasElement | null>(null)

const loading = ref(true)
const errorMsg = ref('')
const zoom = ref(1.0)
const totalPages = ref(1)
const showSecondPage = ref(false)

let pdfDoc: pdfjsLib.PDFDocumentProxy | null = null
let loadingTask: pdfjsLib.PDFDocumentLoadingTask | null = null
let renderSeq = 0

async function renderPageToCanvas(pageNum: number, canvas: HTMLCanvasElement, seq: number) {
  if (!pdfDoc || pageNum < 1 || pageNum > pdfDoc.numPages) return
  const pdfPage = await pdfDoc.getPage(pageNum)
  if (seq !== renderSeq) return

  const baseViewport = pdfPage.getViewport({ scale: 1 })
  const containerW = containerRef.value?.clientWidth || 900
  const containerH = containerRef.value?.clientHeight || 700
  const availW = props.twoCol ? Math.max(260, (containerW - 84) / 2) : Math.max(300, containerW - 64)
  const availH = Math.max(300, containerH - 48)

  const fitScale = Math.min(availW / baseViewport.width, availH / baseViewport.height)
  const cssScale = Math.max(0.4, fitScale * zoom.value)
  const dpr = Math.min(window.devicePixelRatio || 1, 2)

  const viewport = pdfPage.getViewport({ scale: cssScale * dpr })
  canvas.width = Math.floor(viewport.width)
  canvas.height = Math.floor(viewport.height)
  canvas.style.width = `${Math.floor(viewport.width / dpr)}px`
  canvas.style.height = `${Math.floor(viewport.height / dpr)}px`

  const ctx = canvas.getContext('2d')
  if (!ctx) return
  await pdfPage.render({ canvasContext: ctx, viewport, canvas }).promise
}

async function renderCurrent() {
  if (!pdfDoc || !canvasLeftRef.value) return
  const seq = ++renderSeq
  const p1 = Math.min(pdfDoc.numPages, Math.max(1, props.page))
  showSecondPage.value = props.twoCol && p1 + 1 <= pdfDoc.numPages

  await renderPageToCanvas(p1, canvasLeftRef.value, seq)
  if (seq !== renderSeq) return
  if (showSecondPage.value && canvasRightRef.value) {
    await renderPageToCanvas(p1 + 1, canvasRightRef.value, seq)
  }
}

function stepZoom(delta: number) {
  zoom.value = Math.min(2.4, Math.max(0.5, Number((zoom.value + delta).toFixed(2))))
}

let resizeTimer: number | undefined
function handleResize() {
  if (resizeTimer) window.clearTimeout(resizeTimer)
  resizeTimer = window.setTimeout(() => {
    void renderCurrent()
  }, 140)
}

watch(
  () => [props.page, props.twoCol, zoom.value],
  () => {
    void renderCurrent()
  },
)

onMounted(async () => {
  window.addEventListener('resize', handleResize)
  try {
    loading.value = true
    errorMsg.value = ''
    loadingTask = pdfjsLib.getDocument({ url: `/book-file/${props.bookHash}` })
    pdfDoc = await loadingTask.promise
    totalPages.value = pdfDoc.numPages
    emit('loaded', pdfDoc.numPages)
    loading.value = false
    await renderCurrent()
  } catch (err) {
    errorMsg.value = `Không tải được PDF: ${String(err)}`
    loading.value = false
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleResize)
  if (loadingTask) {
    void loadingTask.destroy()
    loadingTask = null
  }
  pdfDoc = null
})
</script>

<template>
  <div ref="containerRef" class="relative flex h-full w-full flex-col items-center justify-center overflow-auto p-4">
    <div v-if="loading" class="flex items-center gap-2 text-[13px] opacity-70">
      <Loader2 class="h-4 w-4 animate-spin" />
      <span>Đang tải tài liệu PDF...</span>
    </div>

    <p v-else-if="errorMsg" class="text-[13px] text-rose-400">
      {{ errorMsg }}
    </p>

    <div v-show="!loading && !errorMsg" class="flex items-center justify-center gap-4">
      <canvas
        ref="canvasLeftRef"
        class="rounded-md bg-white shadow-[0_8px_28px_rgba(0,0,0,0.45)]"
      />
      <canvas
        v-show="showSecondPage"
        ref="canvasRightRef"
        class="rounded-md bg-white shadow-[0_8px_28px_rgba(0,0,0,0.45)]"
      />
    </div>

    <!-- Compact Floating PDF Zoom & Spread Controls -->
    <div
      v-if="!loading && !errorMsg"
      class="fixed bottom-11 left-1/2 z-20 flex -translate-x-1/2 items-center gap-1 rounded-xl border border-white/10 bg-[#232327]/90 px-2 py-1 text-[11.5px] text-zinc-200 shadow-xl backdrop-blur-md"
    >
      <button class="rounded-md p-1 hover:bg-white/10" title="Thu nhỏ" @click="stepZoom(-0.15)">
        <ZoomOut class="h-3.5 w-3.5" />
      </button>
      <button
        class="min-w-11 rounded-md px-1.5 py-0.5 text-center tabular-nums hover:bg-white/10"
        title="Đặt lại 100%"
        @click="zoom = 1.0"
      >
        {{ Math.round(zoom * 100) }}%
      </button>
      <button class="rounded-md p-1 hover:bg-white/10" title="Phóng to" @click="stepZoom(0.15)">
        <ZoomIn class="h-3.5 w-3.5" />
      </button>
      <div class="mx-1 h-3.5 w-px bg-white/15" />
      <button
        class="rounded-md p-1 transition"
        :class="twoCol ? 'bg-white/15 text-blue-400' : 'hover:bg-white/10'"
        :title="twoCol ? 'Chuyển sang 1 trang' : 'Xem 2 trang song song'"
        @click="emit('updateTwoCol', !twoCol)"
      >
        <Columns2 v-if="twoCol" class="h-3.5 w-3.5" />
        <Square v-else class="h-3.5 w-3.5" />
      </button>
    </div>
  </div>
</template>
