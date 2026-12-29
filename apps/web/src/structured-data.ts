import { authorBlogUrl } from './site-links';

export const siteUrl = 'https://yomitomo.app';

const organizationId = `${siteUrl}/#organization`;
const authorId = `${siteUrl}/#author`;
const websiteId = `${siteUrl}/#website`;
const softwareId = `${siteUrl}/#software`;
export const ogImageUrl = `${siteUrl}/assets/og-image.jpg`;
export const ogImageWidth = '2400';
export const ogImageHeight = '1260';

const organization = {
  '@type': 'Organization',
  '@id': organizationId,
  name: 'Yomitomo',
  url: siteUrl,
  logo: `${siteUrl}/assets/yomitomo-logo.png`,
};

const author = {
  '@type': 'Person',
  '@id': authorId,
  name: 'XingKaiXin',
  url: authorBlogUrl,
};

const website = {
  '@type': 'WebSite',
  '@id': websiteId,
  name: 'Yomitomo',
  url: siteUrl,
  author: { '@id': authorId },
  publisher: { '@id': organizationId },
};

export type FaqItem = { question: string; answer: string };
export type BreadcrumbItem = { name: string; url: string };
export type SupportedLanguage = 'zh-CN' | 'en' | 'ja';

const softwareFeatureLists: Record<SupportedLanguage, string[]> = {
  'zh-CN': [
    '本地优先 SQLite 存储（无云端账号）',
    '支持 PDF、EPUB、AZW3、MOBI、网页文章、Markdown 与微信读书笔记同步',
    '原文锚定划线、原样想法与显式触发 AI 伴读讨论',
    '支持自备 API Key（BYOK）与本机 Ollama 离线模型',
    '单条讨论沉淀审阅、本地阅读记忆与 Markdown 导出',
  ],
  en: [
    'Local-first SQLite storage with no cloud account required',
    'Native support for PDF, EPUB, AZW3, MOBI, web articles, Markdown, and WeRead note sync',
    'Passage-anchored highlights, verbatim thoughts, and explicit @-mention AI reading companions',
    'Bring-your-own API key (BYOK) and offline local models via Ollama',
    'Single-highlight distillation review, local Reading Memory, and Markdown export',
  ],
  ja: [
    'アカウント不要のローカルファースト SQLite 保存',
    'PDF・EPUB・AZW3・MOBI・Web記事・Markdown・WeReadノート同期に対応',
    '原文アンカー付きハイライト、思考メモ、明示的呼び出しのAI読書パートナー',
    '自分のAPIキー（BYOK）およびローカルOllamaモデルに対応',
    '1論点ごとのまとめ（蒸留）・レビュー、ローカル読書メモリー、Markdown出力',
  ],
};

function stripMarkdown(input: string) {
  return input
    .replace(/<[^>]+>/g, ' ')
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/\*([^*]+)\*/g, '$1')
    .replace(/^>\s?/gm, '')
    .replace(/\s+/g, ' ')
    .trim();
}

export function extractFaqItemsFromMarkdown(markdown: string): FaqItem[] {
  const faqHeading = markdown.match(/^##\s+[^\n]*(?:FAQ|常见问题|よくある質問)[^\n]*$/im);
  if (!faqHeading || faqHeading.index === undefined) return [];

  const afterHeading = markdown.slice(faqHeading.index + faqHeading[0].length);
  const nextSection = afterHeading.search(/^##\s+/m);
  const sectionBody = nextSection >= 0 ? afterHeading.slice(0, nextSection) : afterHeading;

  const headingMatches = [...sectionBody.matchAll(/^###\s+(.+)$/gm)];
  if (headingMatches.length === 0) return [];

  const items: FaqItem[] = [];
  for (let i = 0; i < headingMatches.length; i++) {
    const match = headingMatches[i];
    const start = (match.index ?? 0) + match[0].length;
    const end =
      i + 1 < headingMatches.length
        ? (headingMatches[i + 1].index ?? sectionBody.length)
        : sectionBody.length;
    const rawAnswer = sectionBody
      .slice(start, end)
      .split('\n')
      .filter((line) => !line.trim().startsWith('|') && line.trim() !== '---')
      .join('\n');

    const question = stripMarkdown(match[1] ?? '').replace(/^Q\d+\s*[:：.]\s*/i, '');
    const answer = stripMarkdown(rawAnswer).replace(/^(?:答|回答|A)\s*[:：]\s*/i, '');
    if (question && answer.length >= 10) {
      items.push({ question, answer });
    }
  }
  return items;
}

function buildBreadcrumbNode(canonicalUrl: string, breadcrumbs: BreadcrumbItem[]) {
  return {
    '@type': 'BreadcrumbList',
    '@id': `${canonicalUrl}#breadcrumb`,
    itemListElement: breadcrumbs.map((crumb, index) => ({
      '@type': 'ListItem',
      position: index + 1,
      name: crumb.name,
      item: crumb.url,
    })),
  };
}

function buildFaqNode(canonicalUrl: string, language: SupportedLanguage, faqItems: FaqItem[]) {
  return {
    '@type': 'FAQPage',
    '@id': `${canonicalUrl}#faq`,
    inLanguage: language,
    mainEntity: faqItems.map((item) => ({
      '@type': 'Question',
      name: item.question,
      acceptedAnswer: {
        '@type': 'Answer',
        text: item.answer,
      },
    })),
  };
}

type LandingStructuredDataOptions = {
  canonicalUrl: string;
  description: string;
  downloads: { mac: string; windows: string };
  faqItems: FaqItem[];
  language: SupportedLanguage;
  sameAs: string[];
  title: string;
  version: string;
};

export function buildLandingStructuredData({
  canonicalUrl,
  description,
  downloads,
  faqItems,
  language,
  sameAs,
  title,
  version,
}: LandingStructuredDataOptions) {
  const screenshotLocale = language === 'zh-CN' ? 'cn' : 'en';
  return {
    '@context': 'https://schema.org',
    '@graph': [
      { ...organization, sameAs },
      author,
      website,
      {
        '@type': 'WebPage',
        '@id': `${canonicalUrl}#webpage`,
        url: canonicalUrl,
        name: title,
        description,
        inLanguage: language,
        isPartOf: { '@id': websiteId },
        about: { '@id': softwareId },
        primaryImageOfPage: { '@id': `${siteUrl}/#primaryimage` },
      },
      {
        '@type': 'ImageObject',
        '@id': `${siteUrl}/#primaryimage`,
        url: ogImageUrl,
        width: 2400,
        height: 1260,
      },
      {
        '@type': 'SoftwareApplication',
        '@id': softwareId,
        name: 'Yomitomo',
        applicationCategory: 'ProductivityApplication',
        operatingSystem: ['macOS', 'Windows'],
        softwareVersion: version,
        url: canonicalUrl,
        image: { '@id': `${siteUrl}/#primaryimage` },
        screenshot: [
          `${siteUrl}/assets/${screenshotLocale}-home.webp`,
          `${siteUrl}/assets/${screenshotLocale}-reader.webp`,
          `${siteUrl}/assets/${screenshotLocale}-assistant.webp`,
        ],
        featureList: softwareFeatureLists[language],
        description,
        author: { '@id': authorId },
        creator: { '@id': authorId },
        publisher: { '@id': organizationId },
        offers: [
          {
            '@type': 'Offer',
            url: downloads.mac,
            price: '0',
            priceCurrency: 'USD',
          },
          {
            '@type': 'Offer',
            url: downloads.windows,
            price: '0',
            priceCurrency: 'USD',
          },
        ],
      },
      buildFaqNode(canonicalUrl, language, faqItems),
    ],
  };
}

type BlogArticleStructuredDataOptions = {
  breadcrumbs?: BreadcrumbItem[];
  canonicalUrl: string;
  dateModified?: Date;
  datePublished?: Date;
  description: string;
  faqItems?: FaqItem[];
  language: SupportedLanguage;
  title: string;
};

export function buildBlogArticleStructuredData({
  breadcrumbs = [],
  canonicalUrl,
  dateModified,
  datePublished,
  description,
  faqItems = [],
  language,
  title,
}: BlogArticleStructuredDataOptions) {
  return {
    '@context': 'https://schema.org',
    '@graph': [
      organization,
      author,
      website,
      {
        '@type': 'WebPage',
        '@id': `${canonicalUrl}#webpage`,
        url: canonicalUrl,
        name: title,
        description,
        inLanguage: language,
        isPartOf: { '@id': websiteId },
        about: { '@id': softwareId },
        mainEntity: { '@id': `${canonicalUrl}#article` },
        ...(breadcrumbs.length > 0 ? { breadcrumb: { '@id': `${canonicalUrl}#breadcrumb` } } : {}),
      },
      {
        '@type': 'BlogPosting',
        '@id': `${canonicalUrl}#article`,
        headline: title,
        description,
        image: ogImageUrl,
        inLanguage: language,
        isAccessibleForFree: true,
        mainEntityOfPage: { '@type': 'WebPage', '@id': `${canonicalUrl}#webpage` },
        author: { '@id': organizationId },
        publisher: { '@id': organizationId },
        ...(datePublished ? { datePublished: datePublished.toISOString() } : {}),
        ...(dateModified ? { dateModified: dateModified.toISOString() } : {}),
      },
      ...(breadcrumbs.length > 0 ? [buildBreadcrumbNode(canonicalUrl, breadcrumbs)] : []),
      ...(faqItems.length > 0 ? [buildFaqNode(canonicalUrl, language, faqItems)] : []),
    ],
  };
}

type PageStructuredDataOptions = {
  breadcrumbs: BreadcrumbItem[];
  canonicalUrl: string;
  description?: string;
  faqItems?: FaqItem[];
  language: SupportedLanguage;
  title: string;
};

export function buildPageStructuredData({
  breadcrumbs,
  canonicalUrl,
  description,
  faqItems = [],
  language,
  title,
}: PageStructuredDataOptions) {
  return {
    '@context': 'https://schema.org',
    '@graph': [
      organization,
      website,
      {
        '@type': 'WebPage',
        '@id': `${canonicalUrl}#webpage`,
        url: canonicalUrl,
        name: title,
        ...(description ? { description } : {}),
        inLanguage: language,
        isPartOf: { '@id': websiteId },
        about: { '@id': softwareId },
        ...(breadcrumbs.length > 0 ? { breadcrumb: { '@id': `${canonicalUrl}#breadcrumb` } } : {}),
      },
      ...(breadcrumbs.length > 0 ? [buildBreadcrumbNode(canonicalUrl, breadcrumbs)] : []),
      ...(faqItems.length > 0 ? [buildFaqNode(canonicalUrl, language, faqItems)] : []),
    ],
  };
}

export function isBlogScenarioPath(pathname: string) {
  return /^\/(?:(?:en|ja)\/)?blog\/scenarios\/[^/]+\/$/.test(pathname);
}
