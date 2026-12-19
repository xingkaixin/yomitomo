import { Autocomplete } from '@base-ui/react/autocomplete';
import { Search01Icon } from '@hugeicons/core-free-icons';
import { HugeiconsIcon } from '@hugeicons/react';
import { useQuery } from '@tanstack/react-query';
import { useReducer } from 'react';
import { useTranslation } from 'react-i18next';
import type { QuickSearchResult } from '../../../ipc-contract';
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
} from '../components/ui/dialog';
import { Kbd } from '../components/ui/kbd';
import { waitForSearchInput } from '../reading-library/use-library-catalog';
import { getDesktopApi } from './app-desktop-api';
import { formatDate } from './app-article-presentation';

export default function QuickSearch({
  onClose,
  onSelect,
}: {
  onClose: () => void;
  onSelect: (result: QuickSearchResult) => void;
}) {
  const { t } = useTranslation();
  const [query, changeQuery] = useReducer((_previous: string, value: string) => value.trim(), '');
  const { data, isError, isPending } = useQuery({
    queryKey: ['library', 'quick-search', query],
    enabled: Boolean(query),
    staleTime: 10_000,
    gcTime: 30_000,
    queryFn: async ({ signal }) => {
      await waitForSearchInput(signal);
      return getDesktopApi().library.quickSearch(query);
    },
  });

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogPortal>
        <DialogOverlay className="quick-search-overlay">
          <DialogContent className="quick-search" aria-label={t('quickSearch.title')}>
            <Autocomplete.Root
              inline
              open
              mode="none"
              autoHighlight="always"
              keepHighlight
              items={data ?? []}
              itemToStringValue={(result) => result.excerpt}
              onValueChange={changeQuery}
            >
              <div className="quick-search-input">
                <HugeiconsIcon icon={Search01Icon} size={20} aria-hidden="true" />
                <Autocomplete.Input
                  aria-label={t('quickSearch.title')}
                  placeholder={t('quickSearch.placeholder')}
                  maxLength={500}
                  spellCheck={false}
                />
                <DialogClose aria-label={t('discussion.close')}>
                  <Kbd>Esc</Kbd>
                </DialogClose>
              </div>
              <Autocomplete.List className="quick-search-results">
                {(result: QuickSearchResult, index) => (
                  <Autocomplete.Item
                    key={`${result.source}:${result.kind}:${result.itemId}`}
                    index={index}
                    value={result}
                    className="quick-search-item"
                    onClick={() => onSelect(result)}
                  >
                    <span className="quick-search-excerpt">
                      <Match excerpt={result.excerpt} query={query} />
                    </span>
                    <span className="quick-search-source">
                      {result.kind !== 'title' && (
                        <strong>{t(`quickSearch.${result.kind}`)}</strong>
                      )}
                      {t(`library.sources.${result.source}`)}
                      {result.kind !== 'title' && <span className="truncate">{result.title}</span>}
                      <time dateTime={result.occurredAt}>{formatDate(result.occurredAt)}</time>
                    </span>
                  </Autocomplete.Item>
                )}
              </Autocomplete.List>
              {query && !data?.length ? (
                <Autocomplete.Status className="quick-search-status">
                  {isPending
                    ? t('quickSearch.searching')
                    : isError
                      ? t('quickSearch.error')
                      : t('quickSearch.empty')}
                </Autocomplete.Status>
              ) : null}
              {data?.length ? (
                <footer>
                  <Kbd>↑</Kbd>
                  <Kbd>↓</Kbd>
                  {t('quickSearch.select')}
                  <Kbd className="ml-3">↵</Kbd>
                  {t('quickSearch.open')}
                </footer>
              ) : null}
            </Autocomplete.Root>
          </DialogContent>
        </DialogOverlay>
      </DialogPortal>
    </Dialog>
  );
}

function Match({ excerpt, query }: { excerpt: string; query: string }) {
  const start = excerpt.toLowerCase().indexOf(query.toLowerCase());
  if (start < 0) return excerpt;
  const end = start + query.length;
  return (
    <>
      {excerpt.slice(0, start)}
      <mark>{excerpt.slice(start, end)}</mark>
      {excerpt.slice(end)}
    </>
  );
}
