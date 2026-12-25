// @vitest-environment jsdom

import React from 'react';
import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { ReaderTooltipProvider } from '@yomitomo/reader-ui/reader-component-primitives';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  ArticleRecord,
  ArticleSummaryRecord,
  Collection,
  CollectionMember,
  ContentRef,
  WeReadBook,
} from '@yomitomo/shared';
import { emptyDesktopStore } from '../../../app-store';
import type { LibraryCatalogEntity, LibraryCatalogListResult } from '../../../ipc-contract';
import { renderWithQueryClient } from '../__tests__/query-test-utils';
import { ensureAppI18nLanguage, initializeAppI18n } from '../i18n/app-i18n';
import { createDesktopStore } from '../shell/app-desktop-store';
import { AppSessionStoreProvider, createAppSessionStore } from '../shell/app-session';
import { appToast } from '../shell/app-toast';
import { LibraryHome } from './app-reading-library-home';
import type { LibraryQuerySession } from './use-library-query-session';

const now = '2026-06-10T00:00:00.000Z';

function makeArticle(id: string, title: string): ArticleSummaryRecord {
  return {
    id,
    url: `https://example.com/${id}`,
    canonicalUrl: `https://example.com/${id}`,
    title,
    byline: 'Author',
    siteName: 'Example',
    sourceType: 'web',
    contentHash: `hash_${id}`,
    createdAt: now,
    updatedAt: now,
    excerpt: 'Excerpt',
    counts: {
      annotationCount: 0,
      thoughtCount: 0,
      aiCommentCount: 0,
      discussionCommentCount: 0,
      distillationCount: 0,
    },
  };
}

function makeWeReadBook(bookId: string, title: string): WeReadBook {
  return {
    bookId,
    title,
    author: 'WeRead Author',
    cover: '',
    readingProgress: 40,
    bookmarkCount: 0,
    noteCount: 2,
    reviewCount: 0,
    updatedAt: now,
  };
}

function makeCollection(id: string, name: string): Collection {
  return {
    id,
    name,
    createdAt: now,
    updatedAt: now,
  };
}

function makeArticleEntity(id: string, title: string, pinned = false): LibraryCatalogEntity {
  return {
    kind: 'item',
    source: 'article',
    pinned,
    sortTime: now,
    article: makeArticle(id, title),
  };
}

function makeWeReadEntity(bookId: string, title: string, pinned = false): LibraryCatalogEntity {
  return {
    kind: 'item',
    source: 'weread',
    pinned,
    sortTime: now,
    weread: makeWeReadBook(bookId, title),
  };
}

function makeCollectionEntity(collection: Collection, pinned = false): LibraryCatalogEntity {
  return {
    kind: 'col',
    pinned,
    sortTime: now,
    collection,
    memberCount: 2,
    coverMembers: [],
  };
}

function makeQuerySession(
  entities: LibraryCatalogEntity[],
  overrides: {
    scope?: LibraryQuerySession['state']['scope'];
    searchQuery?: string;
    statusFilter?: LibraryQuerySession['state']['statusFilter'];
    sort?: LibraryQuerySession['state']['sort'];
    page?: number;
  } = {},
): LibraryQuerySession {
  const result: LibraryCatalogListResult = {
    entities,
    itemCounts: { web: 2, ebook: 0, pdf: 0, text: 0, weread: 1 },
    page: overrides.page ?? 1,
    pageSize: 18,
    query: overrides.searchQuery ?? '',
    totalCount: entities.length,
    unfilteredCount: entities.length,
  };
  const state: LibraryQuerySession['state'] = {
    scope: overrides.scope ?? { kind: 'library' },
    searchQuery: overrides.searchQuery ?? '',
    selectedTypes: new Set(),
    sort: overrides.sort ?? 'title',
    statusFilter: overrides.statusFilter ?? 'all',
    page: overrides.page ?? 1,
    pageSize: 18,
    pageTransition: 'none',
  };
  return {
    actions: {
      changePage: vi.fn(),
      changePageSize: vi.fn(),
      changeSort: vi.fn(),
      changeStatusFilter: vi.fn(),
      closeCollection: vi.fn(),
      openCollection: vi.fn(),
      resetTypes: vi.fn(),
      toggleType: vi.fn(),
      updateSearchQuery: vi.fn(),
    },
    availableTypes: ['web', 'weread'],
    catalog: {
      status: 'ready',
      result,
      error: null,
    },
    input: {
      scope: state.scope,
      query: state.searchQuery,
      sort: state.sort,
      status: state.statusFilter,
      page: state.page,
      pageSize: state.pageSize,
    },
    pageCount: 1,
    state,
  };
}

function renderLibraryHome(options: {
  entities: LibraryCatalogEntity[];
  collections?: Collection[];
  collectionMembers?: CollectionMember[];
  queryOverrides?: Parameters<typeof makeQuerySession>[1];
  onAddCollectionMembers?: (collectionId: string, members: ContentRef[]) => Promise<void>;
  onCreateCollection?: (name: string) => Promise<Collection>;
  onRemoveCollectionMember?: (collectionId: string, member: ContentRef) => Promise<void>;
  onDeleteArticle?: (articleId: string) => Promise<boolean>;
  onOpenArticle?: (article: ArticleRecord | ArticleSummaryRecord) => void;
  onOpenWeReadBook?: (book: WeReadBook) => void;
  onSetLibraryPin?: (input: {
    target: { kind: 'article' | 'weread' | 'collection'; id: string };
    pinned: boolean;
  }) => Promise<boolean | void>;
}) {
  const onAddCollectionMembers = options.onAddCollectionMembers ?? vi.fn(async () => undefined);
  const onCreateCollection =
    options.onCreateCollection ??
    vi.fn(async (name: string) => makeCollection(`col_${name}`, name));
  const onRemoveCollectionMember = options.onRemoveCollectionMember ?? vi.fn(async () => undefined);
  const onDeleteArticle = options.onDeleteArticle ?? vi.fn(async () => true);
  const onOpenArticle = options.onOpenArticle ?? vi.fn();
  const onOpenWeReadBook = options.onOpenWeReadBook ?? vi.fn();
  const onSetLibraryPin = options.onSetLibraryPin ?? vi.fn(async () => true);

  const sessionStore = createAppSessionStore(createDesktopStore());
  const querySession = makeQuerySession(options.entities, options.queryOverrides);

  const renderTree = (nextQuerySession: LibraryQuerySession) => (
    <AppSessionStoreProvider store={sessionStore}>
      <ReaderTooltipProvider>
        <LibraryHome
          catalogRevision={1}
          collectionActions={{
            onAddCollectionMembers,
            onCreateCollection,
            onDeleteCollection: vi.fn(async () => undefined),
            onRemoveCollectionMember,
            onRenameCollection: vi.fn(async () => undefined),
          }}
          content={{
            collections: options.collections ?? [],
            collectionMembers: options.collectionMembers ?? [],
          }}
          imports={{
            onCommitTextImport: vi.fn(async () => undefined),
            onImportArticleUrl: vi.fn(async () => Promise.reject(new Error('unused'))),
            onImportEbookFile: vi.fn(async () => Promise.reject(new Error('unused'))),
            onImportPdfFile: vi.fn(async () => Promise.reject(new Error('unused'))),
          }}
          itemActions={{
            onDeleteArticle,
            onOpenArticle,
            onOpenWeReadBook,
            onOpenWeReadExternal: vi.fn(),
            onSetLibraryPin,
            onUpdateArticleMetadata: vi.fn(async () => undefined),
          }}
          querySession={nextQuerySession}
          settingsControl={{ settings: emptyDesktopStore.settings }}
          weRead={{
            openMessage: '',
            settings: { configured: true, openMethod: 'in-app' },
            syncing: false,
            onSync: vi.fn(),
          }}
        />
      </ReaderTooltipProvider>
    </AppSessionStoreProvider>
  );

  const view = renderWithQueryClient(renderTree(querySession));
  return {
    ...view,
    rerenderWithQuery: (nextOverrides: Parameters<typeof makeQuerySession>[1]) =>
      view.rerender(renderTree(makeQuerySession(options.entities, nextOverrides))),
    mocks: {
      onAddCollectionMembers,
      onCreateCollection,
      onRemoveCollectionMember,
      onDeleteArticle,
      onOpenArticle,
      onOpenWeReadBook,
      onSetLibraryPin,
    },
  };
}

function expectSelectedCount(count: number) {
  const toolbar = screen.getByRole('toolbar', { name: 'Bulk actions' });
  expect(toolbar.querySelector('.library-bulk-bar-count')?.textContent).toBe(`${count} selected`);
}

describe('LibraryHome multi-select and bulk actions', () => {
  beforeAll(async () => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class {
        observe() {}
        unobserve() {}
        disconnect() {}
      };
    }
    if (typeof window.matchMedia !== 'function') {
      Object.defineProperty(window, 'matchMedia', {
        writable: true,
        value: () => ({
          matches: false,
          media: '',
          onchange: null,
          addListener: () => {},
          removeListener: () => {},
          addEventListener: () => {},
          removeEventListener: () => {},
          dispatchEvent: () => false,
        }),
      });
    }
    initializeAppI18n('en');
    await ensureAppI18nLanguage('en');
    await waitFor(() => {
      expect(document.documentElement.lang).toBe('en');
    });
  });

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it('enters select mode from toolbar or hover checkbox, toggles cards without opening reader, and exits on Escape or Cancel', () => {
    const col = makeCollection('col_1', 'Research');
    const entities = [
      makeCollectionEntity(col),
      makeArticleEntity('art_1', 'Article One'),
      makeWeReadEntity('wr_1', 'WeRead Book One'),
    ];
    const { mocks } = renderLibraryHome({ entities, collections: [col] });

    // Collection cards do not render selection checkboxes.
    expect(screen.queryByRole('checkbox', { name: /Research/ })).toBeNull();

    // Entering select mode by clicking a card's hover checkbox selects that item immediately.
    const articleCheckbox = screen.getByRole('checkbox', { name: 'Select “Article One”' });
    fireEvent.click(articleCheckbox);
    expect(mocks.onOpenArticle).not.toHaveBeenCalled();
    expect(screen.getByRole('toolbar', { name: 'Bulk actions' })).toBeTruthy();
    expectSelectedCount(1);
    expect(screen.queryByRole('button', { name: /More actions/i })).toBeNull();

    // Clicking a dimmed collection card in select mode does not open the collection.
    fireEvent.click(screen.getByRole('heading', { name: 'Research' }));
    expect(mocks.onOpenArticle).not.toHaveBeenCalled();

    // Clicking another card body in select mode toggles selection instead of opening the reader.
    fireEvent.click(screen.getByRole('heading', { name: 'WeRead Book One' }));
    expect(mocks.onOpenWeReadBook).not.toHaveBeenCalled();
    expectSelectedCount(2);

    // Pressing Escape exits select mode cleanly.
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();

    // Re-entering via toolbar Select toggle and exiting via Cancel button.
    fireEvent.click(screen.getByRole('button', { name: 'Select' }));
    fireEvent.click(screen.getByRole('heading', { name: 'Article One' }));
    expectSelectedCount(1);
    fireEvent.click(screen.getByRole('toolbar').querySelector('.is-cancel')!);
    expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();
  });

  it('selects all selectable items on page and excludes collection folders', () => {
    const col = makeCollection('col_1', 'Research');
    const entities = [
      makeCollectionEntity(col),
      makeArticleEntity('art_1', 'Article One'),
      makeArticleEntity('art_2', 'Article Two'),
      makeWeReadEntity('wr_1', 'WeRead Book One'),
    ];
    const { mocks } = renderLibraryHome({ entities, collections: [col] });

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    expectSelectedCount(1);

    fireEvent.click(screen.getByRole('button', { name: 'Select all on page' }));
    expectSelectedCount(3);

    fireEvent.click(screen.getByRole('button', { name: 'Deselect all' }));
    expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();

    // Deselecting all exits select mode so clicking a card opens it again.
    fireEvent.click(screen.getByRole('heading', { name: 'Article One' }));
    expect(mocks.onOpenArticle).toHaveBeenCalledTimes(1);
  });

  it('adds all selected items to an existing or newly created collection in one batch call', async () => {
    const col = makeCollection('col_1', 'Research');
    const entities = [
      makeArticleEntity('art_1', 'Article One'),
      makeWeReadEntity('wr_1', 'WeRead Book One'),
    ];
    const { mocks } = renderLibraryHome({ entities, collections: [col] });

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    fireEvent.click(screen.getByRole('heading', { name: 'WeRead Book One' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add to collection' }));

    const researchOption = await screen.findByRole('checkbox', { name: 'Research' });
    fireEvent.click(researchOption);

    await waitFor(() => {
      expect(mocks.onAddCollectionMembers).toHaveBeenCalledTimes(1);
    });
    expect(mocks.onAddCollectionMembers).toHaveBeenCalledWith('col_1', [
      { kind: 'article', id: 'art_1' },
      { kind: 'weread', id: 'wr_1' },
    ]);
    await waitFor(() => {
      expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();
    });

    // Quick-create a new collection and batch-add selected items to it.
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add to collection' }));

    const input = await screen.findByPlaceholderText('New collection name...');
    fireEvent.change(input, { target: { value: 'Reading List' } });
    fireEvent.click(screen.getByRole('button', { name: 'New collection' }));

    await waitFor(() => {
      expect(mocks.onCreateCollection).toHaveBeenCalledWith('Reading List');
      expect(mocks.onAddCollectionMembers).toHaveBeenLastCalledWith('col_Reading List', [
        { kind: 'article', id: 'art_1' },
      ]);
    });
  });

  it('chooses Pin when any selected item is unpinned, Unpin when all are pinned, and reports partial failures', async () => {
    const toastWarning = vi.spyOn(appToast, 'warning').mockImplementation(() => 1);
    const toastSuccess = vi.spyOn(appToast, 'success').mockImplementation(() => 1);
    const entities = [
      makeArticleEntity('art_1', 'Article One', true),
      makeArticleEntity('art_2', 'Article Two', false),
      makeWeReadEntity('wr_1', 'WeRead Book One', true),
    ];
    const onSetLibraryPin = vi.fn(async (input) => {
      if (input.target.id === 'art_2') return false;
      return true;
    });
    renderLibraryHome({ entities, onSetLibraryPin });

    // Select both pinned items -> button shows Unpin.
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    fireEvent.click(screen.getByRole('heading', { name: 'WeRead Book One' }));
    fireEvent.click(screen.getByRole('button', { name: 'Unpin' }));

    await waitFor(() => {
      expect(onSetLibraryPin).toHaveBeenCalledWith(
        {
          target: { kind: 'article', id: 'art_1' },
          pinned: false,
        },
        { silent: true },
      );
      expect(onSetLibraryPin).toHaveBeenCalledWith(
        {
          target: { kind: 'weread', id: 'wr_1' },
          pinned: false,
        },
        { silent: true },
      );
    });
    expect(toastSuccess).toHaveBeenCalledWith('Unpinned 2 items');

    // Select one pinned + one unpinned -> button shows Pin; simulate failure on art_2.
    onSetLibraryPin.mockClear();
    onSetLibraryPin.mockImplementation(async (input) => input.target.id !== 'art_2');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    fireEvent.click(screen.getByRole('heading', { name: 'Article Two' }));
    expect(screen.getByRole('button', { name: 'Pin' })).toBeTruthy();

    // Also test partial failure when two unpinned items are pinned and one fails.
    cleanup();
    const mixedEntities = [
      makeArticleEntity('art_1', 'Article One', false),
      makeArticleEntity('art_2', 'Article Two', false),
    ];
    renderLibraryHome({ entities: mixedEntities, onSetLibraryPin });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    fireEvent.click(screen.getByRole('heading', { name: 'Article Two' }));
    fireEvent.click(screen.getByRole('button', { name: 'Pin' }));

    await waitFor(() => {
      expect(toastWarning).toHaveBeenCalledWith('Pinned 1 items, 1 failed');
    });
  });

  it('only deletes local articles and keeps home previews for items that failed to delete', async () => {
    const toastWarning = vi.spyOn(appToast, 'warning').mockImplementation(() => 1);
    const entities = [
      makeArticleEntity('art_1', 'Article One'),
      makeArticleEntity('art_2', 'Article Two'),
      makeWeReadEntity('wr_1', 'WeRead Book One'),
    ];
    const onDeleteArticle = vi.fn(async (articleId: string) => articleId === 'art_1');
    vi.stubGlobal('yomitomoDesktop', {
      library: {
        catalog: {
          recentReading: async () => ({
            ...makeArticle('art_1', 'Article One'),
            readingProgress: { kind: 'scroll', progress: 0.5, updatedAt: now },
          }),
        },
      },
      readingMemory: {
        review: {
          queue: async () => ({
            items: ['art_1', 'art_2'].map((articleId) => ({
              asset: { articleId },
              source: { title: articleId },
              quote: `Quote from ${articleId}`,
            })),
          }),
        },
      },
    });
    renderLibraryHome({ entities, onDeleteArticle, queryOverrides: { sort: 'recent' } });
    expect(await screen.findByText('Quote from art_1')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Continue reading.*Article One/ })).toBeTruthy();

    // Selecting only a WeRead book disables Delete.
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “WeRead Book One”' }));
    const deleteButton = screen.getByRole('button', { name: 'Delete' });
    expect((deleteButton as HTMLButtonElement).disabled).toBe(true);

    // Adding two local articles enables Delete and confirms exact local article count (2).
    fireEvent.click(screen.getByRole('heading', { name: 'Article One' }));
    fireEvent.click(screen.getByRole('heading', { name: 'Article Two' }));
    const enabledDeleteButton = screen.getByRole('button', { name: 'Delete' });
    expect((enabledDeleteButton as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(enabledDeleteButton);

    expect(screen.getByText('Delete 2 local items?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Delete 2 items' }));

    expect(await screen.findByText('Quote from art_2')).toBeTruthy();
    expect(onDeleteArticle).toHaveBeenCalledWith('art_1', { silent: true });
    expect(onDeleteArticle).toHaveBeenCalledWith('art_2', { silent: true });
    expect(toastWarning).toHaveBeenCalledWith('Deleted 1 items, 1 failed');
    expect(screen.queryByRole('button', { name: /Continue reading.*Article One/ })).toBeNull();
    await waitFor(() => {
      expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();
    });
  });

  it('removes all selected items from the active collection without deleting articles', async () => {
    const toastSuccess = vi.spyOn(appToast, 'success').mockImplementation(() => 1);
    const col = makeCollection('col_1', 'Research');
    const entities = [
      makeArticleEntity('art_1', 'Article One'),
      makeWeReadEntity('wr_1', 'WeRead Book One'),
    ];
    const { mocks } = renderLibraryHome({
      entities,
      collections: [col],
      queryOverrides: { scope: { kind: 'collection', collectionId: 'col_1' } },
    });

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    fireEvent.click(screen.getByRole('heading', { name: 'WeRead Book One' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove from collection' }));

    await waitFor(() => {
      expect(mocks.onRemoveCollectionMember).toHaveBeenCalledTimes(2);
    });
    expect(mocks.onRemoveCollectionMember).toHaveBeenCalledWith(
      'col_1',
      {
        kind: 'article',
        id: 'art_1',
      },
      { silent: true },
    );
    expect(mocks.onRemoveCollectionMember).toHaveBeenCalledWith(
      'col_1',
      {
        kind: 'weread',
        id: 'wr_1',
      },
      { silent: true },
    );
    expect(mocks.onDeleteArticle).not.toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith('Removed 2 items from collection');
  });

  it('clears selection automatically when collection scope or search query changes', () => {
    const col = makeCollection('col_1', 'Research');
    const entities = [makeArticleEntity('art_1', 'Article One')];
    const { rerenderWithQuery } = renderLibraryHome({ entities, collections: [col] });

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    expectSelectedCount(1);

    rerenderWithQuery({ searchQuery: 'article' });
    expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();

    fireEvent.click(screen.getByRole('checkbox', { name: 'Select “Article One”' }));
    expectSelectedCount(1);

    rerenderWithQuery({ scope: { kind: 'collection', collectionId: 'col_1' } });
    expect(screen.queryByRole('toolbar', { name: 'Bulk actions' })).toBeNull();
  });
});
