import { existsSync } from 'node:fs';
import { experimental_AstroContainer as AstroContainer } from 'astro/container';
import { JSDOM } from 'jsdom';
import { beforeAll, describe, expect, it } from 'vitest';
import ReaderLandingPage from '../components/ReaderLandingPage.astro';

let container: AstroContainer;

beforeAll(async () => {
  container = await AstroContainer.create();
});

async function renderLandingPage(lang: 'zh-CN' | 'en' | 'ja') {
  const html = await container.renderToString(ReaderLandingPage, {
    partial: false,
    props: { lang },
    request: new Request(`https://yomitomo.app/${lang === 'zh-CN' ? '' : `${lang}/`}`),
  });
  return new JSDOM(html).window.document;
}

describe('landing page rendering', () => {
  it.each(['zh-CN', 'en', 'ja'] as const)(
    'only references images that exist on the %s landing page',
    async (lang) => {
      const page = await renderLandingPage(lang);
      const images = page.querySelectorAll<HTMLImageElement>('img[src^="/assets/"]');
      const srcsetElements = page.querySelectorAll<HTMLElement>('source[srcset], img[srcset]');

      expect(images.length).toBeGreaterThan(0);
      for (const image of images) {
        const path = image.getAttribute('src')!;
        expect(existsSync(new URL(`../../public${path}`, import.meta.url)), path).toBe(true);
      }
      for (const element of srcsetElements) {
        const entries = element
          .getAttribute('srcset')!
          .split(',')
          .map((item) => item.trim().split(/\s+/)[0] ?? '')
          .filter((path) => path.startsWith('/assets/'));
        for (const path of entries) {
          expect(existsSync(new URL(`../../public${path}`, import.meta.url)), path).toBe(true);
        }
      }
    },
  );

  it.each(['zh-CN', 'en', 'ja'] as const)(
    'links the %s hero CTA directly to installer downloads and includes locale hints',
    async (lang) => {
      const page = await renderLandingPage(lang);
      const primary = page.querySelector<HTMLAnchorElement>('[data-hero-primary]');
      const alt = page.querySelector<HTMLAnchorElement>('[data-hero-alt]');

      expect(primary?.getAttribute('href')).toMatch(
        /^https:\/\/download\.yomitomo\.app\/releases\/download\/v.+\.dmg$/,
      );
      expect(alt?.getAttribute('href')).toMatch(
        /^https:\/\/download\.yomitomo\.app\/releases\/download\/v.+\.exe$/,
      );
      expect(page.querySelectorAll('[data-locale-hint]').length).toBe(2);
    },
  );

  it('features locale-relevant guides instead of WeRead on English and Japanese home pages', async () => {
    const enPage = await renderLandingPage('en');
    const jaPage = await renderLandingPage('ja');

    const enGuides = [...enPage.querySelectorAll<HTMLAnchorElement>('.guides a')].map((a) =>
      a.getAttribute('href'),
    );
    const jaGuides = [...jaPage.querySelectorAll<HTMLAnchorElement>('.guides a')].map((a) =>
      a.getAttribute('href'),
    );

    expect(enGuides).toContain('/en/blog/scenarios/readwise-reader-alternative/');
    expect(enGuides).toContain('/en/blog/scenarios/zotero-academic-workflow/');
    expect(enGuides.some((href) => href?.includes('weread'))).toBe(false);

    expect(jaGuides).toContain('/ja/blog/scenarios/zotero-academic-workflow/');
    expect(jaGuides).toContain('/ja/blog/scenarios/pdf-annotation/');
    expect(jaGuides.some((href) => href?.includes('weread'))).toBe(false);
  });

  it.each(['zh-CN', 'en', 'ja'] as const)(
    'aligns the %s cover button accessible name with its visible text',
    async (lang) => {
      const page = await renderLandingPage(lang);
      const button = page.querySelector<HTMLButtonElement>('button#openCover');

      expect(button).not.toBeNull();
      const visibleParts: string[] = [];
      const walker = page.createTreeWalker(button!, 4);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const text = (node.textContent ?? '').replace(/\s+/g, ' ').trim();
        if (text) visibleParts.push(text);
      }
      const visibleText = visibleParts.join(' ');
      const accessibleName = (button!.getAttribute('aria-label') ?? visibleText)
        .replace(/\s+/g, ' ')
        .trim();

      expect(visibleText.length).toBeGreaterThan(0);
      expect(accessibleName.toLowerCase().startsWith(visibleText.toLowerCase())).toBe(true);
    },
  );

  it.each(['zh-CN', 'en', 'ja'] as const)(
    'renders non-empty headings and SoftwareApplication featureList on the %s landing page',
    async (lang) => {
      const page = await renderLandingPage(lang);
      const headings = [...page.querySelectorAll('h1, h2, h3, h4, h5, h6')];
      expect(headings.length).toBeGreaterThan(0);
      for (const heading of headings) {
        expect(heading.textContent?.trim().length ?? 0).toBeGreaterThan(0);
      }

      const jsonLdScript = page.querySelector('script[type="application/ld+json"]');
      const parsed = JSON.parse(jsonLdScript?.textContent ?? '{}') as {
        '@graph'?: { '@type'?: string; featureList?: string[] }[];
      };
      const software = parsed['@graph']?.find((node) => node['@type'] === 'SoftwareApplication');
      expect(software?.featureList?.length).toBeGreaterThan(0);
    },
  );
});
