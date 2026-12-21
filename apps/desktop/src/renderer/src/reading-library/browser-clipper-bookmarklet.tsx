import { HugeiconsIcon } from '@hugeicons/react';
import { Bookmark02Icon, Copy01Icon, Tick01Icon } from '@hugeicons/core-free-icons';
import React, { useCallback, useReducer, useRef } from 'react';
import { useMountEffect } from '@yomitomo/reader-ui/use-mount-effect';
import { useTranslation } from 'react-i18next';
import { Button } from '../components/ui/button';

export const YOMITOMO_CLIPPER_BOOKMARKLET =
  "javascript:(()=>{window.location.href='yomitomo://import?url='+encodeURIComponent(window.location.href);})();";

export function BrowserClipperBookmarklet({ compact = false }: { compact?: boolean }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useReducer((_state: boolean, next: boolean) => next, false);
  const copyTimerRef = useRef<number | null>(null);

  const attachBookmarkletHref = useCallback((node: HTMLAnchorElement | null) => {
    if (!node) return;
    node.setAttribute('href', YOMITOMO_CLIPPER_BOOKMARKLET);
  }, []);

  useMountEffect(() => () => {
    if (copyTimerRef.current !== null) {
      window.clearTimeout(copyTimerRef.current);
    }
  });

  async function copyBookmarklet() {
    try {
      await navigator.clipboard.writeText(YOMITOMO_CLIPPER_BOOKMARKLET);
      setCopied(true);
      if (copyTimerRef.current !== null) window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = window.setTimeout(() => {
        copyTimerRef.current = null;
        setCopied(false);
      }, 2000);
    } catch {
      setCopied(false);
    }
  }

  return (
    <div
      className={compact ? 'browser-clipper-bookmarklet is-compact' : 'browser-clipper-bookmarklet'}
    >
      {compact ? (
        <div className="browser-clipper-bookmarklet-copy">
          <strong>{t('library.import.clipper.title')}</strong>
          <span>{t('library.import.clipper.description')}</span>
        </div>
      ) : null}
      <div className="browser-clipper-bookmarklet-actions">
        <a
          ref={attachBookmarkletHref}
          className="browser-clipper-bookmarklet-pill"
          draggable
          title={t('library.import.clipper.dragTooltip')}
          onClick={(event) => event.preventDefault()}
        >
          <HugeiconsIcon icon={Bookmark02Icon} size={14} />
          <span>{t('library.import.clipper.bookmarkLabel')}</span>
        </a>
        <Button size="sm" type="button" variant="secondary" onClick={() => void copyBookmarklet()}>
          <HugeiconsIcon icon={copied ? Tick01Icon : Copy01Icon} size={14} />
          {copied ? t('library.import.clipper.copied') : t('library.import.clipper.copy')}
        </Button>
      </div>
    </div>
  );
}
