import { describe, expect, it } from 'vitest';
import {
  buildBlogArticleStructuredData,
  buildPageStructuredData,
  extractFaqItemsFromMarkdown,
} from '../structured-data';

describe('SEO structured data', () => {
  it('extracts multilingual FAQ items while ignoring markdown tables', () => {
    const markdown = `
## Overview
Intro text.

## 常见问题解答 (FAQ)

### Q1：可以离线使用吗？
**答：** 已导入文件与 [Ollama](/blog/scenarios/local-ai-reading-with-ollama/) 本地模型可离线使用。

### Q2: How do I export notes?
Use **Export Markdown (\`.md\`)** from the toolbar.

## 延伸阅读
- Link
`;

    expect(extractFaqItemsFromMarkdown(markdown)).toEqual([
      {
        question: '可以离线使用吗？',
        answer: '已导入文件与 Ollama 本地模型可离线使用。',
      },
      {
        question: 'How do I export notes?',
        answer: 'Use Export Markdown (.md) from the toolbar.',
      },
    ]);

    const tableOnlyFaq = `
## 常见问题

| 问题 | 检查方式 |
| --- | --- |
| 连接失败 | 检查端口 |
`;
    expect(extractFaqItemsFromMarkdown(tableOnlyFaq)).toEqual([]);
  });

  it('includes datePublished, BreadcrumbList, and FAQPage in blog article JSON-LD', () => {
    const data = buildBlogArticleStructuredData({
      canonicalUrl: 'https://yomitomo.app/en/blog/scenarios/readwise-reader-alternative/',
      datePublished: new Date('2026-09-01T00:00:00.000Z'),
      dateModified: new Date('2026-12-29T00:00:00.000Z'),
      description: 'Compare Yomitomo vs Readwise Reader.',
      language: 'en',
      title: 'Free Open-Source Readwise Reader Alternative',
      breadcrumbs: [
        { name: 'Home', url: 'https://yomitomo.app/en/' },
        { name: 'Blog', url: 'https://yomitomo.app/en/blog/' },
        {
          name: 'Free Open-Source Readwise Reader Alternative',
          url: 'https://yomitomo.app/en/blog/scenarios/readwise-reader-alternative/',
        },
      ],
      faqItems: [
        {
          question: 'Is Yomitomo free?',
          answer: 'Yes, Yomitomo is free and open source under the MIT license.',
        },
      ],
    });

    const graph = data['@graph'] as Record<string, unknown>[];
    const article = graph.find((node) => node['@type'] === 'BlogPosting');
    const breadcrumb = graph.find((node) => node['@type'] === 'BreadcrumbList');
    const faq = graph.find((node) => node['@type'] === 'FAQPage');

    expect(article?.datePublished).toBe('2026-09-01T00:00:00.000Z');
    expect(article?.dateModified).toBe('2026-12-29T00:00:00.000Z');
    expect(breadcrumb).toBeDefined();
    expect(faq).toBeDefined();
  });

  it('emits BreadcrumbList for documentation pages', () => {
    const data = buildPageStructuredData({
      canonicalUrl: 'https://yomitomo.app/docs/weread-api-key/',
      description: 'WeRead API key guide.',
      language: 'zh-CN',
      title: '微信读书 API Key 教程',
      breadcrumbs: [
        { name: '首页', url: 'https://yomitomo.app/' },
        { name: '文档', url: 'https://yomitomo.app/docs/' },
        { name: '微信读书 API Key 教程', url: 'https://yomitomo.app/docs/weread-api-key/' },
      ],
    });

    const graph = data['@graph'] as Record<string, unknown>[];
    const breadcrumb = graph.find((node) => node['@type'] === 'BreadcrumbList') as
      | { itemListElement?: { position: number; name: string }[] }
      | undefined;

    expect(breadcrumb?.itemListElement).toHaveLength(3);
    expect(breadcrumb?.itemListElement?.[2]).toMatchObject({
      position: 3,
      name: '微信读书 API Key 教程',
    });
  });
});
