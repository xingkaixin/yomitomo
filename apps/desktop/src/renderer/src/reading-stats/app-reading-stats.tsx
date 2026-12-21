import { Tabs } from '@base-ui/react/tabs';
import { HugeiconsIcon } from '@hugeicons/react';
import { BarChartIcon, Refresh01Icon } from '@hugeicons/core-free-icons';
import React, {
  lazy,
  Suspense,
  useCallback,
  useDeferredValue,
  useMemo,
  useReducer,
  useRef,
} from 'react';
import { useTranslation } from 'react-i18next';
import type {
  Agent,
  ArticleRecord,
  ArticleSummaryRecord,
  ReadingStatsSnapshot,
} from '@yomitomo/shared';
import { Button } from '../components/ui/button';
import { SegmentedControl } from '../components/ui/segmented-control';
import { PanelHeader } from '../shell/app-ui';
import { AiUsagePanel } from '../shell/app-assistant-diagnostics';
import { recordStatsTiming, rendererPerformanceElapsedMs } from '../shell/app-renderer-performance';
import { WeReadReadingStatsPanel } from './app-reading-stats-weread';
import {
  activityMapDescription,
  activityStampLabel,
  activityStampTitle,
  getReadingStatsViewData,
  preloadReadingStatsFirstPaintData,
  type ActivityStamp,
  type ReadingStatsViewData,
} from './app-reading-stats-data';

const loadReadingStatsChart = () => import('./app-reading-stats-chart');
const ReadingStatsChart = lazy(() =>
  loadReadingStatsChart().then((module) => ({ default: module.ReadingStatsChart })),
);

const statsLoadPhases = {
  firstPaint: 'first_paint',
  deferredContentStart: 'deferred_content_start',
  contentReady: 'content_ready',
  chartReady: 'chart_ready',
  ready: 'ready',
} as const;

export { preloadReadingStatsFirstPaintData };

export function ReadingStatsPanel({
  agents = [],
  articles = [],
  navigationStartedAt,
  onRefresh,
  snapshot = null,
}: {
  agents?: Agent[];
  articles?: Array<ArticleRecord | ArticleSummaryRecord>;
  navigationStartedAt?: number;
  onRefresh: () => void;
  snapshot?: ReadingStatsSnapshot | null;
}) {
  const { t } = useTranslation();
  const [{ source, view }, dispatch] = useReducer(readingStatsTabsReducer, {
    source: 'local',
    view: 'reading',
  });
  const recordedPhases = useRef(new Map<StatsLoadPhase, number | undefined>());
  const statsInput = snapshot ?? articles;
  const data = useMemo(() => getReadingStatsViewData(statsInput), [statsInput]);
  // Paints the overview first and renders charts and insights in a later pass.
  const showDeferredContent = useDeferredValue(statsInput, null) === statsInput;
  const sourceOptions = [
    { value: 'local' as const, label: t('readingStats.sources.local') },
    { value: 'weread' as const, label: t('readingStats.sources.weread') },
  ];
  const viewOptions = [
    { value: 'reading' as const, label: t('readingStats.views.reading') },
    { value: 'usage' as const, label: t('readingStats.views.usage') },
  ];
  const articleCount = data.stats.total.articles;
  const recordedDays = data.recordedDays;

  const recordFirstPaint = useCallback(
    (panel: HTMLDivElement | null) => {
      if (!panel) return;
      recordStatsPhaseOnce(
        recordedPhases.current,
        statsLoadPhases.firstPaint,
        navigationStartedAt,
        { articleCount, recordedDays },
      );
    },
    [articleCount, navigationStartedAt, recordedDays],
  );

  const recordDeferredContentStart = useCallback(
    (grid: HTMLElement | null) => {
      if (!grid) return;
      recordStatsPhaseOnce(
        recordedPhases.current,
        statsLoadPhases.deferredContentStart,
        navigationStartedAt,
        { articleCount, recordedDays },
      );
    },
    [articleCount, navigationStartedAt, recordedDays],
  );

  const recordChartReady = useCallback(() => {
    const recorded = recordedPhases.current;
    const recordedNow = recordStatsPhaseOnce(
      recorded,
      statsLoadPhases.chartReady,
      navigationStartedAt,
      { activityDays: data.activityDays.length, articleCount, recordedDays: data.recordedDays },
    );
    if (recordedNow) recordStatsReadyOnce(recorded, navigationStartedAt, data, articleCount);
  }, [articleCount, data, navigationStartedAt]);

  const recordContentReady = useCallback(() => {
    const recorded = recordedPhases.current;
    const recordedNow = recordStatsPhaseOnce(
      recorded,
      statsLoadPhases.contentReady,
      navigationStartedAt,
      {
        activityDays: data.activityDays.length,
        articleCount,
        insightCount: data.insights.length,
        recordedDays: data.recordedDays,
      },
    );
    if (recordedNow) recordStatsReadyOnce(recorded, navigationStartedAt, data, articleCount);
  }, [articleCount, data, navigationStartedAt]);

  return (
    <div ref={recordFirstPaint} className="settings-panel">
      <PanelHeader
        icon={<HugeiconsIcon icon={BarChartIcon} size={20} />}
        title={t('readingStats.title')}
        description={
          view === 'usage'
            ? t('readingStats.description.usage')
            : source === 'local'
              ? t('readingStats.description.local')
              : t('readingStats.description.weread')
        }
        action={
          view === 'reading' && source === 'local' ? (
            <Button type="button" variant="secondary" onClick={onRefresh}>
              <HugeiconsIcon icon={Refresh01Icon} size={16} />
              {t('readingStats.refresh')}
            </Button>
          ) : null
        }
      />
      <Tabs.Root
        value={view}
        onValueChange={(nextView) => {
          if (nextView === 'reading' || nextView === 'usage') {
            dispatch({ type: 'viewSelected', view: nextView });
          }
        }}
      >
        <div className="stats-top-nav">
          <Tabs.List
            activateOnFocus
            aria-label={t('readingStats.viewTabs')}
            className="stats-view-tabs"
          >
            {viewOptions.map((option) => (
              <Tabs.Tab className="stats-view-tab" key={option.value} value={option.value}>
                {option.label}
              </Tabs.Tab>
            ))}
          </Tabs.List>
          {view === 'reading' && source === 'local' ? (
            <span className="stats-top-meta">
              {t('readingStats.overview.recordedDays', { count: data.recordedDays })}
              {' · '}
              {data.peakDay
                ? t('readingStats.overview.weekActiveWithPeak', {
                    count: data.weekActiveDays,
                    label: data.peakDay.label,
                  })
                : t('readingStats.overview.weekActiveStartToday', {
                    count: data.weekActiveDays,
                  })}
            </span>
          ) : null}
        </div>
        <Tabs.Panel value="usage">
          <AiUsagePanel agents={agents} />
        </Tabs.Panel>
        <Tabs.Panel value="reading">
          <SegmentedControl
            aria-label={t('readingStats.sourceTabs')}
            className="stats-source-tabs"
            role="tablist"
            value={source}
            options={sourceOptions}
            onValueChange={(nextSource) => dispatch({ type: 'sourceSelected', source: nextSource })}
          />
          {source === 'weread' ? <WeReadReadingStatsPanel /> : null}
          {source === 'local' ? (
            <>
              <StatsFirstPaintOverview data={data} />
              {showDeferredContent ? (
                <>
                  <section ref={recordDeferredContentStart} className="stats-visual-grid">
                    <Suspense fallback={<StatsChartSkeleton />}>
                      <ReadingStatsChart
                        activityDays={data.activityDays}
                        activityStartDate={data.activityStartDate}
                        onReady={recordChartReady}
                        recordedDays={data.recordedDays}
                      />
                    </Suspense>
                    <StatsActivityCard data={data} />
                  </section>
                  <StatsInsights data={data} onReady={recordContentReady} />
                </>
              ) : (
                <StatsDeferredSkeleton />
              )}
            </>
          ) : null}
        </Tabs.Panel>
      </Tabs.Root>
    </div>
  );
}

function StatsFirstPaintOverview({ data }: { data: ReadingStatsViewData }) {
  const { t } = useTranslation();
  const items = [
    {
      key: 'annotations',
      label: t('readingStats.metrics.annotations'),
      total: data.stats.total.annotations,
      today: data.stats.today.annotations,
    },
    {
      key: 'thoughts',
      label: t('readingStats.metrics.thoughts'),
      total: data.stats.total.thoughts,
      today: data.stats.today.thoughts,
    },
    {
      key: 'distillations',
      label: t('readingStats.metrics.distillations'),
      total: data.stats.total.distillations,
      today: data.stats.today.distillations,
    },
    {
      key: 'aiComments',
      label: t('readingStats.metrics.aiComments'),
      total: data.stats.total.aiComments,
      today: data.stats.today.aiComments,
    },
  ];
  return (
    <div className="stats-metric-strip">
      {items.map((item) => (
        <section className="stats-metric-cell" key={item.key}>
          <span className="stats-metric-label">{item.label}</span>
          <div className="stats-metric-value">
            <strong>{item.total}</strong>
            <small>{t('readingStats.metrics.todayDelta', { count: item.today })}</small>
          </div>
        </section>
      ))}
    </div>
  );
}

type ActivityStampFilter =
  | 'unstarted'
  | 'empty'
  | 'level-1'
  | 'level-2'
  | 'level-3'
  | 'level-4'
  | 'special'
  | 'streak';

type ActivityCardState = {
  focusedIndex: number | null;
  hoveredIndex: number | null;
  hoverFilter: ActivityStampFilter | null;
  lockedFilter: ActivityStampFilter | null;
};

type ActivityCardEvent =
  | { type: 'dayFocused'; index: number }
  | { type: 'dayHovered'; index: number | null }
  | { type: 'filterHovered'; filter: ActivityStampFilter | null }
  | { type: 'filterToggled'; filter: ActivityStampFilter }
  | { type: 'filterCleared' };

function activityCardReducer(
  state: ActivityCardState,
  event: ActivityCardEvent,
): ActivityCardState {
  switch (event.type) {
    case 'dayFocused':
      return state.focusedIndex === event.index && state.hoveredIndex === null
        ? state
        : { ...state, focusedIndex: event.index, hoveredIndex: null };
    case 'dayHovered':
      return state.hoveredIndex === event.index ? state : { ...state, hoveredIndex: event.index };
    case 'filterHovered':
      return state.hoverFilter === event.filter ? state : { ...state, hoverFilter: event.filter };
    case 'filterToggled':
      return {
        ...state,
        lockedFilter: state.lockedFilter === event.filter ? null : event.filter,
      };
    case 'filterCleared':
      return state.lockedFilter === null && state.hoverFilter === null
        ? state
        : { ...state, hoverFilter: null, lockedFilter: null };
  }
}

const HEATMAP_ROW_COUNT = 7;

function nextHeatmapIndex(current: number, key: string, total: number): number | null {
  if (total <= 0) return null;
  const row = current % HEATMAP_ROW_COUNT;
  if (key === 'ArrowUp') return row > 0 ? current - 1 : current;
  if (key === 'ArrowDown')
    return row < HEATMAP_ROW_COUNT - 1 && current + 1 < total ? current + 1 : current;
  if (key === 'ArrowLeft')
    return current >= HEATMAP_ROW_COUNT ? current - HEATMAP_ROW_COUNT : current;
  if (key === 'ArrowRight')
    return current + HEATMAP_ROW_COUNT < total ? current + HEATMAP_ROW_COUNT : current;
  if (key === 'Home') return 0;
  if (key === 'End') return total - 1;
  return null;
}

function matchesActivityStampFilter(
  day: ActivityStamp,
  index: number,
  total: number,
  currentStreak: number,
  filter: ActivityStampFilter,
) {
  if (filter === 'unstarted') return day.status === 'unstarted';
  if (filter === 'empty') return day.status === 'empty' || day.status === 'today';
  if (filter === 'special') return day.special;
  if (filter === 'streak') return currentStreak > 0 && index >= total - currentStreak;
  return day.status === 'lit' && `level-${day.level}` === filter;
}

function StatsActivityCard({ data }: { data: ReadingStatsViewData }) {
  const { t } = useTranslation();
  const stamps = data.activityStamps;
  const stampRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const [cardState, dispatch] = useReducer(activityCardReducer, {
    focusedIndex: null,
    hoveredIndex: null,
    hoverFilter: null,
    lockedFilter: null,
  });

  const lastIndex = Math.max(0, stamps.length - 1);
  const focusedIndex =
    cardState.focusedIndex === null ? lastIndex : Math.min(cardState.focusedIndex, lastIndex);
  const previewIndex =
    cardState.hoveredIndex === null ? focusedIndex : Math.min(cardState.hoveredIndex, lastIndex);
  const previewDay = stamps[previewIndex] ?? null;
  const activeFilter = cardState.hoverFilter ?? cardState.lockedFilter;
  const streakFilterable = data.currentStreak > 0;

  const stampRows = Array.from({ length: HEATMAP_ROW_COUNT }, (_, rowIndex) =>
    stamps
      .map((day, index) => ({ day, index }))
      .filter(({ index }) => index % HEATMAP_ROW_COUNT === rowIndex),
  );

  function handleHeatmapKeyDown(event: React.KeyboardEvent<HTMLDivElement>) {
    if (stamps.length === 0) return;
    if (event.key === 'Escape' && cardState.lockedFilter) {
      event.preventDefault();
      dispatch({ type: 'filterCleared' });
      return;
    }
    const activeCellIndex = stampRefs.current.indexOf(
      document.activeElement as HTMLButtonElement | null,
    );
    const origin = activeCellIndex >= 0 ? activeCellIndex : focusedIndex;
    const next = nextHeatmapIndex(origin, event.key, stamps.length);
    if (next === null) return;
    event.preventDefault();
    dispatch({ type: 'dayFocused', index: next });
    stampRefs.current[next]?.focus();
  }

  const levelLegendItems: Array<{ filter: ActivityStampFilter; className: string; label: string }> =
    [
      {
        filter: 'empty',
        className: 'activity-stamp status-empty level-0',
        label: t('readingStats.activity.legend.empty'),
      },
      {
        filter: 'level-1',
        className: 'activity-stamp status-lit level-1',
        label: t('readingStats.activity.legend.level', { level: 1 }),
      },
      {
        filter: 'level-2',
        className: 'activity-stamp status-lit level-2',
        label: t('readingStats.activity.legend.level', { level: 2 }),
      },
      {
        filter: 'level-3',
        className: 'activity-stamp status-lit level-3',
        label: t('readingStats.activity.legend.level', { level: 3 }),
      },
      {
        filter: 'level-4',
        className: 'activity-stamp status-lit level-4',
        label: t('readingStats.activity.legend.level', { level: 4 }),
      },
    ];

  return (
    <div className="stats-activity-card">
      <button
        aria-pressed={streakFilterable ? cardState.lockedFilter === 'streak' : undefined}
        className={`stats-goal-card${streakFilterable ? ' is-interactive' : ''}${
          activeFilter === 'streak' ? ' is-filter-active' : ''
        }`}
        disabled={!streakFilterable}
        type="button"
        onMouseEnter={
          streakFilterable ? () => dispatch({ type: 'filterHovered', filter: 'streak' }) : undefined
        }
        onMouseLeave={
          streakFilterable ? () => dispatch({ type: 'filterHovered', filter: null }) : undefined
        }
        onClick={
          streakFilterable ? () => dispatch({ type: 'filterToggled', filter: 'streak' }) : undefined
        }
      >
        <div className="stats-goal-copy">
          <span>{t('readingStats.activity.sevenDayProgress')}</span>
          <strong>
            {data.sevenDayProgress}
            <small>/7</small>
          </strong>
          <p>
            {data.sevenDayProgress >= 7
              ? t('readingStats.activity.sevenDayLit')
              : t('readingStats.activity.sevenDayRemaining', {
                  count: data.sevenDayRemaining,
                })}
          </p>
        </div>
        <i className="activity-stamp status-lit level-4 is-special" aria-hidden="true" />
      </button>
      <div className="stats-goal-steps" aria-hidden="true">
        {Array.from({ length: 7 }, (_, index) => (
          <span className={index < data.sevenDayProgress ? 'is-lit' : ''} key={index} />
        ))}
      </div>
      <div className="stats-map-heading">
        <h3>
          {data.hasLitStamp
            ? t('readingStats.activity.mapTitle')
            : t('readingStats.activity.mapEmptyTitle')}
        </h3>
        <p>{activityMapDescription(data.hasLitStamp, data.litStampCount, data.currentStreak)}</p>
      </div>
      <div
        className="activity-heatmap is-compact"
        role="grid"
        aria-label={t('readingStats.activity.mapAria')}
        onKeyDown={handleHeatmapKeyDown}
        onMouseLeave={() => dispatch({ type: 'dayHovered', index: null })}
      >
        {stampRows.map((row, rowIndex) => (
          <div className="activity-heatmap-row" key={rowIndex} role="row">
            {row.map(({ day, index }) => {
              const isFocused = index === focusedIndex;
              const isPreviewed = index === previewIndex;
              const isMatched =
                activeFilter !== null &&
                matchesActivityStampFilter(
                  day,
                  index,
                  stamps.length,
                  data.currentStreak,
                  activeFilter,
                );
              const filterClass =
                activeFilter === null ? '' : isMatched ? ' is-highlighted' : ' is-dimmed';
              return (
                <button
                  ref={(element) => {
                    stampRefs.current[index] = element;
                  }}
                  aria-label={activityStampLabel(day)}
                  aria-selected={isPreviewed}
                  className={`activity-stamp status-${day.status} level-${day.level}${
                    day.special ? ' is-special' : ''
                  }${isPreviewed ? ' is-active' : ''}${filterClass}`}
                  key={day.date}
                  role="gridcell"
                  tabIndex={isFocused ? 0 : -1}
                  title={activityStampTitle(day)}
                  type="button"
                  onClick={() => dispatch({ type: 'dayFocused', index })}
                  onFocus={() => dispatch({ type: 'dayFocused', index })}
                  onMouseEnter={() => dispatch({ type: 'dayHovered', index })}
                />
              );
            })}
          </div>
        ))}
      </div>
      {previewDay ? (
        <div className="activity-detail-bar" role="status" aria-live="polite">
          {activityStampTitle(previewDay)}
        </div>
      ) : null}
      <div
        className="activity-legend"
        role="group"
        aria-label={t('readingStats.activity.legend.filterGroup')}
      >
        <button
          aria-label={t('readingStats.activity.legend.unstarted')}
          aria-pressed={cardState.lockedFilter === 'unstarted'}
          className="activity-legend-button"
          type="button"
          onClick={() => dispatch({ type: 'filterToggled', filter: 'unstarted' })}
          onMouseEnter={() => dispatch({ type: 'filterHovered', filter: 'unstarted' })}
          onMouseLeave={() => dispatch({ type: 'filterHovered', filter: null })}
        >
          <span>{t('readingStats.activity.legend.unstarted')}</span>
          <i className="activity-stamp status-unstarted level-0" aria-hidden="true" />
        </button>
        <span className="activity-legend-label">{t('readingStats.activity.legend.low')}</span>
        {levelLegendItems.map((item) => (
          <button
            key={item.filter}
            aria-label={item.label}
            aria-pressed={cardState.lockedFilter === item.filter}
            className="activity-legend-button is-swatch"
            title={item.label}
            type="button"
            onClick={() => dispatch({ type: 'filterToggled', filter: item.filter })}
            onMouseEnter={() => dispatch({ type: 'filterHovered', filter: item.filter })}
            onMouseLeave={() => dispatch({ type: 'filterHovered', filter: null })}
          >
            <i className={item.className} aria-hidden="true" />
          </button>
        ))}
        <span className="activity-legend-label">{t('readingStats.activity.legend.high')}</span>
        <button
          aria-label={t('readingStats.activity.legend.sevenDay')}
          aria-pressed={cardState.lockedFilter === 'special'}
          className="activity-legend-button activity-legend-special"
          type="button"
          onClick={() => dispatch({ type: 'filterToggled', filter: 'special' })}
          onMouseEnter={() => dispatch({ type: 'filterHovered', filter: 'special' })}
          onMouseLeave={() => dispatch({ type: 'filterHovered', filter: null })}
        >
          <i className="activity-stamp status-lit level-4 is-special" aria-hidden="true" />
          <span>{t('readingStats.activity.legend.sevenDay')}</span>
        </button>
      </div>
    </div>
  );
}

function StatsInsights({ data, onReady }: { data: ReadingStatsViewData; onReady: () => void }) {
  const { t } = useTranslation();
  const reportReady = useCallback(
    (insights: HTMLElement | null) => {
      if (insights) onReady();
    },
    [onReady],
  );

  return (
    <section ref={reportReady} className="stats-insights">
      <div className="stats-section-heading">
        <h3>{t('readingStats.insights.title')}</h3>
        <p>{t('readingStats.insights.description')}</p>
      </div>
      <div className="stats-insight-list">
        {data.insights.map((insight) => (
          <p key={insight.id}>{insight.text}</p>
        ))}
      </div>
    </section>
  );
}

function StatsDeferredSkeleton() {
  return (
    <section className="stats-visual-grid" aria-busy="true">
      <StatsChartSkeleton />
      <div className="stats-activity-card stats-deferred-card">
        <span />
        <span />
        <span />
      </div>
    </section>
  );
}

function StatsChartSkeleton() {
  const { t } = useTranslation();
  return (
    <div className="stats-chart-card stats-chart-skeleton" aria-busy="true">
      <div className="stats-section-heading">
        <h3>{t('readingStats.chart.trendTitle')}</h3>
        <p>{t('readingStats.chart.loading')}</p>
      </div>
      <div className="stats-chart-skeleton-lines" aria-hidden="true">
        <span />
        <span />
        <span />
      </div>
    </div>
  );
}

type StatsLoadPhase = (typeof statsLoadPhases)[keyof typeof statsLoadPhases];

type ReadingStatsTabsState = { source: 'local' | 'weread'; view: 'reading' | 'usage' };

type ReadingStatsTabsEvent =
  | { type: 'sourceSelected'; source: ReadingStatsTabsState['source'] }
  | { type: 'viewSelected'; view: ReadingStatsTabsState['view'] };

function readingStatsTabsReducer(
  state: ReadingStatsTabsState,
  event: ReadingStatsTabsEvent,
): ReadingStatsTabsState {
  switch (event.type) {
    case 'sourceSelected':
      return { ...state, source: event.source };
    case 'viewSelected':
      return { ...state, view: event.view };
  }
}

// Each phase is recorded once per navigation; nothing is recorded without a navigation start.
function recordStatsPhaseOnce(
  recorded: Map<StatsLoadPhase, number | undefined>,
  phase: StatsLoadPhase,
  navigationStartedAt: number | undefined,
  data: Record<string, unknown>,
) {
  if (recorded.get(phase) === navigationStartedAt) return false;
  recorded.set(phase, navigationStartedAt);
  recordStatsLoadTiming(phase, navigationStartedAt, data);
  return true;
}

function recordStatsReadyOnce(
  recorded: Map<StatsLoadPhase, number | undefined>,
  navigationStartedAt: number | undefined,
  data: ReadingStatsViewData,
  articleCount: number,
) {
  if (
    recorded.get(statsLoadPhases.chartReady) !== navigationStartedAt ||
    recorded.get(statsLoadPhases.contentReady) !== navigationStartedAt
  )
    return;
  recordStatsPhaseOnce(recorded, statsLoadPhases.ready, navigationStartedAt, {
    activityDays: data.activityDays.length,
    articleCount,
    insightCount: data.insights.length,
    recordedDays: data.recordedDays,
  });
}

function recordStatsLoadTiming(
  phase: StatsLoadPhase,
  navigationStartedAt: number | undefined,
  data: Record<string, unknown>,
) {
  recordStatsTiming(phase, {
    elapsedMs: navigationStartedAt ? rendererPerformanceElapsedMs(navigationStartedAt) : undefined,
    phase,
    ...data,
  });
}
