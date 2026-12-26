import {
  SidebarLeft01Icon,
  PencilEdit01Icon,
  LanguageCircleIcon,
  Download04Icon,
  LinkSquare02Icon,
  BubbleChatIcon,
  MoreHorizontalIcon,
  BulbIcon,
  Delete02Icon,
  MessageQuestionIcon,
  MinusSignIcon,
  Add01Icon,
  SentIcon,
  StopIcon,
  Settings02Icon,
  Layers02Icon,
  Tick01Icon,
  ArrowRight01Icon,
  Clock01Icon,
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

function strings(app: AppLocaleResource['app']) {
  const words: Record<string, string> = {};
  function visit(value: unknown, path: string) {
    if (typeof value === 'string') words[path] = value;
    else if (value && typeof value === 'object') {
      for (const [key, item] of Object.entries(value)) visit(item, path ? path + '.' + key : key);
    }
  }
  visit(app, '');
  return words;
}

export const nativeReaderResources = {
  words: {
    en: strings(enResources.app),
    zh: strings(zhCNResources.app),
    ja: strings(jaResources.app),
  },
  colors: readerLineColorOptions,
  symbols: {
    toc: renderIcon(SidebarLeft01Icon),
    edit: renderIcon(PencilEdit01Icon),
    translate: renderIcon(LanguageCircleIcon),
    export: renderIcon(Download04Icon),
    external: renderIcon(LinkSquare02Icon),
    discussion: renderIcon(BubbleChatIcon),
    more: renderIcon(MoreHorizontalIcon),
    bulb: renderIcon(BulbIcon),
    remove: renderIcon(Delete02Icon),
    ask: renderIcon(MessageQuestionIcon),
    minimize: renderIcon(MinusSignIcon),
    add: renderIcon(Add01Icon),
    send: renderIcon(SentIcon),
    stop: renderIcon(StopIcon),
    settings: renderIcon(Settings02Icon),
    layers: renderIcon(Layers02Icon),
    tick: renderIcon(Tick01Icon),
    reply: renderIcon(ArrowRight01Icon),
    time: renderIcon(Clock01Icon),
  },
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
