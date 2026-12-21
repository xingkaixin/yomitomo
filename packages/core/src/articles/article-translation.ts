import type { ArticleTranslation } from '@yomitomo/shared';
import type { TextAnchor } from '@yomitomo/shared';
import { createTextAnchor, hashText, resolveTextAnchor } from '@yomitomo/shared';
import { offsetFromArticleStart, rangeFromOffsets } from '../reader/reader-dom';

export type BilingualTranslationSourceBlock = {
  id: string;
  order: number;
  text: string;
  textHash: string;
};

export type WebArticleTranslationBlock = BilingualTranslationSourceBlock;

export type ArticleBilingualTranslationRenderOptions = {
  retryLabel?: string;
  style?: string;
  successBlockIds?: ReadonlySet<string>;
};

const translatableBlockSelector = 'p, li, blockquote, h1, h2, h3, h4, h5, h6';
const codeBlockSelector = 'pre, code, kbd, samp';
export const bilingualTranslationSelector = '[data-reader-translation]';

export function extractWebArticleTranslationBlocks(
  articleDocument: Document,
  html: string,
): WebArticleTranslationBlock[] {
  const container = articleDocument.createElement('div');
  container.innerHTML = html;
  return extractBilingualTranslationBlocks(container);
}

export function extractBilingualTranslationBlocks(
  root: ParentNode,
): BilingualTranslationSourceBlock[] {
  return translationBlockEntries(root).map(({ block }) => block);
}

type BilingualTranslationSegment = ArticleTranslation['segments'][number];
type BilingualTranslationIndicatorStatus = BilingualTranslationSegment['status'] | 'success';

type RenderedSegmentState = {
  indicatorElement: HTMLElement | null;
  indicatorStatus: BilingualTranslationIndicatorStatus;
  retryLabel: string;
  segment: BilingualTranslationSegment;
  sourceElement: HTMLElement;
  sourceText: string;
  status: BilingualTranslationSegment['status'];
  style: string;
  translatedText: string;
  translationElement: HTMLElement | null;
};

type BilingualTranslationRootState = {
  blocksById: Map<string, HTMLElement>;
  renderedByBlockId: Map<string, RenderedSegmentState>;
};

const defaultRetryLabel = 'Retry translation';
const defaultTranslationStyle = 'dashedLine';
const bilingualTranslationRootCache = new WeakMap<ParentNode, BilingualTranslationRootState>();

export function invalidateBilingualTranslationCache(root: ParentNode) {
  bilingualTranslationRootCache.delete(root);
}

export function articleHtmlWithBilingualTranslation(
  articleDocument: Document,
  html: string,
  translation: ArticleTranslation | null,
  options: ArticleBilingualTranslationRenderOptions = {},
): string {
  if (!translation) return html;

  const container = articleDocument.createElement('div');
  container.innerHTML = html;
  const changed = patchBilingualTranslation(container, translation, options);
  return changed ? container.innerHTML : html;
}

export function applyBilingualTranslation(
  root: HTMLElement,
  translation: ArticleTranslation | null,
  options: ArticleBilingualTranslationRenderOptions = {},
) {
  const changed = patchBilingualTranslation(root, translation, options);
  if (!translation) return changed;
  const state = bilingualTranslationRootCache.get(root);
  return changed || Boolean(state && state.renderedByBlockId.size > 0);
}

export function patchBilingualTranslation(
  root: HTMLElement,
  translation: ArticleTranslation | null,
  options: ArticleBilingualTranslationRenderOptions = {},
) {
  if (!translation) return clearBilingualTranslation(root);

  const state = getOrCreateRootState(root);
  const articleDocument = root.ownerDocument;
  const style = options.style || defaultTranslationStyle;
  const retryLabel = options.retryLabel || defaultRetryLabel;
  const successBlockIds = options.successBlockIds;

  let changed = false;
  const previousRenderedCount = state.renderedByBlockId.size;
  let matchedPreviousRenderedCount = 0;

  for (const segment of translation.segments) {
    const blockId = segment.sourceBlockId;
    const prev = state.renderedByBlockId.get(blockId);
    if (prev) matchedPreviousRenderedCount += 1;

    const indicatorStatus: BilingualTranslationIndicatorStatus =
      segment.status === 'ready' && successBlockIds?.has(blockId) ? 'success' : segment.status;

    if (
      prev &&
      prev.segment === segment &&
      prev.style === style &&
      prev.indicatorStatus === indicatorStatus &&
      (indicatorStatus !== 'failed' || prev.retryLabel === retryLabel)
    ) {
      continue;
    }

    const sourceElement = prev?.sourceElement ?? state.blocksById.get(blockId);
    if (!sourceElement) continue;

    const translatedText = segment.translatedText?.trim() || '';
    const sourceText = segment.sourceText;

    if (
      prev &&
      prev.sourceElement === sourceElement &&
      prev.status === segment.status &&
      prev.translatedText === translatedText &&
      prev.style === style &&
      prev.indicatorStatus === indicatorStatus &&
      (indicatorStatus !== 'failed' || prev.retryLabel === retryLabel) &&
      (segment.status === 'failed' ||
        (segment.status === 'ready' && Boolean(translatedText)) ||
        prev.sourceText === sourceText) &&
      (!prev.translationElement || prev.translationElement.parentNode !== null) &&
      (!prev.indicatorElement || prev.indicatorElement.parentNode !== null)
    ) {
      prev.segment = segment;
      continue;
    }

    const needsIndicator = indicatorStatus !== 'ready';
    const needsTranslationElement = segment.status !== 'failed';
    if (!needsIndicator && !needsTranslationElement) {
      if (prev) {
        removeRenderedSegment(prev);
        state.renderedByBlockId.delete(blockId);
        changed = true;
      }
      continue;
    }

    if (sourceElement.getAttribute('data-reader-source-block-id') !== blockId) {
      sourceElement.setAttribute('data-reader-source-block-id', blockId);
      changed = true;
    }

    let nextIndicatorElement = prev?.indicatorElement ?? null;
    const indicatorChanged =
      !prev ||
      prev.indicatorStatus !== indicatorStatus ||
      (indicatorStatus === 'failed' && prev.retryLabel !== retryLabel) ||
      (needsIndicator &&
        (!nextIndicatorElement || nextIndicatorElement.parentNode !== sourceElement));
    if (indicatorChanged) {
      nextIndicatorElement?.remove();
      nextIndicatorElement = createTranslationIndicator(articleDocument, segment, {
        retryLabel,
        status: indicatorStatus,
      });
      if (nextIndicatorElement) sourceElement.append(nextIndicatorElement);
      changed = true;
    }

    let nextTranslationElement = prev?.translationElement ?? null;
    if (!needsTranslationElement) {
      if (nextTranslationElement) {
        nextTranslationElement.remove();
        nextTranslationElement = null;
        changed = true;
      }
    } else if (!nextTranslationElement || nextTranslationElement.parentNode === null) {
      nextTranslationElement = createTranslationElement(articleDocument, segment, style);
      if (nextTranslationElement) {
        sourceElement.insertAdjacentElement('afterend', nextTranslationElement);
        changed = true;
      }
    } else {
      const statusChanged = !prev || prev.status !== segment.status;
      const styleChanged = !prev || prev.style !== style;
      const contentChanged =
        statusChanged ||
        !prev ||
        prev.translatedText !== translatedText ||
        (!(segment.status === 'ready' && Boolean(translatedText)) &&
          prev.sourceText !== sourceText);

      if (statusChanged) {
        nextTranslationElement.className = `reader-bilingual-translation is-${segment.status}`;
        nextTranslationElement.setAttribute('data-reader-translation-status', segment.status);
        changed = true;
      }
      if (styleChanged) {
        nextTranslationElement.setAttribute('data-reader-translation-style', style);
        changed = true;
      }
      if (contentChanged) {
        if (segment.status === 'ready' && translatedText) {
          nextTranslationElement.textContent = translatedText;
        } else {
          nextTranslationElement.replaceChildren(
            createTranslationSkeleton(articleDocument, sourceText),
          );
        }
        changed = true;
      }
    }

    state.renderedByBlockId.set(blockId, {
      indicatorElement: nextIndicatorElement,
      indicatorStatus,
      retryLabel,
      segment,
      sourceElement,
      sourceText,
      status: segment.status,
      style,
      translatedText,
      translationElement: nextTranslationElement,
    });
  }

  if (matchedPreviousRenderedCount < previousRenderedCount) {
    const activeBlockIds = new Set<string>();
    for (const segment of translation.segments) {
      activeBlockIds.add(segment.sourceBlockId);
    }
    for (const [blockId, rendered] of state.renderedByBlockId.entries()) {
      if (activeBlockIds.has(blockId)) continue;
      removeRenderedSegment(rendered);
      state.renderedByBlockId.delete(blockId);
      changed = true;
    }
  }

  return changed;
}

export function patchBilingualTranslationBlockIndicator(
  root: HTMLElement,
  blockId: string,
  status: BilingualTranslationIndicatorStatus,
  options: { retryLabel?: string } = {},
) {
  const state = bilingualTranslationRootCache.get(root);
  if (!state) return false;
  const rendered = state.renderedByBlockId.get(blockId);
  if (!rendered || !root.contains(rendered.sourceElement)) return false;

  const retryLabel = options.retryLabel || rendered.retryLabel || defaultRetryLabel;
  if (
    rendered.indicatorStatus === status &&
    (status !== 'failed' || rendered.retryLabel === retryLabel) &&
    (status === 'ready' || rendered.indicatorElement?.parentNode === rendered.sourceElement)
  ) {
    return false;
  }

  rendered.indicatorElement?.remove();
  const nextIndicator = createTranslationIndicator(
    root.ownerDocument,
    { sourceBlockId: blockId },
    { retryLabel, status },
  );
  if (nextIndicator) rendered.sourceElement.append(nextIndicator);
  rendered.indicatorElement = nextIndicator;
  rendered.indicatorStatus = status;
  rendered.retryLabel = retryLabel;
  return true;
}

export function clearBilingualTranslation(root: ParentNode) {
  const state = bilingualTranslationRootCache.get(root);
  let removedTracked = false;
  if (state) {
    if (!isRootBlockIndexValid(root, state)) {
      bilingualTranslationRootCache.delete(root);
    } else if (state.renderedByBlockId.size > 0) {
      for (const rendered of state.renderedByBlockId.values()) {
        if (root.contains(rendered.sourceElement)) {
          removeRenderedSegment(rendered);
          removedTracked = true;
        }
      }
      state.renderedByBlockId.clear();
    }
  }

  const removedUntracked = clearUntrackedBilingualTranslationNodes(root);
  return removedTracked || removedUntracked;
}

function getOrCreateRootState(root: HTMLElement): BilingualTranslationRootState {
  const cached = bilingualTranslationRootCache.get(root);
  if (cached && isRootBlockIndexValid(root, cached)) {
    return cached;
  }

  clearUntrackedBilingualTranslationNodes(root);
  const blocksById = new Map<string, HTMLElement>();
  for (const { block, element } of translationBlockEntries(root)) {
    blocksById.set(block.id, element);
  }
  const state: BilingualTranslationRootState = {
    blocksById,
    renderedByBlockId: new Map(),
  };
  bilingualTranslationRootCache.set(root, state);
  return state;
}

function isRootBlockIndexValid(root: ParentNode, state: BilingualTranslationRootState) {
  if (state.blocksById.size === 0) {
    return root.firstElementChild === null;
  }
  for (const element of state.blocksById.values()) {
    return root.contains(element);
  }
  return true;
}

function removeRenderedSegment(rendered: RenderedSegmentState) {
  rendered.translationElement?.remove();
  rendered.indicatorElement?.remove();
  rendered.sourceElement.removeAttribute('data-reader-source-block-id');
}

function clearUntrackedBilingualTranslationNodes(root: ParentNode) {
  const translationElements = Array.from(
    root.querySelectorAll<HTMLElement>(bilingualTranslationSelector),
  );
  const indicators = Array.from(
    root.querySelectorAll<HTMLElement>('.reader-bilingual-translation-indicator'),
  );
  const sourceElements = Array.from(
    root.querySelectorAll<HTMLElement>('[data-reader-source-block-id]'),
  );
  translationElements.forEach((element) => element.remove());
  indicators.forEach((element) => element.remove());
  sourceElements.forEach((element) => element.removeAttribute('data-reader-source-block-id'));
  return translationElements.length > 0 || indicators.length > 0 || sourceElements.length > 0;
}

export function sourceTextContent(
  root: HTMLElement,
  ignoredSelector = bilingualTranslationSelector,
) {
  const clone = root.cloneNode(true);
  if (!(clone instanceof HTMLElement)) return root.textContent || '';
  clone.querySelectorAll(ignoredSelector).forEach((element) => element.remove());
  return clone.textContent || '';
}

export function translationElementForRange(range: Range) {
  const start = translationElementForNode(range.startContainer);
  const end = translationElementForNode(range.endContainer);
  return start && start === end ? start : null;
}

export function translationElementForAnchor(root: HTMLElement, anchor: TextAnchor) {
  if (!anchor.segmentId) return null;
  return Array.from(root.querySelectorAll<HTMLElement>(bilingualTranslationSelector)).find(
    (element) => element.getAttribute('data-reader-translation-block-id') === anchor.segmentId,
  );
}

export function rangeIntersectsBilingualTranslation(range: Range) {
  const nodes = [range.startContainer, range.endContainer];
  if (nodes.some((node) => Boolean(elementForNode(node)?.closest(bilingualTranslationSelector)))) {
    return true;
  }

  const articleDocument = range.commonAncestorContainer.ownerDocument;
  if (!articleDocument) return false;
  const container = articleDocument.createElement('div');
  container.append(range.cloneContents());
  return Boolean(container.querySelector(bilingualTranslationSelector));
}

function translationBlockEntries(root: ParentNode) {
  return Array.from(root.querySelectorAll<HTMLElement>(translatableBlockSelector))
    .filter(isTopLevelTranslationBlock)
    .flatMap((element, index) => {
      const text = normalizeTranslationBlockText(element.textContent || '');
      if (!shouldTranslateBlock(element, text)) return [];
      const textHash = hashText(text);
      return [
        {
          block: {
            id: `block_${index + 1}_${textHash.slice(0, 10)}`,
            order: index,
            text,
            textHash,
          },
          element,
        },
      ];
    });
}

export function createTranslationTextAnchor(range: Range, element: HTMLElement) {
  const blockId = element.getAttribute('data-reader-translation-block-id');
  if (!blockId) return null;

  const text = element.textContent || '';
  const start = offsetFromArticleStart(element, range.startContainer, range.startOffset);
  const end = offsetFromArticleStart(element, range.endContainer, range.endOffset);
  const anchor = createTextAnchor(text, start, end);
  if (!anchor.exact.trim()) return null;

  return { ...anchor, segmentId: blockId };
}

export function rangeForTranslationTextAnchor(root: HTMLElement, anchor: TextAnchor) {
  const element = translationElementForAnchor(root, anchor);
  if (!element) return null;

  const position = resolveTextAnchor(element.textContent || '', anchor);
  if (!position) return null;
  return rangeFromOffsets(element, position.start, position.end);
}

export function textForTranslationAnchor(root: HTMLElement, anchor: TextAnchor) {
  return translationElementForAnchor(root, anchor)?.textContent || '';
}

function isTopLevelTranslationBlock(element: HTMLElement) {
  return !element.parentElement?.closest(translatableBlockSelector);
}

function shouldTranslateBlock(element: HTMLElement, text: string) {
  if (!text) return false;
  if (element.matches(codeBlockSelector) || element.querySelector(codeBlockSelector)) return false;
  if (/^https?:\/\/\S+$/.test(text)) return false;
  if (element.tagName.toLowerCase().startsWith('h')) return text.length >= 2;
  return text.length >= 12 || /[\u3400-\u9fff]/.test(text);
}

function normalizeTranslationBlockText(value: string) {
  return value.replace(/\s+/g, ' ').trim();
}

function translationElementForNode(node: Node) {
  return elementForNode(node)?.closest<HTMLElement>(bilingualTranslationSelector) || null;
}

function elementForNode(node: Node) {
  return node.nodeType === 1 ? (node as Element) : node.parentElement;
}

function createTranslationElement(
  articleDocument: Document,
  segment: ArticleTranslation['segments'][number],
  style: string,
) {
  if (segment.status === 'failed') return null;

  const element = articleDocument.createElement('div');
  element.className = `reader-bilingual-translation is-${segment.status}`;
  element.setAttribute('data-reader-translation', 'true');
  element.setAttribute('data-reader-translation-style', style);
  element.setAttribute('data-reader-translation-status', segment.status);
  element.setAttribute('data-reader-translation-block-id', segment.sourceBlockId);
  const translatedText = segment.translatedText?.trim();
  if (segment.status === 'ready' && translatedText) {
    element.textContent = translatedText;
    return element;
  }

  element.append(createTranslationSkeleton(articleDocument, segment.sourceText));
  return element;
}

function createTranslationIndicator(
  articleDocument: Document,
  segment: Pick<BilingualTranslationSegment, 'sourceBlockId'>,
  options: {
    retryLabel?: string;
    status: BilingualTranslationIndicatorStatus;
  },
) {
  if (options.status === 'ready') return null;

  const indicator = articleDocument.createElement(options.status === 'failed' ? 'button' : 'span');
  indicator.className = `reader-bilingual-translation-indicator is-${options.status}`;
  indicator.setAttribute('data-reader-translation-status', options.status);
  indicator.setAttribute('data-reader-translation-block-id', segment.sourceBlockId);
  if (options.status === 'failed') {
    const label = options.retryLabel || 'Retry translation';
    indicator.setAttribute('type', 'button');
    indicator.setAttribute('data-reader-translation-action', 'failed');
    indicator.setAttribute('aria-label', label);
    indicator.setAttribute('title', label);
  } else {
    indicator.setAttribute('aria-hidden', 'true');
  }

  const icon = articleDocument.createElement('span');
  icon.className =
    options.status === 'success'
      ? 'reader-bilingual-translation-check'
      : 'reader-bilingual-translation-spinner';
  indicator.append(icon);
  return indicator;
}

function createTranslationSkeleton(articleDocument: Document, sourceText: string) {
  const skeleton = articleDocument.createElement('span');
  skeleton.className = 'reader-bilingual-translation-skeleton';
  skeleton.setAttribute('aria-hidden', 'true');
  const normalized = normalizeTranslationBlockText(sourceText);
  const cjkCount = (normalized.match(/[\u3040-\u30ff\u3400-\u9fff\uf900-\ufaff]/g) ?? []).length;
  const visualLength = normalized.length + cjkCount;
  const lineCount = Math.min(8, Math.max(1, Math.ceil(visualLength / 52)));
  for (let index = 0; index < lineCount; index += 1) {
    const line = articleDocument.createElement('span');
    line.className = 'reader-bilingual-translation-skeleton-line';
    if (index === lineCount - 1) line.classList.add('is-last');
    skeleton.append(line);
  }
  return skeleton;
}
