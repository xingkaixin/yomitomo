import { describe, expect, it, vi } from 'vitest';
import {
  createProtocolImportCoordinator,
  extractProtocolImportUrlFromArgv,
  parseYomitomoImportProtocolUrl,
} from './protocol-import';

describe('parseYomitomoImportProtocolUrl', () => {
  it('parses and normalizes valid http and https import URLs', () => {
    expect(
      parseYomitomoImportProtocolUrl(
        'yomitomo://import?url=https%3A%2F%2Fexample.com%2Farticles%2F1%3Fref%3Dclipper',
      ),
    ).toBe('https://example.com/articles/1?ref=clipper');

    expect(
      parseYomitomoImportProtocolUrl('yomitomo://import?url=http%3A%2F%2Fexample.org%2Fpage'),
    ).toBe('http://example.org/page');
  });

  it('rejects non-http(s) schemes and malformed protocol links', () => {
    expect(
      parseYomitomoImportProtocolUrl('yomitomo://import?url=javascript%3Aalert(1)'),
    ).toBeNull();
    expect(
      parseYomitomoImportProtocolUrl('yomitomo://import?url=file%3A%2F%2F%2Fetc%2Fpasswd'),
    ).toBeNull();
    expect(parseYomitomoImportProtocolUrl('yomitomo://other?url=https://example.com')).toBeNull();
    expect(parseYomitomoImportProtocolUrl('https://example.com/article')).toBeNull();
    expect(parseYomitomoImportProtocolUrl('yomitomo://import')).toBeNull();
  });
});

describe('extractProtocolImportUrlFromArgv', () => {
  it('finds a valid yomitomo://import link in process arguments', () => {
    expect(
      extractProtocolImportUrlFromArgv([
        'Yomitomo.exe',
        '--flag',
        'yomitomo://import?url=https%3A%2F%2Fexample.com%2Fwin-cold',
      ]),
    ).toBe('https://example.com/win-cold');
  });
});

describe('createProtocolImportCoordinator', () => {
  it('defers cold-launch links until startup finishes and then imports automatically', () => {
    let ready = false;
    const focusWindow = vi.fn();
    const onImportUrl = vi.fn();

    const coordinator = createProtocolImportCoordinator({
      isReady: () => ready,
      isLocked: () => false,
      focusWindow,
      onImportUrl,
    });

    expect(
      coordinator.handleProtocolUrl('yomitomo://import?url=https%3A%2F%2Fexample.com%2Fcold'),
    ).toBe(true);
    expect(onImportUrl).not.toHaveBeenCalled();
    expect(coordinator.getPendingUrls()).toEqual(['https://example.com/cold']);

    ready = true;
    coordinator.flushPending();

    expect(onImportUrl).toHaveBeenCalledExactlyOnceWith('https://example.com/cold');
    expect(coordinator.getPendingUrls()).toEqual([]);
  });

  it('holds incoming links while App Lock is active, focuses lock screen, and imports after unlock', () => {
    let locked = true;
    const focusWindow = vi.fn();
    const onImportUrl = vi.fn();

    const coordinator = createProtocolImportCoordinator({
      isReady: () => true,
      isLocked: () => locked,
      focusWindow,
      onImportUrl,
    });

    expect(
      coordinator.handleProtocolUrl('yomitomo://import?url=https%3A%2F%2Fexample.com%2Flocked'),
    ).toBe(true);
    expect(focusWindow).toHaveBeenCalledOnce();
    expect(onImportUrl).not.toHaveBeenCalled();

    coordinator.flushPending();
    expect(onImportUrl).not.toHaveBeenCalled();

    locked = false;
    coordinator.flushPending();
    expect(onImportUrl).toHaveBeenCalledExactlyOnceWith('https://example.com/locked');
  });
});
