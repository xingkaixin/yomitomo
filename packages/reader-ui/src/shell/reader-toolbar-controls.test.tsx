// @vitest-environment jsdom

import React, { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { readerBackgroundOptions, readerLineColorOptions } from '../reader-settings';
import type { ReaderSettings } from '../reader-types';
import { ReaderToolbarAppearancePopover } from './reader-toolbar-controls';

afterEach(() => {
  cleanup();
});

const lightPapers = readerBackgroundOptions.filter((paper) => paper.tone === 'light');
const annotationColors = ['#e66767', '#54a0ff', '#1dd1a1'] as const;

function AppearancePopoverHarness() {
  const [settings, setSettings] = useState<ReaderSettings>({
    backgroundColor: lightPapers[0].value,
    contentWidth: 760,
    distillationColor: readerLineColorOptions[0],
    fontSize: 18,
  });
  const [annotationColor, setAnnotationColor] = useState<string>(annotationColors[0]);

  return (
    <ReaderToolbarAppearancePopover
      annotationLine={{
        colors: annotationColors,
        value: annotationColor,
        onChange: setAnnotationColor,
      }}
      settings={settings}
      onChange={setSettings}
    />
  );
}

describe('ReaderToolbarAppearancePopover', () => {
  it('supports radiogroup semantics, roving tabIndex, and arrow-key selection for paper and line swatches', async () => {
    render(<AppearancePopoverHarness />);

    fireEvent.click(screen.getByRole('button', { name: '阅读外观' }));

    const paperGroup = screen.getByRole('radiogroup', { name: '纸张' });
    const paperRadios = within(paperGroup).getAllByRole('radio');
    expect(paperRadios).toHaveLength(lightPapers.length);
    expect(paperRadios[0].getAttribute('aria-checked')).toBe('true');
    expect(paperRadios[0].tabIndex).toBe(0);
    expect(paperRadios[1].getAttribute('aria-checked')).toBe('false');
    expect(paperRadios[1].tabIndex).toBe(-1);

    paperRadios[0].focus();
    fireEvent.keyDown(paperRadios[0], { key: 'ArrowRight' });
    await waitFor(() => {
      expect(paperRadios[1].getAttribute('aria-checked')).toBe('true');
      expect(paperRadios[1].tabIndex).toBe(0);
      expect(paperRadios[0].getAttribute('aria-checked')).toBe('false');
      expect(paperRadios[0].tabIndex).toBe(-1);
      expect(document.activeElement).toBe(paperRadios[1]);
    });

    fireEvent.keyDown(paperRadios[1], { key: 'ArrowLeft' });
    await waitFor(() => {
      expect(paperRadios[0].getAttribute('aria-checked')).toBe('true');
      expect(document.activeElement).toBe(paperRadios[0]);
    });

    const annotationGroup = screen.getByRole('radiogroup', { name: '批注划线' });
    const annotationRadios = within(annotationGroup).getAllByRole('radio');
    expect(annotationRadios[0].getAttribute('aria-checked')).toBe('true');
    expect(annotationRadios[0].tabIndex).toBe(0);
    expect(annotationRadios[1].tabIndex).toBe(-1);

    annotationRadios[0].focus();
    fireEvent.keyDown(annotationRadios[0], { key: 'ArrowRight' });
    await waitFor(() => {
      expect(annotationRadios[1].getAttribute('aria-checked')).toBe('true');
      expect(annotationRadios[1].tabIndex).toBe(0);
      expect(document.activeElement).toBe(annotationRadios[1]);
    });

    const distillationGroup = screen.getByRole('radiogroup', { name: '沉淀划线' });
    const distillationRadios = within(distillationGroup).getAllByRole('radio');
    expect(distillationRadios[0].getAttribute('aria-checked')).toBe('true');
    expect(distillationRadios[0].tabIndex).toBe(0);
    expect(distillationRadios[1].tabIndex).toBe(-1);

    distillationRadios[0].focus();
    fireEvent.keyDown(distillationRadios[0], { key: 'ArrowRight' });
    await waitFor(() => {
      expect(distillationRadios[1].getAttribute('aria-checked')).toBe('true');
      expect(distillationRadios[1].tabIndex).toBe(0);
      expect(document.activeElement).toBe(distillationRadios[1]);
    });
  });
});
