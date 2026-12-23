import { HugeiconsIcon } from '@hugeicons/react';
import {
  Activity01Icon,
  ArrowDown01Icon,
  Calendar01Icon,
  FilterIcon,
  Refresh01Icon,
  Route01Icon,
} from '@hugeicons/core-free-icons';
import React, { useMemo, useReducer } from 'react';
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query';
import { addDays, format } from 'date-fns';
import type { DateRange } from 'react-day-picker';
import {
  assistantExecutionModes,
  assistantExecutionStatuses,
  assistantExecutionTaskTypes,
  errorMessageOrFallback,
  normalizeUiLanguage,
  resolveAgentPresetId,
  type Agent,
  type LlmProvider,
} from '@yomitomo/shared';
import type {
  AssistantExecutionQueryInput,
  AssistantExecutionRunDetail,
  AssistantExecutionRunListItem,
  AssistantExecutionSummary,
} from '../../../preload';
import { AvatarImage, PanelHeader } from './app-ui';
import { MorphText } from '@yomitomo/reader-ui/animated-number';
import { resolveAgentPersonaAssets } from '../settings/agent-persona-assets';
import { providerLogoMap } from '../settings/app-settings-provider-assets';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { Button } from '../components/ui/button';
import { Calendar } from '../components/ui/calendar';
import { MiddleEllipsisText } from '../components/ui/middle-ellipsis';
import { Popover, PopoverContent, PopoverTrigger } from '../components/ui/popover';
import { Select, SelectContent, SelectItem, SelectTrigger } from '../components/ui/select';
import { useTranslation } from 'react-i18next';
import { getDesktopApi } from './app-desktop-api';

type DiagnosticsProps = {
  agents: Agent[];
  providers: LlmProvider[];
};

type DiagnosticsFilters = {
  range: DateRange;
  agentId: string;
  providerModel: string;
  taskType: string;
  status: string;
  requestedMode: string;
  effectiveMode: string;
};

const allValue = '__all__';
type Translate = ReturnType<typeof useTranslation>['t'];

const noRuns: AssistantExecutionRunListItem[] = [];

type TracePanelState = {
  expandedId: string;
  filters: DiagnosticsFilters;
  query: AssistantExecutionQueryInput;
};

type TracePanelEvent =
  | { type: 'filtersChanged'; filters: DiagnosticsFilters }
  | { type: 'refreshed'; query: AssistantExecutionQueryInput }
  | { type: 'runToggled'; runId: string };

function tracePanelReducer(state: TracePanelState, event: TracePanelEvent): TracePanelState {
  switch (event.type) {
    case 'filtersChanged':
      return { ...state, filters: event.filters };
    case 'refreshed':
      return { ...state, query: event.query };
    case 'runToggled':
      return { ...state, expandedId: state.expandedId === event.runId ? '' : event.runId };
  }
}

function initialTracePanelState(): TracePanelState {
  const filters = defaultFilters();
  return { expandedId: '', filters, query: queryInput(filters) };
}

function assistantExecutionsQuery(query: AssistantExecutionQueryInput) {
  return queryOptions({
    queryKey: ['diagnostics', 'assistantExecutions', query],
    queryFn: async () => {
      const [runs, summary] = await Promise.all([
        getDesktopApi().diagnostics.assistantExecutions.list(query),
        getDesktopApi().diagnostics.assistantExecutions.summarize(query),
      ]);
      return { runs, summary };
    },
  });
}

// A loaded run detail is kept until the user retries it.
function assistantExecutionDetailQuery(runId: string) {
  return queryOptions({
    queryKey: ['diagnostics', 'assistantExecutionDetail', runId],
    queryFn: async () =>
      (await getDesktopApi().diagnostics.assistantExecutions.getDetail(runId)) ?? null,
    staleTime: Infinity,
  });
}

const aiUsageQuery = queryOptions({
  queryKey: ['diagnostics', 'aiUsage'],
  queryFn: () => getDesktopApi().diagnostics.assistantExecutions.summarize(recentWindowQuery()),
});

export function AiTraceSettingsPanel({ agents, providers }: DiagnosticsProps) {
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();
  const [{ expandedId, filters, query }, dispatch] = useReducer(
    tracePanelReducer,
    undefined,
    initialTracePanelState,
  );
  const executions = useQuery(assistantExecutionsQuery(query));
  const runDetail = useQuery({
    ...assistantExecutionDetailQuery(expandedId),
    enabled: Boolean(expandedId),
  });
  const runs = executions.data?.runs ?? noRuns;
  const summary = executions.data?.summary ?? null;
  const busy = executions.isFetching;
  const error = executions.error
    ? errorMessageOrFallback(executions.error, t('diagnostics.traceReadFailed'))
    : '';
  const runDetailError = runDetail.error
    ? errorMessageOrFallback(runDetail.error, t('diagnostics.traceReadFailed'))
    : runDetail.data === null
      ? t('diagnostics.traceReadFailed')
      : '';

  const options = useDiagnosticsOptions(runs, agents, providers, t);
  const agentById = useAgentMap(agents);

  function refresh() {
    const nextQuery = queryInput(filters);
    dispatch({ type: 'refreshed', query: nextQuery });
    void queryClient.refetchQueries({
      queryKey: assistantExecutionsQuery(nextQuery).queryKey,
      exact: true,
    });
  }

  return (
    <div className="settings-panel diagnostics-panel">
      <PanelHeader
        icon={<HugeiconsIcon icon={Route01Icon} size={20} />}
        title={t('diagnostics.traceTitle')}
        description={t('diagnostics.traceDescription')}
      />
      <DiagnosticsToolbar
        filters={filters}
        options={options}
        showModeFilters
        busy={busy}
        onChange={(nextFilters) => dispatch({ type: 'filtersChanged', filters: nextFilters })}
        onRefresh={refresh}
      />
      <DiagnosticsSummaryCards locale={i18n.language} summary={summary} />
      {error ? <DiagnosticsStatus status="error" message={error} onRetry={refresh} /> : null}
      {!error && !busy && runs.length === 0 ? (
        <DiagnosticsStatus message={t('diagnostics.noRuns')} />
      ) : null}
      {runs.length > 0 ? (
        <div className="diagnostics-run-list" aria-label={t('diagnostics.runList')}>
          <div className="diagnostics-run-table-head" aria-hidden="true">
            <span />
            <span>{t('diagnostics.assistant')}</span>
            <span>{t('diagnostics.task')}</span>
            <span>{t('diagnostics.effectiveMode')}</span>
            <span>{t('diagnostics.model')}</span>
            <span>{t('diagnostics.status')}</span>
            <span className="is-numeric">{t('diagnostics.tokens')}</span>
            <span className="is-numeric">{t('diagnostics.estimatedTotalCost')}</span>
            <span />
          </div>
          {runs.map((run) => {
            const expanded = expandedId === run.id;
            return (
              <section
                className={expanded ? 'diagnostics-run-card is-expanded' : 'diagnostics-run-card'}
                key={run.id}
              >
                <button
                  aria-expanded={expanded}
                  className="diagnostics-run-header"
                  type="button"
                  onClick={() => dispatch({ type: 'runToggled', runId: run.id })}
                >
                  <span className={`diagnostics-status-dot is-${run.status}`} aria-hidden="true" />
                  <AgentIdentity agent={agentById.get(run.agentId)} fallbackName={agentName(run)}>
                    <em>{formatDateTime(run.createdAt)}</em>
                  </AgentIdentity>
                  <span className="diagnostics-run-task">{run.taskType}</span>
                  <span className="diagnostics-run-mode">{run.effectiveMode}</span>
                  <MiddleEllipsisText
                    className="diagnostics-run-model"
                    mode="identifier"
                    value={`${run.providerName} / ${run.modelName}`}
                  />
                  <span>{statusLabel(run)}</span>
                  <span className="is-numeric">
                    {formatTokens(run.usage.totalTokens, i18n.language)}
                  </span>
                  <span className="is-numeric">
                    {formatCost(
                      run.estimatedCostMicros,
                      run.currency,
                      t('diagnostics.missingCost'),
                    )}
                  </span>
                  <HugeiconsIcon
                    className={
                      expanded ? 'diagnostics-run-chevron is-expanded' : 'diagnostics-run-chevron'
                    }
                    icon={ArrowDown01Icon}
                    size={16}
                  />
                </button>
                {expanded ? (
                  <TraceRunDetails
                    busy={runDetail.isFetching}
                    detail={runDetail.data ?? undefined}
                    error={runDetailError}
                    run={run}
                    onRetry={() => void runDetail.refetch()}
                  />
                ) : null}
              </section>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}

const AI_USAGE_WINDOW_DAYS = 70;

export function AiUsagePanel({ agents }: { agents: Agent[] }) {
  const { t, i18n } = useTranslation();
  const usage = useQuery(aiUsageQuery);
  const byAgent = usage.data?.byAgent ?? [];
  const busy = usage.isFetching;
  const error = usage.error
    ? errorMessageOrFallback(usage.error, t('diagnostics.usageReadFailed'))
    : '';
  const agentById = useAgentMap(agents);

  function refresh() {
    void usage.refetch();
  }

  const totals = usage.data?.totals || emptyTotals();
  return (
    <div className="stats-ai-usage">
      <div className="stats-ai-usage-bar">
        <p className="stats-ai-usage-caption">
          {t('diagnostics.usageCaption', { days: AI_USAGE_WINDOW_DAYS })}
        </p>
        <Button
          className={busy ? 'stats-ai-usage-refresh is-loading' : 'stats-ai-usage-refresh'}
          disabled={busy}
          type="button"
          variant="secondary"
          onClick={refresh}
        >
          <HugeiconsIcon icon={Refresh01Icon} size={15} />
          {t('diagnostics.refresh')}
        </Button>
      </div>
      <div className="stats-start-overview">
        <section className="stats-status-card">
          <span>{t('diagnostics.estimatedCost')}</span>
          <strong>
            {formatCost(totals.estimatedCostMicros, 'USD', t('diagnostics.missingCost'))}
          </strong>
        </section>
        <section className="stats-status-card">
          <span>{t('diagnostics.totalTokens')}</span>
          <strong>{formatTokens(totals.usage.totalTokens, i18n.language)}</strong>
        </section>
        <section className="stats-status-card">
          <span>{t('diagnostics.callCount')}</span>
          <strong>{formatNumber(totals.runCount, i18n.language)}</strong>
        </section>
      </div>
      {totals.missingCostCount > 0 ? (
        <p className="stats-ai-usage-note">
          {t('diagnostics.missingCostNote', {
            count: formatNumber(totals.missingCostCount, i18n.language),
          })}
        </p>
      ) : null}
      <section className="stats-ai-usage-agents">
        <div className="stats-section-heading">
          <h3>{t('diagnostics.byAgent')}</h3>
          <p>{t('diagnostics.sortByEstimatedCost')}</p>
        </div>
        {error ? (
          <DiagnosticsStatus status="error" message={error} onRetry={refresh} />
        ) : byAgent.length === 0 ? (
          <DiagnosticsStatus
            message={
              busy
                ? t('diagnostics.loadingUsage')
                : t('diagnostics.noUsage', { days: AI_USAGE_WINDOW_DAYS })
            }
          />
        ) : (
          <div className="stats-ai-usage-list">
            <div className="stats-ai-usage-head" aria-hidden="true">
              <span>{t('diagnostics.assistant')}</span>
              <span className="is-numeric">{t('diagnostics.call')}</span>
              <span className="is-numeric">{t('diagnostics.estimatedCost')}</span>
            </div>
            {byAgent.map((group) => (
              <div className="stats-ai-usage-row" key={group.key}>
                <AgentIdentity agent={agentById.get(group.key)} fallbackName={group.label} />
                <strong className="stats-ai-usage-cell is-numeric">
                  {formatNumber(group.runCount, i18n.language)}
                </strong>
                <strong className="stats-ai-usage-cell is-numeric">
                  {formatCost(group.estimatedCostMicros, 'USD', t('diagnostics.missingCost'))}
                </strong>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

function DiagnosticsToolbar({
  filters,
  options,
  showModeFilters = false,
  busy,
  extraControl,
  onChange,
  onRefresh,
}: {
  filters: DiagnosticsFilters;
  options: DiagnosticsOptions;
  showModeFilters?: boolean;
  busy: boolean;
  extraControl?: React.ReactNode;
  onChange: (filters: DiagnosticsFilters) => void;
  onRefresh: () => void;
}) {
  const { t } = useTranslation();
  const extraFilterCount = [
    filters.providerModel !== allValue,
    filters.taskType !== allValue,
    showModeFilters && filters.requestedMode !== allValue,
    showModeFilters && filters.effectiveMode !== allValue,
  ].filter(Boolean).length;

  return (
    <div className="diagnostics-filter-panel">
      <div className="diagnostics-toolbar">
        <DateRangePicker
          value={filters.range}
          onChange={(range) => onChange({ ...filters, range })}
        />
        <FilterSelect
          label={t('diagnostics.assistant')}
          value={filters.agentId}
          options={options.agents}
          onChange={(agentId) => onChange({ ...filters, agentId })}
        />
        <FilterSelect
          label={t('diagnostics.status')}
          value={filters.status}
          options={[
            { value: allValue, label: t('diagnostics.allStatus') },
            ...assistantExecutionStatuses.map((status) => ({ value: status, label: status })),
          ]}
          onChange={(status) => onChange({ ...filters, status })}
        />
        <Popover>
          <PopoverTrigger asChild>
            <Button
              className={
                extraFilterCount > 0
                  ? 'diagnostics-more-filters-trigger is-active'
                  : 'diagnostics-more-filters-trigger'
              }
              type="button"
              variant="outline"
            >
              <HugeiconsIcon icon={FilterIcon} size={14} />
              <span>{t('diagnostics.moreFilters')}</span>
              {extraFilterCount > 0 ? (
                <span className="diagnostics-more-filters-badge">{extraFilterCount}</span>
              ) : null}
            </Button>
          </PopoverTrigger>
          <PopoverContent className="diagnostics-more-filters-popover" align="start">
            <FilterSelect
              label={t('diagnostics.model')}
              value={filters.providerModel}
              options={options.providerModels}
              contentClassName="diagnostics-provider-select-content"
              onChange={(providerModel) => onChange({ ...filters, providerModel })}
            />
            <FilterSelect
              label={t('diagnostics.task')}
              value={filters.taskType}
              options={options.taskTypes}
              onChange={(taskType) => onChange({ ...filters, taskType })}
            />
            {showModeFilters ? (
              <>
                <FilterSelect
                  label={t('diagnostics.requestedMode')}
                  value={filters.requestedMode}
                  options={options.modes}
                  onChange={(requestedMode) => onChange({ ...filters, requestedMode })}
                />
                <FilterSelect
                  label={t('diagnostics.effectiveMode')}
                  value={filters.effectiveMode}
                  options={options.modes}
                  onChange={(effectiveMode) => onChange({ ...filters, effectiveMode })}
                />
              </>
            ) : null}
          </PopoverContent>
        </Popover>
        {extraControl}
        <Button
          className={busy ? 'diagnostics-refresh is-loading' : 'diagnostics-refresh'}
          disabled={busy}
          type="button"
          onClick={onRefresh}
        >
          <HugeiconsIcon icon={Refresh01Icon} size={15} />
          {t('diagnostics.query')}
        </Button>
      </div>
    </div>
  );
}

function DateRangePicker({
  value,
  onChange,
}: {
  value: DateRange;
  onChange: (range: DateRange) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="diagnostics-filter-field diagnostics-date-field">
      <span>{t('diagnostics.timeRange')}</span>
      <Popover>
        <PopoverTrigger asChild>
          <Button className="diagnostics-date-trigger" variant="outline" type="button">
            <HugeiconsIcon icon={Calendar01Icon} size={15} />
            {dateRangeLabel(value, t)}
          </Button>
        </PopoverTrigger>
        <PopoverContent className="diagnostics-calendar-popover" align="start">
          <Calendar
            mode="range"
            numberOfMonths={2}
            selected={value}
            onSelect={(range) => onChange(range || defaultDateRange())}
          />
        </PopoverContent>
      </Popover>
    </div>
  );
}

function FilterSelect({
  label,
  value,
  options,
  contentClassName,
  onChange,
}: {
  label: string;
  value: string;
  options: DiagnosticsOption[];
  contentClassName?: string;
  onChange: (value: string) => void;
}) {
  const selectedOption = options.find((option) => option.value === value) || options[0];
  return (
    <div className="diagnostics-filter-field">
      <span>{label}</span>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger className="diagnostics-select-trigger" aria-label={label}>
          <DiagnosticsOptionContent option={selectedOption} />
        </SelectTrigger>
        <SelectContent className={`diagnostics-select-content ${contentClassName || ''}`}>
          {options.map((option) => (
            <SelectItem className="diagnostics-select-item" key={option.value} value={option.value}>
              <DiagnosticsOptionContent option={option} />
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

function DiagnosticsSummaryCards({
  locale,
  summary,
}: {
  locale: string;
  summary: AssistantExecutionSummary | null;
}) {
  const { t } = useTranslation();
  const totals = summary?.totals || emptyTotals();
  return (
    <div className="diagnostics-summary-grid">
      <SummaryCard
        label={t('diagnostics.executions')}
        value={formatNumber(totals.runCount, locale)}
      />
      <SummaryCard
        label={t('diagnostics.status')}
        value={`${totals.successCount} / ${totals.fallbackCount} / ${totals.errorCount}`}
        hint={t('diagnostics.statusBreakdown')}
      />
      <SummaryCard
        label={t('diagnostics.totalTokens')}
        value={formatTokens(totals.usage.totalTokens, locale)}
      />
      <SummaryCard
        label={t('diagnostics.estimatedTotalCost')}
        value={formatCost(totals.estimatedCostMicros, 'USD', t('diagnostics.missingCost'))}
      />
      <SummaryCard
        label={t('diagnostics.missingCost')}
        value={formatNumber(totals.missingCostCount, locale)}
      />
      <SummaryCard
        label={t('diagnostics.averageDuration')}
        value={formatDuration(totals.averageDurationMs)}
      />
    </div>
  );
}

function SummaryCard({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <section className="diagnostics-summary-card">
      <span>{label}</span>
      <strong>
        <MorphText value={value} />
      </strong>
      {hint ? <em>{hint}</em> : null}
    </section>
  );
}

function TraceRunDetails({
  busy,
  detail,
  error,
  run,
  onRetry,
}: {
  busy: boolean;
  detail?: AssistantExecutionRunDetail;
  error?: string;
  run: AssistantExecutionRunListItem;
  onRetry: () => void;
}) {
  const { t, i18n } = useTranslation();
  const steps = detail?.safeSteps || [];
  return (
    <div className="diagnostics-run-details">
      <div className="diagnostics-usage-grid">
        <UsageCell
          label={t('diagnostics.usageInput')}
          locale={i18n.language}
          value={run.usage.inputTokens}
        />
        <UsageCell
          label={t('diagnostics.usageOutput')}
          locale={i18n.language}
          value={run.usage.outputTokens}
        />
        <UsageCell
          label={t('diagnostics.usageCached')}
          locale={i18n.language}
          value={run.usage.cachedInputTokens}
        />
        <UsageCell
          label={t('diagnostics.usageCacheWrite')}
          locale={i18n.language}
          value={run.usage.cacheWriteTokens}
        />
        <UsageCell
          label={t('diagnostics.usageReasoning')}
          locale={i18n.language}
          value={run.usage.reasoningTokens}
        />
        <UsageCell
          label={t('diagnostics.usageTotal')}
          locale={i18n.language}
          value={run.usage.totalTokens}
        />
      </div>
      {busy && !detail ? (
        <DiagnosticsStatus message={t('diagnostics.loadingTraceDetail')} />
      ) : error && !detail ? (
        <DiagnosticsStatus status="error" message={error} onRetry={onRetry} />
      ) : steps.length > 0 ? (
        <div className="diagnostics-step-list">
          {steps.map((step) => (
            <div className="diagnostics-step-row" key={`${run.id}:${step.stepIndex}`}>
              <strong>#{step.stepIndex}</strong>
              <span>{step.eventType}</span>
              <ReaderTooltip align="start" content={step.toolName || ''} onlyWhenTruncated>
                <span>{step.toolName || ''}</span>
              </ReaderTooltip>
              <span className="is-numeric">{formatDuration(step.latencyMs)}</span>
              <span className="is-numeric">
                {t('diagnostics.results', { count: step.resultCount })}
              </span>
              <ReaderTooltip align="start" content={step.failureReason || ''} onlyWhenTruncated>
                <em>{step.failureReason || ''}</em>
              </ReaderTooltip>
            </div>
          ))}
        </div>
      ) : (
        <p className="diagnostics-muted">{t('diagnostics.noTraceSteps')}</p>
      )}
    </div>
  );
}

function UsageCell({ label, locale, value }: { label: string; locale: string; value: number }) {
  return (
    <span>
      <em>{label}</em>
      <strong>{formatTokens(value, locale)}</strong>
    </span>
  );
}

function DiagnosticsStatus({
  message,
  status,
  onRetry,
}: {
  message: string;
  status?: 'error';
  onRetry?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className={status === 'error' ? 'diagnostics-status is-error' : 'diagnostics-status'}>
      <HugeiconsIcon icon={Activity01Icon} size={16} />
      <span>{message}</span>
      {onRetry ? (
        <Button size="sm" variant="outline" type="button" onClick={onRetry}>
          {t('diagnostics.retry')}
        </Button>
      ) : null}
    </div>
  );
}

type DiagnosticsOption =
  | { value: string; label: string; kind?: 'plain' }
  | { value: string; label: string; kind: 'agent'; agent?: Agent }
  | { value: string; label: string; kind: 'provider'; provider?: LlmProvider };

type DiagnosticsOptions = {
  agents: DiagnosticsOption[];
  providerModels: DiagnosticsOption[];
  taskTypes: DiagnosticsOption[];
  modes: DiagnosticsOption[];
};

function useAgentMap(agents: Agent[]) {
  return useMemo(() => new Map(agents.map((agent) => [agent.id, agent])), [agents]);
}

function AgentIdentity({
  agent,
  fallbackName,
  children,
}: {
  agent?: Agent;
  fallbackName: string;
  children?: React.ReactNode;
}) {
  const { i18n } = useTranslation();
  const name = agent?.nickname || fallbackName;
  const fallback = (name || agent?.username || '?').trim().slice(0, 1).toUpperCase() || '?';
  const personaAvatar = agent
    ? resolveAgentPersonaAssets(normalizeUiLanguage(i18n.language), resolveAgentPresetId(agent))
        ?.avatar
    : undefined;
  return (
    <span className="diagnostics-agent-identity">
      <AvatarImage
        className="diagnostics-agent-avatar"
        fallback={fallback}
        value={personaAvatar || agent?.avatar || fallback}
      />
      <span className="diagnostics-agent-copy">
        <strong>{name}</strong>
        {children}
      </span>
    </span>
  );
}

function DiagnosticsOptionContent({ option }: { option?: DiagnosticsOption }) {
  if (!option) return <span className="diagnostics-option-label" />;
  if (option.kind === 'agent') {
    return <AgentIdentity agent={option.agent} fallbackName={option.label} />;
  }
  if (option.kind === 'provider') {
    return <ProviderIdentity provider={option.provider} fallbackName={option.label} />;
  }
  return <span className="diagnostics-option-label">{option.label}</span>;
}

function ProviderIdentity({
  provider,
  fallbackName,
}: {
  provider?: LlmProvider;
  fallbackName: string;
}) {
  const name = provider?.name || fallbackName;
  const logo = provider?.logo ? providerLogoMap[provider.logo] : undefined;
  return (
    <span className="diagnostics-provider-identity">
      {logo ? (
        <img className="diagnostics-provider-logo" src={logo} alt="" />
      ) : (
        <span className="diagnostics-provider-logo" aria-hidden="true">
          {name.trim().slice(0, 1).toUpperCase() || '?'}
        </span>
      )}
      <span className="diagnostics-provider-name">{name}</span>
    </span>
  );
}

function useDiagnosticsOptions(
  runs: AssistantExecutionRunListItem[],
  agents: Agent[],
  providers: LlmProvider[],
  t: Translate,
): DiagnosticsOptions {
  return useMemo(() => {
    const providerById = new Map(providers.map((provider) => [provider.id, provider]));
    const providerModels = uniqueOptions([
      ...providers.map((provider) => ({
        value: providerModelValue(provider.id, ''),
        label: provider.name,
        kind: 'provider' as const,
        provider,
      })),
      ...runs.map((run) => ({
        value: providerModelValue(run.providerId, ''),
        label: run.providerName,
        kind: 'provider' as const,
        provider: providerById.get(run.providerId),
      })),
    ]);
    return {
      agents: [
        { value: allValue, label: t('diagnostics.allAssistants') },
        ...agents.map((agent) => ({
          value: agent.id,
          label: agent.nickname,
          kind: 'agent' as const,
          agent,
        })),
      ],
      providerModels: [{ value: allValue, label: t('diagnostics.allModels') }, ...providerModels],
      taskTypes: uniqueOptions([
        { value: allValue, label: t('diagnostics.allTasks') },
        ...assistantExecutionTaskTypes.map((taskType) => ({
          value: taskType,
          label: taskType,
        })),
      ]),
      modes: [
        { value: allValue, label: t('diagnostics.allModes') },
        ...assistantExecutionModes.map((mode) => ({ value: mode, label: mode })),
      ],
    };
  }, [agents, providers, runs, t]);
}

function queryInput(filters: DiagnosticsFilters): AssistantExecutionQueryInput {
  const [providerId, modelName] =
    filters.providerModel === allValue ? ['', ''] : filters.providerModel.split('::');
  const from = filters.range.from || addDays(new Date(), -6);
  const to = filters.range.to || new Date();
  return {
    from: startOfDayIso(from),
    to: endOfDayIso(to),
    agentId: emptyIfAll(filters.agentId),
    providerId: providerId || undefined,
    modelName: modelName || undefined,
    taskType: assistantExecutionTaskTypes.find((taskType) => taskType === filters.taskType),
    status:
      filters.status === allValue
        ? 'all'
        : assistantExecutionStatuses.find((status) => status === filters.status),
    requestedMode: assistantExecutionModes.find((mode) => mode === filters.requestedMode),
    effectiveMode: assistantExecutionModes.find((mode) => mode === filters.effectiveMode),
    limit: 200,
  };
}

function defaultFilters(): DiagnosticsFilters {
  return {
    range: defaultDateRange(),
    agentId: allValue,
    providerModel: allValue,
    taskType: allValue,
    status: allValue,
    requestedMode: allValue,
    effectiveMode: allValue,
  };
}

function defaultDateRange(): DateRange {
  return { from: addDays(new Date(), -6), to: new Date() };
}

function recentWindowQuery(): AssistantExecutionQueryInput {
  return {
    from: startOfDayIso(addDays(new Date(), -(AI_USAGE_WINDOW_DAYS - 1))),
    to: endOfDayIso(new Date()),
    status: 'all',
  };
}

function emptyTotals(): AssistantExecutionSummary['totals'] {
  return {
    runCount: 0,
    successCount: 0,
    fallbackCount: 0,
    errorCount: 0,
    usage: {
      inputTokens: 0,
      outputTokens: 0,
      reasoningTokens: 0,
      cachedInputTokens: 0,
      cacheWriteTokens: 0,
      totalTokens: 0,
    },
    estimatedCostMicros: 0,
    missingCostCount: 0,
  };
}

function uniqueOptions<T extends { value: string; label: string }>(options: T[]) {
  const seen = new Set<string>();
  return options.filter((option) => {
    if (seen.has(option.value)) return false;
    seen.add(option.value);
    return true;
  });
}

function providerModelValue(providerId: string, modelName: string) {
  return `${providerId}::${modelName}`;
}

function emptyIfAll(value: string) {
  return value === allValue ? undefined : value;
}

function startOfDayIso(date: Date) {
  const next = new Date(date);
  next.setHours(0, 0, 0, 0);
  return next.toISOString();
}

function endOfDayIso(date: Date) {
  const next = new Date(date);
  next.setHours(23, 59, 59, 999);
  return next.toISOString();
}

function dateRangeLabel(range: DateRange, t: Translate) {
  if (!range.from) return t('diagnostics.chooseTimeRange');
  if (!range.to) return format(range.from, 'yyyy/MM/dd');
  return `${format(range.from, 'yyyy/MM/dd')} - ${format(range.to, 'yyyy/MM/dd')}`;
}

function agentName(run: AssistantExecutionRunListItem) {
  return run.agentNickname || (run.agentUsername ? `@${run.agentUsername}` : run.agentId);
}

function statusLabel(run: AssistantExecutionRunListItem) {
  return run.fallbackReason ? `${run.status}: ${run.fallbackReason}` : run.status;
}

function formatDateTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : format(date, 'yyyy/MM/dd HH:mm');
}

function formatNumber(value: number, locale: string) {
  return new Intl.NumberFormat(locale).format(value);
}

function formatTokens(value: number, locale: string) {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`;
  if (value >= 1_000) return `${(value / 1_000).toFixed(1)}K`;
  return formatNumber(value, locale);
}

function formatCost(value: number | undefined, currency: string | undefined, missingLabel: string) {
  if (value === undefined) return missingLabel;
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: currency || 'USD',
    maximumFractionDigits: 6,
  }).format(value / 1_000_000);
}

function formatDuration(value: number | undefined) {
  if (value === undefined) return '-';
  if (value >= 1000) return `${(value / 1000).toFixed(1)}s`;
  return `${value}ms`;
}
