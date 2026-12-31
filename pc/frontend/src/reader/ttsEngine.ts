export interface ReadableSentence {
  index: number
  text: string
  startOffset: number
  endOffset: number
}

interface TextSeg {
  node: Text
  start: number
  end: number
}

function collectSegments(root: HTMLElement): { segments: TextSeg[]; fullText: string } {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  const segments: TextSeg[] = []
  let fullText = ''
  let node = walker.nextNode() as Text | null
  while (node) {
    const v = node.nodeValue ?? ''
    if (v.length > 0) {
      const start = fullText.length
      fullText += v
      segments.push({ node, start, end: fullText.length })
    }
    node = walker.nextNode() as Text | null
  }
  return { segments, fullText }
}

/**
 * Groups text from proseEl into natural paragraph/multi-sentence chunks (~450-700 chars)
 * so Edge Neural TTS produces smooth, continuous speech without choppy per-sentence pauses
 * or WebSocket rate-limiting.
 */
export function extractSentencesFromProse(proseEl: HTMLElement): ReadableSentence[] {
  const { fullText } = collectSegments(proseEl)
  if (!fullText.trim()) return []

  const rawUnits: { text: string; start: number; end: number }[] = []
  const sentenceRegex = /[^.!?\u2026;\n]+(?:[.!?\u2026;]+["”’)\]]*|\n+|$)/g
  let match: RegExpExecArray | null

  while ((match = sentenceRegex.exec(fullText)) !== null) {
    if (match[0].length === 0) break
    const raw = match[0]
    const trimmed = raw.trim()
    if (!trimmed || !/[\p{L}\p{N}]/u.test(trimmed)) continue
    const lead = raw.length - raw.trimStart().length
    const trail = raw.length - raw.trimEnd().length
    rawUnits.push({
      text: trimmed.replace(/\s+/g, ' '),
      start: match.index + lead,
      end: match.index + raw.length - trail,
    })
  }

  if (rawUnits.length === 0) return []

  // Merge short adjacent sentences into ~500-700 char smooth reading chunks
  const targetMax = 650
  const targetMin = 280
  const chunks: ReadableSentence[] = []

  let curStart = rawUnits[0].start
  let curEnd = rawUnits[0].end
  let curParts = [rawUnits[0].text]
  let curLen = rawUnits[0].text.length

  const flush = () => {
    if (curParts.length === 0) return
    chunks.push({
      index: chunks.length,
      text: curParts.join(' '),
      startOffset: curStart,
      endOffset: curEnd,
    })
    curParts = []
    curLen = 0
  }

  for (let i = 1; i < rawUnits.length; i++) {
    const u = rawUnits[i]
    const gapBetween = fullText.slice(curEnd, u.start)
    const isParagraphBreak = gapBetween.includes('\n')
    const wouldExceed = curLen + 1 + u.text.length > targetMax

    if (wouldExceed || (isParagraphBreak && curLen >= targetMin)) {
      flush()
      curStart = u.start
      curEnd = u.end
      curParts = [u.text]
      curLen = u.text.length
    } else {
      curParts.push(u.text)
      curEnd = u.end
      curLen += 1 + u.text.length
    }
  }
  flush()

  return chunks
}

/**
 * Removes any temporary TTS active-sentence wrappers without touching user <mark> highlights.
 */
export function clearTtsHighlight(proseEl: HTMLElement): void {
  const spans = proseEl.querySelectorAll('span.eb-tts-active')
  if (spans.length === 0) return
  spans.forEach((span) => {
    const parent = span.parentNode
    if (!parent) return
    while (span.firstChild) {
      parent.insertBefore(span.firstChild, span)
    }
    parent.removeChild(span)
  })
  proseEl.normalize()
}

/**
 * Highlights the currently spoken sentence range and returns its first DOM element for auto-scrolling/page-turning.
 */
export function highlightTtsSentence(
  proseEl: HTMLElement,
  startOffset: number,
  endOffset: number,
): HTMLElement | null {
  clearTtsHighlight(proseEl)
  const { segments } = collectSegments(proseEl)
  const intersecting = segments.filter((s) => s.end > startOffset && s.start < endOffset)
  if (intersecting.length === 0) return null

  let firstSpan: HTMLElement | null = null
  for (let i = intersecting.length - 1; i >= 0; i--) {
    const seg = intersecting[i]
    const sliceStart = Math.max(0, startOffset - seg.start)
    const sliceEnd = Math.min(seg.node.length, endOffset - seg.start)
    if (sliceEnd <= sliceStart) continue

    let targetNode = seg.node
    if (sliceEnd < targetNode.length) {
      targetNode.splitText(sliceEnd)
    }
    if (sliceStart > 0) {
      targetNode = targetNode.splitText(sliceStart)
    }
    const span = document.createElement('span')
    span.className = 'eb-tts-active'
    targetNode.parentNode?.insertBefore(span, targetNode)
    span.appendChild(targetNode)
    firstSpan = span
  }
  return firstSpan
}
