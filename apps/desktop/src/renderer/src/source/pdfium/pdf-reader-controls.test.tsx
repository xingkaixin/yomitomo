// @vitest-environment jsdom

import React from 'react';
import { HotkeysProvider } from '@tanstack/react-hotkeys';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  computePdfFitPageZoom,
  computePdfFitWidthZoom,
  stepPdfZoom,
} from './pdfium-annotation-layout';
import { usePdfZoomShortcuts } from './pdf-reader-controls';

afterEach(() => {
  cleanup();
});

function PdfZoomHarness({
  enabled = true,
  onZoomIn,
  onZoomOut,
  onZoomReset,
}: {
  enabled?: boolean;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onZoomReset: () => void;
}) {
  usePdfZoomShortcuts({ enabled, onZoomIn, onZoomOut, onZoomReset });
  return <input aria-label="search" />;
}

describe('PDF zoom calculations', () => {
  it('computes fit-width zoom with horizontal padding and bounds clamping', () => {
    expect(computePdfFitWidthZoom({ viewportWidth: 848, baseWidth: 800 })).toBe(1);
    expect(computePdfFitWidthZoom({ viewportWidth: 1248, baseWidth: 600 })).toBe(2);
    expect(computePdfFitWidthZoom({ viewportWidth: 3000, baseWidth: 600 })).toBe(2);
    expect(computePdfFitWidthZoom({ viewportWidth: 248, baseWidth: 800 })).toBe(0.5);
    expect(computePdfFitWidthZoom({ viewportWidth: 0, baseWidth: 800 })).toBeNull();
  });

  it('computes fit-page zoom constrained by the tighter viewport dimension', () => {
    expect(
      computePdfFitPageZoom({
        viewportWidth: 1048,
        viewportHeight: 832,
        baseWidth: 500,
        baseHeight: 800,
      }),
    ).toBe(1);
    expect(
      computePdfFitPageZoom({
        viewportWidth: 648,
        viewportHeight: 1232,
        baseWidth: 600,
        baseHeight: 800,
      }),
    ).toBe(1);
    expect(
      computePdfFitPageZoom({
        viewportWidth: 1000,
        viewportHeight: 0,
        baseWidth: 600,
        baseHeight: 800,
      }),
    ).toBeNull();
  });

  it('steps PDF zoom in and out within [0.5, 2.0]', () => {
    expect(stepPdfZoom(1, 'in')).toBe(1.1);
    expect(stepPdfZoom(1, 'out')).toBe(0.9);
    expect(stepPdfZoom(2, 'in')).toBe(2);
    expect(stepPdfZoom(0.5, 'out')).toBe(0.5);
  });
});

describe('usePdfZoomShortcuts', () => {
  it('maps Mod +, -, 0 to PDF zoom actions and ignores focused inputs', () => {
    const onZoomIn = vi.fn();
    const onZoomOut = vi.fn();
    const onZoomReset = vi.fn();

    render(
      <HotkeysProvider defaultOptions={{ platform: 'mac' }}>
        <PdfZoomHarness onZoomIn={onZoomIn} onZoomOut={onZoomOut} onZoomReset={onZoomReset} />
      </HotkeysProvider>,
    );

    fireEvent.keyDown(document, { key: '=', metaKey: true });
    fireEvent.keyDown(document, { key: '+', metaKey: true, shiftKey: true });
    fireEvent.keyDown(document, { key: '-', metaKey: true });
    fireEvent.keyDown(document, { key: '0', metaKey: true });
    fireEvent.keyDown(document, { key: '=', metaKey: false });
    fireEvent.keyDown(document, { key: '=', metaKey: true, altKey: true });

    expect(onZoomIn).toHaveBeenCalledTimes(2);
    expect(onZoomOut).toHaveBeenCalledTimes(1);
    expect(onZoomReset).toHaveBeenCalledTimes(1);

    const input = screen.getByLabelText('search');
    input.focus();
    fireEvent.keyDown(input, { key: '=', metaKey: true });
    expect(onZoomIn).toHaveBeenCalledTimes(2);
  });
});
