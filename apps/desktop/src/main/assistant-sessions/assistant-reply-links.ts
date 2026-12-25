import {
  anchorTextRange,
  createArticleTextIndex,
  isTextRangeWithinVisibleRanges,
  mergeReadingContextTextRanges,
  type ArticleTextBlock,
  type ArticleTextIndex,
  type ReadingContextTextRange,
} from '@yomitomo/core';
import {
  assistantReferenceHref,
  parseAssistantReference,
  type ArticleRecord,
  type ArticleTextSnapshot,
  type AssistantReference,
  type TextAnchor,
} from '@yomitomo/shared';
import { visibleRanges as assistantVisibleRanges } from './assistant-readable-ranges';

export type ReplyDiscussion = { annotationId: string; quote: string; anchor?: TextAnchor };

const BLOCK_ID = String.raw`b\d+(?:\s*[-–—]\s*b?\d+)?`;
const CITED_ID = String.raw`${BLOCK_ID}|(?:comment|annotation)_\w+`;
// An agent link [label](#id), a bracketed id [b12], or a bare id such as b12 or comment_x.
const CITATION = new RegExp(
  String.raw`\[([^\]\n]+)\]\(#([\w:–—-]+)\)|\[(${CITED_ID})\](?!\()|(?<![\w#:/.-])(${CITED_ID})(?!\w)`,
  'gi',
);
const ID_IN_LABEL = new RegExp(String.raw`(?<!\w)(?:${CITED_ID})(?!\w)`, 'i');
const EXCERPT_LENGTH = 16;
const graphemes = new Intl.Segmenter('zh', { granularity: 'grapheme' });

// Agents are asked to cite as [label](#b12) but often write the bare id. Saved replies carry
// in-app links instead; a bare id gets the cited text as its label, and a link that resolves
// to nothing keeps only its label.
export function resolveReplyLinks(
  text: string,
  snapshot: ArticleTextSnapshot | undefined,
  findDiscussion: (id: string) => ReplyDiscussion | undefined,
  visibleRanges?: ReadingContextTextRange[] | null,
) {
  return replyLinkResolver(snapshot, findDiscussion, visibleRanges)(text);
}

export async function resolveReplyLinksAsync(
  text: string,
  snapshot: ArticleTextSnapshot | undefined,
  findDiscussion: (
    id: string,
  ) => ReplyDiscussion | undefined | Promise<ReplyDiscussion | undefined>,
  visibleRanges?: ReadingContextTextRange[] | null,
) {
  const discussionIds = new Set<string>();
  for (const match of text.matchAll(CITATION)) {
    const [, label, linkId, bracketId, bareId] = match;
    const rawId = linkId ?? bracketId ?? bareId;
    if (!rawId) continue;
    const savedReference = linkId ? parseAssistantReference(`#${linkId}`) : undefined;
    if (visibleRanges == null && savedReference && label && !ID_IN_LABEL.test(label)) continue;
    const reference = parseAssistantReference(`#${rawId}`);
    if (reference?.kind === 'passage') continue;
    const id = reference?.kind === 'discussion' ? reference.annotationId : rawId;
    if (/^b(\d+)(?:\s*[-–—]\s*b?(\d+))?$/i.test(id)) continue;
    discussionIds.add(id);
  }
  const discussions = new Map<string, ReplyDiscussion | undefined>();
  for (const id of discussionIds) {
    discussions.set(id, await findDiscussion(id));
  }
  return resolveReplyLinks(text, snapshot, (id) => discussions.get(id), visibleRanges);
}

export function resolveArticleReplyLinks(article: ArticleRecord, snapshot: ArticleTextSnapshot) {
  const discussions = new Map<string, ReplyDiscussion>();
  for (const annotation of article.annotations) {
    const discussion: ReplyDiscussion = {
      annotationId: annotation.id,
      quote: annotation.anchor.exact,
      anchor: annotation.anchor,
    };
    if (!discussions.has(annotation.id)) discussions.set(annotation.id, discussion);
    for (const comment of annotation.comments) {
      if (!discussions.has(comment.id)) discussions.set(comment.id, discussion);
    }
  }
  const findDiscussion = (id: string) => discussions.get(id);
  let sharedIndex: ArticleTextIndex | undefined;
  const getTextIndex = () => (sharedIndex ??= createArticleTextIndex(snapshot));
  return {
    ...article,
    annotations: article.annotations.map((annotation) => {
      const hasAgentCitation = annotation.comments.some(
        (comment) => comment.author.kind === 'agent' && comment.content.search(CITATION) !== -1,
      );
      if (!hasAgentCitation) return annotation;
      const resolveLinks = replyLinkResolver(
        snapshot,
        findDiscussion,
        assistantVisibleRanges(snapshot, annotation.anchor, {
          ebookIndex: article.ebook?.index,
          readingProgress: article.readingProgress,
        }),
        getTextIndex,
      );
      return {
        ...annotation,
        comments: annotation.comments.map((comment) =>
          comment.author.kind === 'agent'
            ? { ...comment, content: resolveLinks(comment.content) }
            : comment,
        ),
      };
    }),
  };
}

function replyLinkResolver(
  snapshot: ArticleTextSnapshot | undefined,
  findDiscussion: (id: string) => ReplyDiscussion | undefined,
  visibleRanges?: ReadingContextTextRange[] | null,
  getSharedTextIndex?: () => ArticleTextIndex,
) {
  let localIndex: ArticleTextIndex | undefined;
  let mergedVisibleRanges: ReadingContextTextRange[] | undefined;
  const getTextIndex = (currentSnapshot: ArticleTextSnapshot) =>
    getSharedTextIndex
      ? getSharedTextIndex()
      : (localIndex ??= createArticleTextIndex(currentSnapshot));
  const resolve = (id: string): { reference: AssistantReference; label: string } | undefined => {
    const reference = parseAssistantReference(`#${id}`);
    if (reference?.kind === 'passage') {
      return snapshot &&
        reference.end <= snapshot.text.length &&
        isTextRangeWithinVisibleRanges(
          { textStart: reference.start, textEnd: reference.end },
          visibleRanges,
        )
        ? { reference, label: excerpt(snapshot.text.slice(reference.start, reference.end)) }
        : undefined;
    }
    if (reference?.kind === 'discussion') id = reference.annotationId;
    const range = id.match(/^b(\d+)(?:\s*[-–—]\s*b?(\d+))?$/i);
    if (range) {
      if (!snapshot) return undefined;
      const mergedRanges =
        visibleRanges == null
          ? undefined
          : (mergedVisibleRanges ??= mergeReadingContextTextRanges(visibleRanges));
      if (mergedRanges && mergedRanges.length === 0) return undefined;
      const index = getTextIndex(snapshot);
      const first = clipBlockToVisibleRanges(
        snapshot.text,
        index.readBlocks(`b${range[1]}`, 1)?.blocks[0],
        mergedRanges,
      );
      const last = range[2]
        ? clipBlockToVisibleRanges(
            snapshot.text,
            index.readBlocks(`b${range[2]}`, 1)?.blocks[0],
            mergedRanges,
          )
        : first;
      return first && last && first.start <= last.start
        ? {
            reference: { kind: 'passage', start: first.start, end: last.end },
            label: excerpt(first.text),
          }
        : undefined;
    }
    const discussion = findDiscussion(id);
    if (!discussion) return undefined;
    if (
      discussion.anchor &&
      !isTextRangeWithinVisibleRanges(anchorTextRange(discussion.anchor), visibleRanges)
    ) {
      return undefined;
    }
    return {
      reference: { kind: 'discussion', annotationId: discussion.annotationId },
      label: excerpt(discussion.quote),
    };
  };
  return (text: string) =>
    text.replace(
      CITATION,
      (
        match,
        label: string | undefined,
        linkId: string | undefined,
        bracketId: string | undefined,
        bareId: string | undefined,
      ) => {
        const id = (linkId ?? bracketId ?? bareId)!;
        const savedReference = linkId ? parseAssistantReference(`#${linkId}`) : undefined;
        if (visibleRanges == null && savedReference && label && !ID_IN_LABEL.test(label)) {
          return match;
        }
        const resolved = resolve(id);
        if (!resolved) return visibleRanges == null && savedReference ? match : (label ?? match);
        const shown = label && !ID_IN_LABEL.test(label) ? label : resolved.label;
        return `[${shown}](${assistantReferenceHref(resolved.reference)})`;
      },
    );
}

function clipBlockToVisibleRanges(
  text: string,
  block: ArticleTextBlock | undefined,
  mergedVisibleRanges: ReadingContextTextRange[] | undefined,
): ArticleTextBlock | undefined {
  if (!block || !mergedVisibleRanges) return block;
  let clippedStart: number | undefined;
  let clippedEnd: number | undefined;
  for (const range of mergedVisibleRanges) {
    if (range.textEnd <= block.start) continue;
    if (range.textStart >= block.end) break;
    const textStart = Math.max(range.textStart, block.start);
    const textEnd = Math.min(range.textEnd, block.end);
    if (textEnd <= textStart) continue;
    clippedStart ??= textStart;
    clippedEnd = textEnd;
  }
  if (clippedStart === undefined || clippedEnd === undefined) return undefined;
  if (clippedStart === block.start && clippedEnd === block.end) return block;
  const raw = text.slice(clippedStart, clippedEnd);
  const leading = raw.length - raw.trimStart().length;
  const content = raw.trim();
  if (!content) return undefined;
  return {
    id: block.id,
    start: clippedStart + leading,
    end: clippedStart + leading + content.length,
    text: content,
  };
}

function excerpt(text: string) {
  const cleaned = text.replace(/[[\]]/g, '').replace(/\s+/g, ' ').trim();
  const chars = Array.from(graphemes.segment(cleaned), (part) => part.segment);
  const head = chars.slice(0, EXCERPT_LENGTH).join('');
  return `「${chars.length > EXCERPT_LENGTH ? `${head}…` : head}」`;
}
