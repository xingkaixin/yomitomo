import { defineRouteMiddleware } from '@astrojs/starlight/route-data';
import type { StarlightRouteData } from '@astrojs/starlight/route-data';
import { compareVersionLabelsDesc } from './changelog-utils';
import {
  buildBlogArticleStructuredData,
  buildPageStructuredData,
  extractFaqItemsFromMarkdown,
  isBlogScenarioPath,
  ogImageHeight,
  ogImageUrl,
  ogImageWidth,
  siteUrl,
  type BreadcrumbItem,
  type SupportedLanguage,
} from './structured-data';

const upsertHeadLink = (
  head: StarlightRouteData['head'],
  rel: string,
  hreflang: string,
  href: string,
) => {
  const existing = head.find(
    (item) => item.tag === 'link' && item.attrs?.rel === rel && item.attrs?.hreflang === hreflang,
  );
  if (existing?.attrs) {
    existing.attrs.href = href;
  } else {
    head.push({ tag: 'link', attrs: { rel, hreflang, href } });
  }
};

const ensureMeta = (
  head: StarlightRouteData['head'],
  attrName: 'name' | 'property',
  attrValue: string,
  content: string,
) => {
  if (head.some((item) => item.tag === 'meta' && item.attrs?.[attrName] === attrValue)) return;
  head.push({ tag: 'meta', attrs: { [attrName]: attrValue, content } });
};

const flattenSidebarGroup = (sidebar: StarlightRouteData['sidebar'], label: string) => {
  const group = sidebar.find((item) => item.type === 'group' && item.label === label);

  return group?.type === 'group' ? group.entries : [];
};

const flattenNestedGroups = (sidebar: StarlightRouteData['sidebar']) =>
  sidebar.flatMap((item) => (item.type === 'group' ? item.entries : [item]));

const paginateFlatSidebar = (route: StarlightRouteData, homeHref: string, homeLabel: string) => {
  const links = route.sidebar.filter((entry) => entry.type === 'link');
  const index = links.findIndex((link) => link.isCurrent);
  if (index < 0) return;
  const home = {
    type: 'link' as const,
    label: homeLabel,
    href: homeHref,
    isCurrent: false,
    badge: undefined,
    attrs: {},
  };
  route.pagination = { prev: links[index - 1] ?? home, next: links[index + 1] };
};

export const onRequest = defineRouteMiddleware((context) => {
  const { pathname } = context.url;
  const route = context.locals.starlightRoute;
  const sidebar = route.sidebar;
  const isEnglish = pathname.startsWith('/en/');
  const isJapanese = pathname.startsWith('/ja/');
  const localePrefix = isEnglish ? '/en' : isJapanese ? '/ja' : '';
  const docsPrefix = `${localePrefix}/docs`;
  const blogPrefix = `${localePrefix}/blog`;
  const changelogsPrefix = `${localePrefix}/changelogs`;

  const viewportMeta = route.head.find(
    (item) => item.tag === 'meta' && item.attrs?.name === 'viewport',
  );
  if (viewportMeta?.attrs) {
    viewportMeta.attrs.content = 'width=device-width, initial-scale=1, viewport-fit=cover';
  }

  const isVersionedChangelog = /^\/(?:(?:en|ja)\/)?changelogs\/v\d/.test(pathname);
  if (isVersionedChangelog) {
    route.head.push({
      tag: 'meta',
      attrs: { name: 'robots', content: 'noindex, follow' },
    });
  }

  const pathWithoutLocale = pathname.replace(/^\/(?:en|ja)(?=\/|$)/, '') || '/';
  const zhHref = new URL(pathWithoutLocale, siteUrl).href;
  const xDefaultHref = new URL(
    pathWithoutLocale === '/' ? '/en/' : `/en${pathWithoutLocale}`,
    siteUrl,
  ).href;
  upsertHeadLink(route.head, 'alternate', 'zh', zhHref);
  upsertHeadLink(route.head, 'alternate', 'x-default', xDefaultHref);

  const isBlogPage = pathname.startsWith(blogPrefix);
  const titleTag = route.head.find((item) => item.tag === 'title');
  const rawTitle = route.entry.data.title;
  if (titleTag && rawTitle) {
    if (/yomitomo/i.test(rawTitle)) {
      titleTag.content = rawTitle;
    } else if (isBlogPage) {
      titleTag.content = `${rawTitle} | Yomitomo`;
    }
  }
  if (isBlogPage) {
    const siteNameMeta = route.head.find(
      (item) => item.tag === 'meta' && item.attrs?.property === 'og:site_name',
    );
    if (siteNameMeta?.attrs) {
      siteNameMeta.attrs.content = 'Yomitomo';
    }
  }

  ensureMeta(route.head, 'property', 'og:image', ogImageUrl);
  ensureMeta(route.head, 'property', 'og:image:width', ogImageWidth);
  ensureMeta(route.head, 'property', 'og:image:height', ogImageHeight);
  ensureMeta(route.head, 'name', 'twitter:image', ogImageUrl);

  const language: SupportedLanguage = isEnglish ? 'en' : isJapanese ? 'ja' : 'zh-CN';
  const canonicalUrl = new URL(pathname, siteUrl).href;

  if (!isVersionedChangelog) {
    const homeName = isEnglish ? 'Home' : isJapanese ? 'ホーム' : '首页';
    const homeUrl = new URL(`${localePrefix}/`, siteUrl).href;
    const breadcrumbs: BreadcrumbItem[] = [{ name: homeName, url: homeUrl }];

    if (pathname.startsWith(blogPrefix)) {
      const blogUrl = new URL(`${blogPrefix}/`, siteUrl).href;
      const blogName = isEnglish ? 'Blog' : isJapanese ? 'ブログ' : '博客';
      breadcrumbs.push({ name: blogName, url: blogUrl });
      if (pathname !== `${blogPrefix}/`) {
        breadcrumbs.push({ name: route.entry.data.title, url: canonicalUrl });
      }
    } else if (pathname.startsWith(docsPrefix)) {
      const docsUrl = new URL(`${docsPrefix}/`, siteUrl).href;
      const docsName = isEnglish ? 'Docs' : isJapanese ? 'ドキュメント' : '文档';
      breadcrumbs.push({ name: docsName, url: docsUrl });
      if (pathname !== `${docsPrefix}/`) {
        breadcrumbs.push({ name: route.entry.data.title, url: canonicalUrl });
      }
    } else if (pathname === `${changelogsPrefix}/`) {
      const changelogsName = isEnglish ? 'Release Notes' : isJapanese ? '更新履歴' : '更新日志';
      breadcrumbs.push({ name: changelogsName, url: canonicalUrl });
    }

    const faqItems = extractFaqItemsFromMarkdown(route.entry.body ?? '');
    const structuredData =
      isBlogScenarioPath(pathname) && route.entry.data.description
        ? buildBlogArticleStructuredData({
            breadcrumbs,
            canonicalUrl,
            dateModified: route.lastUpdated,
            datePublished: route.entry.data.datePublished,
            description: route.entry.data.description,
            faqItems,
            language,
            title: route.entry.data.title,
          })
        : buildPageStructuredData({
            breadcrumbs,
            canonicalUrl,
            description: route.entry.data.description,
            faqItems,
            language,
            title: route.entry.data.title,
          });

    route.head.push({
      tag: 'script',
      attrs: { type: 'application/ld+json' },
      content: JSON.stringify(structuredData),
    });
  }

  if (pathname.startsWith(changelogsPrefix)) {
    context.locals.starlightRoute.sidebar = flattenSidebarGroup(sidebar, '版本记录').toSorted(
      (a, b) => compareVersionLabelsDesc(a.label, b.label),
    );
  } else if (pathname.startsWith(docsPrefix)) {
    const sections = [
      '',
      'library',
      'reader',
      'ai-companions',
      'sedimentation',
      'settings',
      'weread-api-key',
      'stats-and-faq',
    ];
    const order = sections.map((section) => docsPrefix + '/' + (section ? section + '/' : ''));
    const rank = (item: StarlightRouteData['sidebar'][number]) =>
      item.type === 'link' ? order.indexOf(item.href) + 1 || Infinity : Infinity;
    route.sidebar = flattenNestedGroups(flattenSidebarGroup(sidebar, '产品文档')).toSorted(
      (a, b) => rank(a) - rank(b),
    );
  } else if (pathname.startsWith(blogPrefix)) {
    context.locals.starlightRoute.sidebar = flattenNestedGroups(
      flattenSidebarGroup(sidebar, '博客'),
    );
  } else {
    return;
  }

  paginateFlatSidebar(
    route,
    `${localePrefix}/`,
    isEnglish ? 'Home' : isJapanese ? 'ホーム' : '首页',
  );
});
