import { ViVut } from 'vivut'
import type { TTSVoice } from '../types/models'

export const VIVUT_VOICES: TTSVoice[] = [
  {
    id: 'vivut:mai-anh',
    name: 'Mai Anh (Nữ miền Bắc · ViVút AI)',
    language: 'vi',
    gender: 'Female',
    engine: 'vivut',
  },
  {
    id: 'vivut:duc-tri',
    name: 'Đức Trí (Nam miền Bắc · ViVút AI)',
    language: 'vi',
    gender: 'Male',
    engine: 'vivut',
  },
  {
    id: 'vivut:kim-thanh',
    name: 'Kim Thành (Nữ miền Nam · ViVút AI)',
    language: 'vi',
    gender: 'Female',
    engine: 'vivut',
  },
  {
    id: 'vivut:adam',
    name: 'Adam (Nam miền Nam · ViVút AI)',
    language: 'vi',
    gender: 'Male',
    engine: 'vivut',
  },
]

let vivutPromise: Promise<ViVut> | null = null

function getViVut(): Promise<ViVut> {
  if (!vivutPromise) {
    vivutPromise = ViVut.load({
      baseUrl: '/vivut/',
      worker: false,
    }).catch((err) => {
      vivutPromise = null
      throw err
    })
  }
  return vivutPromise
}

/**
 * Synthesizes Vietnamese speech 100% offline in WebView2 using ViVut 1.0 (WASM SIMD, 24 kHz)
 * and returns a WAV Blob ready for instant HTML5 Audio playback.
 */
export async function synthesizeViVutWavBlob(
  text: string,
  voiceId: string,
  rate: number,
): Promise<Blob> {
  const tts = await getViVut()
  const rawVoice = voiceId.replace(/^vivut:/, '') || 'mai-anh'
  const speed = Math.min(2.0, Math.max(0.5, rate || 1.0))
  const audio = await tts.speak(text, {
    voice: rawVoice,
    speed,
  })
  return audio.toWav('blob')
}
