import type { Highlight, TextQuote } from '../types/models'

export interface SelectionAnchor {
  startOffset: number
  endOffset: number
  textQuote: TextQuote
  rect: DOMRect
}

interface TextSegment {
  node: Text
  start: number
  end: number
}

function collectTextSegments(root: HTMLElement): { segments: TextSegment[]; fullText: string } {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  const segments: TextSegment[] = []
  let fullText = ''
  let current = walker.nextNode() as Text | null
  while (current) {
    const val = current.nodeValue ?? ''
    if (val.length > 0) {
      const start = fullText.length
      fullText += val
      segments.push({ node: current, start, end: fullText.length })
    }
    current = walker.nextNode() as Text | null
  }
  return { segments, fullText }
}

function resolveDomOffset(
  segments: TextSegment[],
  container: Node,
  offset: number,
  root: HTMLElement,
): number {
  if (container.nodeType === Node.TEXT_NODE) {
    const seg = segments.find((s) => s.node === container)
    if (seg) return seg.start + Math.min(offset, seg.end - seg.start)
  }

  // Fallback for element-node selection boundaries using Range length from root start
  const preRange = document.createRange()
  preRange.selectNodeContents(root)
  try {
    preRange.setEnd(container, offset)
    return preRange.toString().length
  } catch {
    return -1
  }
}

/**
 * Extracts a W3C Text Quote + character offsets from the current browser Selection inside proseEl.
 */
export function extractSelectionAnchor(
  proseEl: HTMLElement,
  selection: Selection,
): SelectionAnchor | null {
  if (!selection || selection.isCollapsed || selection.rangeCount === 0) return null
  const range = selection.getRangeAt(0)
  if (!proseEl.contains(range.startContainer) || !proseEl.contains(range.endContainer)) {
    return null
  }

  const rawText = selection.toString()
  if (!rawText.trim()) return null

  const { segments, fullText } = collectTextSegments(proseEl)
  const startOffset = resolveDomOffset(segments, range.startContainer, range.startOffset, proseEl)
  const endOffset = resolveDomOffset(segments, range.endContainer, range.endOffset, proseEl)
  if (startOffset < 0 || endOffset <= startOffset) return null

  const exact = fullText.slice(startOffset, endOffset)
  if (!exact.trim()) return null

  const prefix = fullText.slice(Math.max(0, startOffset - 32), startOffset)
  const suffix = fullText.slice(endOffset, Math.min(fullText.length, endOffset + 32))

  // Prefer the first client rect if selection spans columns, else bounding rect
  const rects = range.getClientRects()
  const rect = rects.length > 0 ? rects[0] : range.getBoundingClientRect()
  if (rect.width === 0 && rect.height === 0) return null

  return {
    startOffset,
    endOffset,
    textQuote: { prefix, exact, suffix },
    rect,
  }
}

/**
 * Removes all injected <mark class="eb-hl"> wrappers while restoring clean normalized Text nodes.
 */
export function clearHighlightsFromDOM(proseEl: HTMLElement): void {
  const marks = proseEl.querySelectorAll('mark[data-highlight-id]')
  if (marks.length === 0) return
  marks.forEach((mark) => {
    const parent = mark.parentNode
    if (!parent) return
    while (mark.firstChild) {
      parent.insertBefore(mark.firstChild, mark)
    }
    parent.removeChild(mark)
  })
  proseEl.normalize()
}

function locateHighlightOffsets(
  fullText: string,
  hl: Highlight,
): { start: number; end: number } | null {
  const exact = hl.textQuote?.exact ?? ''
  if (!exact) return null

  // 1. Fast path: exact match at stored offsets
  if (
    hl.startOffset >= 0 &&
    hl.endOffset <= fullText.length &&
    fullText.slice(hl.startOffset, hl.endOffset) === exact
  ) {
    return { start: hl.startOffset, end: hl.endOffset }
  }

  // 2. Resilient W3C Text Quote search: score all occurrences by prefix/suffix + proximity
  let bestIdx = -1
  let bestScore = -1
  let searchFrom = 0
  const prefix = hl.textQuote?.prefix ?? ''
  const suffix = hl.textQuote?.suffix ?? ''

  while (searchFrom <= fullText.length - exact.length) {
    const idx = fullText.indexOf(exact, searchFrom)
    if (idx === -1) break
    let score = 0
    if (prefix) {
      const actualPre = fullText.slice(Math.max(0, idx - prefix.length), idx)
      if (actualPre === prefix) score += 100
      else if (actualPre.endsWith(prefix.slice(-12))) score += 50
    }
    if (suffix) {
      const actualSuf = fullText.slice(idx + exact.length, idx + exact.length + suffix.length)
      if (actualSuf === suffix) score += 100
      else if (actualSuf.startsWith(suffix.slice(0, 12))) score += 50
    }
    // Prefer closer to original startOffset on ties
    const distPenalty = Math.min(40, Math.abs(idx - hl.startOffset) / 50)
    score += 40 - distPenalty

    if (score > bestScore) {
      bestScore = score
      bestIdx = idx
    }
    searchFrom = idx + 1
  }

  if (bestIdx === -1) return null
  return { start: bestIdx, end: bestIdx + exact.length }
}

/**
 * Applies all highlights for the current chapter onto proseEl cleanly.
 */
export function applyHighlightsToDOM(proseEl: HTMLElement, highlights: Highlight[]): void {
  clearHighlightsFromDOM(proseEl)
  if (!highlights.length) return

  // Sort by startOffset ascending; apply in reverse order per highlight so earlier splits stay valid
  const resolved: { hl: Highlight; start: number; end: number }[] = []
  const initial = collectTextSegments(proseEl)
  for (const hl of highlights) {
    if (hl.deleted) continue
    const loc = locateHighlightOffsets(initial.fullText, hl)
    if (loc) resolved.push({ hl, start: loc.start, end: loc.end })
  }

  for (const item of resolved) {
    const { segments } = collectTextSegments(proseEl)
    // Wrap matching text segments from end to start so DOM mutations do not shift prior segments
    const intersecting = segments.filter((s) => s.end > item.start && s.start < item.end)
    for (let i = intersecting.length - 1; i >= 0; i--) {
      const seg = intersecting[i]
      const sliceStart = Math.max(0, item.start - seg.start)
      const sliceEnd = Math.min(seg.node.length, item.end - seg.start)
      if (sliceEnd <= sliceStart) continue

      let targetNode = seg.node
      if (sliceEnd < targetNode.length) {
        targetNode.splitText(sliceEnd)
      }
      if (sliceStart > 0) {
        targetNode = targetNode.splitText(sliceStart)
      }

      const mark = document.createElement('mark')
      const style = item.hl.style || 'highlight'
      const color = item.hl.color || 'yellow'
      mark.className = `eb-hl eb-hl-${style} eb-hl-${color}${item.hl.note ? ' eb-hl-has-note' : ''}`
      mark.dataset.highlightId = item.hl.id
      if (item.hl.note) {
        mark.title = `Ghi chú: ${item.hl.note}`
      }
      targetNode.parentNode?.insertBefore(mark, targetNode)
      mark.appendChild(targetNode)
    }
  }
}

/**
 * Finds the first <mark> element for a highlight ID so the reader can navigate to its column/page.
 */
export function findHighlightElement(proseEl: HTMLElement, highlightId: string): HTMLElement | null {
  return proseEl.querySelector(`mark[data-highlight-id="${CSS.escape(highlightId)}"]`)
}
