import type { ComponentPropsWithoutRef } from 'react';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';

export type MiddleEllipsisMode = 'path' | 'filename' | 'identifier';

type SegmenterLike = {
  segment(input: string): Iterable<{ segment: string }>;
};

const graphemeSegmenter: SegmenterLike | null =
  typeof Intl !== 'undefined' && 'Segmenter' in Intl
    ? new (
        Intl as unknown as {
          Segmenter: new (locale: string, opts: { granularity: 'grapheme' }) => SegmenterLike;
        }
      ).Segmenter('en', { granularity: 'grapheme' })
    : null;

function splitGraphemes(text: string): string[] {
  if (!graphemeSegmenter) return Array.from(text);
  return Array.from(graphemeSegmenter.segment(text), (entry) => entry.segment);
}

export function splitMiddleEllipsis(
  value: string,
  mode: MiddleEllipsisMode = 'identifier',
): { head: string; tail: string } {
  if (!value) return { head: '', tail: '' };

  if (mode === 'path') {
    const slashIndex = Math.max(value.lastIndexOf('/'), value.lastIndexOf('\\'));
    if (slashIndex > 0 && slashIndex < value.length - 1) {
      const trailing = value.slice(slashIndex);
      if (splitGraphemes(trailing).length <= 18) {
        return {
          head: value.slice(0, slashIndex),
          tail: trailing,
        };
      }
      const nested = splitMiddleEllipsis(trailing.slice(1), 'filename');
      if (nested.tail) {
        return {
          head: `${value.slice(0, slashIndex + 1)}${nested.head}`,
          tail: nested.tail,
        };
      }
    }
  }

  if (mode === 'filename') {
    const dotIndex = value.lastIndexOf('.');
    const hasExtension = dotIndex > 0 && value.length - dotIndex <= 8;
    const base = hasExtension ? value.slice(0, dotIndex) : value;
    const ext = hasExtension ? value.slice(dotIndex) : '';
    const baseChars = splitGraphemes(base);
    if (baseChars.length > 6) {
      const keepTail = Math.min(8, Math.max(4, Math.floor(baseChars.length * 0.35)));
      return {
        head: baseChars.slice(0, baseChars.length - keepTail).join(''),
        tail: `${baseChars.slice(baseChars.length - keepTail).join('')}${ext}`,
      };
    }
    return { head: value, tail: '' };
  }

  const slashIndex = value.lastIndexOf('/');
  if (slashIndex > 0 && slashIndex < value.length - 1) {
    const afterSlash = value.slice(slashIndex);
    if (afterSlash.length <= 16) {
      return { head: value.slice(0, slashIndex), tail: afterSlash };
    }
  }

  const chars = splitGraphemes(value);
  if (chars.length <= 14) return { head: value, tail: '' };
  const keepTail = Math.min(12, Math.max(8, Math.floor(chars.length * 0.45)));
  return {
    head: chars.slice(0, chars.length - keepTail).join(''),
    tail: chars.slice(chars.length - keepTail).join(''),
  };
}

export function MiddleEllipsisText({
  as = 'span',
  className,
  mode = 'identifier',
  tooltipSide = 'top',
  value,
}: {
  as?: 'code' | 'span' | 'strong';
  className?: string;
  mode?: MiddleEllipsisMode;
  tooltipSide?: ComponentPropsWithoutRef<typeof ReaderTooltip>['side'];
  value: string;
}) {
  const { head, tail } = splitMiddleEllipsis(value, mode);
  const Tag = as;
  const classes = ['ui-middle-ellipsis', className || ''].filter(Boolean).join(' ');

  return (
    <ReaderTooltip
      align="start"
      content={value}
      onlyWhenTruncated
      side={tooltipSide}
      truncateSelector=".ui-middle-ellipsis-head, .ui-middle-ellipsis-tail"
    >
      <Tag className={classes} aria-label={value}>
        <span className="ui-middle-ellipsis-head">{head}</span>
        {tail ? <span className="ui-middle-ellipsis-tail">{tail}</span> : null}
      </Tag>
    </ReaderTooltip>
  );
}
