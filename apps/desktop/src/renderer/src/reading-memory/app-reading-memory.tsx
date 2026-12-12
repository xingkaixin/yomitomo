import { useReducer } from 'react';
import { useTranslation } from 'react-i18next';
import type { Collection } from '@yomitomo/shared';
import type { ReadingReviewQueueItem } from '../../../ipc-contract';
import { readingMemoryEnabled } from '../../../reading-memory-release';
import { SegmentedControl } from '../components/ui/segmented-control';
import { DistillationLibrary } from '../distillations/app-distillation-library';
import type { ReadingEvidenceSourceTarget } from '../shell/app-reading-types';
import { ReadingLibraryQuestion } from './reading-library-question';
import { ReadingMemoryProgressBanner } from './reading-memory-progress-banner';
import { ReadingReview } from './reading-review';
import { recordReadingMemoryUsage } from './reading-memory-usage';
import './app-reading-memory.css';

type ReadingMemoryTab = 'distillations' | 'library' | 'review';

export function ReadingMemory({
  collections,
  catalogRevision,
  initialReview,
  onOpenEvidenceSource,
}: {
  collections: Collection[];
  catalogRevision: unknown;
  initialReview?: ReadingReviewQueueItem;
  onOpenEvidenceSource: (target: ReadingEvidenceSourceTarget) => void;
}) {
  const { t } = useTranslation();
  const [view, dispatch] = useReducer(
    readingMemoryTabReducer,
    initialReview ? { tab: 'review', initialReview } : { tab: 'distillations' },
  );
  const { tab } = view;

  if (!readingMemoryEnabled)
    return <DistillationLibrary onOpenEvidenceSource={onOpenEvidenceSource} />;

  return (
    <section className="reading-memory" aria-label={t('readingMemory.title')}>
      <header className="reading-memory-navigation">
        <span>{t('readingMemory.title')}</span>
        <SegmentedControl
          role="tablist"
          aria-label={t('readingMemory.tabs.label')}
          value={tab}
          onValueChange={(next) => {
            dispatch({ type: 'tabSelected', tab: next });
            if (next !== tab && next !== 'distillations')
              recordReadingMemoryUsage('feature_opened');
          }}
          options={[
            { value: 'distillations', label: t('readingMemory.tabs.distillations') },
            { value: 'library', label: t('readingMemory.tabs.library') },
            { value: 'review', label: t('readingMemory.tabs.review') },
          ]}
        />
      </header>
      <div className="reading-memory-progress-slot">
        <ReadingMemoryProgressBanner className="reading-memory-top-progress" />
      </div>
      <div
        className="reading-memory-content"
        role="tabpanel"
        aria-label={t(`readingMemory.tabs.${tab}`)}
      >
        {tab === 'distillations' ? (
          <DistillationLibrary onOpenEvidenceSource={onOpenEvidenceSource} />
        ) : null}
        {tab === 'library' ? (
          <ReadingLibraryQuestion
            collections={collections}
            catalogRevision={catalogRevision}
            onOpenEvidenceSource={onOpenEvidenceSource}
          />
        ) : null}
        {tab === 'review' ? (
          <ReadingReview
            initialItem={view.initialReview}
            catalogRevision={catalogRevision}
            onOpenEvidenceSource={onOpenEvidenceSource}
          />
        ) : null}
      </div>
    </section>
  );
}

type ReadingMemoryView = { tab: ReadingMemoryTab; initialReview?: ReadingReviewQueueItem };

function readingMemoryTabReducer(
  _view: ReadingMemoryView,
  event: { type: 'tabSelected'; tab: ReadingMemoryTab },
): ReadingMemoryView {
  return { tab: event.tab };
}
