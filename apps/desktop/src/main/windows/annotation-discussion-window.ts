import { BrowserWindow, type IpcMainInvokeEvent } from 'electron';
import type {
  AnnotationDiscussionWindowOpenInput,
  AnnotationDiscussionWindowStateEvent,
  AnnotationDiscussionWindowsCloseArticleInput,
} from '../../ipc-contract';
import { handleDesktopIpc, type DesktopMainIpcContext } from '../ipc/ipc';
import { sendDesktopIpcRendererEvent } from '../ipc/ipc-events';
import {
  annotationWindowRoutes,
  closeArticleAnnotationWindows,
  consumeAnnotationThoughtDraft,
  findRelatedFromDiscussion,
  openAnnotationWindow,
  type AnnotationWindowConfiguration,
  type AnnotationWindowIpcContext,
} from './annotation-window-lifecycle';
import {
  respondToDiscussionWindowTransition,
  transitionDiscussionWindow,
} from './discussion-window-transition';
import { installNativeWindowMinimize } from './native-window-minimize';

const discussionWindowConfiguration = {
  route: annotationWindowRoutes.discussion,
  dimensions: {
    width: 920,
    height: 680,
    minWidth: 720,
    minHeight: 520,
  },
  initialTitle: ({ annotationId }) => `Annotation discussion - ${annotationId.slice(0, 8)}`,
  installDomainEvents: (context, input, window) => {
    installNativeWindowMinimize(window, () => {
      void transitionDiscussionWindow(context.getMainWindow(), window, 'minimize', input);
    });
    window.once('ready-to-show', () => sendWindowState(context, input, window, false));
    window.on('minimize', () => {
      void transitionDiscussionWindow(context.getMainWindow(), window, 'minimize', input);
    });
    window.on('hide', () => sendWindowState(context, input, window, true));
    window.on('restore', () => sendWindowState(context, input, window, false));
    window.on('show', () => sendWindowState(context, input, window, false));
    window.on('focus', () => sendWindowState(context, input, window, false));
  },
  onRemoved: (context, input, windowId) => sendWindowStateRemoved(context, input, windowId),
} satisfies AnnotationWindowConfiguration<AnnotationDiscussionWindowOpenInput>;

export function registerAnnotationDiscussionWindowIpc(
  context: AnnotationWindowIpcContext & Pick<DesktopMainIpcContext, 'getPersistenceModules'>,
) {
  handleDesktopIpc('annotation-discussion:transition-response', (event, response) =>
    respondToDiscussionWindowTransition(BrowserWindow.fromWebContents(event.sender), response),
  );
  handleDesktopIpc('annotation-discussion:open', async (event, input) => {
    if (input.thoughtDraft !== undefined) {
      const { storeArticles } = await context.getPersistenceModules();
      const article = await storeArticles.readArticle(input.articleId);
      if (!article?.annotations.some((annotation) => annotation.id === input.annotationId)) {
        throw new Error('Reading source is unavailable');
      }
    }
    return openAnnotationDiscussionWindow(context, input, event);
  });
  handleDesktopIpc('annotation-discussion:close-article', (_event, input) =>
    closeArticleDiscussionWindows(input),
  );
  handleDesktopIpc('annotation-discussion:find-related', (event) =>
    findRelatedFromDiscussion(context, event.sender),
  );
  handleDesktopIpc('annotation-discussion:consume-thought-draft', (event) =>
    consumeAnnotationThoughtDraft(event.sender),
  );
}

function openAnnotationDiscussionWindow(
  context: AnnotationWindowIpcContext,
  input: AnnotationDiscussionWindowOpenInput,
  event: IpcMainInvokeEvent,
) {
  return openAnnotationWindow(context, event, input, discussionWindowConfiguration);
}

function sendWindowState(
  context: AnnotationWindowIpcContext,
  input: AnnotationDiscussionWindowOpenInput,
  window: BrowserWindow,
  minimized: boolean,
) {
  sendStateEvent(context, {
    type: 'upsert',
    window: {
      articleId: input.articleId,
      annotationId: input.annotationId,
      windowId: window.id,
      minimized,
    },
  });
}

function sendWindowStateRemoved(
  context: AnnotationWindowIpcContext,
  input: AnnotationDiscussionWindowOpenInput,
  windowId: number,
) {
  sendStateEvent(context, {
    type: 'remove',
    articleId: input.articleId,
    annotationId: input.annotationId,
    windowId,
  });
}

function sendStateEvent(
  context: AnnotationWindowIpcContext,
  event: AnnotationDiscussionWindowStateEvent,
) {
  const mainWindow = context.getMainWindow();
  if (!mainWindow || mainWindow.isDestroyed()) return;
  sendDesktopIpcRendererEvent(mainWindow.webContents, 'annotation-discussion:window-state', event);
}

function closeArticleDiscussionWindows({
  articleId,
}: AnnotationDiscussionWindowsCloseArticleInput) {
  return { closed: closeArticleAnnotationWindows(annotationWindowRoutes.discussion, articleId) };
}
