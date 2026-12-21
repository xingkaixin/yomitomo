import { useQuery, type QueryClient } from '@tanstack/react-query';
import type { FeedEntryListQuery, FeedSummaryCounts } from '@yomitomo/shared';
import { getOptionalDesktopApi } from '../shell/app-desktop-api';

export const feedQueryRootKey = ['feed'] as const;
export const feedCountsQueryKey = ['feed', 'counts'] as const;
export const feedSubscriptionsQueryKey = ['feed', 'subscriptions'] as const;

export function feedEntriesQueryKey(query: FeedEntryListQuery) {
  return ['feed', 'entries', query] as const;
}

export function invalidateFeedQueries(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: feedQueryRootKey });
}

export function applyFeedCountsEvent(queryClient: QueryClient, counts: FeedSummaryCounts) {
  queryClient.setQueryData(feedCountsQueryKey, counts);
  void queryClient.invalidateQueries({ queryKey: feedSubscriptionsQueryKey });
  void queryClient.invalidateQueries({ queryKey: ['feed', 'entries'] });
}

export function useFeedSummaryCounts(enabled: boolean) {
  return useQuery({
    queryKey: feedCountsQueryKey,
    enabled: enabled && Boolean(getOptionalDesktopApi()?.feed?.getCounts),
    queryFn: async () => {
      const getCounts = getOptionalDesktopApi()?.feed?.getCounts;
      if (!getCounts) return { unread: 0, saved: 0, dismissed: 0 };
      return getCounts();
    },
    staleTime: 60_000,
  });
}

export function useFeedSubscriptions() {
  return useQuery({
    queryKey: feedSubscriptionsQueryKey,
    queryFn: async () => {
      const listSubscriptions = getOptionalDesktopApi()?.feed?.listSubscriptions;
      if (!listSubscriptions) return [];
      return listSubscriptions();
    },
  });
}

export function useFeedEntries(query: FeedEntryListQuery) {
  return useQuery({
    queryKey: feedEntriesQueryKey(query),
    queryFn: async () => {
      const listEntries = getOptionalDesktopApi()?.feed?.listEntries;
      if (!listEntries) return { entries: [], counts: { unread: 0, saved: 0, dismissed: 0 } };
      return listEntries(query);
    },
  });
}
