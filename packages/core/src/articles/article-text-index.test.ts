import { describe, expect, it } from 'vitest';
import { createArticleTextIndex } from './article-text-index';

describe('createArticleTextIndex', () => {
  const text = 'Chapter one\nAlpha meets Beta.\nChapter two\nBeta betrays Alpha.';
  const sections = [
    { id: 'c1', title: 'Chapter one', start: 0, end: 29 },
    { id: 'c2', title: 'Chapter two', start: 29, end: text.length },
  ];

  it('hides text outside the visible ranges from every reader', () => {
    const index = createArticleTextIndex({ text, sections }, [{ textStart: 0, textEnd: 29 }]);
    expect(index.outline().map((section) => section.id)).toEqual(['c1']);
    expect(index.search('betrays', 5)).toEqual([]);
    expect(index.readSection('c2')).toEqual({ blocks: [] });
    expect(index.search('Beta', 5).map((hit) => hit.section?.id)).toEqual(['c1']);
  });

  it('counts clipped block starts independently in overlapping outline sections', () => {
    const body = 'Skip.\n\nPartly visible.\n\nGap.\n\nLast.';
    const start = body.indexOf('visible');
    const last = body.indexOf('Last');
    const book = { id: 'book', title: 'Book', start: 0, end: body.length };
    const hidden = { id: 'hidden', title: 'Hidden', start: 0, end: start };
    const excerpt = { id: 'excerpt', title: 'Excerpt', start, end: last, depth: 1 };
    const tail = { id: 'tail', title: 'Tail', start: last, end: body.length };
    const index = createArticleTextIndex({ text: body, sections: [tail, hidden, book, excerpt] }, [
      { textStart: start, textEnd: body.indexOf('Gap') },
      { textStart: last, textEnd: body.length },
    ]);

    expect(index.outline()).toEqual([
      { ...tail, firstBlockId: 'b4', blockCount: 1 },
      { ...book, firstBlockId: 'b2', blockCount: 2 },
      { ...excerpt, firstBlockId: 'b2', blockCount: 1 },
    ]);
  });
});
