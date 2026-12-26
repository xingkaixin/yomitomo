import {
  ArrowDown01Icon,
  ArrowHorizontalIcon,
  ArrowLeft01Icon,
  ArrowUp01Icon,
  Cancel01Icon,
  CaseSensitiveIcon,
  Copy01Icon,
  HighlighterIcon,
  MessageAdd01Icon,
  PaintBoardIcon,
  Search01Icon,
} from '@hugeicons/core-free-icons';
import { HugeiconsIcon } from '@hugeicons/react';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  defaultReaderSettings,
  readerBackgroundOptions,
  readerBodyLineHeight,
  readerLineColorOptions,
} from '@yomitomo/reader-ui/reader-settings';
import { enResources } from '../renderer/src/i18n/locales/en';
import { jaResources } from '../renderer/src/i18n/locales/ja';
import { zhCNResources, type AppLocaleResource } from '../renderer/src/i18n/locales/zh-CN';
import { darkTheme, lightTheme, type AppTheme } from '../renderer/src/theme/app-theme';

function readerTheme({ reader, effect, font, surface, interactive }: AppTheme) {
  return {
    desk: effect.shellBackground,
    paper: reader.paper,
    accent: reader.accent,
    accentStrong: reader.accentStrong,
    panel: surface.card.top,
    shadow: surface.shadowColor,
    link: interactive.link,
    ink: reader.ink,
    muted: reader.muted,
    primary: reader.primary,
    edge: reader.line,
    selection: reader.selection,
    track: reader.toolbar.progressTrack,
    progress: reader.toolbar.progressFill,
    serif: font.readerSerif.replaceAll("'", ''),
    ui: font.ui.replaceAll("'", ''),
  };
}

function labels({ common, readerUi, theme }: AppLocaleResource['app']) {
  return {
    relativeTime: readerUi.relativeTime,
    cancel: common.cancel,
    saveFailed: common.saveFailed,
    library: readerUi.readerLibrary,
    copy: readerUi.copySelection,
    highlight: readerUi.submitHighlight,
    thought: readerUi.recordThought,
    post: readerUi.submitThought,
    placeholder: readerUi.thoughtPlaceholder,
    previous: readerUi.previousHighlight,
    next: readerUi.nextHighlight,
    fontSize: readerUi.fontSize,
    width: readerUi.articleWidth,
    paper: readerUi.readerPaper,
    search: readerUi.searchBody,
    closeSearch: readerUi.closeSearch,
    previousMatch: readerUi.previousSearchResult,
    nextMatch: readerUi.nextSearchResult,
    paperNames: readerBackgroundOptions.map(({ label }) => theme.readerPaperNames[label]),
    emptyTitle: readerUi.emptyNotesTitle,
    emptyDescription: readerUi.emptyNotesDescription,
    emptyGesture: readerUi.emptyNotesGestureLabel,
    adjustStart: readerUi.adjustSelectionStart,
    adjustEnd: readerUi.adjustSelectionEnd,
  };
}

function renderIcon(icon: typeof Copy01Icon, strokeWidth = 1.8) {
  return renderToStaticMarkup(createElement(HugeiconsIcon, { icon, size: 24, strokeWidth }));
}

export const nativeReaderResources = {
  icons: {
    back: renderIcon(ArrowLeft01Icon),
    previous: renderIcon(ArrowUp01Icon),
    next: renderIcon(ArrowDown01Icon),
    fontSize: renderIcon(CaseSensitiveIcon),
    width: renderIcon(ArrowHorizontalIcon),
    paper: renderIcon(PaintBoardIcon),
    search: renderIcon(Search01Icon),
    close: renderIcon(Cancel01Icon),
    copy: renderIcon(Copy01Icon, 2.2),
    highlight: renderIcon(HighlighterIcon, 2.2),
    thought: renderIcon(MessageAdd01Icon, 2.2),
  },
  defaults: defaultReaderSettings,
  lineHeight: Number(readerBodyLineHeight),
  line: readerLineColorOptions[0],
  papers: readerBackgroundOptions,
  light: readerTheme(lightTheme),
  dark: readerTheme(darkTheme),
  labels: {
    en: labels(enResources.app),
    ja: labels(jaResources.app),
    zh: labels(zhCNResources.app),
  },
};
