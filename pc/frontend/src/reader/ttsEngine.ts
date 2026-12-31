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
 * Extracts natural sentences from proseEl with exact DOM character offsets.
 * Long sentences (>260 chars) are split softly on commas/spaces for low-latency TTS synthesis.
 */
export function extractSentencesFromProse(proseEl: HTMLElement): ReadableSentence[] {
  const { fullText } = collectSegments(proseEl)
  if (!fullText.trim()) return []

  const sentences: ReadableSentence[] = []
  const sentenceRegex = /[^.!?\u2026;\n]+(?:[.!?\u2026;]+["”’)\]]*|\n+|$)/g
  let match: RegExpExecArray | null

  const pushChunk = (start: number, end: number) => {
    const raw = fullText.slice(start, end)
    const trimmed = raw.trim()
    if (!trimmed || !/[\p{L}\p{N}]/u.test(trimmed)) return

    const leadSpaces = raw.length - raw.trimStart().length
    const trailSpaces = raw.length - raw.trimEnd().length
    const adjStart = start + leadSpaces
    const adjEnd = end - trailSpaces

    if (trimmed.length <= 260) {
      sentences.push({
        index: sentences.length,
        text: trimmed.replace(/\s+/g, ' '),
        startOffset: adjStart,
        endOffset: adjEnd,
      })
      return
    }

    // Split overly long run-on sentences at comma or space near ~220 chars
    let cursor = adjStart
    while (cursor < adjEnd) {
      if (adjEnd - cursor <= 260) {
        const sub = fullText.slice(cursor, adjEnd).trim()
        if (sub) {
          sentences.push({
            index: sentences.length,
            text: sub.replace(/\s+/g, ' '),
            startOffset: cursor,
            endOffset: adjEnd,
          })
        }
        break
      }
      const windowEnd = cursor + 240
      let splitAt = fullText.lastIndexOf(',', windowEnd)
      if (splitAt <= cursor + 80) {
        splitAt = fullText.lastIndexOf(' ', windowEnd)
      }
      if (splitAt <= cursor + 40) {
        splitAt = windowEnd
      } else {
        splitAt += 1
      }
      const sub = fullText.slice(cursor, splitAt).trim()
      if (sub) {
        sentences.push({
          index: sentences.length,
          text: sub.replace(/\s+/g, ' '),
          startOffset: cursor,
          endOffset: splitAt,
        })
      }
      cursor = splitAt
      while (cursor < adjEnd && /\s/.test(fullText[cursor])) cursor++
    }
  }

  while ((match = sentenceRegex.exec(fullText)) !== null) {
    if (match[0].length === 0) break
    pushChunk(match.index, match.index + match[0].length)
  }

  return sentences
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
