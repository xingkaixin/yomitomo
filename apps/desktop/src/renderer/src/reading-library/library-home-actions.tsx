import { ArrowRight01Icon, BookOpen01Icon, QuoteUpIcon } from '@hugeicons/core-free-icons';
import { HugeiconsIcon } from '@hugeicons/react';
import { keepPreviousData, queryOptions, useQuery, type QueryClient } from '@tanstack/react-query';
import { readingProgressRatio } from '@yomitomo/core';
import type { ArticleSummaryRecord } from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import { readingMemoryEnabled } from '../../../reading-memory-release';
import { Button } from '../components/ui/button';
import { readingReviewQueueQuery } from '../reading-memory/use-reading-review';
import { getDesktopApi } from '../shell/app-desktop-api';
import { useAppSessionStoreApi } from '../shell/app-session';
import { articleDisplayTitle } from './app-reading-library-utils';

function recentReadingQuery(catalogRevision: unknown) {
  return queryOptions({
    queryKey: ['library', 'recentReading', catalogRevision],
    queryFn: () => getDesktopApi().library.catalog.recentReading(),
    placeholderData: keepPreviousData,
    staleTime: Infinity,
  });
}

export function removeDeletedHomeArticle(
  client: QueryClient,
  catalogRevision: unknown,
  articleId: string,
) {
  // keepPreviousData would otherwise leave deleted articles clickable during the final refresh.
  client.setQueryData(recentReadingQuery(catalogRevision).queryKey, (article) =>
    article?.id === articleId ? null : undefined,
  );
  client.setQueryData(readingReviewQueueQuery(catalogRevision).queryKey, (queue) => {
    if (!queue) return;
    const items = queue.items.filter((item) => item.asset.articleId !== articleId);
    if (items.length !== queue.items.length) return { ...queue, items };
  });
}

export function LibraryHomeActions({
  catalogRevision,
  onOpenArticle,
}: {
  catalogRevision: unknown;
  onOpenArticle: (article: ArticleSummaryRecord) => void;
}) {
  const { t } = useTranslation();
  const session = useAppSessionStoreApi();
  const { data: article } = useQuery(recentReadingQuery(catalogRevision));
  const queue = useQuery({
    ...readingReviewQueueQuery(catalogRevision),
    placeholderData: keepPreviousData,
    enabled: readingMemoryEnabled,
  });
  const item =
    readingMemoryEnabled && queue.isSuccess
      ? queue.data.items.find((candidate) => candidate.quote.trim())
      : undefined;
  const progress = article?.readingProgress;
  if (!progress && !item) return null;

  const position =
    progress?.kind === 'chapter'
      ? t('ebookReader.chapterLabel', { chapter: progress.chapterIndex + 1 })
      : progress?.kind === 'page'
        ? t('pdfReader.pageLabel', { page: progress.pageIndex + 1 })
        : null;
  const percent = Math.min(99, Math.round(readingProgressRatio(progress) * 100));
  const progressLabel = percent ? `${percent}%` : progress?.kind === 'page' ? null : '<1%';

  return (
    <div className="library-home-reading">
      {article && progress ? (
        <ReadingAction
          icon={BookOpen01Icon}
          label={t('library.continueReading')}
          detail={[position, progressLabel].filter(Boolean).join(' · ')}
          content={articleDisplayTitle(article)}
          onClick={() => onOpenArticle(article)}
        />
      ) : null}
      {item ? (
        <ReadingAction
          icon={QuoteUpIcon}
          label={t('readingMemory.tabs.review')}
          detail={item.source.title}
          content={item.quote}
          onClick={() => session.getState().actions.openReadingReview(item)}
        />
      ) : null}
    </div>
  );
}

function ReadingAction({
  icon,
  label,
  detail,
  content,
  onClick,
}: {
  icon: typeof BookOpen01Icon;
  label: string;
  detail: string;
  content: string;
  onClick: () => void;
}) {
  return (
    <Button type="button" variant="ghost" className="library-reading-action" onClick={onClick}>
      <HugeiconsIcon icon={icon} size={19} aria-hidden="true" />
      <span className="grid min-w-0 flex-1 gap-1 text-left">
        <span className="flex items-baseline gap-2 text-xs">
          <strong>{label}</strong>
          <span className="truncate tabular-nums">{detail}</span>
        </span>
        <span className="library-reading-content truncate">{content}</span>
      </span>
      <HugeiconsIcon icon={ArrowRight01Icon} size={16} aria-hidden="true" />
    </Button>
  );
}
