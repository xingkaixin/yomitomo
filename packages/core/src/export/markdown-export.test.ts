import { describe, expect, it } from 'vitest';
import { createPdfTextAnchor } from '@yomitomo/shared';
import type { ArticleRecord, PublicAgent, UserProfile, WeReadBookDetail } from '@yomitomo/shared';
import {
  DEFAULT_MARKDOWN_EXPORT_TEMPLATE,
  disambiguateMarkdownFileName,
  extractArticleCsvRows,
  extractWeReadBookCsvRows,
  formatArticleNotesMarkdown,
  formatDistillationMarkdown,
  formatHighlightsCsv,
  formatWeReadBookMarkdown,
  formatYamlFrontmatter,
  sanitizeMarkdownFileName,
} from './markdown-export';

const userProfile: UserProfile = {
  id: 'user_1',
  nickname: 'Kevin',
  username: 'kevin',
  avatar: '',
  annotationColor: '#f4c95d',
  updatedAt: '2026-06-01T00:00:00.000Z',
};

const agent: PublicAgent = {
  id: 'agent_1',
  kind: 'annotation',
  nickname: '林知微',
  username: 'linzhiwei',
  avatar: '',
  annotationColor: '#8ab6d6',
  annotationDensity: 'medium',
  enabled: true,
  personalityName: '页边同读者',
  temperature: 0.35,
};

describe('markdown export formatting', () => {
  it('formats article highlights, verbatim user thoughts, AI discussions, and published distillations in reading order', () => {
    const article: ArticleRecord = {
      id: 'article_1',
      sourceType: 'web',
      url: 'https://example.com/essay',
      canonicalUrl: 'https://example.com/essay',
      title: 'Deep Work Notes',
      byline: 'Cal Newport',
      contentHtml: '<p>Body</p>',
      contentHash: 'hash',
      createdAt: '2026-06-01T00:00:00.000Z',
      updatedAt: '2026-06-02T00:00:00.000Z',
      annotations: [
        {
          id: 'anno_2',
          anchor: { exact: 'Second quote', prefix: '', suffix: '', start: 120, end: 132 },
          author: { kind: 'user', userId: userProfile.id, username: 'kevin', nickname: 'Kevin' },
          color: '#f4c95d',
          comments: [],
          distillation: {
            status: 'unpublished',
            content: 'Unpublished draft should not appear',
            updatedAt: '2026-06-02T00:00:00.000Z',
          },
          createdAt: '2026-06-01T02:00:00.000Z',
          updatedAt: '2026-06-01T02:00:00.000Z',
        },
        {
          id: 'anno_1',
          anchor: {
            exact: 'First line\nSecond line with *verbatim* text',
            prefix: '',
            suffix: '',
            start: 10,
            end: 50,
          },
          author: { kind: 'user', userId: userProfile.id, username: 'kevin', nickname: 'Kevin' },
          color: '#f4c95d',
          distillation: {
            status: 'published',
            content: 'Published synthesis **verbatim**.',
            publishedAt: '2026-06-02T00:00:00.000Z',
            updatedAt: '2026-06-02T00:00:00.000Z',
          },
          comments: [
            {
              id: 'c_reply',
              author: {
                kind: 'agent',
                agentId: agent.id,
                username: agent.username,
                nickname: agent.nickname,
              },
              content: 'Follow-up question',
              createdAt: '2026-06-01T01:05:00.000Z',
              replyTo: 'c_root',
            },
            {
              id: 'c_root',
              author: {
                kind: 'user',
                userId: userProfile.id,
                username: 'kevin',
                nickname: 'Kevin',
              },
              content: '```ts\nconst value = 1;\n```',
              createdAt: '2026-06-01T01:00:00.000Z',
            },
          ],
          createdAt: '2026-06-01T01:00:00.000Z',
          updatedAt: '2026-06-02T00:00:00.000Z',
        },
      ],
    };

    const markdown = formatArticleNotesMarkdown({
      article,
      userProfile,
      agents: [agent],
    });

    expect(markdown).toBe(
      [
        '# Deep Work Notes',
        '',
        '- 作者: Cal Newport',
        '- 来源: https://example.com/essay',
        '',
        '> First line',
        '> Second line with \\*verbatim\\* text',
        '',
        '### 沉淀',
        '',
        'Published synthesis **verbatim**.',
        '',
        '- **Kevin**:',
        '',
        '  ```ts',
        '  const value = 1;',
        '  ```',
        '  - **林知微** (AI):',
        '',
        '    Follow-up question',
        '',
        '---',
        '',
        '> Second quote',
        '',
      ].join('\n'),
    );
    expect(markdown).not.toContain('Unpublished draft should not appear');

    const pdf = formatArticleNotesMarkdown({
      userProfile,
      article: {
        ...article,
        sourceType: 'pdf',
        pdf: { metadata: { format: 'pdf', fileName: 'notes.pdf', fileSize: 1024, pageCount: 2 } },
        annotations: article.annotations.map((annotation, index) =>
          Object.assign({}, annotation, {
            anchor: createPdfTextAnchor({
              pageIndex: 1 - index,
              pageText: index === 0 ? 'later page' : 'an earlier page',
              start: index === 0 ? 0 : 3,
              end: index === 0 ? 10 : 15,
              pageWidth: 600,
              pageHeight: 800,
              rects: [],
            }),
          }),
        ),
      },
    });
    expect(pdf).toMatch(/> earlier page[\s\S]*> later page/);
  });

  it('formats a single distillation while preserving quote and user content verbatim', () => {
    const markdown = formatDistillationMarkdown({
      articleTitle: 'Systems Thinking',
      articleByline: 'Donella Meadows',
      sourceUrl: 'https://example.com/systems',
      quote: 'A system is an interconnected set of elements.',
      content: 'My distilled note:\n\n- Keep feedback loops short.',
    });

    expect(markdown).toBe(
      [
        '# Systems Thinking',
        '',
        '- 作者: Donella Meadows',
        '- 来源: https://example.com/systems',
        '',
        '> A system is an interconnected set of elements\\.',
        '',
        'My distilled note:',
        '',
        '- Keep feedback loops short.',
        '',
      ].join('\n'),
    );
  });

  it('formats WeRead book highlights and thoughts grouped by chapter order', () => {
    const detail: WeReadBookDetail = {
      book: {
        bookId: 'book_1',
        title: '思考，快与慢',
        author: '丹尼尔·卡尼曼',
        reviewCount: 2,
        noteCount: 2,
        bookmarkCount: 2,
        readingProgress: 0.5,
        updatedAt: '2026-06-01T00:00:00.000Z',
      },
      chapters: [
        { bookId: 'book_1', chapterUid: 20, chapterIdx: 2, title: '第二章 锚定效应', level: 1 },
        {
          bookId: 'book_1',
          chapterUid: 10,
          chapterIdx: 1,
          title: '第一章 系统一与系统二',
          level: 1,
        },
      ],
      highlights: [
        {
          bookmarkId: 'h_2',
          bookId: 'book_1',
          chapterUid: 20,
          range: '100-140',
          markText: '锚定效应非常顽固。',
          createTime: 2000,
        },
        {
          bookmarkId: 'h_1',
          bookId: 'book_1',
          chapterUid: 10,
          range: '10-30',
          markText: '系统一运行是无意识且快速的。',
          createTime: 1000,
        },
      ],
      thoughts: [
        {
          reviewId: 't_1',
          bookId: 'book_1',
          chapterUid: 10,
          range: '10-30',
          abstract: '系统一运行是无意识且快速的。',
          content: '写代码评审时也要防直觉误判。',
          createTime: 1005,
        },
        {
          reviewId: 't_book',
          bookId: 'book_1',
          content: '全书总结想法。',
          createTime: 3000,
        },
      ],
    };

    const markdown = formatWeReadBookMarkdown({ detail });

    expect(markdown).toBe(
      [
        '# 思考，快与慢',
        '',
        '- 作者: 丹尼尔·卡尼曼',
        '',
        '## 第一章 系统一与系统二',
        '',
        '> 系统一运行是无意识且快速的。',
        '',
        '- 写代码评审时也要防直觉误判。',
        '',
        '## 第二章 锚定效应',
        '',
        '> 锚定效应非常顽固。',
        '',
        '## 其他想法',
        '',
        '- 全书总结想法。',
        '',
      ].join('\n'),
    );
  });

  it('sanitizes markdown file names against path separators and invalid filename characters', () => {
    expect(sanitizeMarkdownFileName('  Notes: A/B\\C*?"<>|  ')).toBe('Notes A B C.md');
    expect(sanitizeMarkdownFileName('already.md')).toBe('already.md');
    expect(sanitizeMarkdownFileName('...   ...')).toBe('notes.md');
  });

  it('generates valid escaped YAML frontmatter with title, author, source, source_type, collections, and exported_at', () => {
    const frontmatter = formatYamlFrontmatter({
      title: 'Deep Work: "Rules" & Notes\nLine 2',
      author: 'Cal: Newport',
      sourceUrl: 'https://example.com/deep-work?a=1&b=2',
      sourceType: 'web',
      collections: ['PKM: Obsidian', 'Favorites'],
      exportedAt: '2026-06-01T12:00:00.000Z',
    });

    expect(frontmatter).toBe(
      [
        '---',
        'title: "Deep Work: \\"Rules\\" & Notes\\nLine 2"',
        'author: "Cal: Newport"',
        'source: "https://example.com/deep-work?a=1&b=2"',
        'source_type: "web"',
        'collections:',
        '  - "PKM: Obsidian"',
        '  - "Favorites"',
        'exported_at: "2026-06-01T12:00:00.000Z"',
        '---',
      ].join('\n'),
    );
  });

  it('renders custom Markdown templates with safe tokens and without executing JavaScript', () => {
    const article: ArticleRecord = {
      id: 'article_tpl',
      sourceType: 'web',
      url: 'https://example.com/tpl',
      canonicalUrl: 'https://example.com/tpl',
      title: 'Template Test',
      byline: 'Jane Doe',
      contentHtml: '',
      contentHash: 'hash',
      createdAt: '2026-06-01T00:00:00.000Z',
      updatedAt: '2026-06-01T00:00:00.000Z',
      annotations: [
        {
          id: 'anno_tpl_1',
          anchor: { exact: 'Key quote here', prefix: '', suffix: '', start: 0, end: 14 },
          author: { kind: 'user', userId: userProfile.id, username: 'kevin', nickname: 'Kevin' },
          color: '#f4c95d',
          distillation: {
            status: 'published',
            content: 'Distilled insight',
            publishedAt: '2026-06-01T01:00:00.000Z',
            updatedAt: '2026-06-01T01:00:00.000Z',
          },
          comments: [
            {
              id: 'c_1',
              author: {
                kind: 'user',
                userId: userProfile.id,
                username: 'kevin',
                nickname: 'Kevin',
              },
              content: 'My note',
              createdAt: '2026-06-01T00:30:00.000Z',
            },
          ],
          createdAt: '2026-06-01T00:15:00.000Z',
          updatedAt: '2026-06-01T01:00:00.000Z',
        },
      ],
    };

    const customTemplate = [
      '# {{title}}',
      '{{#author}}By {{author}} ({{source_type}}){{/author}}',
      '{{#collections}}Collections: {{collections}}{{/collections}}',
      'Literal expression: {{process.exit(1)}} ${1+1}',
      '',
      '{{#annotations}}',
      '## Highlight',
      '{{quote}}',
      '{{#distillation}}**Takeaway**: {{distillation}}{{/distillation}}',
      '{{#comments}}',
      '### Notes',
      '{{comments}}',
      '{{/comments}}',
      '{{/annotations}}',
    ].join('\n');

    const markdown = formatArticleNotesMarkdown({
      article,
      userProfile,
      agents: [agent],
      includeFrontmatter: true,
      template: customTemplate,
      collections: ['Research'],
      exportedAt: '2026-06-01T12:00:00.000Z',
    });

    expect(markdown).toContain('---\ntitle: "Template Test"');
    expect(markdown).toContain('By Jane Doe (web)');
    expect(markdown).toContain('Collections: Research');
    expect(markdown).toContain('Literal expression: {{process.exit(1)}} ${1+1}');
    expect(markdown).toContain('> Key quote here');
    expect(markdown).toContain('**Takeaway**: Distilled insight');
    expect(markdown).toContain('- **Kevin**:\n\n  My note');

    const defaultRendered = formatArticleNotesMarkdown({
      article,
      userProfile,
      agents: [agent],
      includeFrontmatter: false,
      template: DEFAULT_MARKDOWN_EXPORT_TEMPLATE,
    });
    expect(defaultRendered).toContain('# Template Test');
    expect(defaultRendered).toContain('> Key quote here');
  });

  it('preserves literal {{...}} tokens inside user highlights, distillations, notes, and titles without second-pass mutation', () => {
    const article: ArticleRecord = {
      id: 'article_literal_tokens',
      sourceType: 'web',
      url: 'https://example.com/tokens',
      canonicalUrl: 'https://example.com/tokens',
      title: 'Mustache {{author}} Guide',
      byline: 'Real Author',
      contentHtml: '',
      contentHash: 'hash',
      createdAt: '2026-06-01T00:00:00.000Z',
      updatedAt: '2026-06-01T00:00:00.000Z',
      annotations: [
        {
          id: 'anno_literal_1',
          anchor: {
            exact: 'Use {{title}} and {{comments}} and {{#author}}raw{{/author}} verbatim',
            prefix: '',
            suffix: '',
            start: 0,
            end: 69,
          },
          author: { kind: 'user', userId: userProfile.id, username: 'kevin', nickname: 'Kevin' },
          color: '#f4c95d',
          distillation: {
            status: 'published',
            content: 'Keep {{title}} and {{quote}} intact',
            publishedAt: '2026-06-01T01:00:00.000Z',
            updatedAt: '2026-06-01T01:00:00.000Z',
          },
          comments: [
            {
              id: 'c_literal_1',
              author: {
                kind: 'user',
                userId: userProfile.id,
                username: 'kevin',
                nickname: 'Kevin',
              },
              content: 'Note referencing {{title}} and {{author}} and {{distillation}}',
              createdAt: '2026-06-01T00:30:00.000Z',
            },
          ],
          createdAt: '2026-06-01T00:15:00.000Z',
          updatedAt: '2026-06-01T01:00:00.000Z',
        },
      ],
    };

    const customTemplate = [
      '# {{title}}',
      '{{#author}}By {{author}}{{/author}}',
      '',
      '{{#annotations}}',
      '{{#quote}}RAW: {{quote_text}}{{/quote}}',
      '{{#distillation}}DISTILL: {{distillation}}{{/distillation}}',
      '{{#comments}}COMMENTS:\n{{comments}}{{/comments}}',
      '{{/annotations}}',
    ].join('\n');

    const markdown = formatArticleNotesMarkdown({
      article,
      userProfile,
      agents: [agent],
      includeFrontmatter: false,
      template: customTemplate,
    });

    expect(markdown).toContain('# Mustache {{author}} Guide');
    expect(markdown).toContain('By Real Author');
    expect(markdown).toContain(
      'RAW: Use {{title}} and {{comments}} and {{#author}}raw{{/author}} verbatim',
    );
    expect(markdown).toContain('DISTILL: Keep {{title}} and {{quote}} intact');
    expect(markdown).toContain('Note referencing {{title}} and {{author}} and {{distillation}}');
  });

  it('disambiguates duplicate titles deterministically without overwriting', () => {
    const used = new Set<string>();
    const first = disambiguateMarkdownFileName('Duplicate Title', 'art_aaaa1111', used);
    const second = disambiguateMarkdownFileName('Duplicate Title', 'art_bbbb2222', used);
    const third = disambiguateMarkdownFileName('duplicate title', 'art_cccc3333', used);

    expect(first).toBe('Duplicate Title.md');
    expect(second).toBe('Duplicate Title-art_bbbb.md');
    expect(third).toBe('duplicate title-art_cccc.md');
    expect(new Set([first.toLowerCase(), second.toLowerCase(), third.toLowerCase()]).size).toBe(3);
  });

  it('exports article and WeRead highlights to UTF-8 BOM RFC 4180 CSV with formula-injection neutralization', () => {
    const article: ArticleRecord = {
      id: 'article_csv',
      sourceType: 'web',
      url: 'https://example.com/csv',
      canonicalUrl: 'https://example.com/csv',
      title: 'Quotes, "Commas" & Lines',
      byline: 'Author, Jr.',
      contentHtml: '',
      contentHash: 'hash',
      createdAt: '2026-06-01T00:00:00.000Z',
      updatedAt: '2026-06-01T00:00:00.000Z',
      annotations: [
        {
          id: 'anno_csv_1',
          anchor: { exact: 'Line 1\n"Quoted", text', prefix: '', suffix: '', start: 0, end: 20 },
          author: { kind: 'user', userId: userProfile.id, username: 'kevin', nickname: 'Kevin' },
          color: '#f4c95d',
          distillation: {
            status: 'published',
            content: 'Summary, with comma',
            publishedAt: '2026-06-01T01:00:00.000Z',
            updatedAt: '2026-06-01T01:00:00.000Z',
          },
          comments: [
            {
              id: 'c_csv_1',
              author: {
                kind: 'user',
                userId: userProfile.id,
                username: 'kevin',
                nickname: 'Kevin',
              },
              content: 'Note "here"',
              createdAt: '2026-06-01T00:30:00.000Z',
            },
          ],
          createdAt: '2026-06-01T00:15:00.000Z',
          updatedAt: '2026-06-01T01:00:00.000Z',
        },
      ],
    };

    const detail: WeReadBookDetail = {
      book: {
        bookId: 'book_csv',
        title: 'WeRead Book',
        author: 'Writer',
        reviewCount: 1,
        noteCount: 1,
        bookmarkCount: 1,
        readingProgress: 0.5,
        updatedAt: '2026-06-01T00:00:00.000Z',
      },
      chapters: [],
      highlights: [
        {
          bookmarkId: 'h_csv',
          bookId: 'book_csv',
          chapterUid: 1,
          range: '0-10',
          markText: 'Book highlight',
          createTime: 1000,
        },
      ],
      thoughts: [
        {
          reviewId: 't_csv',
          bookId: 'book_csv',
          chapterUid: 1,
          range: '0-10',
          abstract: 'Book highlight',
          content: 'Book thought',
          createTime: 1001,
        },
      ],
    };

    const rows = [
      ...extractArticleCsvRows({ article, userProfile, agents: [agent] }),
      ...extractWeReadBookCsvRows({ detail }),
    ];
    const csv = formatHighlightsCsv(rows);

    expect(csv.startsWith('\uFEFF')).toBe(true);
    expect(csv).toBe(
      `\uFEFF${[
        'article_title,author,source_url,quote,distillation,note',
        '"Quotes, ""Commas"" & Lines","Author, Jr.",https://example.com/csv,"Line 1\n""Quoted"", text","Summary, with comma","Kevin: Note ""here"""',
        'WeRead Book,Writer,,Book highlight,,Book thought',
        '',
      ].join('\r\n')}`,
    );

    const formulaCsv = formatHighlightsCsv([
      {
        articleTitle: "=CMD|' /C calc'!A0",
        author: '+1+1',
        sourceUrl: '-2+3',
        quote: '@SUM(1+1)',
        distillation: '\t=1+1',
        note: '  =HYPERLINK("https://evil.example")',
      },
    ]);
    expect(formulaCsv).toBe(
      `\uFEFF${[
        'article_title,author,source_url,quote,distillation,note',
        `'=CMD|' /C calc'!A0,'+1+1,'-2+3,'@SUM(1+1),'\t=1+1,"'  =HYPERLINK(""https://evil.example"")"`,
        '',
      ].join('\r\n')}`,
    );
  });
});
