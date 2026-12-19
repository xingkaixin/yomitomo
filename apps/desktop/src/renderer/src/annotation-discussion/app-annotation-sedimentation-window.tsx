import { HugeiconsIcon } from '@hugeicons/react';
import {
  CloudUploadIcon,
  Copy01Icon,
  Download01Icon,
  MoreHorizontalIcon,
  RotateLeft01Icon,
  PencilEdit01Icon,
  SentIcon,
  SparklesIcon,
  Tick01Icon,
} from '@hugeicons/core-free-icons';
import { useId, type CSSProperties } from 'react';
import type { Annotation, ArticleRecord, UserProfile } from '@yomitomo/shared';
import { annotationAuthorName, formatDistillationMarkdown } from '@yomitomo/core';
import i18next from 'i18next';
import { useTranslation } from 'react-i18next';
import { FloatingComposer } from '@yomitomo/reader-ui/floating-composer';
import {
  AgentAvatarStack,
  ReaderTooltipProvider,
  ReaderTooltip,
  SubmitShortcutTooltipContent,
} from '@yomitomo/reader-ui/reader-component-primitives';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '../components/ui/dropdown-menu';
import { Label } from '../components/ui/label';
import { AppIsland } from '../shell/app-island';
import {
  copyMarkdownText,
  markdownExportLabels,
  saveMarkdownFile,
} from '../shell/app-markdown-export';
import { useSourceAwareWindowTransition } from '../shell/app-window-transition';
import { openAssistantReferenceFromClick } from '../shell/app-assistant-references';
import {
  DraftAnchorHighlightLayer,
  DraftChangePreviewLayer,
  DraftDocument,
} from './app-annotation-sedimentation-draft-preview';
import {
  OrganizeDiscussionCard,
  OrganizeDiscussionConfirmDialog,
} from './app-annotation-sedimentation-organize-card';
import { SedimentationReviewTimeline } from './app-annotation-sedimentation-review-timeline';
import { annotationWindowActions } from './app-annotation-window-actions';
import { readAnnotationWindowRoute, type AnnotationWindowRoute } from './annotation-window-startup';
import {
  bindSedimentationWindow,
  createSedimentationWindowStore,
  SedimentationWindowStoreProvider,
  useSedimentationWindow,
  type SedimentationWindowStatus,
} from './app-annotation-sedimentation-window-store';
import {
  useAnnotationSedimentationController,
  type SedimentationReadyStatus,
} from './use-annotation-sedimentation-controller';

export function createAnnotationSedimentationWindow() {
  const route = readAnnotationWindowRoute();
  const store = createSedimentationWindowStore();
  const unbind = bindSedimentationWindow(store, route);
  import.meta.hot?.dispose(unbind);
  return function AnnotationSedimentationWindow() {
    return (
      <SedimentationWindowStoreProvider store={store}>
        <AnnotationSedimentationWindowApp route={route} />
      </SedimentationWindowStoreProvider>
    );
  };
}

function AnnotationSedimentationWindowApp({ route }: { route: AnnotationWindowRoute }) {
  const status = useSedimentationWindow((state) => state.status);
  const user = useSedimentationWindow((state) => state.user);
  const annotationChanged = useSedimentationWindow((state) => state.actions.annotationChanged);
  const windowTransition = useSourceAwareWindowTransition(route.params);

  if (status.type !== 'ready' || !user) {
    return (
      <SedimentationEmptyState
        status={status.type === 'ready' ? { type: 'loading' } : status}
        className={windowTransition.className}
        style={windowTransition.style}
      />
    );
  }
  return (
    <>
      <SedimentationShell
        status={status}
        user={user}
        style={windowTransition.style}
        className={windowTransition.className}
        onStatusChange={annotationChanged}
      />
      <AppIsland />
    </>
  );
}

export function SedimentationShell({
  className,
  status,
  style,
  user,
  onStatusChange,
}: {
  className: string;
  status: SedimentationReadyStatus;
  user: UserProfile;
  style: CSSProperties;
  onStatusChange: (status: SedimentationReadyStatus) => void;
}) {
  const { t } = useTranslation();
  const draftTextareaId = useId();
  const { article, annotation } = status;
  const { draft, organize, publication, review, shortcut } = useAnnotationSedimentationController({
    status,
    onStatusChange,
  });
  const userProfile = sedimentationUserProfile(annotation, article, user);
  const statusLabel = publication.isPublished
    ? t('sedimentation.status.published')
    : t('sedimentation.status.draft');
  const publishLabel = publication.isPublished
    ? t('sedimentation.updatePublish')
    : t('sedimentation.publish');

  return (
    <ReaderTooltipProvider>
      <main
        className={[sedimentationWindowClassName(), className].filter(Boolean).join(' ')}
        style={style}
        onClick={(event) => openAssistantReferenceFromClick(event, article.id)}
      >
        <section className="annotation-sedimentation-quote" aria-label={t('sedimentation.quote')}>
          <span aria-hidden="true">“</span>
          <p>{annotation.anchor.exact}</p>
        </section>
        <section className="annotation-sedimentation-body">
          <section
            className="annotation-sedimentation-document"
            aria-label={t('sedimentation.document')}
            onKeyDown={draft.handlePublishKeyDown}
          >
            <header>
              <div className="annotation-sedimentation-document-title">
                <ReaderTooltip
                  align="start"
                  content={t('sedimentation.draftTitle')}
                  onlyWhenTruncated
                >
                  <strong>{t('sedimentation.draftTitle')}</strong>
                </ReaderTooltip>
                <span
                  className={`annotation-sedimentation-status is-${publication.isPublished ? 'published' : 'draft'}`}
                >
                  {statusLabel}
                </span>
              </div>
              <div className="annotation-sedimentation-document-actions">
                <ReaderTooltip
                  content={
                    draft.editing ? t('sedimentation.finishEditing') : t('sedimentation.editDraft')
                  }
                >
                  <button
                    className="is-secondary is-icon"
                    type="button"
                    disabled={Boolean(draft.preview) || !draft.value.trim()}
                    onClick={draft.toggleEditing}
                    aria-label={
                      draft.editing
                        ? t('sedimentation.finishEditing')
                        : t('sedimentation.editDraft')
                    }
                  >
                    <HugeiconsIcon icon={draft.editing ? Tick01Icon : PencilEdit01Icon} size={15} />
                  </button>
                </ReaderTooltip>
                <ReaderTooltip
                  content={
                    <SedimentationActionTooltipContent
                      label={t('sedimentation.organizeDiscussion')}
                      description={t('sedimentation.organizeTooltip')}
                    />
                  }
                >
                  <button
                    className="is-secondary"
                    type="button"
                    disabled={!organize.canRun}
                    onClick={organize.request}
                  >
                    <HugeiconsIcon icon={SparklesIcon} size={15} />
                    <span>{t('sedimentation.organizeDiscussion')}</span>
                  </button>
                </ReaderTooltip>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <button
                      aria-label={t('markdownExport.menuAria')}
                      className="is-secondary is-icon"
                      disabled={!draft.value.trim() && !publication.isPublished}
                      type="button"
                    >
                      <HugeiconsIcon icon={MoreHorizontalIcon} size={16} />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="annotation-sedimentation-more-menu">
                    <DropdownMenuItem asChild>
                      <button
                        disabled={!draft.value.trim()}
                        type="button"
                        onClick={() =>
                          void copyMarkdownText(
                            formatDistillationMarkdown({
                              articleTitle: article.title,
                              articleByline: article.byline,
                              sourceUrl:
                                article.sourceType === 'web'
                                  ? article.canonicalUrl || article.url
                                  : undefined,
                              quote: annotation.anchor.exact,
                              content: draft.value,
                              labels: markdownExportLabels(),
                            }),
                          )
                        }
                      >
                        <HugeiconsIcon icon={Copy01Icon} size={14} />
                        <span>{t('markdownExport.copyAction')}</span>
                      </button>
                    </DropdownMenuItem>
                    <DropdownMenuItem asChild>
                      <button
                        disabled={!draft.value.trim()}
                        type="button"
                        onClick={() =>
                          void saveMarkdownFile(
                            `${article.title || t('discussion.untitledArticle')}-${t('markdownExport.distillation')}`,
                            formatDistillationMarkdown({
                              articleTitle: article.title,
                              articleByline: article.byline,
                              sourceUrl:
                                article.sourceType === 'web'
                                  ? article.canonicalUrl || article.url
                                  : undefined,
                              quote: annotation.anchor.exact,
                              content: draft.value,
                              labels: markdownExportLabels(),
                            }),
                          )
                        }
                      >
                        <HugeiconsIcon icon={Download01Icon} size={14} />
                        <span>{t('markdownExport.saveAction')}</span>
                      </button>
                    </DropdownMenuItem>
                    {publication.isPublished ? (
                      <DropdownMenuItem asChild>
                        <button
                          disabled={!publication.canUnpublish}
                          type="button"
                          onClick={() => void publication.unpublish()}
                        >
                          <HugeiconsIcon icon={RotateLeft01Icon} size={14} />
                          <span>{t('sedimentation.unpublish')}</span>
                        </button>
                      </DropdownMenuItem>
                    ) : null}
                  </DropdownMenuContent>
                </DropdownMenu>
                <ReaderTooltip
                  content={
                    <SubmitShortcutTooltipContent
                      label={publishLabel}
                      shortcut={shortcut.messageSendShortcut}
                      shortcutModifier={shortcut.shortcutModifier}
                    />
                  }
                >
                  <button
                    className="is-primary"
                    type="button"
                    disabled={!publication.canPublish}
                    onClick={() => void publication.publish()}
                  >
                    <HugeiconsIcon icon={CloudUploadIcon} size={15} />
                    <span>{publishLabel}</span>
                  </button>
                </ReaderTooltip>
              </div>
            </header>
            <div className="annotation-sedimentation-draft-workspace">
              <div className="annotation-sedimentation-draft-editor">
                {draft.preview ? (
                  <DraftChangePreviewLayer
                    changeSet={draft.preview.changeSet}
                    decisions={draft.preview.decisions}
                    previewRef={draft.previewRef}
                    onNavigate={draft.navigatePreview}
                    onDecision={(proposalId, decision) =>
                      void draft.decidePreview(proposalId, decision)
                    }
                  />
                ) : !draft.editing && draft.value.trim() ? (
                  <DraftDocument draft={draft.value} />
                ) : (
                  <>
                    {draft.hoveredAnchor ? (
                      <DraftAnchorHighlightLayer
                        anchor={draft.hoveredAnchor}
                        draft={draft.value}
                        scrollLeft={draft.scroll.left}
                        scrollTop={draft.scroll.top}
                      />
                    ) : null}
                    <Label className="sr-only" htmlFor={draftTextareaId}>
                      {t('sedimentation.draftLabel')}
                    </Label>
                    <textarea
                      id={draftTextareaId}
                      ref={draft.textareaRef}
                      value={draft.value}
                      placeholder={t('sedimentation.draftPlaceholder')}
                      onChange={(event) => draft.change(event.target.value)}
                      onClick={draft.recordSelection}
                      onKeyUp={draft.recordSelection}
                      onScroll={draft.syncScroll}
                      onSelect={draft.recordSelection}
                    />
                  </>
                )}
              </div>
              {organize.state.type !== 'idle' ? (
                <OrganizeDiscussionCard
                  state={organize.state}
                  appliedProposalIds={organize.appliedProposalIds}
                  canRetry={organize.canRun}
                  dismissedProposalIds={organize.dismissedProposalIds}
                  pendingProposalIds={organize.pendingProposalIds}
                  onProposalAnchorEnter={draft.enterProposalAnchor}
                  onProposalAnchorLeave={draft.leaveProposalAnchor}
                  onPreviewProposals={(proposals) => {
                    organize.previewProposals(proposals);
                  }}
                  onClose={organize.close}
                  onRetry={() => void organize.retry()}
                />
              ) : null}
            </div>
          </section>

          <aside
            className="annotation-sedimentation-review-panel"
            aria-label={t('sedimentation.reviewPanel')}
          >
            <header>
              <div>
                <strong>{t('sedimentation.reviewTitle')}</strong>
                {review.notice ? <span>{review.notice}</span> : null}
              </div>
            </header>
            <SedimentationReviewTimeline
              agents={review.agents}
              sessions={review.sessions}
              userProfile={userProfile}
              pendingProposalIds={review.pendingProposalIds}
              onProposalAnchorEnter={draft.enterProposalAnchor}
              onProposalAnchorLeave={draft.leaveProposalAnchor}
              onProposalPreview={(messageId, proposals, proposalId) => {
                review.previewProposals(messageId, proposals, true, proposalId);
              }}
              onProposalIgnore={review.ignoreProposal}
              onProposalRestore={review.restoreProposal}
            />
            <footer>
              <FloatingComposer
                className="annotation-sedimentation-review-composer"
                accessory={
                  <div
                    className="annotation-sedimentation-review-composer-accessory"
                    aria-label={t('sedimentation.reviewAgents')}
                  >
                    <AgentAvatarStack
                      agents={review.agents}
                      activeAgentIds={review.activeAgentId ? [review.activeAgentId] : []}
                      ariaLabel={t('sedimentation.reviewAgents')}
                      className={review.reviewing ? 'is-reviewing' : ''}
                      revealLabelOnDoubleClick={false}
                      onAgentClick={review.selectAgent}
                    />
                  </div>
                }
                submitDisabled={!review.canSubmit}
                submitIcon={<HugeiconsIcon icon={SentIcon} size={14} />}
                submitLabel={t('sedimentation.send')}
                submitTooltip={
                  <SubmitShortcutTooltipContent
                    label={t('sedimentation.sendReviewRequest')}
                    shortcut={shortcut.messageSendShortcut}
                    shortcutModifier={shortcut.shortcutModifier}
                  />
                }
                textarea={{
                  value: review.value,
                  placeholder: t('sedimentation.reviewPlaceholder'),
                  rows: 2,
                  onChange: (event) => review.change(event.target.value),
                  onKeyDown: review.handleKeyDown,
                }}
                onSubmit={() => void review.submit()}
              />
            </footer>
          </aside>
        </section>
        <OrganizeDiscussionConfirmDialog
          disabled={!organize.canRun}
          open={organize.confirmOpen}
          onCancel={organize.cancel}
          onConfirm={organize.confirm}
        />
      </main>
    </ReaderTooltipProvider>
  );
}

function SedimentationActionTooltipContent({
  description,
  label,
}: {
  description: string;
  label: string;
}) {
  return (
    <span className="annotation-sedimentation-action-tooltip">
      <strong>{label}</strong>
      <em>{description}</em>
    </span>
  );
}

function SedimentationEmptyState({
  className,
  status,
  style,
}: {
  className: string;
  status: Exclude<SedimentationWindowStatus, { type: 'ready' }>;
  style: CSSProperties;
}) {
  const { t } = useTranslation();
  return (
    <main
      className={[sedimentationWindowClassName(), className].filter(Boolean).join(' ')}
      style={style}
    >
      <section className="annotation-sedimentation-empty">
        <strong>
          {status.type === 'loading' ? t('sedimentation.loading') : t('sedimentation.openFailed')}
        </strong>
        <p>{status.type === 'error' ? status.message : t('sedimentation.missing')}</p>
      </section>
    </main>
  );
}

function sedimentationWindowClassName() {
  return [
    'annotation-sedimentation-window',
    `is-${annotationWindowActions.platform() ?? 'unknown'}`,
  ]
    .filter(Boolean)
    .join(' ');
}

function sedimentationUserProfile(
  annotation: Annotation,
  article: ArticleRecord,
  user: UserProfile,
): UserProfile {
  const author = annotation.author.kind === 'user' ? annotation.author : undefined;
  return {
    id: author?.userId || 'user',
    nickname: author ? annotationAuthorName(author) : i18next.t('common.me'),
    username: author?.username || 'user',
    avatar: user.avatar,
    annotationColor: author?.annotationColor || annotation.color,
    updatedAt: article.updatedAt,
  };
}
