<script setup lang="ts">
import { AlertTriangle, CloudOff, HardDrive, Trash2, X } from 'lucide-vue-next'
import { ref } from 'vue'
import type { DeleteBookOptions } from '../types/models'

const props = defineProps<{
  hashes: string[]
  bookTitle?: string
}>()

const emit = defineEmits<{
  confirm: [opts: DeleteBookOptions]
  close: []
}>()

const scope = ref<'local' | 'local_and_cloud'>('local')
const deleteReadData = ref(false)

function submit() {
  emit('confirm', {
    hashes: props.hashes,
    scope: scope.value,
    deleteReadData: deleteReadData.value,
  })
}
</script>

<template>
  <div
    class="fixed inset-0 z-[60] flex items-center justify-center bg-black/65 p-4 backdrop-blur-xs select-none"
    @click="emit('close')"
  >
    <div
      class="w-full max-w-md rounded-2xl border border-white/10 bg-[#232327] p-5 text-[#e8e8ea] shadow-2xl"
      @click.stop
    >
      <div class="flex items-start justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-rose-500/15 text-rose-400">
            <AlertTriangle class="h-4.5 w-4.5" />
          </div>
          <div>
            <h3 class="text-[14.5px] font-semibold">Xóa sách</h3>
            <p class="mt-0.5 text-[12px] text-zinc-400">
              {{
                hashes.length === 1 && bookTitle
                  ? bookTitle
                  : `Đã chọn ${hashes.length} cuốn sách`
              }}
            </p>
          </div>
        </div>
        <button class="rounded-md p-1 text-zinc-400 hover:bg-white/10 hover:text-white" @click="emit('close')">
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Scope: Local vs Local + Cloud -->
      <div class="mt-4 space-y-2">
        <p class="text-[11.5px] font-semibold uppercase tracking-wider text-zinc-500">
          Phạm vi xóa
        </p>

        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition"
          :class="
            scope === 'local'
              ? 'border-blue-500/60 bg-blue-500/10'
              : 'border-white/10 bg-white/[0.02] hover:bg-white/[0.05]'
          "
        >
          <input v-model="scope" type="radio" value="local" class="mt-0.5 accent-blue-500" />
          <div class="flex-1">
            <div class="flex items-center gap-1.5 text-[13px] font-medium">
              <HardDrive class="h-3.5 w-3.5 text-zinc-300" />
              <span>Chỉ xóa trên máy này (Local)</span>
            </div>
            <p class="mt-0.5 text-[11.5px] text-zinc-400">
              Xóa file sách khỏi bộ nhớ máy. Nếu đã đồng bộ Cloud, sách vẫn còn trên Drive/Box để tải lại sau.
            </p>
          </div>
        </label>

        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition"
          :class="
            scope === 'local_and_cloud'
              ? 'border-rose-500/60 bg-rose-500/10'
              : 'border-white/10 bg-white/[0.02] hover:bg-white/[0.05]'
          "
        >
          <input v-model="scope" type="radio" value="local_and_cloud" class="mt-0.5 accent-rose-500" />
          <div class="flex-1">
            <div class="flex items-center gap-1.5 text-[13px] font-medium text-rose-300">
              <CloudOff class="h-3.5 w-3.5" />
              <span>Xóa cả trên máy và trên Cloud</span>
            </div>
            <p class="mt-0.5 text-[11.5px] text-zinc-400">
              Xóa file trên máy và đưa lệnh xóa khỏi Google Drive / Box khi đồng bộ.
            </p>
          </div>
        </label>
      </div>

      <!-- Reading Data Option -->
      <div class="mt-4 space-y-2">
        <p class="text-[11.5px] font-semibold uppercase tracking-wider text-zinc-500">
          Dữ liệu đọc đi kèm
        </p>

        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition"
          :class="
            !deleteReadData
              ? 'border-blue-500/50 bg-blue-500/8'
              : 'border-white/10 bg-white/[0.02] hover:bg-white/[0.05]'
          "
        >
          <input
            type="radio"
            :checked="!deleteReadData"
            class="mt-0.5 accent-blue-500"
            @change="deleteReadData = false"
          />
          <div class="flex-1">
            <p class="text-[13px] font-medium">Chỉ xóa sách — giữ lại dữ liệu đọc</p>
            <p class="mt-0.5 text-[11.5px] text-zinc-400">
              Giữ lại ghi chú, highlights, bookmarks và tiến độ đọc (sẽ tự khôi phục nếu thêm lại cùng file sách).
            </p>
          </div>
        </label>

        <label
          class="flex cursor-pointer items-start gap-3 rounded-xl border p-3 transition"
          :class="
            deleteReadData
              ? 'border-rose-500/60 bg-rose-500/10'
              : 'border-white/10 bg-white/[0.02] hover:bg-white/[0.05]'
          "
        >
          <input
            type="radio"
            :checked="deleteReadData"
            class="mt-0.5 accent-rose-500"
            @change="deleteReadData = true"
          />
          <div class="flex-1">
            <p class="text-[13px] font-medium text-rose-300">Xóa luôn toàn bộ dữ liệu đọc</p>
            <p class="mt-0.5 text-[11.5px] text-zinc-400">
              Xóa sạch mọi highlights, notes, bookmarks và lịch sử vị trí của sách này.
            </p>
          </div>
        </label>
      </div>

      <!-- Footer Buttons -->
      <div class="mt-5 flex items-center justify-end gap-2">
        <button
          class="rounded-xl bg-white/8 px-4 py-2 text-[12.5px] font-medium text-zinc-200 hover:bg-white/14"
          @click="emit('close')"
        >
          Hủy
        </button>
        <button
          class="flex items-center gap-1.5 rounded-xl bg-rose-600 px-4 py-2 text-[12.5px] font-medium text-white hover:bg-rose-500"
          @click="submit"
        >
          <Trash2 class="h-3.5 w-3.5" />
          <span>Xác nhận xóa</span>
        </button>
      </div>
    </div>
  </div>
</template>
