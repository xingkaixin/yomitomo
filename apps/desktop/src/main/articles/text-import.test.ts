// @vitest-environment jsdom

import { describe, expect, it } from 'vitest';
import { decodeTextContent, renderTextBodyHtml, splitFrontMatter } from './text-import';

describe('decodeTextContent', () => {
  it('falls back to GB18030 when UTF-8 decoding is invalid', () => {
    const result = decodeTextContent(new Uint8Array([0xd6, 0xd0])); // GBK 中
    expect(result).toEqual({ ok: true, text: '中', encoding: 'gb18030' });
  });

  it('decodes UTF-16LE via BOM', () => {
    const result = decodeTextContent(new Uint8Array([0xff, 0xfe, 0x2d, 0x4e]));
    expect(result).toEqual({ ok: true, text: '中', encoding: 'utf-16le' });
  });

  it('rejects binary content containing NUL bytes', () => {
    const result = decodeTextContent(new Uint8Array([0x68, 0x00, 0x69]));
    expect(result).toEqual({ ok: false, reason: 'binary' });
  });
});

describe('splitFrontMatter', () => {
  it('extracts a YAML front matter block', () => {
    const { frontMatter, body } = splitFrontMatter(
      '---\ntitle: 架构札记\nauthor: "周明"\n---\n# 正文\n内容',
    );
    expect(frontMatter).toEqual({ title: '架构札记', author: '周明' });
    expect(body).toBe('# 正文\n内容');
  });
});

describe('renderTextBodyHtml', () => {
  it.each([
    [
      '  <img src=x> & &lt;b&gt;\r\n续行\r\n \t\r\n第二段 😀  ',
      '<p>&lt;img src=x&gt; &amp; &amp;lt;b&amp;gt;<br>续行</p><p>第二段 😀</p>',
    ],
    ['a\u00a0b', '<p>a&nbsp;b</p>'],
    ['a\rb', '<p>a\nb</p>'],
    ['a\0b', '<p>ab</p>'],
  ])('preserves the saved plain text representation of %j', (body, expected) => {
    expect(renderTextBodyHtml(body, 'plain', document, 'text:test')).toBe(expected);
  });

  it('keeps source metadata when importing pasted plain text', () => {
    const html = renderTextBodyHtml('正文', 'plain', document, 'text:test', { source: '<a>' });
    expect(html).toBe(
      '<dl class="text-frontmatter"><dt>source</dt><dd>&lt;a&gt;</dd></dl><p>正文</p>',
    );
  });
});
