// @vitest-environment jsdom

import React from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ArticleRecord, ReadingStatsSnapshot } from '@yomitomo/shared';
import { computeReadingActivityDays, computeReadingStats } from '@yomitomo/core';
import { initializeAppI18n } from '../i18n/app-i18n';

function MockResponsiveContainer({ children }: { children?: React.ReactNode }) {
  return <>{children}</>;
}

function MockLineChart({ children }: { children?: React.ReactNode }) {
  return <svg>{children}</svg>;
}

vi.mock('recharts', () => ({
  CartesianGrid: () => <g data-testid="chart-grid" />,
  Line: () => <path data-testid="chart-line" />,
  LineChart: MockLineChart,
  ReferenceArea: () => <rect data-testid="chart-unstarted-area" />,
  ResponsiveContainer: MockResponsiveContainer,
  Tooltip: () => null,
  XAxis: () => <g data-testid="chart-x-axis" />,
  YAxis: () => <g data-testid="chart-y-axis" />,
}));

import { ReadingStatsPanel } from '../reading-stats/app-reading-stats';

beforeEach(() => {
  initializeAppI18n('zh-CN');
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

type WebArticleRecord = Extract<ArticleRecord, { sourceType: 'web' }>;

function article(overrides: Partial<WebArticleRecord> = {}): WebArticleRecord {
  const now = new Date().toISOString();
  return {
    id: 'article_1',
    url: 'https://example.com/post',
    canonicalUrl: 'https://example.com/post',
    sourceType: 'web',
    title: '文章',
    contentHtml: '<p>正文</p>',
    contentHash: 'hash_1',
    annotations: [
      {
        id: 'annotation_1',
        anchor: {
          exact: '正文',
          prefix: '',
          suffix: '',
          start: 0,
          end: 2,
        },
        author: { kind: 'user', username: 'reader' },
        color: '#f4c95d',
        comments: [
          {
            id: 'comment_1',
            author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
            content: 'AI 评论',
            createdAt: now,
          },
        ],
        createdAt: now,
        updatedAt: now,
      },
    ],
    createdAt: now,
    updatedAt: now,
    ...overrides,
  };
}

describe('ReadingStatsPanel', () => {
  it('marks a special stamp for seven consecutive active days', async () => {
    const articles = Array.from({ length: 7 }, (_, index) => {
      const date = new Date();
      date.setHours(12, 0, 0, 0);
      date.setDate(date.getDate() - 6 + index);
      const createdAt = date.toISOString();
      return article({
        annotations: [],
        createdAt,
        id: `article_${index}`,
        updatedAt: createdAt,
      });
    });

    render(<ReadingStatsPanel articles={articles} onRefresh={vi.fn()} />);

    const specialCell = await screen.findByLabelText(/连续 7 天特殊印章/);
    expect(specialCell).toBeTruthy();

    const grid = screen.getByRole('grid', { name: '近 70 天伴读活动' });
    const rows = screen.getAllByRole('row');
    expect(rows).toHaveLength(7);

    const rowAboveLast = rows[5].querySelectorAll('[role="gridcell"]');
    const aboveSpecialCell = rowAboveLast[rowAboveLast.length - 1] as HTMLElement;
    const hoveredCell = rows[0].querySelectorAll('[role="gridcell"]')[0] as HTMLElement;

    // Hover previews another day without moving the keyboard navigation origin.
    specialCell.focus();
    fireEvent.mouseEnter(hoveredCell);
    expect(screen.getByRole('status').textContent).toBe(hoveredCell.getAttribute('title'));

    fireEvent.keyDown(grid, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(aboveSpecialCell);
    expect(screen.getByRole('status').textContent).toBe(aboveSpecialCell.getAttribute('title'));

    // Edge navigation stays on the current cell instead of wrapping to another row.
    const leftEdgeCell = rows[3].querySelectorAll('[role="gridcell"]')[0] as HTMLElement;
    leftEdgeCell.focus();
    fireEvent.keyDown(grid, { key: 'ArrowLeft' });
    expect(document.activeElement).toBe(leftEdgeCell);

    const sevenDayFilter = screen.getByRole('button', { name: '七日章' });
    fireEvent.click(sevenDayFilter);
    expect(sevenDayFilter.getAttribute('aria-pressed')).toBe('true');
  });

  it('renders pre-aggregated ReadingStatsSnapshot directly without full article records', async () => {
    const articles = Array.from({ length: 7 }, (_, index) => {
      const date = new Date();
      date.setHours(12, 0, 0, 0);
      date.setDate(date.getDate() - 6 + index);
      const createdAt = date.toISOString();
      return article({
        annotations: [],
        createdAt,
        id: `article_${index}`,
        updatedAt: createdAt,
      });
    });
    const activityDays = computeReadingActivityDays(articles);
    const snapshot: ReadingStatsSnapshot = {
      stats: computeReadingStats(articles),
      activityDays,
      activityStartDate: activityDays[activityDays.length - 7].date,
    };

    render(<ReadingStatsPanel articles={[]} snapshot={snapshot} onRefresh={vi.fn()} />);

    const specialCell = await screen.findByLabelText(/连续 7 天特殊印章/);
    expect(specialCell).toBeTruthy();
  });
});
