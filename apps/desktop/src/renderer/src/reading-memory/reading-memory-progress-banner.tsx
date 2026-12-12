import { useTranslation } from 'react-i18next';
import { SpringProgressLine } from './spring-progress-line';
import { readingMemoryActiveProgress, useReadingMemoryStatus } from './use-reading-memory-status';
import './reading-memory-progress-banner.css';

export function ReadingMemoryProgressBanner({ className }: { className?: string }) {
  const { t } = useTranslation();
  const { data: snapshot } = useReadingMemoryStatus();
  const progress = readingMemoryActiveProgress(snapshot);
  if (!progress) return null;

  const label = t(`readingMemory.progress.${progress.kind}`, { percent: progress.percent });

  return (
    <div
      className={['reading-memory-progress-banner', className].filter(Boolean).join(' ')}
      role="status"
      aria-live="polite"
    >
      <span>{label}</span>
      <SpringProgressLine
        key={progress.kind}
        ariaLabel={label}
        percent={progress.percent}
        size="compact"
      />
    </div>
  );
}
