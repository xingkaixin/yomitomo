import type { YomitomoDesktopApi } from '../../../preload';
import { getDesktopApi } from '../shell/app-desktop-api';

type AnnotationWindowDesktopApi = Pick<
  YomitomoDesktopApi,
  'agent' | 'annotations' | 'article' | 'platform' | 'store'
>;

export function distillationDraftKey(articleId: string, annotationId: string) {
  return `annotation-distillation-draft:${articleId}:${annotationId}`;
}

export function createAnnotationWindowActions(getDesktop: () => AnnotationWindowDesktopApi) {
  let pendingDraft = Promise.resolve();
  function saveDraft(value: string | null) {
    const write = () => getDesktop().annotations.sedimentation.saveDraft(value);
    pendingDraft = pendingDraft.then(write, write);
    return pendingDraft;
  }

  return {
    saveDraft,
    commitSedimentation: (
      input: Parameters<AnnotationWindowDesktopApi['annotations']['sedimentation']['commit']>[0],
    ) => getDesktop().annotations.sedimentation.commit(input),
    deleteCommentAndReload: async (articleId: string, annotationId: string, commentId: string) => {
      const desktop = getDesktop();
      await desktop.article.deleteComment({ articleId, annotationId, commentId });
      return desktop.article.get(articleId);
    },
    loadArticle: (articleId: string) => getDesktop().article.get(articleId),
    loadWindow: async (articleId: string, draftKey?: string) => {
      const desktop = getDesktop();
      const [article, store, draft] = await Promise.all([
        desktop.article.get(articleId),
        desktop.store.getState(),
        draftKey ? desktop.annotations.sedimentation.getDraft() : null,
      ]);
      if (draftKey) {
        if (draft) {
          if (draft.content === null) window.localStorage.removeItem(draftKey);
          else window.localStorage.setItem(draftKey, draft.content);
        } else {
          const legacy = window.localStorage.getItem(draftKey);
          if (legacy !== null) await saveDraft(legacy);
        }
      }
      return { article, store };
    },
    openSedimentation: (
      input: Parameters<AnnotationWindowDesktopApi['annotations']['sedimentation']['open']>[0],
    ) => getDesktop().annotations.sedimentation.open(input),
    platform: () => getDesktop().platform,
    requestAgentDistillationReviewStream: (
      payload: Parameters<
        AnnotationWindowDesktopApi['agent']['requestDistillationReviewStream']
      >[0],
      onEvent: Parameters<
        AnnotationWindowDesktopApi['agent']['requestDistillationReviewStream']
      >[1],
    ) => getDesktop().agent.requestDistillationReviewStream(payload, onEvent),
    saveAnnotationColor: (
      input: Parameters<AnnotationWindowDesktopApi['article']['saveAnnotationColor']>[0],
    ) => getDesktop().article.saveAnnotationColor(input),
    saveComment: (
      articleId: string,
      annotationId: string,
      comment: Parameters<AnnotationWindowDesktopApi['article']['saveComment']>[0]['comment'],
      updatedAt?: string,
    ) => getDesktop().article.saveComment({ articleId, annotationId, comment, updatedAt }),
    saveDistillationAndReload: async (
      input: Parameters<AnnotationWindowDesktopApi['article']['saveAnnotationDistillation']>[0],
    ) => {
      const desktop = getDesktop();
      const patch = await desktop.article.saveAnnotationDistillation(input);
      return patch ? desktop.article.get(patch.article.id) : null;
    },
    subscribeToArticlePatches: (
      onPatch: Parameters<AnnotationWindowDesktopApi['article']['onPatched']>[0],
    ) => {
      const subscribe = getDesktop().article?.onPatched;
      return typeof subscribe === 'function' ? subscribe(onPatch) : () => undefined;
    },
  };
}

export const annotationWindowActions = createAnnotationWindowActions(getDesktopApi);
