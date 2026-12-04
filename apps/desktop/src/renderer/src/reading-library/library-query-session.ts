import { ARTICLE_SOURCE_TYPES } from '@yomitomo/shared';
import type {
  LibraryCatalogItemType,
  LibraryCatalogListInput,
  LibraryCatalogSort,
  LibraryCatalogStatusFilter,
} from '../../../ipc-contract';
import type { LibraryTypeFilter } from './library-filter-types';

export const LIBRARY_PAGE_SIZE_OPTIONS = [6, 12, 18, 24] as const;

const STARTUP_LIBRARY_PREFETCH_KEY = 'yomitomo.desktop.startupLibraryPrefetch';

export function readStartupLibraryPrefetchPageSize(): LibraryPageSize | null {
  try {
    const raw = window.localStorage.getItem(STARTUP_LIBRARY_PREFETCH_KEY);
    if (!raw || !/^\d+$/.test(raw)) return null;
    const parsed = Number(raw);
    return LIBRARY_PAGE_SIZE_OPTIONS.includes(parsed as LibraryPageSize)
      ? (parsed as LibraryPageSize)
      : null;
  } catch {
    return null;
  }
}

export function syncStartupLibraryPrefetchHint(
  settings: {
    onboardingCompletedAt?: string | null;
    appLockEnabled?: boolean;
    appLockLocked?: boolean;
    appLockLockOnStartup?: boolean;
    libraryPageSize?: unknown;
  } | null,
) {
  try {
    const enabled = Boolean(
      settings?.onboardingCompletedAt &&
      !(settings.appLockEnabled && (settings.appLockLocked || settings.appLockLockOnStartup)),
    );
    if (enabled) {
      window.localStorage.setItem(
        STARTUP_LIBRARY_PREFETCH_KEY,
        String(normalizeLibraryPageSize(settings?.libraryPageSize)),
      );
    } else {
      window.localStorage.removeItem(STARTUP_LIBRARY_PREFETCH_KEY);
    }
  } catch {
    // Ignore storage restrictions.
  }
}

export const LIBRARY_SORT_OPTIONS: readonly LibraryCatalogSort[] = [
  'recent',
  'title',
  'progress',
  'annotations',
];

export const LIBRARY_STATUS_FILTER_OPTIONS: readonly LibraryCatalogStatusFilter[] = [
  'all',
  'unread',
  'reading',
  'completed',
  'annotated',
];

export type LibraryPageSize = (typeof LIBRARY_PAGE_SIZE_OPTIONS)[number];

export type LibraryQueryScope = { kind: 'library' } | { kind: 'collection'; collectionId: string };

export type LibraryTransitionDirection = 'backward' | 'forward' | 'none';

export type LibraryQuerySessionState = {
  scope: LibraryQueryScope;
  selectedTypes: ReadonlySet<LibraryTypeFilter>;
  searchQuery: string;
  sort: LibraryCatalogSort;
  statusFilter: LibraryCatalogStatusFilter;
  page: number;
  pageSize: LibraryPageSize;
  pageTransition: LibraryTransitionDirection;
};

export type LibraryQuerySessionEvent =
  | { type: 'query-changed'; query: string }
  | { type: 'sort-changed'; sort: LibraryCatalogSort }
  | { type: 'status-changed'; status: LibraryCatalogStatusFilter }
  | { type: 'type-toggled'; value: LibraryTypeFilter; availableCount: number }
  | { type: 'types-reset' }
  | { type: 'types-pruned'; available: ReadonlySet<LibraryTypeFilter> }
  | { type: 'collection-opened'; collectionId: string }
  | { type: 'collection-closed' }
  | { type: 'collection-removed'; existingIds: ReadonlySet<string> }
  | { type: 'page-changed'; page: number }
  | { type: 'page-clamped'; pageCount: number }
  | { type: 'page-size-changed'; pageSize: number };

type LibraryQuerySessionInitialState = {
  activeCollectionId: string | null;
  page?: number;
  pageSize: unknown;
  searchQuery: string;
  selectedTypes: ReadonlySet<LibraryTypeFilter>;
  sort?: LibraryCatalogSort;
  statusFilter?: LibraryCatalogStatusFilter;
};

export function createLibraryQuerySessionState({
  activeCollectionId,
  page = 1,
  pageSize,
  searchQuery,
  selectedTypes,
  sort = 'recent',
  statusFilter = 'all',
}: LibraryQuerySessionInitialState): LibraryQuerySessionState {
  return {
    scope: activeCollectionId
      ? { kind: 'collection', collectionId: activeCollectionId }
      : { kind: 'library' },
    selectedTypes: new Set(selectedTypes),
    searchQuery,
    sort,
    statusFilter,
    page: normalizePage(page),
    pageSize: normalizeLibraryPageSize(pageSize),
    pageTransition: 'none',
  };
}

export function libraryQuerySessionReducer(
  state: LibraryQuerySessionState,
  event: LibraryQuerySessionEvent,
): LibraryQuerySessionState {
  switch (event.type) {
    case 'query-changed':
      return resetList(state, { searchQuery: event.query });
    case 'sort-changed':
      return resetList(state, { sort: event.sort });
    case 'status-changed':
      return resetList(state, { statusFilter: event.status });
    case 'type-toggled':
      return resetList(state, {
        selectedTypes: toggledTypes(state.selectedTypes, event.value, event.availableCount),
      });
    case 'types-reset':
      return resetList(state, { selectedTypes: new Set<LibraryTypeFilter>() });
    case 'types-pruned':
      return pruneTypes(state, event.available);
    case 'collection-opened':
      if (
        state.scope.kind === 'collection' &&
        state.scope.collectionId === event.collectionId &&
        state.page === 1 &&
        state.pageTransition === 'none'
      ) {
        return state;
      }
      return {
        ...state,
        scope: { kind: 'collection', collectionId: event.collectionId },
        selectedTypes: withoutCollectionType(state.selectedTypes),
        page: 1,
        pageTransition: 'none',
      };
    case 'collection-closed':
      if (state.scope.kind === 'library' && state.page === 1 && state.pageTransition === 'none') {
        return state;
      }
      return {
        ...state,
        scope: { kind: 'library' },
        page: 1,
        pageTransition: 'none',
      };
    case 'collection-removed':
      return removeMissingCollection(state, event.existingIds);
    case 'page-changed':
      return changePage(state, event.page);
    case 'page-clamped':
      return clampPage(state, event.pageCount);
    case 'page-size-changed':
      return resetList(state, { pageSize: normalizeLibraryPageSize(event.pageSize) });
  }
}

export function libraryCatalogInput(state: LibraryQuerySessionState): LibraryCatalogListInput {
  return {
    scope: state.scope,
    types:
      state.selectedTypes.size > 0
        ? ([...state.selectedTypes] as LibraryCatalogListInput['types'])
        : undefined,
    query: state.searchQuery,
    sort: state.sort !== 'recent' ? state.sort : undefined,
    status: state.statusFilter !== 'all' ? state.statusFilter : undefined,
    page: state.page,
    pageSize: state.pageSize,
  };
}

export function resolvedLibraryAvailableTypes(
  availableTypes: readonly LibraryCatalogItemType[] | null,
  wereadCount: number | undefined,
): readonly LibraryCatalogItemType[] {
  const knownTypes = availableTypes ?? ARTICLE_SOURCE_TYPES;
  if (knownTypes.includes('weread') || !wereadCount) return knownTypes;
  return [...knownTypes, 'weread'];
}

export function librarySelectableTypes(
  scope: LibraryQueryScope,
  availableTypes: readonly LibraryCatalogItemType[],
): ReadonlySet<LibraryTypeFilter> {
  return new Set<LibraryTypeFilter>(
    scope.kind === 'library' ? ['collection', ...availableTypes] : availableTypes,
  );
}

export function libraryPageCount(totalCount: number | undefined, pageSize: number) {
  return Math.max(1, Math.ceil((totalCount || 0) / pageSize));
}

export function normalizeLibraryPageSize(value: unknown): LibraryPageSize {
  return LIBRARY_PAGE_SIZE_OPTIONS.includes(value as LibraryPageSize)
    ? (value as LibraryPageSize)
    : 12;
}

function resetList(
  state: LibraryQuerySessionState,
  values: Partial<
    Pick<
      LibraryQuerySessionState,
      'pageSize' | 'searchQuery' | 'selectedTypes' | 'sort' | 'statusFilter'
    >
  >,
): LibraryQuerySessionState {
  const selectedTypes = values.selectedTypes || state.selectedTypes;
  const searchQuery = values.searchQuery ?? state.searchQuery;
  const pageSize = values.pageSize ?? state.pageSize;
  const sort = values.sort ?? state.sort;
  const statusFilter = values.statusFilter ?? state.statusFilter;
  if (
    state.page === 1 &&
    state.pageTransition === 'none' &&
    state.searchQuery === searchQuery &&
    state.pageSize === pageSize &&
    state.sort === sort &&
    state.statusFilter === statusFilter &&
    sameTypes(state.selectedTypes, selectedTypes)
  ) {
    return state;
  }
  return {
    ...state,
    selectedTypes,
    searchQuery,
    sort,
    statusFilter,
    pageSize,
    page: 1,
    pageTransition: 'none',
  };
}

function toggledTypes(
  selectedTypes: ReadonlySet<LibraryTypeFilter>,
  value: LibraryTypeFilter,
  availableCount: number,
): ReadonlySet<LibraryTypeFilter> {
  const nextTypes = new Set(selectedTypes);
  if (nextTypes.has(value)) nextTypes.delete(value);
  else nextTypes.add(value);
  return nextTypes.size === normalizeAvailableCount(availableCount)
    ? new Set<LibraryTypeFilter>()
    : nextTypes;
}

function pruneTypes(
  state: LibraryQuerySessionState,
  available: ReadonlySet<LibraryTypeFilter>,
): LibraryQuerySessionState {
  const selectedTypes = new Set([...state.selectedTypes].filter((type) => available.has(type)));
  return sameTypes(state.selectedTypes, selectedTypes) ? state : { ...state, selectedTypes };
}

function withoutCollectionType(selectedTypes: ReadonlySet<LibraryTypeFilter>) {
  if (!selectedTypes.has('collection')) return selectedTypes;
  return new Set([...selectedTypes].filter((type) => type !== 'collection'));
}

function removeMissingCollection(
  state: LibraryQuerySessionState,
  existingIds: ReadonlySet<string>,
): LibraryQuerySessionState {
  if (state.scope.kind === 'library' || existingIds.has(state.scope.collectionId)) return state;
  return {
    ...state,
    scope: { kind: 'library' },
    page: 1,
    pageTransition: 'none',
  };
}

function changePage(state: LibraryQuerySessionState, page: number): LibraryQuerySessionState {
  const nextPage = normalizePage(page);
  if (nextPage === state.page) {
    return state.pageTransition === 'none' ? state : { ...state, pageTransition: 'none' };
  }
  return {
    ...state,
    page: nextPage,
    pageTransition: nextPage > state.page ? 'forward' : 'backward',
  };
}

function clampPage(state: LibraryQuerySessionState, pageCount: number): LibraryQuerySessionState {
  const page = Math.min(state.page, normalizePage(pageCount));
  return page === state.page ? state : { ...state, page, pageTransition: 'none' };
}

function normalizeAvailableCount(value: number) {
  return Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
}

function normalizePage(value: number) {
  return Number.isFinite(value) ? Math.max(1, Math.floor(value)) : 1;
}

function sameTypes(left: ReadonlySet<LibraryTypeFilter>, right: ReadonlySet<LibraryTypeFilter>) {
  return left.size === right.size && [...left].every((type) => right.has(type));
}
