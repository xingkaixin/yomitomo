import { useCallback } from 'react';
import i18next from 'i18next';
import type { ArticleReadingProgress, ArticleRecord, Annotation, Comment } from '@yomitomo/shared';
import { annotationsWithSavedColor } from '../source/bookcase/source-annotation-updates';
import { deleteAnnotationComment, sortAnnotations } from '@yomitomo/core';
import type {
  ArticleMetadataUpdateInput,
  ArticleReaderChatStateSaveInput,
  TextImportCommitInput,
  WindowAnimationSourceRect,
} from '../../../ipc-contract';
import { articleStorePatchCommit, type ArticleStore } from './app-article-store';
import { getDesktopApi } from './app-desktop-api';

type ImportProgressCallback = (progress: number) => void;

type UseAppArticleStoreActionsInput = {
  articleStore: ArticleStore;
};

export function useAppArticleStoreActions({ articleStore }: UseAppArticleStoreActionsInput) {
  const deleteArticle = useCallback(
    async (articleId: string) => {
      await articleStore.runMutation({
        invoke: () => getDesktopApi().article.delete(articleId),
        reconcile: (patch) => articleStorePatchCommit({ type: 'article-delete', ...patch }),
      });
    },
    [articleStore],
  );

  const readArticle = useCallback(async (articleId: string) => {
    return getDesktopApi().article.get(articleId);
  }, []);

  const deleteArticleAnnotation = useCallback(
    async (articleId: string, annotationId: string) => {
      const result = await articleStore.runMutation({
        invoke: () =>
          getDesktopApi().article.deleteAnnotation({
            articleId,
            annotationId,
          }),
        reconcile: (patch) => ({
          patches: patch ? [patch] : [],
          current: patch
            ? {
                type: 'update',
                articleId,
                update: (article) => ({
                  ...article,
                  annotations: article.annotations.filter(
                    (annotation) => annotation.id !== annotationId,
                  ),
                  updatedAt: patch.article.updatedAt,
                }),
              }
            : undefined,
        }),
      });
      return result?.article.updatedAt;
    },
    [articleStore],
  );

  const deleteArticleComment = useCallback(
    async (articleId: string, annotationId: string, commentId: string) => {
      const result = await articleStore.runMutation({
        invoke: () =>
          getDesktopApi().article.deleteComment({
            articleId,
            annotationId,
            commentId,
          }),
        reconcile: (patch) => ({
          patches: patch ? [patch] : [],
          current: patch
            ? {
                type: 'update',
                articleId,
                update: (article) =>
                  articleWithAnnotations(
                    article,
                    annotationsWithoutDeletedComment(
                      article.annotations,
                      annotationId,
                      commentId,
                      patch.article.updatedAt,
                    ),
                    patch.article.updatedAt,
                  ),
              }
            : undefined,
        }),
      });
      return result?.article.updatedAt;
    },
    [articleStore],
  );

  const saveArticleAnnotation = useCallback(
    async (articleId: string, annotation: Annotation, updatedAt?: string) => {
      const result = await articleStore.runMutation({
        invoke: () =>
          getDesktopApi().article.saveAnnotation({
            articleId,
            annotation,
            updatedAt,
          }),
        reconcile: (patch) => ({
          patches: patch ? [patch] : [],
          current: patch
            ? {
                type: 'update',
                articleId,
                update: (article) =>
                  articleWithAnnotations(
                    article,
                    annotationsWithSavedAnnotation(article.annotations, annotation),
                    patch.article.updatedAt,
                  ),
              }
            : undefined,
        }),
      });
      return result?.article.updatedAt;
    },
    [articleStore],
  );

  const saveArticleAnnotationColor = useCallback(
    async (articleId: string, annotationId: string, color: string, updatedAt: string) => {
      const result = await articleStore.runMutation({
        invoke: () =>
          getDesktopApi().article.saveAnnotationColor({
            articleId,
            annotationId,
            color,
            updatedAt,
          }),
        reconcile: (patch) => ({
          patches: patch ? [patch] : [],
          current: patch
            ? {
                type: 'update',
                articleId,
                update: (article) =>
                  articleWithAnnotations(
                    article,
                    annotationsWithSavedColor(article.annotations, annotationId, color, updatedAt),
                    patch.article.updatedAt,
                  ),
              }
            : undefined,
        }),
      });
      return result?.article.updatedAt;
    },
    [articleStore],
  );

  const saveArticleComment = useCallback(
    async (articleId: string, annotationId: string, comment: Comment, updatedAt?: string) => {
      const result = await articleStore.runMutation({
        invoke: () =>
          getDesktopApi().article.saveComment({
            articleId,
            annotationId,
            comment,
            updatedAt,
          }),
        reconcile: (patch) => ({
          patches: patch ? [patch] : [],
          current: patch
            ? {
                type: 'update',
                articleId,
                update: (article) =>
                  articleWithAnnotations(
                    article,
                    annotationsWithSavedComment(article.annotations, annotationId, comment),
                    patch.article.updatedAt,
                  ),
              }
            : undefined,
        }),
      });
      return result?.article.updatedAt;
    },
    [articleStore],
  );

  const openArticleDiscussion = useCallback(
    async (articleId: string, annotationId: string, sourceRect?: WindowAnimationSourceRect) => {
      await getDesktopApi().annotations.discussion.open({
        articleId,
        annotationId,
        ...(sourceRect ? { sourceRect } : {}),
      });
    },
    [],
  );

  const closeArticleDiscussions = useCallback(async (articleId: string) => {
    await getDesktopApi().annotations.discussion.closeArticle({ articleId });
  }, []);

  const saveArticleReadingProgress = useCallback(
    async (articleId: string, progress: ArticleReadingProgress) => {
      await articleStore.runMutation({
        optimistic: {
          patches: [
            {
              type: 'article-reading-progress',
              articleId,
              readingProgress: progress,
              updatedAt: progress.updatedAt,
            },
          ],
          current: {
            type: 'update',
            articleId,
            update: (article) => ({
              ...article,
              readingProgress: progress,
              updatedAt: progress.updatedAt,
            }),
          },
        },
        invoke: () =>
          getDesktopApi().article.saveReadingProgress({
            articleId,
            progress,
          }),
        reconcile: (patch) => ({
          patches: [{ type: 'article-reading-progress', ...patch }],
          current: {
            type: 'update',
            articleId,
            update: (article) => ({
              ...article,
              readingProgress: patch.readingProgress,
              updatedAt: patch.updatedAt,
            }),
          },
        }),
        serialize: 'reading-progress',
      });
    },
    [articleStore],
  );

  const saveArticleReaderChatState = useCallback(
    async (input: ArticleReaderChatStateSaveInput) => {
      return articleStore.runMutation({
        invoke: () => getDesktopApi().article.saveReaderChatState(input),
        reconcile: articleStorePatchCommit,
      });
    },
    [articleStore],
  );

  const updateArticleMetadata = useCallback(
    async (input: ArticleMetadataUpdateInput) => {
      return articleStore.runMutation({
        invoke: () => getDesktopApi().article.updateMetadata(input),
        reconcile: (patch) => ({
          patches: patch ? [patch] : [],
          current: patch
            ? {
                type: 'update',
                articleId: input.articleId,
                update: (article): ArticleRecord => {
                  if (article.sourceType === 'pdf' && patch.article.sourceType === 'pdf') {
                    return {
                      ...article,
                      title: patch.article.title,
                      byline: patch.article.byline,
                      updatedAt: patch.article.updatedAt,
                      pdf: { ...article.pdf, metadata: patch.article.pdf.metadata },
                    };
                  }
                  if (article.sourceType === 'ebook' && patch.article.sourceType === 'ebook') {
                    return {
                      ...article,
                      title: patch.article.title,
                      byline: patch.article.byline,
                      updatedAt: patch.article.updatedAt,
                      ebook: { ...article.ebook, metadata: patch.article.ebook.metadata },
                    };
                  }
                  return {
                    ...article,
                    title: patch.article.title,
                    byline: patch.article.byline,
                    updatedAt: patch.article.updatedAt,
                  };
                },
              }
            : undefined,
        }),
      });
    },
    [articleStore],
  );

  const importArticleUrl = useCallback(
    async (url: string, requestId?: string, options?: { interactive?: boolean }) => {
      return articleStore.runMutation({
        invoke: () =>
          getDesktopApi().article.importUrl({
            url,
            requestId,
            ...(options?.interactive ? { interactive: true } : {}),
          }),
        reconcile: (result) => ({
          patches: result.status === 'imported' ? [result.patch] : [],
        }),
      });
    },
    [articleStore],
  );

  const cancelArticleUrlImport = useCallback((requestId: string) => {
    return getDesktopApi().article.cancelUrlImport(requestId);
  }, []);

  const importEbookFile = useCallback(
    async (file: File, onProgress?: ImportProgressCallback) => {
      return articleStore.runMutation({
        invoke: async () => {
          onProgress?.(4);
          const data = await readFileArrayBuffer(
            file,
            (progress) => {
              onProgress?.(Math.min(76, Math.round(progress * 76)));
            },
            i18next.t('library.import.ebook.readFailed'),
          );
          onProgress?.(82);
          const result = await getDesktopApi().article.ebook.importFile({
            fileName: file.name,
            mimeType: file.type,
            data,
          });
          onProgress?.(100);
          return result;
        },
        reconcile: (result) => ({
          patches: result.status === 'imported' ? [result.patch] : [],
        }),
      });
    },
    [articleStore],
  );

  const commitTextImport = useCallback(
    async (input: TextImportCommitInput) => {
      return articleStore.runMutation({
        invoke: () => getDesktopApi().article.text.commitImport(input),
        reconcile: (result) => ({
          // main excludes the sender from article:patched, so this result is the
          // importing window's only source for its own new articles.
          patches: result.patches,
        }),
      });
    },
    [articleStore],
  );

  const importPdfFile = useCallback(
    async (file: File, onProgress?: ImportProgressCallback) => {
      return articleStore.runMutation({
        invoke: async () => {
          onProgress?.(4);
          const data = await readFileArrayBuffer(
            file,
            (progress) => {
              onProgress?.(Math.min(76, Math.round(progress * 76)));
            },
            i18next.t('library.import.pdf.readFailed'),
          );
          onProgress?.(82);
          const result = await getDesktopApi().article.pdf.importFile({
            fileName: file.name,
            mimeType: file.type,
            data,
          });
          onProgress?.(100);
          return result;
        },
        reconcile: (result) => ({
          patches: result.status === 'imported' ? [result.patch] : [],
        }),
      });
    },
    [articleStore],
  );

  return {
    deleteArticle,
    deleteArticleAnnotation,
    deleteArticleComment,
    closeArticleDiscussions,
    openArticleDiscussion,
    readArticle,
    saveArticleAnnotation,
    saveArticleAnnotationColor,
    saveArticleComment,
    saveArticleReadingProgress,
    saveArticleReaderChatState,
    updateArticleMetadata,
    importArticleUrl,
    cancelArticleUrlImport,
    commitTextImport,
    importEbookFile,
    importPdfFile,
  };
}

export type ArticleActions = ReturnType<typeof useAppArticleStoreActions>;
export type ReaderArticleActions = Pick<
  ArticleActions,
  | 'deleteArticleAnnotation'
  | 'deleteArticleComment'
  | 'openArticleDiscussion'
  | 'saveArticleAnnotationColor'
  | 'saveArticleAnnotation'
  | 'saveArticleComment'
  | 'saveArticleReadingProgress'
  | 'saveArticleReaderChatState'
>;

function articleWithAnnotations(
  article: ArticleRecord,
  annotations: Annotation[],
  updatedAt: string,
) {
  return {
    ...article,
    annotations: sortAnnotations(annotations),
    updatedAt,
  };
}

function annotationsWithSavedAnnotation(annotations: Annotation[], saved: Annotation) {
  const existing = annotations.some((annotation) => annotation.id === saved.id);
  return existing ? annotations : [...annotations, saved];
}

function annotationsWithSavedComment(
  annotations: Annotation[],
  annotationId: string,
  saved: Comment,
) {
  return annotations.map((annotation) => {
    if (annotation.id !== annotationId) return annotation;
    const existing = annotation.comments.some((comment) => comment.id === saved.id);
    return existing ? annotation : { ...annotation, comments: [...annotation.comments, saved] };
  });
}

function annotationsWithoutDeletedComment(
  annotations: Annotation[],
  annotationId: string,
  commentId: string,
  updatedAt: string,
) {
  return (
    deleteAnnotationComment(annotations, annotationId, commentId, updatedAt) ||
    annotations.map((annotation) =>
      annotation.id === annotationId ? { ...annotation, updatedAt } : annotation,
    )
  );
}

function readFileArrayBuffer(
  file: File,
  onProgress: (progress: number) => void,
  errorMessage: string,
) {
  return new Promise<ArrayBuffer>((resolve, reject) => {
    const reader = new FileReader();
    reader.addEventListener('progress', (event) => {
      if (!event.lengthComputable) return;
      onProgress(event.loaded / event.total);
    });
    reader.addEventListener('load', () => {
      if (reader.result instanceof ArrayBuffer) {
        onProgress(1);
        resolve(reader.result);
        return;
      }
      reject(new Error(errorMessage));
    });
    reader.addEventListener('error', () => reject(reader.error || new Error(errorMessage)));
    reader.readAsArrayBuffer(file);
  });
}
