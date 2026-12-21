import type {
  Annotation,
  ArticleRecord,
  Comment,
  PublicAgent,
  UserProfile,
  WeReadBookDetail,
  WeReadChapter,
  WeReadHighlight,
  WeReadThought,
} from '@yomitomo/shared';
import { annotationCommentThreads, commentPersona } from '../reader/annotations';
import { sortAnnotations } from '../reader/reading';

export type MarkdownExportLabels = {
  aiTag: string;
  author: string;
  chapterFallback: (chapterUid: number) => string;
  distillation: string;
  otherNotes: string;
  source: string;
  untitled: string;
};

export const defaultMarkdownExportLabels: MarkdownExportLabels = {
  aiTag: 'AI',
  author: '作者',
  chapterFallback: (chapterUid) => `第 ${chapterUid} 章`,
  distillation: '沉淀',
  otherNotes: '其他想法',
  source: '来源',
  untitled: '未命名文章',
};

export type MarkdownExportSourceType = ArticleRecord['sourceType'] | 'weread';

export type MarkdownExportFrontmatterInput = {
  title: string;
  author?: string;
  sourceUrl?: string;
  sourceType: MarkdownExportSourceType;
  collections?: string[];
  exportedAt: string;
};

export type MarkdownExportOptions = {
  includeFrontmatter?: boolean;
  template?: string;
  collections?: string[];
  exportedAt?: string;
};

export const DEFAULT_MARKDOWN_EXPORT_TEMPLATE = [
  '# {{title}}',
  '',
  '{{#metadata}}{{metadata}}',
  '',
  '{{/metadata}}{{annotations}}',
].join('\n');

export const MARKDOWN_EXPORT_TEMPLATE_TOKENS = [
  '{{title}}',
  '{{author}}',
  '{{source_url}}',
  '{{source_type}}',
  '{{collections}}',
  '{{exported_at}}',
  '{{metadata}}',
  '{{annotations}}',
  '{{#annotations}}...{{/annotations}}',
  '{{quote}}',
  '{{quote_text}}',
  '{{distillation}}',
  '{{comments}}',
  '{{chapter}}',
] as const;

export type ArticleMarkdownExportInput = MarkdownExportOptions & {
  article: ArticleRecord;
  userProfile: UserProfile;
  agents?: PublicAgent[];
  labels?: Partial<MarkdownExportLabels>;
};

export type DistillationMarkdownExportInput = {
  articleTitle: string;
  articleByline?: string;
  sourceUrl?: string;
  quote: string;
  content: string;
  labels?: Partial<MarkdownExportLabels>;
};

export type WeReadBookMarkdownExportInput = MarkdownExportOptions & {
  detail: WeReadBookDetail;
  labels?: Partial<MarkdownExportLabels>;
};

export type HighlightCsvRow = {
  articleTitle: string;
  author: string;
  sourceUrl: string;
  quote: string;
  distillation: string;
  note: string;
};

export function sanitizeMarkdownFileName(title: string, fallback = 'notes'): string {
  const cleaned = stripControlChars(title)
    .replace(/\.md$/i, '')
    .replace(/[\\/:*?"<>|]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/^\.+|\.+$/g, '')
    .slice(0, 80)
    .trim();
  const base = cleaned || fallback;
  return `${base}.md`;
}

export function disambiguateMarkdownFileName(
  title: string,
  stableId: string,
  usedNames: Set<string>,
  fallback = 'notes',
): string {
  const baseFileName = sanitizeMarkdownFileName(title, fallback);
  const baseKey = baseFileName.toLowerCase();
  if (!usedNames.has(baseKey)) {
    usedNames.add(baseKey);
    return baseFileName;
  }

  const stem = baseFileName.replace(/\.md$/i, '');
  const shortId = stableShortId(stableId);
  let candidate = `${stem}-${shortId}.md`;
  let counter = 2;
  while (usedNames.has(candidate.toLowerCase())) {
    candidate = `${stem}-${shortId}-${counter}.md`;
    counter += 1;
  }
  usedNames.add(candidate.toLowerCase());
  return candidate;
}

function stableShortId(value: string): string {
  const normalized = value.replace(/[^a-zA-Z0-9_-]/g, '');
  if (normalized.length >= 6) {
    return normalized.slice(0, 8).toLowerCase();
  }
  // Deterministic 32-bit FNV-1a hash fallback for short or non-ASCII IDs.
  let hash = 0x811c9dc5;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 0x01000193);
  }
  return (hash >>> 0).toString(36).padStart(6, '0').slice(0, 8);
}

export function formatYamlFrontmatter(input: MarkdownExportFrontmatterInput): string {
  const lines: string[] = ['---'];
  lines.push(`title: ${escapeYamlString(input.title)}`);
  if (input.author?.trim()) {
    lines.push(`author: ${escapeYamlString(input.author.trim())}`);
  }
  if (input.sourceUrl?.trim()) {
    lines.push(`source: ${escapeYamlString(input.sourceUrl.trim())}`);
  }
  lines.push(`source_type: ${escapeYamlString(input.sourceType)}`);
  const collections = (input.collections ?? []).map((name) => name.trim()).filter(Boolean);
  if (collections.length > 0) {
    lines.push('collections:');
    for (const collection of collections) {
      lines.push(`  - ${escapeYamlString(collection)}`);
    }
  }
  lines.push(`exported_at: ${escapeYamlString(input.exportedAt)}`);
  lines.push('---');
  return lines.join('\n');
}

function escapeYamlString(value: string): string {
  // JSON double-quoted strings are valid YAML 1.2 scalars and safely escape
  // colons, quotes, newlines, control characters, and YAML keywords.
  return JSON.stringify(normalizeLineEndings(value));
}

type TemplateAnnotationItem = {
  quote: string;
  quoteText: string;
  distillation: string;
  comments: string;
  chapter: string;
};

type TemplateRenderContext = {
  title: string;
  author: string;
  sourceUrl: string;
  sourceType: MarkdownExportSourceType;
  collections: string;
  exportedAt: string;
  metadata: string;
  defaultAnnotationsBody: string;
  items: TemplateAnnotationItem[];
};

const TEMPLATE_NODE_PATTERN = /\{\{#([a-z_]+)\}\}([\s\S]*?)\{\{\/\1\}\}|\{\{([a-z_]+)\}\}/g;

export function renderMarkdownTemplate(template: string, context: TemplateRenderContext): string {
  const normalizedTemplate = normalizeLineEndings(template);
  const itemTokens = (item: TemplateAnnotationItem): Record<string, string> => ({
    quote: item.quote,
    quote_text: item.quoteText,
    distillation: item.distillation,
    comments: item.comments,
    chapter: item.chapter,
  });

  const docTokens: Record<string, string> = {
    title: context.title,
    author: context.author,
    source_url: context.sourceUrl,
    source_type: context.sourceType,
    collections: context.collections,
    exported_at: context.exportedAt,
    metadata: context.metadata,
    annotations: context.defaultAnnotationsBody,
  };

  const rendered = renderTemplateSinglePass(normalizedTemplate, docTokens, (key, inner) => {
    if (key === 'annotations') {
      if (context.items.length === 0) return '';
      const renderedItems = context.items
        .map((item) => renderItemTemplate(inner, itemTokens(item)))
        .map((block) => block.trim())
        .filter(Boolean);
      return renderedItems.join('\n\n---\n\n');
    }
    if (!docTokens[key]) return '';
    return renderTemplateSinglePass(inner, docTokens, (nestedKey, nestedInner) => {
      if (nestedKey === 'annotations' || !docTokens[nestedKey]) return '';
      return renderSimpleTokens(nestedInner, docTokens);
    });
  })
    .replace(/\n{3,}/g, '\n\n')
    .trim();
  return rendered ? `${rendered}\n` : '';
}

function renderItemTemplate(template: string, tokens: Record<string, string>): string {
  return renderTemplateSinglePass(template, tokens, (key, inner) => {
    if (!tokens[key]) return '';
    return renderSimpleTokens(inner, tokens);
  });
}

function renderTemplateSinglePass(
  template: string,
  tokens: Record<string, string>,
  onBlock: (key: string, inner: string) => string,
): string {
  return template.replace(
    TEMPLATE_NODE_PATTERN,
    (
      match,
      blockKey: string | undefined,
      blockInner: string | undefined,
      tokenKey: string | undefined,
    ) => {
      if (blockKey !== undefined && blockInner !== undefined) {
        return onBlock(blockKey, blockInner);
      }
      if (tokenKey !== undefined && Object.hasOwn(tokens, tokenKey)) {
        return tokens[tokenKey];
      }
      return match;
    },
  );
}

function renderSimpleTokens(template: string, tokens: Record<string, string>): string {
  return template.replace(/\{\{([a-z_]+)\}\}/g, (match, key: string) =>
    Object.hasOwn(tokens, key) ? tokens[key] : match,
  );
}

function stripControlChars(value: string) {
  let result = '';
  for (const char of value) {
    const code = char.charCodeAt(0);
    result += code < 0x20 || code === 0x7f ? ' ' : char;
  }
  return result;
}

export function formatArticleNotesMarkdown({
  article,
  userProfile,
  agents = [],
  labels: labelOverrides,
  includeFrontmatter = false,
  template,
  collections,
  exportedAt,
}: ArticleMarkdownExportInput): string {
  const labels = resolveLabels(labelOverrides);
  const title = article.title.trim() || labels.untitled;
  const author = articleAuthor(article);
  const sourceUrl = articleSourceUrl(article);
  const resolvedExportedAt = exportedAt || new Date().toISOString();

  const meta = buildMetadataLines({
    author,
    sourceUrl,
    labels,
  });

  const annotations = sortAnnotations(article.annotations);
  const annotationBlocks = annotations
    .map((annotation) => formatAnnotationBlock(annotation, userProfile, agents, labels))
    .filter(Boolean);
  const defaultAnnotationsBody = annotationBlocks.join('\n\n---\n\n');

  let body: string;
  if (template?.trim()) {
    const items = annotations.map((annotation) =>
      buildArticleTemplateItem(annotation, userProfile, agents, labels),
    );
    body = renderMarkdownTemplate(template, {
      title,
      author: author ?? '',
      sourceUrl: sourceUrl ?? '',
      sourceType: article.sourceType,
      collections: (collections ?? []).filter(Boolean).join(', '),
      exportedAt: resolvedExportedAt,
      metadata: meta.join('\n'),
      defaultAnnotationsBody,
      items,
    });
  } else {
    const sections: string[] = [`# ${title}`];
    if (meta.length > 0) sections.push(meta.join('\n'));
    if (defaultAnnotationsBody) sections.push(defaultAnnotationsBody);
    body = `${sections.join('\n\n')}\n`;
  }

  if (!includeFrontmatter) return body;

  const frontmatter = formatYamlFrontmatter({
    title,
    author,
    sourceUrl,
    sourceType: article.sourceType,
    collections,
    exportedAt: resolvedExportedAt,
  });
  return body ? `${frontmatter}\n\n${body}` : `${frontmatter}\n`;
}

export function formatDistillationMarkdown({
  articleTitle,
  articleByline,
  sourceUrl,
  quote,
  content,
  labels: labelOverrides,
}: DistillationMarkdownExportInput): string {
  const labels = resolveLabels(labelOverrides);
  const title = articleTitle.trim() || labels.untitled;
  const sections: string[] = [`# ${title}`];

  const meta = buildMetadataLines({
    author: articleByline?.trim() || undefined,
    sourceUrl: sourceUrl?.trim() || undefined,
    labels,
  });
  if (meta.length > 0) sections.push(meta.join('\n'));

  if (quote.trim()) {
    sections.push(formatBlockquote(quote));
  }
  if (content.trim()) {
    sections.push(content);
  }

  return `${sections.join('\n\n')}\n`;
}

export function formatWeReadBookMarkdown({
  detail,
  labels: labelOverrides,
  includeFrontmatter = false,
  template,
  collections,
  exportedAt,
}: WeReadBookMarkdownExportInput): string {
  const labels = resolveLabels(labelOverrides);
  const title = detail.book.title.trim() || labels.untitled;
  const author = detail.book.author?.trim() || undefined;
  const resolvedExportedAt = exportedAt || new Date().toISOString();

  const meta = buildMetadataLines({
    author,
    labels,
  });

  const groups = groupWeReadNotes(detail);
  const groupsByChapter = new Map<number | 'other', WeReadNoteGroup[]>();
  for (const group of groups) {
    const key = group.chapterUid === undefined ? 'other' : group.chapterUid;
    const list = groupsByChapter.get(key) ?? [];
    list.push(group);
    groupsByChapter.set(key, list);
  }

  const chapterOrder = orderedWeReadChapters(detail, groupsByChapter, labels);
  const chapterSections: string[] = [];
  const templateItems: TemplateAnnotationItem[] = [];
  for (const chapter of chapterOrder) {
    const chapterGroups = groupsByChapter.get(chapter.key);
    if (!chapterGroups || chapterGroups.length === 0) continue;
    const itemBlocks = chapterGroups.map(formatWeReadNoteGroup).filter(Boolean);
    if (itemBlocks.length === 0) continue;
    chapterSections.push(`## ${chapter.title}\n\n${itemBlocks.join('\n\n')}`);
    for (const group of chapterGroups) {
      templateItems.push(buildWeReadTemplateItem(group, chapter.title));
    }
  }
  const defaultAnnotationsBody = chapterSections.join('\n\n');

  let body: string;
  if (template?.trim()) {
    body = renderMarkdownTemplate(template, {
      title,
      author: author ?? '',
      sourceUrl: '',
      sourceType: 'weread',
      collections: (collections ?? []).filter(Boolean).join(', '),
      exportedAt: resolvedExportedAt,
      metadata: meta.join('\n'),
      defaultAnnotationsBody,
      items: templateItems,
    });
  } else {
    const sections: string[] = [`# ${title}`];
    if (meta.length > 0) sections.push(meta.join('\n'));
    if (defaultAnnotationsBody) sections.push(defaultAnnotationsBody);
    body = `${sections.join('\n\n')}\n`;
  }

  if (!includeFrontmatter) return body;

  const frontmatter = formatYamlFrontmatter({
    title,
    author,
    sourceType: 'weread',
    collections,
    exportedAt: resolvedExportedAt,
  });
  return body ? `${frontmatter}\n\n${body}` : `${frontmatter}\n`;
}

export function extractArticleCsvRows({
  article,
  userProfile,
  agents = [],
  labels: labelOverrides,
}: Pick<
  ArticleMarkdownExportInput,
  'article' | 'userProfile' | 'agents' | 'labels'
>): HighlightCsvRow[] {
  const labels = resolveLabels(labelOverrides);
  const articleTitle = article.title.trim() || labels.untitled;
  const author = articleAuthor(article) ?? '';
  const sourceUrl = articleSourceUrl(article) ?? '';

  return sortAnnotations(article.annotations).map((annotation) => {
    const distillation =
      annotation.distillation?.status === 'published' ? annotation.distillation.content.trim() : '';
    const note = formatAnnotationPlainComments(annotation, userProfile, agents, labels);
    return {
      articleTitle,
      author,
      sourceUrl,
      quote: annotation.anchor.exact.trim(),
      distillation,
      note,
    };
  });
}

export function extractWeReadBookCsvRows({
  detail,
  labels: labelOverrides,
}: Pick<WeReadBookMarkdownExportInput, 'detail' | 'labels'>): HighlightCsvRow[] {
  const labels = resolveLabels(labelOverrides);
  const articleTitle = detail.book.title.trim() || labels.untitled;
  const author = detail.book.author?.trim() ?? '';

  return groupWeReadNotes(detail)
    .map((group) => {
      const quote = (group.highlight?.markText || group.thoughts[0]?.abstract || '').trim();
      const note = group.thoughts
        .map((thought) => thought.content.trim())
        .filter(Boolean)
        .join('\n\n');
      return {
        articleTitle,
        author,
        sourceUrl: '',
        quote,
        distillation: '',
        note,
      };
    })
    .filter((row) => Boolean(row.quote || row.note));
}

export function formatHighlightsCsv(rows: HighlightCsvRow[]): string {
  const header = ['article_title', 'author', 'source_url', 'quote', 'distillation', 'note'];
  const lines = [
    header.join(','),
    ...rows.map((row) =>
      [
        escapeCsvField(row.articleTitle),
        escapeCsvField(row.author),
        escapeCsvField(row.sourceUrl),
        escapeCsvField(row.quote),
        escapeCsvField(row.distillation),
        escapeCsvField(row.note),
      ].join(','),
    ),
  ];
  return `\uFEFF${lines.join('\r\n')}\r\n`;
}

const CSV_FORMULA_TRIGGER_PATTERN = /^(?:[=+\-@\t\r]|[ ]+[=+\-@])/;

function neutralizeCsvFormula(value: string): string {
  return CSV_FORMULA_TRIGGER_PATTERN.test(value) ? `'${value}` : value;
}

function escapeCsvField(value: string): string {
  const safeValue = neutralizeCsvFormula(value);
  if (/[",\r\n]/.test(safeValue)) {
    return `"${safeValue.replace(/"/g, '""')}"`;
  }
  return safeValue;
}

export function formatSampleExportPreview({
  includeFrontmatter,
  template,
  labels,
}: {
  includeFrontmatter: boolean;
  template?: string;
  labels?: Partial<MarkdownExportLabels>;
}): string {
  const sampleUser: UserProfile = {
    id: 'sample_user',
    nickname: 'Reader',
    username: 'reader',
    avatar: '',
    annotationColor: '#f4c95d',
    updatedAt: '2026-06-01T00:00:00.000Z',
  };
  const sampleArticle: ArticleRecord = {
    id: 'sample_article',
    sourceType: 'web',
    url: 'https://example.com/deep-work',
    canonicalUrl: 'https://example.com/deep-work',
    title: 'Deep Work: Rules for Focused Success',
    byline: 'Cal Newport',
    contentHtml: '',
    contentHash: 'sample',
    createdAt: '2026-06-01T00:00:00.000Z',
    updatedAt: '2026-06-01T00:00:00.000Z',
    annotations: [
      {
        id: 'sample_annotation',
        anchor: {
          exact: 'Clarity about what matters provides clarity about what does not.',
          prefix: '',
          suffix: '',
          start: 0,
          end: 64,
        },
        author: { kind: 'user', userId: 'sample_user', username: 'reader', nickname: 'Reader' },
        color: '#f4c95d',
        distillation: {
          status: 'published',
          content: 'Focus requires explicit boundaries around low-value tasks.',
          publishedAt: '2026-06-01T01:00:00.000Z',
          updatedAt: '2026-06-01T01:00:00.000Z',
        },
        comments: [
          {
            id: 'sample_comment',
            author: { kind: 'user', userId: 'sample_user', username: 'reader', nickname: 'Reader' },
            content: 'Apply this to weekly planning.',
            createdAt: '2026-06-01T00:30:00.000Z',
          },
        ],
        createdAt: '2026-06-01T00:15:00.000Z',
        updatedAt: '2026-06-01T01:00:00.000Z',
      },
    ],
  };

  return formatArticleNotesMarkdown({
    article: sampleArticle,
    userProfile: sampleUser,
    labels,
    includeFrontmatter,
    template,
    collections: ['Productivity', 'Favorites'],
    exportedAt: '2026-06-01T12:00:00.000Z',
  });
}

function resolveLabels(overrides?: Partial<MarkdownExportLabels>): MarkdownExportLabels {
  return {
    ...defaultMarkdownExportLabels,
    ...overrides,
  };
}

function articleAuthor(article: ArticleRecord): string | undefined {
  if (article.byline?.trim()) return article.byline.trim();
  if (article.sourceType === 'pdf' && article.pdf?.metadata.author?.trim()) {
    return article.pdf.metadata.author.trim();
  }
  return undefined;
}

function articleSourceUrl(article: ArticleRecord): string | undefined {
  if (article.sourceType !== 'web') return undefined;
  const raw = (article.canonicalUrl || article.url || '').trim();
  return /^https?:\/\//i.test(raw) ? raw : undefined;
}

function buildMetadataLines({
  author,
  sourceUrl,
  labels,
}: {
  author?: string;
  sourceUrl?: string;
  labels: MarkdownExportLabels;
}): string[] {
  const lines: string[] = [];
  if (author) lines.push(`- ${labels.author}: ${author}`);
  if (sourceUrl) lines.push(`- ${labels.source}: ${sourceUrl}`);
  return lines;
}

function formatAnnotationBlock(
  annotation: Annotation,
  userProfile: UserProfile,
  agents: PublicAgent[],
  labels: MarkdownExportLabels,
): string {
  const parts: string[] = [];
  if (annotation.anchor.exact.trim()) {
    parts.push(formatBlockquote(annotation.anchor.exact));
  }

  if (annotation.distillation?.status === 'published' && annotation.distillation.content.trim()) {
    parts.push(`### ${labels.distillation}\n\n${annotation.distillation.content}`);
  }

  const threadLines = formatAnnotationThreadLines(annotation, userProfile, agents, labels);
  if (threadLines.length > 0) {
    parts.push(threadLines.join('\n'));
  }

  return parts.join('\n\n');
}

function buildArticleTemplateItem(
  annotation: Annotation,
  userProfile: UserProfile,
  agents: PublicAgent[],
  labels: MarkdownExportLabels,
): TemplateAnnotationItem {
  const quoteText = annotation.anchor.exact.trim();
  const quote = quoteText ? formatBlockquote(annotation.anchor.exact) : '';
  const distillation =
    annotation.distillation?.status === 'published' && annotation.distillation.content.trim()
      ? annotation.distillation.content.trim()
      : '';
  const comments = formatAnnotationThreadLines(annotation, userProfile, agents, labels).join('\n');
  return {
    quote,
    quoteText,
    distillation,
    comments,
    chapter: '',
  };
}

function buildWeReadTemplateItem(
  group: WeReadNoteGroup,
  chapterTitle: string,
): TemplateAnnotationItem {
  const quoteText = (group.highlight?.markText || group.thoughts[0]?.abstract || '').trim();
  const quote = quoteText ? formatBlockquote(quoteText) : '';
  const comments = group.thoughts
    .filter((thought) => thought.content.trim())
    .map((thought) => {
      const lines = normalizeLineEndings(thought.content).split('\n');
      if (lines.length === 1) return `- ${lines[0]}`;
      return [`- ${lines[0]}`, ...lines.slice(1).map((line) => (line ? `  ${line}` : ''))].join(
        '\n',
      );
    })
    .join('\n');
  return {
    quote,
    quoteText,
    distillation: '',
    comments,
    chapter: chapterTitle,
  };
}

function formatAnnotationThreadLines(
  annotation: Annotation,
  userProfile: UserProfile,
  agents: PublicAgent[],
  labels: MarkdownExportLabels,
): string[] {
  const threads = annotationCommentThreads(annotation.comments)
    .map(({ root, replies }) => ({
      root,
      replies: replies.toSorted(compareCommentsOldestFirst),
    }))
    .toSorted((left, right) => compareCommentsOldestFirst(left.root, right.root));

  const threadLines: string[] = [];
  for (const thread of threads) {
    if (thread.root.content.trim()) {
      threadLines.push(formatCommentListItem(thread.root, userProfile, agents, labels, 0));
    }
    for (const reply of thread.replies) {
      if (!reply.content.trim()) continue;
      threadLines.push(formatCommentListItem(reply, userProfile, agents, labels, 1));
    }
  }
  return threadLines;
}

function formatAnnotationPlainComments(
  annotation: Annotation,
  userProfile: UserProfile,
  agents: PublicAgent[],
  labels: MarkdownExportLabels,
): string {
  const threads = annotationCommentThreads(annotation.comments)
    .map(({ root, replies }) => ({
      root,
      replies: replies.toSorted(compareCommentsOldestFirst),
    }))
    .toSorted((left, right) => compareCommentsOldestFirst(left.root, right.root));

  const entries: string[] = [];
  for (const thread of threads) {
    for (const comment of [thread.root, ...thread.replies]) {
      const text = comment.content.trim();
      if (!text) continue;
      const persona = commentPersona(comment, userProfile, agents);
      const authorLabel =
        comment.author.kind === 'agent'
          ? `${persona.nickname} (${labels.aiTag})`
          : persona.nickname;
      entries.push(`${authorLabel}: ${text}`);
    }
  }
  return entries.join('\n\n');
}

function formatCommentListItem(
  comment: Comment,
  userProfile: UserProfile,
  agents: PublicAgent[],
  labels: MarkdownExportLabels,
  depth: 0 | 1,
): string {
  const persona = commentPersona(comment, userProfile, agents);
  const authorLabel =
    comment.author.kind === 'agent'
      ? `**${persona.nickname}** (${labels.aiTag})`
      : `**${persona.nickname}**`;
  const indent = depth === 1 ? '  ' : '';
  const continuationIndent = depth === 1 ? '    ' : '  ';
  const lines = normalizeLineEndings(comment.content).split('\n');
  const body = lines.map((line) => (line ? `${continuationIndent}${line}` : ''));
  return [`${indent}- ${authorLabel}:`, '', ...body].join('\n');
}

function formatBlockquote(text: string): string {
  return (
    normalizeLineEndings(text)
      // CommonMark allows backslash escapes for all ASCII punctuation.
      .replace(/[!-/:-@[-\x60{-~]/g, '\\$&')
      .split('\n')
      .map((line) => (line ? `> ${line}` : '>'))
      .join('\n')
  );
}

function formatWeReadNoteGroup(group: WeReadNoteGroup): string {
  const parts: string[] = [];
  const quote = group.highlight?.markText || group.thoughts[0]?.abstract || '';
  if (quote.trim()) {
    parts.push(formatBlockquote(quote));
  }
  const thoughts = group.thoughts
    .filter((thought) => thought.content.trim())
    .map((thought) => {
      const lines = normalizeLineEndings(thought.content).split('\n');
      if (lines.length === 1) return `- ${lines[0]}`;
      return [`- ${lines[0]}`, ...lines.slice(1).map((line) => (line ? `  ${line}` : ''))].join(
        '\n',
      );
    });
  if (thoughts.length > 0) {
    parts.push(thoughts.join('\n'));
  }
  return parts.join('\n\n');
}

type WeReadNoteGroup = {
  key: string;
  chapterUid?: number;
  range?: string;
  highlight?: WeReadHighlight;
  thoughts: WeReadThought[];
  createTime: number;
};

function orderedWeReadChapters(
  detail: WeReadBookDetail,
  groupsByChapter: Map<number | 'other', WeReadNoteGroup[]>,
  labels: MarkdownExportLabels,
): Array<{ key: number | 'other'; title: string }> {
  const known = detail.chapters
    .toSorted((left, right) => left.chapterIdx - right.chapterIdx)
    .map((chapter) => ({
      key: chapter.chapterUid as number | 'other',
      title: chapter.title.trim() || labels.chapterFallback(chapter.chapterUid),
    }));
  const knownUids = new Set(detail.chapters.map((chapter) => chapter.chapterUid));
  const orphanUids = Array.from(groupsByChapter.keys())
    .filter((key): key is number => typeof key === 'number' && !knownUids.has(key))
    .toSorted((left, right) => left - right)
    .map((chapterUid) => ({
      key: chapterUid as number | 'other',
      title:
        groupsByChapter
          .get(chapterUid)
          ?.flatMap((group) => group.thoughts)
          .find((thought) => thought.chapterName?.trim())
          ?.chapterName?.trim() || labels.chapterFallback(chapterUid),
    }));

  const ordered = [...known, ...orphanUids];
  if (groupsByChapter.has('other')) {
    ordered.push({ key: 'other', title: labels.otherNotes });
  }
  return ordered;
}

function groupWeReadNotes(detail: WeReadBookDetail): WeReadNoteGroup[] {
  const groups = new Map<string, WeReadNoteGroup>();
  for (const highlight of detail.highlights) {
    const key = weReadGroupKey(highlight.bookId, highlight.chapterUid, highlight.range);
    groups.set(key, {
      key,
      chapterUid: highlight.chapterUid,
      range: highlight.range,
      highlight,
      thoughts: [],
      createTime: highlight.createTime,
    });
  }
  for (const thought of detail.thoughts) {
    const key =
      thought.chapterUid !== undefined && thought.range
        ? weReadGroupKey(thought.bookId, thought.chapterUid, thought.range)
        : thought.reviewId;
    const existing = groups.get(key) || {
      key,
      chapterUid: thought.chapterUid,
      range: thought.range,
      thoughts: [],
      createTime: thought.createTime,
    };
    existing.thoughts.push(thought);
    existing.createTime = Math.min(existing.createTime, thought.createTime);
    groups.set(key, existing);
  }
  return Array.from(groups.values()).toSorted(
    (left, right) =>
      chapterSortValue(detail.chapters, left.chapterUid) -
        chapterSortValue(detail.chapters, right.chapterUid) ||
      rangeStart(left.range) - rangeStart(right.range) ||
      left.createTime - right.createTime,
  );
}

function weReadGroupKey(bookId: string, chapterUid: number, range: string | undefined) {
  return `${bookId}:${chapterUid}:${range || 'unknown'}`;
}

function chapterSortValue(chapters: WeReadChapter[], chapterUid: number | undefined) {
  if (chapterUid === undefined) return Number.MAX_SAFE_INTEGER;
  return chapters.find((chapter) => chapter.chapterUid === chapterUid)?.chapterIdx ?? chapterUid;
}

function rangeStart(range: string | undefined) {
  if (!range) return Number.MAX_SAFE_INTEGER;
  const start = Number(range.split('-')[0]);
  return Number.isFinite(start) ? start : Number.MAX_SAFE_INTEGER;
}

function compareCommentsOldestFirst(left: Comment, right: Comment) {
  const leftTime = Date.parse(left.createdAt);
  const rightTime = Date.parse(right.createdAt);
  return (Number.isNaN(leftTime) ? 0 : leftTime) - (Number.isNaN(rightTime) ? 0 : rightTime);
}

function normalizeLineEndings(value: string) {
  return value.replace(/\r\n?/g, '\n');
}
