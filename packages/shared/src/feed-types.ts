export type FeedEntryStatus = 'unread' | 'saved' | 'dismissed';

export type FeedFormat = 'rss' | 'atom' | 'json';

export type FeedSubscription = {
  id: string;
  feedUrl: string;
  siteUrl?: string;
  title: string;
  folder?: string;
  description?: string;
  iconUrl?: string;
  pollIntervalMinutes: number;
  enabled: boolean;
  lastFetchedAt?: string;
  lastError?: string;
  unreadCount: number;
  createdAt: string;
  updatedAt: string;
};

export type FeedEntry = {
  id: string;
  subscriptionId: string;
  subscriptionTitle: string;
  subscriptionFolder?: string;
  url?: string;
  title: string;
  author?: string;
  summary?: string;
  contentHtml?: string;
  publishedAt?: string;
  status: FeedEntryStatus;
  savedArticleId?: string;
  createdAt: string;
  updatedAt: string;
};

export type FeedSummaryCounts = {
  unread: number;
  saved: number;
  dismissed: number;
};

export type FeedDiscoveryResult = {
  feedUrl: string;
  title: string;
  siteUrl?: string;
  description?: string;
  format: FeedFormat;
};

export type FeedRefreshError = {
  subscriptionId: string;
  title: string;
  error: string;
};

export type FeedRefreshResult = {
  refreshedCount: number;
  newEntryCount: number;
  skippedCount: number;
  errors: FeedRefreshError[];
};

export type FeedOpmlImportResult = {
  canceled?: boolean;
  importedCount: number;
  skippedDuplicateCount: number;
  invalidCount: number;
  subscriptions: FeedSubscription[];
};

export type FeedOpmlExportResult = {
  canceled: boolean;
  filePath?: string;
  xml: string;
};

export type FeedStateChangedEvent = {
  counts: FeedSummaryCounts;
};

export type FeedEntryListQuery = {
  status: FeedEntryStatus;
  subscriptionId?: string;
  folder?: string;
  search?: string;
  limit?: number;
  offset?: number;
};

export type FeedEntryListResult = {
  entries: FeedEntry[];
  counts: FeedSummaryCounts;
};
