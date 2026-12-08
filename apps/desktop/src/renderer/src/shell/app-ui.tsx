import { HugeiconsIcon } from '@hugeicons/react';
import { ClipboardIcon, LinkSquare01Icon, Tick01Icon } from '@hugeicons/core-free-icons';
import React, { useReducer } from 'react';
import type { ArticleRecord } from '@yomitomo/shared';
import { articleExternalUrl } from './app-article-presentation';
import { isImageAvatar, isSvgAvatar } from './app-avatar';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { IconButton } from '../components/ui/icon-button';
import { useTranslation } from 'react-i18next';
import { getOptionalDesktopApi } from './app-desktop-api';

export function CopyIconButton({ label, value }: { label: string; value: string }) {
  const { t } = useTranslation();
  const [copied, dispatch] = useReducer(copyReducer, false);

  async function copy() {
    await navigator.clipboard.writeText(value);
    dispatch({ type: 'copied' });
    window.setTimeout(() => dispatch({ type: 'copiedNoticeExpired' }), 2000);
  }

  const tooltipLabel = copied ? t('common.copied') : label;
  return (
    <ReaderTooltip content={tooltipLabel}>
      <IconButton
        aria-label={tooltipLabel}
        className={copied ? 'copy-icon-button is-copied' : 'copy-icon-button'}
        onClick={copy}
      >
        {copied ? (
          <HugeiconsIcon icon={Tick01Icon} size={15} />
        ) : (
          <HugeiconsIcon icon={ClipboardIcon} size={14} />
        )}
      </IconButton>
    </ReaderTooltip>
  );
}

type CopyEvent = { type: 'copied' } | { type: 'copiedNoticeExpired' };

function copyReducer(_copied: boolean, event: CopyEvent) {
  return event.type === 'copied';
}

export function OpenArticleButton({
  article,
  iconOnly = false,
}: {
  article: ArticleRecord;
  iconOnly?: boolean;
}) {
  const { t } = useTranslation();
  const url = articleExternalUrl(article);

  async function open() {
    if (!url) return;
    const openUrl = getOptionalDesktopApi()?.app?.openUrl;
    if (!openUrl) {
      window.open(url, '_blank', 'noopener,noreferrer');
      return;
    }
    try {
      await openUrl(url);
      return;
    } catch {
      window.open(url, '_blank', 'noopener,noreferrer');
    }
  }

  const unavailableLabel = t('common.originalLinkUnavailable');
  if (iconOnly) {
    return (
      <ReaderTooltip content={url ? t('common.openOriginalLink') : unavailableLabel} side="bottom">
        <IconButton
          aria-label={t('common.openOriginalLink')}
          className="open-article-button is-icon-only"
          disabled={!url}
          onClick={open}
        >
          <HugeiconsIcon icon={LinkSquare01Icon} size={16} />
        </IconButton>
      </ReaderTooltip>
    );
  }

  return (
    <ReaderTooltip content={unavailableLabel} disabled={Boolean(url)} side="bottom">
      <button
        aria-label={t('common.openOriginalLink')}
        className="open-article-button"
        disabled={!url}
        type="button"
        onClick={open}
      >
        <HugeiconsIcon icon={LinkSquare01Icon} size={16} />
        <span>{t('common.openOriginalLink')}</span>
      </button>
    </ReaderTooltip>
  );
}

export function PanelHeader({
  icon,
  title,
  description,
  action,
}: {
  icon: React.ReactNode;
  title: string;
  description: string;
  action?: React.ReactNode;
}) {
  return (
    <header className="panel-header">
      <div className="flex min-w-0 items-center gap-3">
        <div className="grid size-11 shrink-0 place-items-center rounded-2xl bg-primary text-primary-foreground">
          {icon}
        </div>
        <div className="min-w-0">
          <h2>{title}</h2>
          <p>{description}</p>
        </div>
      </div>
      {action}
    </header>
  );
}

export function AvatarImage({
  value,
  fallback,
  className = 'size-10',
}: {
  value: string;
  fallback: string;
  className?: string;
}) {
  const image = isImageAvatar(value);
  const svg = isSvgAvatar(value);
  const classes = ['avatar-image', className, image ? 'is-image' : '', svg ? 'is-svg' : '']
    .filter(Boolean)
    .join(' ');

  return (
    <span className={classes}>
      {image ? <img alt="" src={value} /> : <span>{value || fallback}</span>}
    </span>
  );
}
