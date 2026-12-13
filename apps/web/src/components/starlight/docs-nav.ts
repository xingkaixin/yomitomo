import type { StarlightRouteData } from '@astrojs/starlight/route-data';
import { githubUrl, xUrl } from '../../site-links';

type Toc = NonNullable<StarlightRouteData['toc']>;
type TocItem = Toc['items'][number];

export type OutlineItem = { slug: string; text: string; depth: number };

const flatten = (items: TocItem[]): OutlineItem[] =>
  items.flatMap((item) => [
    { slug: item.slug, text: item.text, depth: item.depth },
    ...flatten(item.children),
  ]);

export const getOutline = (toc: StarlightRouteData['toc']) =>
  flatten(toc?.items ?? []).filter((item) => item.slug !== '_top');

export const getPageLinks = (sidebar: StarlightRouteData['sidebar']) =>
  sidebar.filter((entry) => entry.type === 'link');

export const getDocsLabels = (lang: string) => {
  if (lang === 'en') {
    return {
      feedback: 'Questions or feedback?',
      pager: 'Pagination',
      next: 'Next',
    };
  }
  if (lang === 'ja') {
    return {
      feedback: 'ご質問・フィードバック',
      pager: 'ページ送り',
      next: '次のページ',
    };
  }
  return {
    feedback: '有疑问或建议？',
    pager: '翻页',
    next: '下一页',
  };
};

export const helpLinks = [
  { label: 'GitHub Issues', href: `${githubUrl}/issues` },
  { label: 'X', href: xUrl },
];

export const siteLanguage = (lang: string) => (lang === 'en' || lang === 'ja' ? lang : 'zh-CN');

export const blogGroups = [
  ['academic-paper-reading', 'pdf-annotation', 'deep-ebook-reading', 'web-article-collection'],
  ['local-ai-reading-with-ollama', 'critical-reading', 'ai-reading-companion'],
  [
    'knowledge-distillation',
    'obsidian-knowledge-bridge',
    'reading-habits',
    'zotero-academic-workflow',
  ],
  ['weread-migration', 'local-first-privacy', 'readwise-reader-alternative'],
];
export const groupFor = (id: string) =>
  Math.max(
    0,
    blogGroups.findIndex((group) => group.includes(id.split('/').at(-1)!)),
  );
