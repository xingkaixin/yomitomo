import { createElement, useCallback, useReducer, useRef, useSyncExternalStore } from 'react';
import type {
  Annotation,
  ResolvedAppSettings,
  MessageSendShortcut,
  ReaderQuestionContext,
  SelectionActionShortcuts,
} from '@yomitomo/shared';
import { errorMessageOrFallback } from '@yomitomo/shared';
import {
  createUserAnnotation,
  formatArticleNotesMarkdown,
  type HighlightBox,
} from '@yomitomo/core';
import type { ReaderAppViewProps } from '@yomitomo/reader-ui/reader-app-view';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import i18next from 'i18next';
import { readingMemoryEnabled } from '../../../../reading-memory-release';
import type { ReaderArticleActions } from '../../shell/app-article-store-actions';
import type { ReadingEvidenceSourceTarget } from '../../shell/app-reading-types';
import { ReadingRelationsPanel } from '../../reading-memory/reading-relations-panel';
import { useReadingRelations } from '../../reading-memory/use-reading-relations';
import { useOptionalAppSessionStoreApi } from '../../shell/app-session';
import { appToast } from '../../shell/app-toast';
import { playAppSoundEffect } from '../../sound/app-sound-effects';
import { MarkdownExportMenu, markdownExportLabels } from '../../shell/app-markdown-export';
import {
  useSourceReaderSession,
  type UseSourceReaderSessionOptions,
} from './use-source-reader-session';
import { useSourceReaderWorkspace } from './use-source-reader-workspace';
import { useRecentAnnotationFeedback } from './use-recent-annotation-feedback';
import { useSourceReaderSurface } from './use-source-reader-surface';
import { openAssistantReference } from '../../shell/app-assistant-references';

type ReaderAppActions = ReaderAppViewProps['actions'];
type ReaderAnnotationActions = ReaderAppActions['annotation'];
type ReaderChatActions = NonNullable<ReaderAppActions['chat']>;
type ReaderSelectionActions = ReaderAppActions['selection'];
type ReaderShellActions = ReaderAppActions['shell'];
type ReaderTocActions = ReaderAppActions['toc'];
type ReaderSearchMatch = NonNullable<
  NonNullable<ReaderAppViewProps['toolbar']>['search']
>['matches'][number];
type ReaderSearchHighlightBox = Omit<HighlightBox, 'annotationId' | 'color' | 'contributorId'>;
type SourceReaderSessionInput = Omit<
  UseSourceReaderSessionOptions,
  | 'onDeleteArticleAnnotation'
  | 'onDeleteArticleComment'
  | 'onSaveArticleAnnotation'
  | 'onSaveArticleComment'
  | 'onOpenAnnotation'
> & {
  onOpenAnnotation?: (annotationId: string | null) => void;
};

type SourceReaderLifecycleObserver = {
  onAskSelection?: (anchor: Annotation['anchor']) => void;
  onBeforeCreateAnnotation?: (note: string, anchor: Annotation['anchor']) => void;
  onCancelComposer?: () => void;
  onClearSelection?: () => void;
  onOpenComposer?: (action: Parameters<ReaderSelectionActions['onOpenComposer']>[0]) => void;
};

export type SourceReaderAdapter = {
  lifecycle?: SourceReaderLifecycleObserver;
  navigation: Pick<
    ReaderAnnotationActions,
    'onNavigateAnnotation' | 'onResolveAnnotationNavigation' | 'onScrollToHighlight'
  > & {
    onScrollToHeading: ReaderTocActions['onScrollToHeading'];
  };
  onHighlightClick: ReaderAnnotationActions['onHighlightClick'];
  onAnnotationLayoutChange?: ReaderAnnotationActions['onAnnotationLayoutChange'];
  onRevealReaderChatContext?: ReaderChatActions['onRevealContext'];
  questionContext: (anchor: Annotation['anchor']) => ReaderQuestionContext;
  search: {
    externalPreparing?: boolean;
    revealSearchMatch: (
      match: ReaderSearchMatch,
    ) => ReaderSearchHighlightBox[] | Promise<ReaderSearchHighlightBox[]>;
    text: string;
  };
  selection?: Pick<
    ReaderSelectionActions,
    | 'onMouseUp'
    | 'onSelectionHandleDrag'
    | 'onSelectionHandleDragEnd'
    | 'onSelectionHandleDragStart'
  >;
};

type SourceReaderAnnotationSurface = Omit<ReaderAppViewProps['annotations'], 'annotationTotals'>;

export type SourceReaderAppSurface = {
  adapter: SourceReaderAdapter;
  annotations: SourceReaderAnnotationSurface;
  article: ReaderAppViewProps['article'];
  shell: {
    onClose: ReaderShellActions['onClose'];
    onCloseFloatingPanels?: ReaderShellActions['onCloseFloatingPanels'];
    onCloseResponsivePanels?: ReaderShellActions['onCloseResponsivePanels'];
    onToggleSettings?: ReaderShellActions['onToggleSettings'];
    settingsOpen?: boolean;
    showSettings?: boolean;
  };
  toc: Omit<ReaderAppViewProps['toc'], 'open'> & {
    onClose?: () => void;
    onToggle?: ReaderTocActions['onToggleToc'];
    open?: boolean;
  };
  userProfile: ReaderAppViewProps['userProfile'];
  toolbar?: ReaderAppViewProps['toolbar'];
};

type SourceReaderPanelsState = {
  articleId: string;
  settingsOpen: boolean;
  statusMessage: string;
  tocOpen: boolean;
};

type SourceReaderPanelsEvent =
  | { type: 'articleOpened'; articleId: string }
  | { type: 'settingsClosed' }
  | { type: 'settingsToggled' }
  | { type: 'statusChanged'; message: string }
  | { type: 'tocClosed' }
  | { type: 'tocToggled' };

function sourceReaderPanelsReducer(
  state: SourceReaderPanelsState,
  event: SourceReaderPanelsEvent,
): SourceReaderPanelsState {
  switch (event.type) {
    case 'articleOpened':
      return initialSourceReaderPanels(event.articleId);
    case 'settingsClosed':
      return state.settingsOpen ? { ...state, settingsOpen: false } : state;
    case 'settingsToggled':
      return { ...state, settingsOpen: !state.settingsOpen };
    case 'statusChanged':
      return state.statusMessage === event.message
        ? state
        : { ...state, statusMessage: event.message };
    case 'tocClosed':
      return state.tocOpen ? { ...state, tocOpen: false } : state;
    case 'tocToggled':
      return { ...state, tocOpen: !state.tocOpen };
  }
}

function initialSourceReaderPanels(articleId: string): SourceReaderPanelsState {
  return { articleId, settingsOpen: false, statusMessage: '', tocOpen: false };
}

export type UseSourceReaderAppInput = {
  articleActions: ReaderArticleActions;
  collections?: string[];
  onOpenEvidenceSource?: (target: ReadingEvidenceSourceTarget) => void;
  beforeOpenAnnotation?: () => void;
  messageSendShortcut?: MessageSendShortcut;
  settings?: ResolvedAppSettings;
  selectionActionShortcuts?: Partial<SelectionActionShortcuts>;
  session: SourceReaderSessionInput;
};

const noSubscription = () => () => undefined;

export function useSourceReaderApp({
  articleActions,
  collections,
  onOpenEvidenceSource,
  beforeOpenAnnotation,
  messageSendShortcut,
  settings,
  selectionActionShortcuts,
  session: sessionInput,
}: UseSourceReaderAppInput) {
  const surface = useSourceReaderSurface();
  const appSessionStore = useOptionalAppSessionStoreApi();
  const relations = useReadingRelations(sessionInput.article.id);
  const relatedHighlight = useSyncExternalStore(
    appSessionStore?.subscribe ?? noSubscription,
    () => appSessionStore?.getState().pendingRelatedHighlight ?? null,
  );
  const [panels, dispatchPanels] = useReducer(
    sourceReaderPanelsReducer,
    sessionInput.article.id,
    initialSourceReaderPanels,
  );
  // Ebook and PDF readers stay mounted across articles, so panels reset while rendering.
  if (panels.articleId !== sessionInput.article.id) {
    dispatchPanels({ type: 'articleOpened', articleId: sessionInput.article.id });
  }
  const { settingsOpen, statusMessage, tocOpen } = panels;
  const setStatusMessage = useCallback(
    (message: string) => dispatchPanels({ type: 'statusChanged', message }),
    [],
  );
  const session = useSourceReaderSession({
    ...sessionInput,
    onDeleteArticleAnnotation: articleActions.deleteArticleAnnotation,
    onDeleteArticleComment: articleActions.deleteArticleComment,
    onSaveArticleAnnotation: articleActions.saveArticleAnnotation,
    onSaveArticleComment: articleActions.saveArticleComment,
    onOpenAnnotation: sessionInput.onOpenAnnotation
      ? (annotationId) => openAnnotation(annotationId)
      : undefined,
  });
  const workspace = useSourceReaderWorkspace({
    article: sessionInput.article,
    canvasRef: surface.canvasRef,
    messageSendShortcut,
    onRequestSelectionCopy: surface.requestSelectionCopy,
    selectionActionShortcuts,
    session,
    onSaveArticleReaderChatState: articleActions.saveArticleReaderChatState,
  });
  const { markAnnotationCreated, newAnnotationIds } = useRecentAnnotationFeedback(
    sessionInput.article.id,
    settings,
  );
  const submittedComposerRef = useRef<typeof workspace.selection.composer>(null);
  const currentSelection = useStableCallback(() => workspace.selection.selectionAction);
  const submittedQuickHighlightRef = useRef<typeof workspace.selection.selectionAction>(null);

  function isCurrentArticle(articleId: string) {
    return session.isCurrentArticle(articleId);
  }

  function openAnnotation(annotationId: string) {
    beforeOpenAnnotation?.();
    sessionInput.onOpenAnnotation?.(annotationId);
  }

  async function createAnnotation(note: string) {
    const composer = workspace.selection.composer;
    if (!composer || submittedComposerRef.current === composer) return;
    submittedComposerRef.current = composer;
    const annotation = createUserAnnotation(composer.anchor, sessionInput.userProfile, note);
    try {
      await session.saveAnnotation(annotation);
    } catch (error) {
      if (submittedComposerRef.current === composer) submittedComposerRef.current = null;
      throw error;
    }
    if (!isCurrentArticle(sessionInput.article.id)) return;
    workspace.selection.cancelComposer();
    markAnnotationCreated(annotation.id);
    openAnnotation(annotation.id);
  }

  async function quickHighlightSelection(
    action: Parameters<NonNullable<ReaderSelectionActions['onHighlightSelection']>>[0],
  ) {
    if (submittedQuickHighlightRef.current === action) return;
    submittedQuickHighlightRef.current = action;
    const annotation = createUserAnnotation(action.anchor, sessionInput.userProfile, '');
    try {
      await session.saveAnnotation(annotation);
    } catch (error) {
      if (submittedQuickHighlightRef.current === action) {
        submittedQuickHighlightRef.current = null;
      }
      throw error;
    }
    if (!isCurrentArticle(sessionInput.article.id) || currentSelection()?.anchor !== action.anchor)
      return false;
    workspace.selection.clearSelection();
    window.getSelection()?.removeAllRanges();
    markAnnotationCreated(annotation.id);
    openAnnotation(annotation.id);
    return true;
  }

  async function runReaderPersistenceAction(action: string, operation: () => Promise<void>) {
    try {
      await operation();
    } catch (error) {
      const fallback =
        i18next.t('common.saveFailed', { defaultValue: 'Save failed.' }) || 'Save failed.';
      console.warn('[reader] persistence action failed', {
        action,
        articleId: sessionInput.article.id,
        error: error instanceof Error ? error.message : String(error),
      });
      appToast.error(fallback, { description: errorMessageOrFallback(error, fallback) });
      if (action === 'edit-comment') throw error;
    }
  }

  function askSelection(
    action: { anchor: Annotation['anchor'] },
    questionContext: (anchor: Annotation['anchor']) => ReaderQuestionContext,
  ) {
    workspace.readerChat.askSelection(questionContext(action.anchor));
    workspace.selection.clearSelection();
  }

  function closeSettings() {
    if (settingsOpen) playAppSoundEffect('ui.panel_close', settings);
    dispatchPanels({ type: 'settingsClosed' });
  }

  function closeToc() {
    if (tocOpen) playAppSoundEffect('ui.panel_close', settings);
    dispatchPanels({ type: 'tocClosed' });
  }

  function toggleSettings() {
    playAppSoundEffect(settingsOpen ? 'ui.panel_close' : 'ui.panel_open', settings);
    dispatchPanels({ type: 'settingsToggled' });
  }

  function toggleToc() {
    playAppSoundEffect(tocOpen ? 'ui.panel_close' : 'ui.panel_open', settings);
    dispatchPanels({ type: 'tocToggled' });
  }

  function viewProps(
    { adapter, annotations, article, shell, toc, toolbar, userProfile }: SourceReaderAppSurface,
    onAnnotationLayoutChange?: ReaderAnnotationActions['onAnnotationLayoutChange'],
  ): ReaderAppViewProps {
    const activeTocOpen = toc.open ?? tocOpen;
    const closeReaderToc = toc.onClose ?? closeToc;
    const actions: ReaderAppActions = {
      annotation: {
        onAnnotationLayoutChange,
        onChangeAnnotationColor: (annotationId, color) =>
          runReaderPersistenceAction('update-annotation-color', () =>
            session.changeAnnotationColor(
              annotationId,
              color,
              articleActions.saveArticleAnnotationColor,
            ),
          ),
        onClearActiveAnnotation: () => sessionInput.onOpenAnnotation?.(null),
        onCreateAnnotation: async (note) => {
          await runReaderPersistenceAction('create-annotation', async () => {
            const composer = workspace.selection.composer;
            if (composer) adapter.lifecycle?.onBeforeCreateAnnotation?.(note, composer.anchor);
            await createAnnotation(note);
          });
        },
        onDeleteAnnotation: (annotationId) =>
          runReaderPersistenceAction('delete-annotation', async () => {
            await session.deleteAnnotation(annotationId);
            playAppSoundEffect('search.clear_dissolve', settings);
          }),
        onEditComment: (annotationId, commentId, content) =>
          runReaderPersistenceAction('edit-comment', () =>
            session.editComment(annotationId, commentId, content),
          ),
        onFocusAnnotation: openAnnotation,
        onHighlightClick: adapter.onHighlightClick,
        onNavigateAnnotation: adapter.navigation.onNavigateAnnotation,
        onOpenAnnotationDiscussion: (annotationId, sourceRect) =>
          void articleActions.openArticleDiscussion(
            sessionInput.article.id,
            annotationId,
            sourceRect,
          ),
        onResolveAnnotationNavigation: adapter.navigation.onResolveAnnotationNavigation,
        onScrollToHighlight: adapter.navigation.onScrollToHighlight,
      },
      chat: {
        ...workspace.readerChat.actions,
        onOpenReference: (href) => openAssistantReference(sessionInput.article.id, href),
        ...(appSessionStore
          ? {
              onOpenSettings: () =>
                appSessionStore.getState().actions.runMenuCommand('open-model-settings'),
            }
          : {}),
        ...(adapter.onRevealReaderChatContext
          ? { onRevealContext: adapter.onRevealReaderChatContext }
          : {}),
      },
      selection: {
        onFindRelated:
          readingMemoryEnabled && onOpenEvidenceSource
            ? (anchor) => {
                void relations.search(adapter.questionContext(anchor));
                adapter.lifecycle?.onClearSelection?.();
                workspace.selection.clearSelection();
              }
            : undefined,
        onAskSelection: (action) => {
          adapter.lifecycle?.onAskSelection?.(action.anchor);
          askSelection(action, adapter.questionContext);
        },
        onCancelComposer: () => {
          adapter.lifecycle?.onCancelComposer?.();
          workspace.selection.cancelComposer();
        },
        onClearSelection: () => {
          adapter.lifecycle?.onClearSelection?.();
          workspace.selection.clearSelection();
        },
        onCloseHighlightChoice: () => workspace.selection.setHighlightChoice(null),
        onCopySelection: workspace.selection.copySelection,
        onHighlightSelection: async (action) => {
          await runReaderPersistenceAction('create-annotation', async () => {
            adapter.lifecycle?.onBeforeCreateAnnotation?.('', action.anchor);
            if (await quickHighlightSelection(action)) adapter.lifecycle?.onClearSelection?.();
          });
        },
        onMouseUp: adapter.selection?.onMouseUp ?? (() => undefined),
        onOpenComposer: (action) => {
          adapter.lifecycle?.onOpenComposer?.(action);
          workspace.selection.openComposer(action);
        },
        ...adapter.selection,
      },
      shell: {
        onClose: shell.onClose,
        onCloseFloatingPanels: shell.onCloseFloatingPanels ?? closeSettings,
        onCloseResponsivePanels: shell.onCloseResponsivePanels ?? closeReaderToc,
        onToggleSettings: shell.onToggleSettings ?? toggleSettings,
        onUpdateReaderSettings: workspace.updateReaderSettings,
      },
      toc: {
        onScrollToHeading: adapter.navigation.onScrollToHeading,
        onToggleToc: toc.onToggle ?? toggleToc,
      },
    };

    const exportNotesMenu = createElement(MarkdownExportMenu, {
      buildMarkdown: () =>
        formatArticleNotesMarkdown({
          article: { ...sessionInput.article, annotations: session.annotations },
          userProfile,
          agents: session.personaAgents,
          labels: markdownExportLabels(),
          includeFrontmatter: settings?.markdownExportFrontmatter ?? true,
          template: settings?.markdownExportTemplate,
          collections,
        }),
      buttonClassName: 'open-article-button is-icon-only',
      disabled: session.annotations.length === 0,
      fileName: sessionInput.article.title || i18next.t('discussion.untitledArticle'),
    });
    const toolbarArticleAction = toolbar?.articleAction
      ? createElement(
          'span',
          { className: 'reader-toolbar-action-group' },
          exportNotesMenu,
          toolbar.articleAction,
        )
      : exportNotesMenu;

    return {
      actions,
      agents: {
        agents: session.annotationAgents,
        pendingAnnotationAgents: session.pendingAnnotationAgents,
        personaAgents: session.personaAgents,
      },
      annotations: {
        annotationTotals: workspace.annotationTotals,
        ...annotations,
      },
      article,
      chat: workspace.readerChat.model,
      labels: workspace.labels,
      options: { embedded: true },
      overlays:
        relatedHighlight && relatedHighlight.articleId === article.id
          ? createElement('span', {
              hidden: true,
              ref: (node: HTMLSpanElement | null) => {
                const sessionState = appSessionStore?.getState();
                if (!node || sessionState?.pendingRelatedHighlight !== relatedHighlight) return;
                sessionState.actions.consumeRelatedHighlight();
                const match = session.annotations.find(
                  (item) => item.id === relatedHighlight.annotationId,
                );
                if (match) actions.selection.onFindRelated?.(match.anchor);
                else appToast.error(i18next.t('readingEvidence.sourceUnavailable'));
              },
            })
          : readingMemoryEnabled && relations.state
            ? createElement(ReadingRelationsPanel, {
                state: relations.state,
                returnFocus: surface.canvasRef,
                onClose: relations.close,
                onSearch: (question) => {
                  if (relations.state)
                    void relations.search(relations.state.request.context, question);
                },
                onJudge: (confirmPrivacy) => void relations.judge(confirmPrivacy),
                onDismissPrivacy: relations.dismissPrivacy,
                onOpenEvidenceSource,
              })
            : null,
      selection: {
        composer: workspace.selection.composer,
        highlightChoice: workspace.selection.highlightChoice,
        selectionAction: workspace.selection.selectionAction,
      },
      settings: {
        messageSendShortcut: workspace.sendShortcut,
        readerSettings: workspace.readerSettings,
        selectionActionShortcuts: workspace.actionShortcuts,
        settingsOpen: shell.settingsOpen ?? settingsOpen,
        shortcutModifier: workspace.shortcutModifier,
        showSettings: shell.showSettings ?? false,
      },
      toc: {
        ...toc,
        open: activeTocOpen,
      },
      toolbar: {
        ...toolbar,
        articleAction: toolbarArticleAction,
      },
      userProfile,
    };
  }

  return {
    askSelection,
    closeSettings,
    closeToc,
    createAnnotation,
    isCurrentArticle,
    newAnnotationIds,
    openAnnotation,
    session,
    setStatusMessage,
    statusMessage,
    surface,
    toggleSettings,
    toggleToc,
    viewProps,
    workspace,
  };
}
