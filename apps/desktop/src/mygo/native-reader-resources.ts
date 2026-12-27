import {
  AlertCircleIcon,
  Alert02Icon,
  CancelCircleIcon,
  CheckmarkCircle02Icon,
  ComputerIcon,
  BlocksIcon,
  Key02Icon,
  Settings01Icon,
  DatabaseIcon,
  GlobeIcon,
  Image01Icon,
  InternetAntenna01Icon,
  Sun03Icon,
  Moon02Icon,
  Globe02Icon,
  SmartPhone01Icon,
  BookOpen01Icon,
  Book02Icon,
  File01Icon,
  File02Icon,
  Pdf01Icon,
  TextIcon,
  Folder01Icon,
  FolderOpenIcon,
  HardDriveIcon,
  PinIcon,
  FilterIcon,
  CheckListIcon,
  QuoteUpIcon,
  ArrowReloadHorizontalIcon,
  ArrowExpand01Icon,
  Database02Icon,
  KeyboardIcon,
  InformationCircleIcon,
  UserIcon,
  AiBrain01Icon,
  ChartBarLineIcon,
  VolumeHighIcon,
  VolumeOffIcon,
  Link01Icon,
  LockKeyIcon,
  LockIcon,
  Upload01Icon,
  ClipboardTypeIcon,
  FloppyDiskIcon,
  SidebarLeft01Icon,
  PanelLeftOpenIcon,
  PanelLeftCloseIcon,
  PencilEdit01Icon,
  LanguageCircleIcon,
  ViewIcon,
  ViewOffIcon,
  Download01Icon,
  LinkSquare02Icon,
  BubbleChatIcon,
  MoreHorizontalIcon,
  BulbIcon,
  Delete02Icon,
  MessageQuestionIcon,
  GitPullRequestDraftIcon,
  TextAlignLeftIcon,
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
  SearchAddIcon,
} from '@hugeicons/core-free-icons';
import { HugeiconsIcon } from '@hugeicons/react';
import {
  agentPersonalities,
  providerPresets,
  resolveAgentPersonalityPresentation,
  type UiLanguage,
} from '@yomitomo/shared';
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

export { recordedSoundEffects } from '../renderer/src/sound/app-sound-effects';
import {
  bookCoverColors,
  darkTheme,
  lightTheme,
  themeToCssVariables,
  type AppTheme,
} from '../renderer/src/theme/app-theme';

function readerTheme(theme: AppTheme) {
  const { reader, effect, font, surface, interactive, dataColor, palette, action } = theme;
  const variables = themeToCssVariables(theme);
  return {
    desk: effect.shellBackground,
    background: `hsl(${palette.background})`,
    foreground: `hsl(${palette.foreground})`,
    mutedForeground: `hsl(${palette.mutedForeground})`,
    border: `hsl(${palette.border})`,
    bubbleMe: surface.bubbleMe,
    bubbleThem: surface.bubbleThem,
    card: surface.card,
    raised: surface.raised,
    distill: surface.distill,
    chart: [dataColor.chart3, dataColor.chart2, dataColor.chart1],
    halftonePaper: surface.halftone.paper,
    halftoneInk: surface.halftone.ink,
    surfaceTop: surface.panel.top,
    surfaceBottom: surface.panel.bottom,
    well: surface.well.top,
    wellBottom: surface.well.bottom,
    inkTop: surface.ink.top,
    field: surface.field.top,
    fieldBottom: surface.field.bottom,
    primaryAction: action.primary,
    stroke: surface.edge,
    faint: surface.edgeSoft,
    shelfTop: surface.shelf.top,
    shelfBottom: surface.shelf.bottom,
    crate: surface.crate,
    contrast: surface.ink.bottom,
    onContrast: surface.ink.foreground,
    scrim: effect.overlayScrim,
    danger: reader.danger,
    dangerSurface: variables['--app-danger-surface'],
    dangerLine: variables['--app-danger-line'],
    brandSurface: variables['--app-brand-surface'],
    warning: interactive.warningForeground,
    success: interactive.successForeground,
    error: action.danger.background,
    paper: reader.paper,
    codeBackground: reader.codeBackground,
    codeForeground: reader.codeForeground,
    accent: reader.accent,
    accentStrong: reader.accentStrong,
    panel: surface.card.top,
    shadow: surface.shadowColor,
    link: interactive.link,
    selected: interactive.selectedBackground,
    selectedBorder: interactive.selectedBorder,
    ink: reader.ink,
    muted: reader.muted,
    primary: reader.primary,
    edge: reader.line,
    selection: reader.selection,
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

function personas(locale: UiLanguage) {
  return agentPersonalities.map(({ id, kind }) => {
    const info = resolveAgentPersonalityPresentation(id, locale);
    return {
      id,
      kind,
      name: info?.name,
      username: info?.username,
      pinyin: info?.pinyin,
      role: info?.roleTitle,
      description: info?.description,
      introduction: info?.selfIntroduction || info?.introduction,
    };
  });
}

// Keep the same controls mounted when the OS switches appearance.
function systemColors(light: unknown, dark: unknown): unknown {
  if (light === dark) return light;
  if (Array.isArray(light) && Array.isArray(dark)) {
    return light.map((value, i) => systemColors(value, dark[i]));
  }
  if (light && dark && typeof light === 'object' && typeof dark === 'object') {
    return Object.fromEntries(
      Object.entries(light).map(([key, value]) => [
        key,
        systemColors(value, (dark as Record<string, unknown>)[key]),
      ]),
    );
  }
  return [light, dark];
}

const light = readerTheme(lightTheme);
const dark = readerTheme(darkTheme);

export const nativeReaderResources = {
  providers: providerPresets.map(({ id, name, type, baseUrl, modelName, modelNames, logo }) => ({
    presetId: id,
    name,
    type,
    baseUrl,
    modelName,
    modelNames,
    logo,
  })),
  personas: { 'zh-CN': personas('zh-CN'), en: personas('en'), ja: personas('ja') },
  words: {
    en: strings(enResources.app),
    zh: strings(zhCNResources.app),
    ja: strings(jaResources.app),
  },
  colors: readerLineColorOptions,
  symbols: {
    warning: renderIcon(AlertCircleIcon),
    noticeWarning: renderIcon(Alert02Icon),
    noticeError: renderIcon(CancelCircleIcon),
    noticeSuccess: renderIcon(CheckmarkCircle02Icon),
    system: renderIcon(ComputerIcon),
    light: renderIcon(Sun03Icon),
    dark: renderIcon(Moon02Icon),
    web: renderIcon(Globe02Icon),
    weread: renderIcon(SmartPhone01Icon),
    reading: renderIcon(BookOpen01Icon),
    ebook: renderIcon(Book02Icon),
    file: renderIcon(File02Icon),
    logFile: renderIcon(File01Icon),
    folderOpen: renderIcon(FolderOpenIcon),
    drive: renderIcon(HardDriveIcon),
    pdf: renderIcon(Pdf01Icon),
    text: renderIcon(TextIcon),
    collection: renderIcon(Folder01Icon),
    pin: renderIcon(PinIcon),
    filter: renderIcon(FilterIcon),
    select: renderIcon(CheckListIcon),
    quote: renderIcon(QuoteUpIcon),
    refresh: renderIcon(ArrowReloadHorizontalIcon),
    data: renderIcon(Database02Icon),
    keyboard: renderIcon(KeyboardIcon),
    about: renderIcon(InformationCircleIcon),
    profile: renderIcon(UserIcon),
    agents: renderIcon(AiBrain01Icon),
    stats: renderIcon(ChartBarLineIcon),
    volume: renderIcon(VolumeHighIcon),
    mute: renderIcon(VolumeOffIcon),
    link: renderIcon(Link01Icon),
    local: renderIcon(LockKeyIcon),
    lock: renderIcon(LockIcon),
    upload: renderIcon(Upload01Icon),
    paste: renderIcon(ClipboardTypeIcon),
    save: renderIcon(FloppyDiskIcon),
    toc: renderIcon(SidebarLeft01Icon),
    panelOpen: renderIcon(PanelLeftOpenIcon),
    panelClose: renderIcon(PanelLeftCloseIcon),
    zoom: renderIcon(SearchAddIcon, 1.5),
    expand: renderIcon(ArrowExpand01Icon),
    edit: renderIcon(PencilEdit01Icon, 1.5),
    translate: renderIcon(LanguageCircleIcon, 1.5),
    showTranslation: renderIcon(ViewIcon, 1.5),
    hideTranslation: renderIcon(ViewOffIcon, 1.5),
    export: renderIcon(Download01Icon, 1.5),
    external: renderIcon(LinkSquare02Icon),
    discussion: renderIcon(BubbleChatIcon),
    more: renderIcon(MoreHorizontalIcon),
    bulb: renderIcon(BulbIcon),
    remove: renderIcon(Delete02Icon),
    ask: renderIcon(MessageQuestionIcon),
    split: renderIcon(GitPullRequestDraftIcon),
    left: renderIcon(TextAlignLeftIcon),
    minimize: renderIcon(MinusSignIcon),
    add: renderIcon(Add01Icon),
    send: renderIcon(SentIcon),
    stop: renderIcon(StopIcon),
    settings: renderIcon(Settings02Icon),
    general: renderIcon(Settings01Icon, 1.5),
    modelKey: renderIcon(Key02Icon, 1.5),
    sources: renderIcon(BlocksIcon, 1.5),
    database: renderIcon(DatabaseIcon, 1.5),
    globe: renderIcon(GlobeIcon, 1.5),
    capture: renderIcon(Image01Icon, 1.5),
    telemetry: renderIcon(InternetAntenna01Icon, 1.5),
    help: renderIcon(InformationCircleIcon, 2.2),
    layers: renderIcon(Layers02Icon),
    tick: renderIcon(Tick01Icon),
    reply: renderIcon(ArrowRight01Icon),
    time: renderIcon(Clock01Icon),
  },
  icons: {
    back: renderIcon(ArrowLeft01Icon, 1.5),
    previous: renderIcon(ArrowUp01Icon, 1.5),
    next: renderIcon(ArrowDown01Icon, 1.5),
    fontSize: renderIcon(CaseSensitiveIcon, 1.5),
    width: renderIcon(ArrowHorizontalIcon, 1.5),
    paper: renderIcon(PaintBoardIcon, 1.5),
    search: renderIcon(Search01Icon, 1.5),
    close: renderIcon(Cancel01Icon, 1.5),
    copy: renderIcon(Copy01Icon, 2.2),
    highlight: renderIcon(HighlighterIcon, 2.2),
    thought: renderIcon(MessageAdd01Icon, 2.2),
  },
  defaults: defaultReaderSettings,
  lineHeight: Number(readerBodyLineHeight),
  line: readerLineColorOptions[0],
  papers: readerBackgroundOptions,
  books: {
    ...bookCoverColors,
    text: `hsl(${bookCoverColors.text})`,
    markdown: `hsl(${bookCoverColors.markdown})`,
  },
  light,
  dark,
  system: systemColors(light, dark),
  labels: {
    en: labels(enResources.app),
    ja: labels(jaResources.app),
    zh: labels(zhCNResources.app),
  },
};
