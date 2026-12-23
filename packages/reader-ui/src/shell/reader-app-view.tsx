import React from 'react';
import { ReaderChatPanel } from './reader-chat-panel';
import { ReaderFloatingPanels } from './reader-floating-panels';
import { ReaderSurfaceView } from './reader-surface-view';
import { ReaderTocPanel } from './reader-toc-panel';
import { ReaderFloatingToolbar, ReaderToolbar } from './reader-toolbar';
import type {
  ReaderAppViewProps,
  ReaderChatActivationSource,
  ReaderUiLabels,
  SelectionAction,
} from './reader-app-view-types';
import { defaultReaderUiLabels } from './reader-app-view-types';
import { readerBackgroundTone, readerPaperCssVariables } from '../reader-settings';
import { normalizeSelectionActionShortcuts } from '@yomitomo/shared';
import { formatReaderShortcutForDisplay } from '../reader-shortcuts';
import { ReaderTooltipProvider } from '../shared/reader-component-primitives';
import { useReaderShellState } from './use-reader-shell-state';

type ReaderAppStyle = React.CSSProperties & {
  '--reader-font-size': string;
  '--reader-content-width': string;
  '--reader-content-bg': string;
  '--reader-distillation-line': string;
  '--reader-layout-article-width'?: string;
} & ReturnType<typeof readerPaperCssVariables>;

type ChatTriggerEvent = { type: 'chatTriggered'; source: ReaderChatActivationSource };

function chatActivationSourceReducer(
  _source: ReaderChatActivationSource,
  event: ChatTriggerEvent,
): ReaderChatActivationSource {
  return event.source;
}

export type {
  AnnotationNavigationDirection,
  AnnotationNavigationRequest,
  AnnotationNavigationState,
  HighlightChoice,
  PendingComposer,
  ReaderAppViewProps,
  ReaderArticle,
  ReaderSurfaceHandle,
  ReaderUiLabels,
  SelectionAdjustmentHandle,
  SelectionAdjustmentPointer,
  SelectionAction,
} from './reader-app-view-types';

export function ReaderAppView({
  actions,
  agents: agentModel,
  annotations: annotationModel,
  article,
  chat,
  labels = defaultReaderUiLabels,
  options,
  overlays,
  ref: surfaceHandleRef,
  selection,
  settings,
  toc,
  toolbar,
  userProfile,
  viewportOverlay,
}: ReaderAppViewProps) {
  const {
    annotation: annotationActions,
    chat: chatActions,
    selection: selectionActions,
    shell,
    toc: tocActions,
  } = actions;
  const {
    activeId,
    annotationTotals,
    annotations,
    boxes,
    filteredAnnotations,
    railLayoutOverride,
  } = annotationModel;
  const { agents } = agentModel;
  const {
    messageSendShortcut,
    readerSettings,
    selectionActionShortcuts,
    settingsOpen,
    shortcutModifier,
    showSettings = true,
  } = settings;
  const readerChatShortcut = formatReaderShortcutForDisplay(
    normalizeSelectionActionShortcuts(selectionActionShortcuts).readerChat,
  );
  const { composer, highlightChoice, selectionAction } = selection;
  const articleRef = React.useRef<HTMLElement | null>(null);
  const canvasRef = React.useRef<HTMLDivElement | null>(null);
  const noteRefs = React.useRef(new Map<string, HTMLElement>());
  const notesRef = React.useRef<HTMLElement | null>(null);
  const searchInputRef = React.useRef<HTMLInputElement | null>(null);
  const surfaceRef = React.useRef<HTMLDivElement | null>(null);
  const { embedded = false } = options ?? {};
  const tocOpen = toc.open;
  const tocItems = toc.items;
  const [chatActivationSource, dispatchChatTrigger] = React.useReducer(
    chatActivationSourceReducer,
    'pointer',
  );
  const openReaderChat = React.useCallback(
    (source: ReaderChatActivationSource) => {
      dispatchChatTrigger({ type: 'chatTriggered', source });
      chatActions?.onOpen();
    },
    [chatActions],
  );
  const closeReaderChat = React.useCallback(
    (source: ReaderChatActivationSource) => {
      dispatchChatTrigger({ type: 'chatTriggered', source });
      chatActions?.onClose();
    },
    [chatActions],
  );
  const askSelection = React.useCallback(
    (action: SelectionAction, source: ReaderChatActivationSource) => {
      dispatchChatTrigger({ type: 'chatTriggered', source });
      selectionActions.onAskSelection?.(action);
    },
    [selectionActions],
  );
  const openSearch = React.useCallback(() => {
    toolbar?.search?.onOpen();
    const input = searchInputRef.current;
    if (input) {
      input.focus();
      input.select();
    }
  }, [toolbar?.search]);
  const {
    annotationNavigation,
    annotationRail,
    annotationRailLayout,
    clearHiddenActiveAnnotation,
    handleReaderPointerDownCapture,
    navigateAnnotation,
    railLayoutRef,
    requestSelectionCopy,
    selectionMenuRef,
  } = useReaderShellState({
    activeId,
    annotationRailLayoutOverride: railLayoutOverride,
    annotations,
    articleId: article.id,
    articleRef,
    boxes,
    canvasRef,
    composer,
    filteredAnnotations,
    highlightChoice,
    noteRefs,
    readerContentWidth: readerSettings.contentWidth,
    selectionAction,
    selectionActionShortcuts,
    settingsOpen,
    surfaceRef,
    onAnnotationLayoutChange: annotationActions.onAnnotationLayoutChange,
    onCancelComposer: selectionActions.onCancelComposer,
    onClearActiveAnnotation: annotationActions.onClearActiveAnnotation,
    onClearSelection: selectionActions.onClearSelection,
    onCloseFloatingPanels: shell.onCloseFloatingPanels,
    onCloseHighlightChoice: selectionActions.onCloseHighlightChoice,
    onCloseReaderChat: chatActions ? closeReaderChat : undefined,
    onAskSelection: selectionActions.onAskSelection ? askSelection : undefined,
    onNavigateAnnotation: annotationActions.onNavigateAnnotation,
    onOpenReaderChat: chatActions ? openReaderChat : undefined,
    onOpenComposer: selectionActions.onOpenComposer,
    onOpenSearch: toolbar?.search ? openSearch : undefined,
    onResolveAnnotationNavigation: annotationActions.onResolveAnnotationNavigation,
    onToggleSettings: shell.onToggleSettings,
    readerChatOpen: chat?.open,
  });
  React.useImperativeHandle(
    surfaceHandleRef,
    () => ({
      getArticleElement: () => articleRef.current,
      getCanvasElement: () => canvasRef.current,
      getRailElement: () => notesRef.current,
      getViewportElement: () => surfaceRef.current,
      requestSelectionCopy,
    }),
    [requestSelectionCopy],
  );
  const surfaceActions = React.useMemo(
    () => ({
      annotation: annotationActions,
      selection: {
        ...selectionActions,
        onAskSelection: (action: SelectionAction) => askSelection(action, 'pointer'),
      },
    }),
    [annotationActions, askSelection, selectionActions],
  );
  const surfaceRefs = React.useMemo(
    () => ({ articleRef, canvasRef, notesRef, selectionMenuRef, surfaceRef }),
    [selectionMenuRef],
  );
  // Recreated when the active annotation or the filters change, so a hidden active annotation is cleared after that commit.
  const attachRoot = React.useCallback(() => {
    clearHiddenActiveAnnotation();
  }, [clearHiddenActiveAnnotation]);
  const hasToc = tocItems.length > 0;

  const style: ReaderAppStyle = {
    '--reader-font-size': `${readerSettings.fontSize}px`,
    '--reader-content-width': `${readerSettings.contentWidth}px`,
    '--reader-content-bg': readerSettings.backgroundColor,
    '--reader-distillation-line': readerSettings.distillationColor,
    ...readerPaperCssVariables(readerSettings.backgroundColor),
    ...(annotationRailLayout.articleWidth
      ? { '--reader-layout-article-width': `${annotationRailLayout.articleWidth}px` }
      : {}),
  };

  return (
    <ReaderTooltipProvider>
      <div
        ref={attachRoot}
        className={[
          'reader-app',
          embedded ? 'is-embedded' : '',
          annotationRailLayout.mode === 'both' ? 'is-annotation-both' : '',
          annotationRailLayout.mode === 'left' ? 'is-annotation-left' : '',
          annotationRailLayout.mode === 'stacked' ? 'is-annotation-stacked' : '',
          annotationRailLayout.mode === 'right' ? 'is-annotation-right' : '',
          hasToc ? 'has-toc' : '',
          hasToc && tocOpen ? 'is-toc-open' : '',
          readerBackgroundTone(readerSettings.backgroundColor) === 'dark'
            ? 'is-reader-background-dark'
            : 'is-reader-background-light',
        ]
          .filter(Boolean)
          .join(' ')}
        style={style}
        onPointerDownCapture={handleReaderPointerDownCapture}
      >
        <ReaderToolbar
          articleLeadingVisual={toolbar?.articleLeadingVisual}
          extracted={article.extracted}
          headerMeta={toolbar?.headerMeta}
          labels={labels}
          readingProgress={toolbar?.readingProgress}
          toolbarArticleAction={toolbar?.articleAction}
          onClose={shell.onClose}
        />

        <ReaderFloatingToolbar
          annotationNavigation={annotationNavigation}
          controls={toolbar?.controls}
          hasToc={hasToc}
          labels={labels}
          search={toolbar?.search}
          searchInputRef={searchInputRef}
          showAnnotationNavigation={Boolean(
            annotationActions.onResolveAnnotationNavigation &&
            annotationActions.onNavigateAnnotation,
          )}
          tocOpen={tocOpen}
          onNavigateAnnotation={navigateAnnotation}
          onToggleToc={tocActions.onToggleToc}
        />

        {showSettings ? (
          <ReaderFloatingPanels
            labels={readerSettingsLabels(labels)}
            readerSettings={readerSettings}
            settingsOpen={settingsOpen}
            onUpdateReaderSettings={shell.onUpdateReaderSettings}
          />
        ) : null}

        <button
          className="reader-responsive-scrim"
          type="button"
          aria-label={labels.closeSidebar}
          onClick={shell.onCloseResponsivePanels}
        />

        <main className="reader-main" ref={railLayoutRef}>
          <ReaderTocPanel
            annotationTotals={annotationTotals}
            hasToc={hasToc}
            labels={labels}
            activeTocIndex={toc.activeIndex}
            tocAnnotationStats={toc.annotationStats}
            tocItems={tocItems}
            tocOpen={tocOpen}
            onScrollToHeading={tocActions.onScrollToHeading}
          />

          <ReaderSurfaceView
            actions={surfaceActions}
            agents={agentModel}
            annotationRail={annotationRail}
            annotationRailLayout={annotationRailLayout}
            annotations={annotationModel}
            article={article}
            chatAvailable={Boolean(chat)}
            labels={labels}
            refs={surfaceRefs}
            search={toolbar?.search}
            selection={selection}
            settings={settings}
            userProfile={userProfile}
          />
        </main>

        {viewportOverlay}

        {chat && chatActions ? (
          <ReaderChatPanel
            activationSource={chatActivationSource}
            agents={agents}
            draftContext={chat.draftContext}
            error={chat.error}
            errorCanRetry={chat.errorCanRetry}
            errorOpenSettings={chat.errorOpenSettings}
            labels={labels}
            messageSendShortcut={messageSendShortcut}
            open={chat.open}
            selectedAssistantId={chat.selectedAssistantId}
            sending={chat.sending}
            shortcutModifier={shortcutModifier}
            state={chat.state}
            toggleShortcut={readerChatShortcut}
            onClearDraftContext={chatActions.onClearDraftContext}
            onClearSession={chatActions.onClearSession}
            onClose={closeReaderChat}
            onNewSession={chatActions.onNewSession}
            onOpen={openReaderChat}
            onOpenReference={chatActions.onOpenReference}
            onOpenSettings={chatActions.onOpenSettings}
            onRetry={chatActions.onRetry}
            onRevealContext={chatActions.onRevealContext}
            onSelectAssistant={chatActions.onSelectAssistant}
            onSelectSession={chatActions.onSelectSession}
            onStop={chatActions.onStop}
            onSubmit={chatActions.onSubmit}
          />
        ) : null}

        {overlays}
      </div>
    </ReaderTooltipProvider>
  );
}

function readerSettingsLabels(labels: ReaderUiLabels) {
  return {
    articleWidth: labels.articleWidth,
    fontSize: labels.fontSize,
  };
}
