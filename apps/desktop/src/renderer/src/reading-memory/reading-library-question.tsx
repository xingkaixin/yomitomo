import { useCallback, useReducer, useRef } from 'react';
import { useReadingMemoryStatus } from './use-reading-memory-status';
import { useTranslation } from 'react-i18next';
import type { Collection, ReadingEvidenceScope, ReadingJudgmentClaim } from '@yomitomo/shared';
import type { ReadingLibraryAnswerResult, ReadingLibraryContext } from '../../../ipc-contract';
import { Button } from '../components/ui/button';
import { ShimmeringText } from '../components/ui/shimmering-text';
import { Textarea } from '../components/ui/textarea';
import type { ReadingEvidenceSourceTarget } from '../shell/app-reading-types';
import { useOptionalAppSessionStoreApi } from '../shell/app-session';
import { ReadingLibraryAnswer } from './reading-library-answer';
import { ReadingLibraryThoughtDraft } from './reading-library-thought-draft';
import { ReadingMemoryEvidenceCard } from './reading-memory-evidence-card';
import {
  ReadingMemorySourcePicker,
  type ReadingMemorySourceSelection,
} from './reading-memory-source-picker';
import { useReadingLibraryQuestion } from './use-reading-library-question';
import './reading-library-question.css';

type ScopeSelection =
  | { kind: 'library' }
  | { kind: 'collection'; id: string }
  | { kind: 'sources'; sources: ReadingMemorySourceSelection[] };

const localFailureLabels = {
  input_too_large: 'readingMemory.inputTooLarge',
  unconfigured: 'readingMemory.noProvider',
  no_evidence: 'readingMemory.evidenceChanged',
  failed: 'readingMemory.library.generationFailed',
} as const;

export function ReadingLibraryQuestion({
  collections,
  catalogRevision,
  onOpenEvidenceSource,
  onOpenLocalModelSettings,
  onOpenModelSettings,
}: {
  collections: Collection[];
  catalogRevision: unknown;
  onOpenEvidenceSource: (target: ReadingEvidenceSourceTarget) => void;
  onOpenLocalModelSettings?: () => void;
  onOpenModelSettings?: () => void;
}) {
  const { t } = useTranslation();
  const appSessionStore = useOptionalAppSessionStoreApi();
  const openModelSettings = () => {
    if (onOpenModelSettings) onOpenModelSettings();
    else appSessionStore?.getState().actions.openSettingsSection('models');
  };
  const openLocalModelSettings = () => {
    if (onOpenLocalModelSettings) onOpenLocalModelSettings();
    else appSessionStore?.getState().actions.openSettingsSection('models', 'local-memory');
  };
  const { data: liveStatus } = useReadingMemoryStatus();
  const canNavigateSettings = Boolean(
    onOpenModelSettings || onOpenLocalModelSettings || appSessionStore,
  );
  const [{ citation, draft, question, selection, sourcePickerOpen }, dispatch] = useReducer(
    libraryQuestionReducer,
    initialLibraryQuestionState,
  );
  const submitRef = useRef<HTMLButtonElement>(null);
  const privacyRef = useRef<HTMLElement>(null);
  const answeringRef = useRef<HTMLParagraphElement>(null);
  const scope: ReadingEvidenceScope | null =
    selection.kind === 'collection'
      ? collections.some((collection) => collection.id === selection.id)
        ? { kind: 'collection', collectionId: selection.id }
        : null
      : selection.kind === 'sources'
        ? { kind: 'sources', sources: selection.sources.map((source) => source.ref) }
        : { kind: 'library' };
  const {
    contextState,
    history,
    state,
    ask,
    answer,
    dismissPrivacy,
    cancel,
    reloadContext,
    selectHistory,
  } = useReadingLibraryQuestion(scope, catalogRevision);
  const context = contextState?.phase === 'ready' ? contextState.context : null;
  const showKeywordHint =
    context?.semantic.queryModelVersion === null ||
    (state?.phase === 'ready' && state.result.mode === 'keyword');
  const needsAttention =
    liveStatus?.model.status === 'failed' ||
    liveStatus?.semantic.state === 'failed' ||
    liveStatus?.semantic.indexingPaused;
  const showLocalModelSettings =
    canNavigateSettings &&
    (liveStatus
      ? liveStatus.model.status === 'not-installed' || needsAttention
      : context?.semantic.state === 'not_installed');
  const ready = state?.phase === 'ready' ? state : null;
  const result = ready?.result;
  const judged =
    (ready?.remote === 'idle' || ready?.remote === 'history') && result && 'judgment' in result
      ? result
      : undefined;
  const judgment = judged?.judgment;
  const evidence = judgment?.evidence ?? result?.evidence ?? [];
  const output =
    !result?.providerChanged &&
    judgment?.state === 'generated' &&
    judgment.output.kind === 'library-answer'
      ? judgment.output
      : undefined;
  const busy = state?.phase === 'searching' || ready?.remote === 'answering';
  const canAsk =
    scope !== null &&
    context !== null &&
    context.sourceCount > 0 &&
    (scope.kind !== 'sources' || scope.sources.length > 0) &&
    question.trim().length > 0 &&
    question.length <= 10000 &&
    !busy;
  const canRetryAnswer =
    ready?.remote === 'failed' || (judgment?.state === 'local' && judgment.reason === 'failed');
  const recipient = result?.provider
    ? { provider: result.provider.name, model: result.provider.modelName }
    : undefined;
  const canAnswer =
    ready &&
    ready.remote !== 'history' &&
    recipient &&
    evidence.length > 0 &&
    !result?.providerChanged &&
    (canRetryAnswer || (ready.remote === 'idle' && !judgment));

  const remote = ready?.remote;
  const motion =
    state?.phase === 'searching' ? 'searching' : remote === 'answering' ? 'answering' : undefined;
  const leftFocusedRemote = useRef(false);

  // Attached to the root so it runs after the privacy, answering and submit elements commit.
  const moveFocusWithRemote = useCallback(() => {
    const focusedRemote = remote === 'privacy' || remote === 'answering';
    if (focusedRemote) (remote === 'privacy' ? privacyRef : answeringRef).current?.focus();
    else if (leftFocusedRemote.current) submitRef.current?.focus();
    leftFocusedRemote.current = false;
    return () => {
      leftFocusedRemote.current = focusedRemote;
    };
  }, [remote]);

  return (
    <div className="reading-library-frame" data-motion={motion}>
      <div className="reading-library-aurora" aria-hidden="true">
        <div className="reading-library-aurora-glow">
          <span />
          <span />
          <span />
        </div>
        {output ? (
          <>
            <span className="reading-library-aurora-flood" />
            <span className="reading-library-aurora-arc" />
          </>
        ) : null}
      </div>
      <div ref={moveFocusWithRemote} className="reading-library-question">
        <div className="reading-library-question-inner">
          <header className="reading-library-heading">
            <h1>{t('readingMemory.library.title')}</h1>
            <p>{t('readingMemory.library.description')}</p>
            <p>{t('readingMemory.library.scopeHint')}</p>
          </header>
          <div className="reading-library-scope-controls">
            <label>
              <span>{t('readingMemory.library.scope')}</span>
              <select
                value={selection.kind}
                onChange={(event) =>
                  dispatch({ type: 'scopeKindChosen', kind: event.target.value })
                }
              >
                <option value="library">{t('readingMemory.library.scopeLibrary')}</option>
                <option value="collection">{t('readingMemory.library.scopeCollection')}</option>
                <option value="sources">{t('readingMemory.library.scopeSources')}</option>
              </select>
            </label>
            {selection.kind === 'collection' ? (
              <label>
                <span>{t('readingMemory.library.collection')}</span>
                <select
                  value={scope?.kind === 'collection' ? scope.collectionId : ''}
                  onChange={(event) =>
                    dispatch({ type: 'collectionChosen', id: event.target.value })
                  }
                >
                  <option value="">{t('readingMemory.library.collection')}</option>
                  {collections.map((collection) => (
                    <option key={collection.id} value={collection.id}>
                      {collection.name}
                    </option>
                  ))}
                </select>
              </label>
            ) : null}
            {selection.kind === 'sources' ? (
              <div className="reading-library-source-selection">
                <Button
                  variant="secondary"
                  onClick={() => dispatch({ type: 'sourcePickerOpened' })}
                >
                  {t('readingMemory.library.chooseSources')}
                </Button>
                <span>
                  {t('readingMemory.library.selectedSources', { count: selection.sources.length })}
                </span>
              </div>
            ) : null}
          </div>

          <section
            className="reading-library-context"
            aria-label={t('readingMemory.library.context')}
          >
            <h2>{t('readingMemory.library.context')}</h2>
            {!scope ? <p>{t('readingMemory.library.chooseCollection')}</p> : null}
            {scope?.kind === 'sources' && scope.sources.length === 0 ? (
              <p>{t('readingMemory.library.chooseSomeSources')}</p>
            ) : null}
            {contextState?.phase === 'loading' ? (
              <p role="status">{t('readingMemory.library.contextLoading')}</p>
            ) : null}
            {contextState?.phase === 'failed' ? (
              <div>
                <p role="alert">{t('readingMemory.library.contextFailed')}</p>
                <Button variant="secondary" onClick={reloadContext}>
                  {t('readingMemory.library.reloadContext')}
                </Button>
              </div>
            ) : null}
            {context ? (
              <LibraryContextSummary
                context={context}
                onOpenModelSettings={canNavigateSettings ? openModelSettings : undefined}
              />
            ) : null}
            {showKeywordHint || showLocalModelSettings ? (
              <div className="reading-library-onboarding-row">
                {showKeywordHint ? <p>{t('readingMemory.library.keywordHint')}</p> : null}
                {showLocalModelSettings ? (
                  <Button
                    className="reading-library-inline-cta"
                    type="button"
                    variant="secondary"
                    size="sm"
                    onClick={openLocalModelSettings}
                  >
                    {t(
                      needsAttention
                        ? 'settings.models.localMemory.title'
                        : 'readingMemory.onboarding.downloadLocalModel',
                    )}
                  </Button>
                ) : null}
              </div>
            ) : null}
          </section>

          {history.length > 0 ? (
            <nav
              className="reading-library-history"
              aria-label={t('readingMemory.library.historyLabel')}
            >
              <span>{t('readingMemory.library.historyLabel')}</span>
              <div className="reading-library-history-list">
                {history.map((entry) => {
                  const active = state?.request.requestId === entry.id;
                  return (
                    <button
                      key={entry.id}
                      type="button"
                      className={`reading-library-history-item${active ? ' is-active' : ''}`}
                      data-label={entry.question}
                      aria-current={active ? 'true' : undefined}
                      onClick={() => selectHistory(entry.id)}
                    >
                      <span>{entry.question}</span>
                    </button>
                  );
                })}
              </div>
            </nav>
          ) : null}

          <form
            className="reading-library-query"
            onSubmit={(event) => {
              event.preventDefault();
              if (canAsk) void ask(question);
            }}
          >
            <label>
              <span>{t('readingMemory.library.question')}</span>
              <Textarea
                value={question}
                maxLength={10000}
                disabled={busy}
                placeholder={t('readingMemory.library.placeholder')}
                onChange={(event) =>
                  dispatch({ type: 'questionEdited', question: event.target.value })
                }
              />
            </label>
            <div className="reading-library-actions">
              {busy ? (
                <Button type="button" variant="secondary" onClick={cancel}>
                  {t('common.cancel')}
                </Button>
              ) : null}
              <Button ref={submitRef} type="submit" disabled={!canAsk}>
                {t('readingMemory.library.ask')}
              </Button>
            </div>
          </form>

          {state ? (
            <blockquote
              className="reading-library-submitted"
              aria-label={t('readingMemory.library.submittedQuestion')}
            >
              {state.request.question}
            </blockquote>
          ) : null}
          {state?.phase === 'searching' ? (
            <p role="status">
              <ShimmeringText text={t('readingMemory.relations.searching')} duration={1.6} />
            </p>
          ) : null}
          {state?.phase === 'search-failed' ? (
            <p role="alert">{t('readingMemory.relations.searchFailed')}</p>
          ) : null}
          {ready?.remote === 'answering' ? (
            <p ref={answeringRef} tabIndex={-1} role="status">
              <ShimmeringText text={t('readingMemory.library.answering')} duration={1.6} />
            </p>
          ) : null}
          {ready?.remote === 'privacy' && recipient ? (
            <section
              ref={privacyRef}
              tabIndex={-1}
              className="reading-library-privacy"
              aria-label={t('readingMemory.privacy.title')}
            >
              <h2>{t('readingMemory.privacy.title')}</h2>
              <p>{t('readingMemory.privacy.content')}</p>
              <p>{t('readingMemory.privacy.excluded')}</p>
              <p>{t('readingMemory.privacy.control')}</p>
              <p>{t('readingMemory.privacy.recipient', recipient)}</p>
              <div className="reading-library-actions">
                <Button variant="secondary" onClick={dismissPrivacy}>
                  {t('readingMemory.privacy.stayLocal')}
                </Button>
                <Button onClick={() => void answer(true)}>
                  {t('readingMemory.library.confirmPrivacy')}
                </Button>
              </div>
            </section>
          ) : null}
          {result?.providerChanged ? (
            <p role="alert">{t('readingMemory.providerChanged')}</p>
          ) : null}
          {ready?.remote === 'canceled' ? (
            <p role="status">{t('readingMemory.library.canceled')}</p>
          ) : null}
          {ready?.remote === 'failed' ? (
            <p role="alert">{t('readingMemory.library.generationFailed')}</p>
          ) : null}
          {judgment?.state === 'local' && !result?.providerChanged ? (
            <p role="alert">{t(localFailureLabels[judgment.reason])}</p>
          ) : null}
          {canAnswer ? (
            <div className="reading-library-actions">
              <Button variant="secondary" onClick={() => void answer()}>
                {canRetryAnswer
                  ? t('readingMemory.library.retryAnswer')
                  : t('readingMemory.library.answerWith', recipient)}
              </Button>
            </div>
          ) : null}
          {judged ? (
            <section
              className="reading-library-receipt"
              aria-label={t('readingMemory.library.receipt')}
            >
              <h2>{t('readingMemory.library.receipt')}</h2>
              {judged.sentProvider ? (
                <p>
                  {t('readingMemory.privacy.recipient', {
                    provider: judged.sentProvider.name,
                    model: judged.sentProvider.modelName,
                  })}
                </p>
              ) : null}
              <p>{t('readingMemory.sentEvidence', { count: judged.judgment.sentEvidenceCount })}</p>
              {judged.judgment.inputTruncated ? <p>{t('readingMemory.inputTruncated')}</p> : null}
            </section>
          ) : null}
          {output && judged ? (
            <ReadingLibraryAnswer
              question={state?.request.question}
              output={output}
              evidence={evidence}
              onShowCitation={(index, originId) => {
                dispatch({ type: 'citationOpened', citation: { result: judged, index, originId } });
                focusReadingTarget(`library-evidence-${index}`);
              }}
              onSaveThought={(claim) =>
                dispatch({ type: 'thoughtDraftOpened', claim, result: judged })
              }
            />
          ) : null}
          {result ? (
            <section
              className="reading-library-evidence"
              aria-label={t('readingMemory.library.localEvidence')}
            >
              <header>
                <h2>{t('readingMemory.library.localEvidence')}</h2>
                <p>
                  {t('readingMemory.library.evidenceCount', { count: evidence.length })} ·{' '}
                  {t(`readingMemory.mode.${result.mode}`)}
                </p>
              </header>
              {evidence.length === 0 ? <p>{t('readingMemory.library.emptyEvidence')}</p> : null}
              {evidence.map((item, index) => {
                const selected = citation && citation.result === judged && citation.index === index;
                return (
                  <div
                    key={item.id}
                    id={`library-evidence-${index}`}
                    tabIndex={-1}
                    className="reading-library-evidence-item"
                    data-selected={selected || undefined}
                  >
                    {output ? (
                      <div className="reading-library-evidence-label">
                        <span>
                          {t('readingMemory.library.answer.evidenceNumber', { number: index + 1 })}
                        </span>
                        {selected ? (
                          <button
                            type="button"
                            onClick={() => {
                              focusReadingTarget(citation.originId);
                              dispatch({ type: 'citationClosed' });
                            }}
                          >
                            {t('readingMemory.library.answer.backToAnswer')}
                          </button>
                        ) : null}
                      </div>
                    ) : null}
                    <ReadingMemoryEvidenceCard
                      evidence={item}
                      onOpenEvidenceSource={onOpenEvidenceSource}
                    />
                  </div>
                );
              })}
            </section>
          ) : null}
          {sourcePickerOpen && selection.kind === 'sources' ? (
            <ReadingMemorySourcePicker
              catalogRevision={catalogRevision}
              selectedSources={selection.sources}
              onConfirm={(sources) => dispatch({ type: 'sourcesConfirmed', sources })}
              onClose={() => dispatch({ type: 'sourcePickerClosed' })}
            />
          ) : null}
          {draft && draft.result === judged ? (
            <ReadingLibraryThoughtDraft
              claim={draft.claim}
              evidence={evidence}
              onClose={() => dispatch({ type: 'thoughtDraftClosed' })}
            />
          ) : null}
        </div>
      </div>
    </div>
  );
}

function focusReadingTarget(id: string) {
  const target = document.getElementById(id);
  target?.focus({ preventScroll: true });
  target?.scrollIntoView({
    block: target.clientHeight > window.innerHeight / 2 ? 'start' : 'center',
  });
}

type LibraryQuestionState = {
  citation: { result: ReadingLibraryAnswerResult; index: number; originId: string } | null;
  draft: { claim: ReadingJudgmentClaim; result: ReadingLibraryAnswerResult } | null;
  question: string;
  selection: ScopeSelection;
  sourcePickerOpen: boolean;
};

type LibraryQuestionEvent =
  | { type: 'citationOpened'; citation: NonNullable<LibraryQuestionState['citation']> }
  | { type: 'citationClosed' }
  | { type: 'collectionChosen'; id: string }
  | { type: 'questionEdited'; question: string }
  | { type: 'scopeKindChosen'; kind: string }
  | { type: 'sourcePickerClosed' }
  | { type: 'sourcePickerOpened' }
  | { type: 'sourcesConfirmed'; sources: ReadingMemorySourceSelection[] }
  | { type: 'thoughtDraftClosed' }
  | { type: 'thoughtDraftOpened'; claim: ReadingJudgmentClaim; result: ReadingLibraryAnswerResult };

const initialLibraryQuestionState: LibraryQuestionState = {
  citation: null,
  draft: null,
  question: '',
  selection: { kind: 'library' },
  sourcePickerOpen: false,
};

function libraryQuestionReducer(
  state: LibraryQuestionState,
  event: LibraryQuestionEvent,
): LibraryQuestionState {
  switch (event.type) {
    case 'citationOpened':
      return { ...state, citation: event.citation };
    case 'citationClosed':
      return { ...state, citation: null };
    case 'collectionChosen':
      return { ...state, selection: { kind: 'collection', id: event.id } };
    case 'questionEdited':
      return { ...state, question: event.question };
    case 'scopeKindChosen':
      return {
        ...state,
        selection:
          event.kind === 'collection'
            ? { kind: 'collection', id: '' }
            : event.kind === 'sources'
              ? { kind: 'sources', sources: [] }
              : { kind: 'library' },
      };
    case 'sourcePickerClosed':
      return { ...state, sourcePickerOpen: false };
    case 'sourcePickerOpened':
      return { ...state, sourcePickerOpen: true };
    case 'sourcesConfirmed':
      return { ...state, selection: { kind: 'sources', sources: event.sources } };
    case 'thoughtDraftClosed':
      return { ...state, draft: null };
    case 'thoughtDraftOpened':
      return { ...state, draft: { claim: event.claim, result: event.result } };
  }
}

function LibraryContextSummary({
  context,
  onOpenModelSettings,
}: {
  context: ReadingLibraryContext;
  onOpenModelSettings?: () => void;
}) {
  const { t } = useTranslation();
  const { projection, semantic } = context;
  const showProjection =
    projection.state !== 'available' ||
    projection.coverage.projectedAssetCount < projection.coverage.eligibleAssetCount;
  const showSemantic =
    semantic.indexingPaused ||
    semantic.state === 'failed' ||
    (semantic.queryModelVersion !== null &&
      semantic.coverage.indexedEntryCount < semantic.coverage.eligibleEntryCount);
  return (
    <>
      <p className="reading-library-context-scope">
        {context.scope.kind === 'library'
          ? t('readingMemory.library.scopeLibrary')
          : context.scope.kind === 'collection'
            ? t('readingMemory.library.actualCollection', { name: context.collectionName })
            : t('readingMemory.library.selectedSources', { count: context.sourceCount })}
      </p>
      <p>
        {t('readingMemory.library.counts', {
          sources: context.sourceCount,
          judgments: context.judgmentCount,
        })}
      </p>
      <div className="reading-library-onboarding-row">
        <p>
          {context.provider
            ? t('readingMemory.privacy.recipient', {
                provider: context.provider.name,
                model: context.provider.modelName,
              })
            : t('readingMemory.noProvider')}
        </p>
        {!context.provider && onOpenModelSettings ? (
          <Button
            className="reading-library-inline-cta"
            type="button"
            variant="secondary"
            size="sm"
            onClick={onOpenModelSettings}
          >
            {t('readingMemory.onboarding.configureProvider')}
          </Button>
        ) : null}
      </div>
      {showProjection || showSemantic ? (
        <div className="reading-library-coverage" aria-label={t('readingMemory.coverage')}>
          {showProjection ? (
            <p>
              {t('readingMemory.projectionCoverage', {
                count: projection.coverage.projectedAssetCount,
                total: projection.coverage.eligibleAssetCount,
              })}{' '}
              · {t(`settings.models.localMemory.projectionState.${projection.state}`)}
            </p>
          ) : null}
          {showSemantic ? (
            <p>
              {t('readingMemory.semanticCoverage', {
                count: semantic.coverage.indexedEntryCount,
                total: semantic.coverage.eligibleEntryCount,
              })}{' '}
              ·{' '}
              {semantic.indexingPaused && semantic.state !== 'failed'
                ? t('settings.models.localMemory.paused')
                : t(`settings.models.localMemory.semanticState.${semantic.state}`)}
            </p>
          ) : null}
        </div>
      ) : null}
      {context.sourceCount === 0 ? <p>{t('readingMemory.library.emptyScope')}</p> : null}
      {context.sourceCount < 2 || context.judgmentCount < 5 ? (
        <p className="reading-library-sparse">{t('readingMemory.library.sparse')}</p>
      ) : null}
    </>
  );
}
