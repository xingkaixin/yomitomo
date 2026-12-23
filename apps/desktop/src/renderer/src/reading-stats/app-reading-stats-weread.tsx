import { HugeiconsIcon } from '@hugeicons/react';
import {
  ArrowLeft01Icon,
  ArrowRight01Icon,
  Refresh01Icon,
  Search01Icon,
} from '@hugeicons/core-free-icons';
import React, { useMemo, useReducer } from 'react';
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query';
import i18next from 'i18next';
import { useTranslation } from 'react-i18next';
import type {
  WeReadReadingStatsMode,
  WeReadReadingStatsSnapshot,
  WeReadReadingStatsState,
} from '@yomitomo/shared';
import { errorMessageOrFallback, formatDateTimeValue } from '@yomitomo/shared';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import {
  CountUpNumber,
  MorphText,
  renderLocalizedCount,
} from '@yomitomo/reader-ui/animated-number';
import { Button } from '../components/ui/button';
import { SegmentedControl } from '../components/ui/segmented-control';
import { appToast } from '../shell/app-toast';
import { getDesktopApi } from '../shell/app-desktop-api';

const MODES: WeReadReadingStatsMode[] = ['weekly', 'monthly', 'annually', 'overall'];

const weReadReadingStatsQuery = queryOptions({
  queryKey: ['weread', 'readingStats'],
  queryFn: () => getDesktopApi().weRead.getReadingStats(),
});

const emptyReadingStats: WeReadReadingStatsState = { snapshots: [] };

export function WeReadReadingStatsPanel() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const statsQuery = useQuery(weReadReadingStatsQuery);
  const state = statsQuery.data ?? emptyReadingStats;
  const [{ loading, message: actionMessage, mode, periodStart }, dispatch] = useReducer(
    weReadStatsReducer,
    undefined,
    initialWeReadStatsState,
  );
  const message =
    actionMessage ??
    (statsQuery.error
      ? errorMessageOrFallback(statsQuery.error, t('readingStats.weread.cacheReadFailed'))
      : '');
  const activePeriodStart = mode === 'overall' ? 0 : periodStart;
  const snapshot = useMemo(
    () =>
      state.snapshots.find((item) => item.mode === mode && item.periodStart === activePeriodStart),
    [activePeriodStart, mode, state.snapshots],
  );
  const latestSnapshot = state.snapshots[0];

  function changeMode(nextMode: WeReadReadingStatsMode) {
    dispatch({
      type: 'modeChanged',
      mode: nextMode,
      periodStart: nextMode === 'overall' ? null : getPeriodStart(nextMode),
    });
  }

  async function queryStats() {
    dispatch({ type: 'queryStarted' });
    try {
      const nextState = await getDesktopApi().weRead.queryReadingStats({
        mode,
        ...(mode === 'overall' ? {} : { baseTime: activePeriodStart * 1000 }),
      });
      await queryClient.cancelQueries({ queryKey: weReadReadingStatsQuery.queryKey });
      queryClient.setQueryData(weReadReadingStatsQuery.queryKey, nextState);
      const queriedSnapshot = nextState.snapshots.find(
        (item) => item.mode === mode && item.periodStart === activePeriodStart,
      );
      appToast.success(t('readingStats.weread.querySuccess'), {
        description: queriedSnapshot
          ? t('readingStats.weread.querySuccessDescription', {
              days: queriedSnapshot.data.readDays ?? 0,
              duration: formatDuration(queriedSnapshot.data.totalReadTime),
              period: periodLabel(mode, activePeriodStart),
            })
          : t('readingStats.weread.querySuccessDescriptionFallback', {
              period: periodLabel(mode, activePeriodStart),
            }),
      });
      dispatch({ type: 'queryFinished' });
    } catch (error) {
      const failureMessage = errorMessageOrFallback(error, t('readingStats.weread.queryFailed'));
      dispatch({ type: 'queryFailed', message: failureMessage });
      appToast.error(t('readingStats.weread.queryFailed'), { description: failureMessage });
    }
  }

  return (
    <section className="weread-stats-panel">
      <div className="weread-stats-toolbar">
        <SegmentedControl
          aria-label={t('readingStats.weread.periodTabs')}
          className="stats-chart-switch"
          role="tablist"
          value={mode}
          options={MODES.map((modeOption) => ({
            value: modeOption,
            label: t(`readingStats.weread.mode.${modeOption}`),
          }))}
          onValueChange={changeMode}
        />
        <div className="weread-stats-period">
          {mode === 'overall' ? null : (
            <button
              type="button"
              aria-label={t('readingStats.weread.previousPeriod')}
              onClick={() =>
                dispatch({
                  type: 'periodChanged',
                  periodStart: shiftPeriod(mode, activePeriodStart, -1),
                })
              }
            >
              <HugeiconsIcon icon={ArrowLeft01Icon} size={15} />
            </button>
          )}
          <span>{periodLabel(mode, activePeriodStart)}</span>
          {mode === 'overall' ? null : (
            <button
              type="button"
              aria-label={t('readingStats.weread.nextPeriod')}
              disabled={activePeriodStart >= getPeriodStart(mode)}
              onClick={() =>
                dispatch({
                  type: 'periodChanged',
                  periodStart: shiftPeriod(mode, activePeriodStart, 1),
                })
              }
            >
              <HugeiconsIcon icon={ArrowRight01Icon} size={15} />
            </button>
          )}
        </div>
        <Button type="button" variant="secondary" disabled={loading} onClick={queryStats}>
          {loading ? (
            <HugeiconsIcon icon={Refresh01Icon} size={16} className="is-spinning" />
          ) : (
            <HugeiconsIcon icon={Search01Icon} size={16} />
          )}
          {snapshot ? t('readingStats.weread.queryAgain') : queryButtonLabel(mode)}
        </Button>
      </div>
      {message ? <p className="weread-stats-message is-error">{message}</p> : null}
      {snapshot ? (
        <WeReadStatsSnapshotView snapshot={snapshot} />
      ) : (
        <div className="weread-stats-empty">
          <h3>{t('readingStats.weread.emptyTitle', { period: periodNoun(mode) })}</h3>
          <p>{t('readingStats.weread.emptyDescription', { action: queryButtonLabel(mode) })}</p>
          {latestSnapshot ? (
            <span>
              {t('readingStats.weread.latestQuery', {
                date: formatDateTime(latestSnapshot.fetchedAt),
                period: periodLabel(latestSnapshot.mode, latestSnapshot.periodStart),
              })}
            </span>
          ) : null}
        </div>
      )}
    </section>
  );
}

type WeReadStatsState = {
  loading: boolean;
  message: string | null;
  mode: WeReadReadingStatsMode;
  periodStart: number;
};

type WeReadStatsEvent =
  | { type: 'modeChanged'; mode: WeReadReadingStatsMode; periodStart: number | null }
  | { type: 'periodChanged'; periodStart: number }
  | { type: 'queryFailed'; message: string }
  | { type: 'queryFinished' }
  | { type: 'queryStarted' };

function initialWeReadStatsState(): WeReadStatsState {
  return { loading: false, message: null, mode: 'monthly', periodStart: getPeriodStart('monthly') };
}

// A null message falls back to the cache read error until the user changes mode or queries.
function weReadStatsReducer(state: WeReadStatsState, event: WeReadStatsEvent): WeReadStatsState {
  switch (event.type) {
    case 'modeChanged':
      return {
        ...state,
        message: '',
        mode: event.mode,
        periodStart: event.periodStart ?? state.periodStart,
      };
    case 'periodChanged':
      return { ...state, periodStart: event.periodStart };
    case 'queryFailed':
      return { ...state, loading: false, message: event.message };
    case 'queryFinished':
      return { ...state, loading: false };
    case 'queryStarted':
      return { ...state, loading: true, message: '' };
  }
}

function WeReadStatsSnapshotView({ snapshot }: { snapshot: WeReadReadingStatsSnapshot }) {
  const { t } = useTranslation();
  const data = snapshot.data;
  const readTimes = Object.entries(data.readTimes)
    .map(([key, value]) => ({ key, label: readTimeBucketLabel(snapshot.mode, key), value }))
    .filter((item) => item.value > 0)
    .toSorted((left, right) => Number(left.key) - Number(right.key));
  const maxReadTime = Math.max(...readTimes.map((item) => item.value), 1);

  return (
    <>
      <div className="weread-stats-summary">
        <section className="stats-status-card">
          <span>{periodLabel(snapshot.mode, snapshot.periodStart)}</span>
          <strong>
            <MorphText value={formatDuration(data.totalReadTime)} />
          </strong>
        </section>
        <section className="stats-status-card">
          <span>{t('readingStats.weread.readDays')}</span>
          <strong>
            {renderLocalizedCount(
              t('readingStats.weread.days', { count: data.readDays ?? 0 }),
              data.readDays ?? 0,
              () => (
                <CountUpNumber value={data.readDays ?? 0} />
              ),
              i18next.language,
            )}
          </strong>
        </section>
        <section className="stats-status-card">
          <span>{t('readingStats.weread.dailyAverage')}</span>
          <strong>
            <MorphText value={formatDuration(data.dayAverageReadTime || 0)} />
          </strong>
        </section>
      </div>
      <div className="weread-stats-meta">
        <span>
          {t('readingStats.weread.queriedAt', { date: formatDateTime(snapshot.fetchedAt) })}
        </span>
        {data.preferTimeWord ? <span>{data.preferTimeWord}</span> : null}
        {data.preferCategoryWord ? <span>{data.preferCategoryWord}</span> : null}
      </div>
      <section className="weread-stats-grid">
        <div className="stats-insights weread-stats-card">
          <div className="stats-section-heading">
            <h3>{t('readingStats.weread.overview')}</h3>
            <p>{t('readingStats.weread.overviewDescription')}</p>
          </div>
          <div className="weread-stats-kpis">
            {data.readStat.map((item) => {
              const rawCount = item.counts.trim();
              const numericCount = /^\d+$/.test(rawCount) ? Number(rawCount) : null;
              return (
                <span key={item.stat}>
                  <strong>
                    {numericCount !== null ? (
                      <CountUpNumber value={numericCount} />
                    ) : (
                      <MorphText value={rawCount} />
                    )}
                  </strong>
                  {wereadStatLabel(item.stat)}
                </span>
              );
            })}
            {data.authorCount !== undefined ? (
              <span>
                <strong>
                  <CountUpNumber value={data.authorCount} />
                </strong>
                {t('readingStats.weread.authors')}
              </span>
            ) : null}
          </div>
        </div>
        <div className="stats-insights weread-stats-card">
          <div className="stats-section-heading">
            <h3>{t('readingStats.weread.distribution')}</h3>
            <p>{readTimeBucketDescription(snapshot.mode)}</p>
          </div>
          <div className="weread-stats-bars">
            {readTimes.length > 0 ? (
              readTimes.map((item) => (
                <div key={item.key}>
                  <span>{item.label}</span>
                  <i style={{ width: `${Math.max(6, (item.value / maxReadTime) * 100)}%` }} />
                  <strong>{formatDuration(item.value)}</strong>
                </div>
              ))
            ) : (
              <p>{t('readingStats.weread.noBucketData')}</p>
            )}
          </div>
        </div>
      </section>
      {data.readLongest.length > 0 ? (
        <section className="stats-insights weread-stats-card">
          <div className="stats-section-heading">
            <h3>{t('readingStats.weread.topBooks')}</h3>
            <p>{t('readingStats.weread.topBooksDescription')}</p>
          </div>
          <div className="weread-stats-book-list">
            {data.readLongest.slice(0, 6).map((book, index) => {
              const title = book.title || t('readingStats.weread.untitledBook');
              const duration = formatDuration(book.readTime || 0);
              return (
                <article key={`${book.bookId || book.title || index}`}>
                  {book.cover ? <img alt="" src={book.cover} loading="lazy" /> : <span />}
                  <div className="weread-stats-book-copy">
                    <ReaderTooltip align="start" content={title} onlyWhenTruncated>
                      <strong>{title}</strong>
                    </ReaderTooltip>
                    <p className="weread-stats-book-meta">
                      {book.author ? (
                        <ReaderTooltip align="start" content={book.author} onlyWhenTruncated>
                          <span className="weread-stats-book-author">{book.author}</span>
                        </ReaderTooltip>
                      ) : null}
                      {book.author && duration ? (
                        <span className="weread-stats-book-sep" aria-hidden="true">
                          ·
                        </span>
                      ) : null}
                      {duration ? (
                        <span className="weread-stats-book-duration">{duration}</span>
                      ) : null}
                    </p>
                  </div>
                </article>
              );
            })}
          </div>
        </section>
      ) : null}
    </>
  );
}

function readTimeBucketLabel(mode: WeReadReadingStatsMode, key: string) {
  const timestamp = Number(key);
  if (!Number.isFinite(timestamp)) return key;
  const date = new Date(timestamp * 1000);
  if (mode === 'overall')
    return i18next.t('readingStats.weread.bucket.year', { year: date.getFullYear() });
  if (mode === 'annually')
    return i18next.t('readingStats.weread.bucket.month', { month: date.getMonth() + 1 });
  return `${date.getMonth() + 1}/${date.getDate()}`;
}

function wereadStatLabel(value: string) {
  return i18next.t(`readingStats.weread.readStat.${value}`, { defaultValue: value });
}

function readTimeBucketDescription(mode: WeReadReadingStatsMode) {
  if (mode === 'overall') return i18next.t('readingStats.weread.bucket.byYear');
  if (mode === 'annually') return i18next.t('readingStats.weread.bucket.byMonth');
  return i18next.t('readingStats.weread.bucket.byDate');
}

function getPeriodStart(mode: WeReadReadingStatsMode, value = Date.now()) {
  if (mode === 'overall') return 0;
  const date = new Date(value);
  date.setHours(0, 0, 0, 0);
  if (mode === 'weekly') {
    const day = date.getDay() || 7;
    date.setDate(date.getDate() - day + 1);
  } else if (mode === 'monthly') {
    date.setDate(1);
  } else {
    date.setMonth(0, 1);
  }
  return Math.floor(date.getTime() / 1000);
}

function shiftPeriod(mode: WeReadReadingStatsMode, periodStart: number, amount: number) {
  const date = new Date(periodStart * 1000);
  if (mode === 'weekly') date.setDate(date.getDate() + amount * 7);
  else if (mode === 'monthly') date.setMonth(date.getMonth() + amount);
  else if (mode === 'annually') date.setFullYear(date.getFullYear() + amount);
  return getPeriodStart(mode, date.getTime());
}

function periodLabel(mode: WeReadReadingStatsMode, periodStart: number) {
  if (mode === 'overall') return i18next.t('readingStats.weread.mode.overall');
  const date = new Date(periodStart * 1000);
  if (mode === 'weekly') {
    const end = new Date(date);
    end.setDate(date.getDate() + 6);
    return i18next.t('readingStats.weread.period.weekly', {
      endDay: end.getDate(),
      endMonth: end.getMonth() + 1,
      startDay: date.getDate(),
      startMonth: date.getMonth() + 1,
      year: date.getFullYear(),
    });
  }
  if (mode === 'monthly')
    return i18next.t('readingStats.weread.period.monthly', {
      month: date.getMonth() + 1,
      year: date.getFullYear(),
    });
  return i18next.t('readingStats.weread.period.annually', { year: date.getFullYear() });
}

function queryButtonLabel(mode: WeReadReadingStatsMode) {
  return i18next.t(`readingStats.weread.query.${mode}`);
}

function periodNoun(mode: WeReadReadingStatsMode) {
  return i18next.t(`readingStats.weread.periodNoun.${mode}`);
}

function formatDuration(value: number) {
  const minutes = Math.round(value / 60);
  if (minutes < 60) return i18next.t('readingStats.weread.duration.minutes', { count: minutes });
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest
    ? i18next.t('readingStats.weread.duration.hoursMinutes', { hours, minutes: rest })
    : i18next.t('readingStats.weread.duration.hours', { count: hours });
}

function formatDateTime(value: string) {
  return formatDateTimeValue(value, i18next.language, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}
