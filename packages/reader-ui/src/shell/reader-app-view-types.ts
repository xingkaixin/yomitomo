import type React from 'react';
import type {
  Annotation,
  MessageSendShortcut,
  PublicAgent,
  ReaderChatState,
  ReaderQuestionContext,
  RelativeTimeParts,
  SelectionActionShortcuts,
  UserProfile,
} from '@yomitomo/shared';
import type { HighlightBox, TocItem } from '@yomitomo/core';
import type { AnnotationRailLayout } from '../annotations/annotation-rail-layout';
import type { buildTocAnnotationStats } from '../annotations/annotation-toc-stats';
import type { ReaderWindowSourceRect } from '../annotations/reader-annotation-types';
import type { HighlightChoiceAction, ReaderSettings } from '../reader-types';

export type SelectionAction = {
  x: number;
  y: number;
  anchor: Annotation['anchor'];
  adjustable?: boolean;
  draggingHandle?: SelectionAdjustmentHandle;
};

export type SelectionAdjustmentHandle = 'start' | 'end';

export type SelectionAdjustmentPointer = {
  handle: SelectionAdjustmentHandle;
  clientX: number;
  clientY: number;
};

export type PendingComposer = SelectionAction;

export type HighlightChoice = HighlightChoiceAction & {
  annotationIds: string[];
};

export type ReaderArticle = {
  title: string;
  byline?: string;
  excerpt?: string;
  content: string;
};

export type ReaderHeaderArticleMeta = {
  title: string;
  byline?: string;
  dateLabel?: string;
  hasCover?: boolean;
};

export type AnnotationNavigationDirection = 'previous' | 'next';

export type AnnotationNavigationRequest = {
  activeId: string | null;
  annotations: Annotation[];
};

export type AnnotationNavigationState = {
  currentIndex: number;
  previousId: string | null;
  nextId: string | null;
  totalCount: number;
};

export type ReaderSearchToolbarMatch = {
  id: string;
  start: number;
  end: number;
  preview: string;
};

export type ReaderSearchToolbarState = {
  activeMatchIndex: number;
  limited: boolean;
  matches: ReaderSearchToolbarMatch[];
  open: boolean;
  preparing?: boolean;
  query: string;
  showTrackMarkers?: boolean;
  textLength?: number;
  onClose: () => void;
  onNextMatch: () => void;
  onOpen: () => void;
  onPreviousMatch: () => void;
  onQueryChange: (query: string) => void;
  onSelectMatch?: (index: number) => void;
};

export type ReaderArticleModel = {
  content?: React.ReactNode;
  extracted: ReaderArticle;
  id: string;
};

export type ReaderSurfaceHandle = {
  getArticleElement: () => HTMLElement | null;
  getCanvasElement: () => HTMLDivElement | null;
  getRailElement: () => HTMLElement | null;
  getViewportElement: () => HTMLDivElement | null;
  requestSelectionCopy: () => void;
};

export type ReaderAnnotationModel = {
  activeId: string | null;
  railLayoutOverride?: AnnotationRailLayout;
  annotationTotals: { annotations: number; distillations: number };
  annotations: Annotation[];
  boxes: HighlightBox[];
  distillationAnimation?: {
    annotationId: string;
    transition: 'publish' | 'update' | 'unpublish';
    phase: 'morph-out' | 'morph-in' | 'update';
    overlayDistillation?: {
      content: string;
      publishedAt?: string;
      updatedAt?: string;
    };
    token: number;
  } | null;
  filteredAnnotations: Annotation[];
  newAnnotationIds?: ReadonlySet<string>;
  passageFlashBoxes?: HighlightBox[];
  searchBoxes?: HighlightBox[];
  showEmptyNotes?: boolean;
  temporaryBoxes: HighlightBox[];
};

export type ReaderAgentModel = {
  agents: PublicAgent[];
  pendingAnnotationAgents?: Record<string, PublicAgent[]>;
  // Authors of saved notes, including disabled agents; only used to resolve names and avatars.
  personaAgents?: PublicAgent[];
};

export type ReaderSelectionModel = {
  composer: PendingComposer | null;
  highlightChoice: HighlightChoice | null;
  selectionAction: SelectionAction | null;
};

export type ReaderChatModel = {
  draftContext?: ReaderQuestionContext;
  error?: string;
  errorCanRetry?: boolean;
  errorOpenSettings?: boolean;
  open: boolean;
  selectedAssistantId?: string;
  sending?: boolean;
  state?: ReaderChatState;
};

export type ReaderChatActivationSource = 'keyboard' | 'pointer';

export type ReaderSettingsModel = {
  messageSendShortcut: MessageSendShortcut;
  readerSettings: ReaderSettings;
  selectionActionShortcuts?: Partial<SelectionActionShortcuts>;
  settingsOpen: boolean;
  showSettings?: boolean;
  shortcutModifier: string;
};

export type ReaderTocModel = {
  activeIndex?: number | null;
  annotationStats: ReturnType<typeof buildTocAnnotationStats>;
  items: TocItem[];
  open: boolean;
};

// Scroll-driven readers publish progress through a source so only the toolbar re-renders.
export type ReaderProgressSource = {
  getSnapshot: () => number;
  subscribe: (listener: () => void) => () => void;
};

export type ReaderToolbarModel = {
  articleAction?: React.ReactNode;
  articleLeadingVisual?: React.ReactNode;
  controls?: React.ReactNode;
  headerMeta?: ReaderHeaderArticleMeta;
  readingProgress?: number | ReaderProgressSource;
  search?: ReaderSearchToolbarState;
};

export type ReaderUiLabels = {
  annotations: string;
  annotationCardTab: string;
  annotationNavigation: string;
  annotationProcessing: string;
  articleWidth: string;
  distillationColor: string;
  annotationLineColor: string;
  readerAppearance: string;
  readerPaper: string;
  adjustSelectionEnd: string;
  adjustSelectionStart: string;
  askSelection: string;
  findRelated: string;
  assistant: string;
  assistantAnswering: string;
  assistantParticipationSummary: (names: string[], processing: boolean) => string;
  assistantToolStep: (toolName: string) => string;
  backToLibrary: string;
  cancel: string;
  clearSearch: string;
  closeReader: string;
  closeHighlightChoice: string;
  closeSearch: string;
  closeSidebar: string;
  collapseReaderChat: string;
  copiedSelection: string;
  copySelection: string;
  currentSelection: string;
  deleteHighlight: string;
  deleteAnnotation: string;
  deleteAnnotationConfirmTitle: string;
  deleteAnnotationConfirmDescription: string;
  deleteAnnotationConfirmAction: string;
  dateLocale?: string;
  distillations: string;
  editThought: string;
  emptyNotesDescription: string;
  emptyNotesGestureLabel: string;
  emptyNotesTitle: string;
  enterDiscussion: string;
  fontSize: string;
  highlightActions: string;
  highlightChoice: string;
  highlightColor: string;
  me: string;
  nextHighlight: string;
  nextSearchResult: string;
  noAssistantParticipation: string;
  openDistillationActions: string;
  openHighlightActions: string;
  openReaderChat: string;
  previousHighlight: string;
  previousSearchResult: string;
  readerChat: string;
  readerChatAria: string;
  readerChatAssistantPicker: string;
  readerChatClearConfirmAction: string;
  readerChatClearConfirmDescription: string;
  readerChatClearConfirmTitle: string;
  readerChatClearQuote: string;
  readerChatClearSession: string;
  readerChatContent: string;
  readerChatContextSelection: string;
  readerChatCopyAnswer: string;
  readerChatEmpty: string;
  readerChatNewSession: string;
  readerChatOpenSettings: string;
  readerChatPlaceholder: string;
  readerChatRetry: string;
  readerChatSelectionPlaceholder: string;
  readerChatStop: string;
  readerChatSwitchSession: string;
  readerChatUntitledSession: string;
  readerControls: string;
  readingProgress: string;
  relativeTimeLabel?: (parts: RelativeTimeParts) => string;
  readerLibrary: string;
  recordThought: string;
  save: string;
  searchBody: string;
  searchBodyPlaceholder: string;
  searchPreparing: string;
  searchToolbar: string;
  send: string;
  sending: string;
  submitHighlight: string;
  submitThought: string;
  thoughtContent: string;
  thoughtPlaceholder: string;
  thoughtSummary: (count: number, processing: boolean) => string;
  toc: string;
  tocSummary: (annotations: number, distillations: number) => string;
  toggleToc: string;
};

export const defaultReaderUiLabels: ReaderUiLabels = {
  annotations: '划线',
  annotationCardTab: '批注',
  annotationNavigation: '划线快捷选择',
  annotationProcessing: '助手处理中',
  articleWidth: '文章宽度',
  distillationColor: '沉淀划线',
  annotationLineColor: '批注划线',
  readerAppearance: '阅读外观',
  readerPaper: '纸张',
  adjustSelectionEnd: '调整选区终点',
  adjustSelectionStart: '调整选区起点',
  askSelection: '问一下',
  findRelated: '查找关联',
  assistant: '助手',
  assistantAnswering: '正在回答...',
  assistantToolStep: (toolName) => toolName,
  assistantParticipationSummary: (names, processing) => {
    if (names.length === 0) return '暂无助手参与';
    const visibleNames = names.slice(0, 2).join('、');
    const suffix = names.length > 2 ? `等 ${names.length} 位助手` : '参与';
    return `${visibleNames}${suffix}${processing ? '，处理中' : ''}`;
  },
  backToLibrary: '阅读库',
  cancel: '取消',
  clearSearch: '清空搜索',
  closeReader: '关闭阅读器',
  closeHighlightChoice: '关闭划线选择',
  closeSearch: '关闭搜索',
  closeSidebar: '关闭侧栏',
  collapseReaderChat: '收起阅读问答',
  copiedSelection: '已复制',
  copySelection: '复制',
  currentSelection: '当前选区',
  deleteHighlight: '删除划线',
  deleteAnnotation: '删除',
  deleteAnnotationConfirmTitle: '删除这条划线？',
  deleteAnnotationConfirmDescription:
    '会删除这条划线，以及它的想法和评论。此操作无法从应用内恢复。',
  deleteAnnotationConfirmAction: '删除划线',
  distillations: '沉淀',
  editThought: '编辑想法',
  emptyNotesDescription: '在正文里选中文字，即可高亮、写想法或发起讨论。',
  emptyNotesGestureLabel: '在正文里选中文字后，生成一条保存在右侧的划线或想法',
  emptyNotesTitle: '划线、想法就留在这里',
  enterDiscussion: '进入讨论区',
  fontSize: '字号',
  highlightActions: '打开划线操作',
  highlightChoice: '选择划线',
  highlightColor: '划线颜色',
  me: '我',
  nextHighlight: '下一个划线',
  nextSearchResult: '下一个搜索结果',
  noAssistantParticipation: '暂无助手参与',
  openDistillationActions: '打开沉淀操作',
  openHighlightActions: '打开划线操作',
  openReaderChat: '打开阅读问答',
  previousHighlight: '上一个划线',
  previousSearchResult: '上一个搜索结果',
  readerChat: '阅读问答',
  readerChatAria: '阅读问答',
  readerChatAssistantPicker: '选择回答助手',
  readerChatClearConfirmAction: '清空会话',
  readerChatClearConfirmDescription: '会清空当前会话中的全部问答记录，无法恢复。',
  readerChatClearConfirmTitle: '清空当前会话？',
  readerChatClearQuote: '清除引用',
  readerChatClearSession: '清空当前会话',
  readerChatContent: '阅读问答内容',
  readerChatContextSelection: '当前选区',
  readerChatCopyAnswer: '复制回答',
  readerChatEmpty: '问一个和当前文章有关的问题',
  readerChatNewSession: '新建会话',
  readerChatOpenSettings: '前往模型设置',
  readerChatPlaceholder: '输入你的问题',
  readerChatRetry: '重试',
  readerChatSelectionPlaceholder: '围绕这段文字提问',
  readerChatStop: '停止生成',
  readerChatSwitchSession: '切换会话',
  readerChatUntitledSession: '新会话',
  readerControls: '阅读控制',
  readingProgress: '阅读进度',
  readerLibrary: '阅读库',
  recordThought: '记录想法',
  save: '保存',
  searchBody: '搜索正文',
  searchBodyPlaceholder: '搜索正文',
  searchPreparing: '准备中',
  searchToolbar: '正文搜索',
  send: '发送',
  sending: '发送中',
  submitHighlight: '划线',
  submitThought: '发布',
  thoughtContent: '想法内容',
  thoughtPlaceholder: '写下你的想法，留空则只划线…',
  thoughtSummary: (count, processing) => `${count} 条想法${processing ? '，助手处理中' : ''}`,
  toc: '目录',
  tocSummary: (annotations, distillations) => `${annotations} 划线，${distillations} 沉淀`,
  toggleToc: '切换目录',
};

export type ReaderShellOptions = {
  embedded?: boolean;
};

export type ReaderAnnotationActions = {
  onAnnotationLayoutChange?: () => void;
  onChangeAnnotationColor?: (annotationId: string, color: string) => void | Promise<void>;
  onClearActiveAnnotation: () => void;
  onCreateAnnotation: (note: string) => void | Promise<void>;
  onDeleteAnnotation: (annotationId: string) => void | Promise<void>;
  onEditComment?: (
    annotationId: string,
    commentId: string,
    content: string,
  ) => void | Promise<void>;
  onFocusAnnotation: (annotationId: string) => void;
  onHighlightClick: (
    annotationId: string,
    event: React.MouseEvent<HTMLButtonElement>,
    annotationIds: string[],
  ) => void;
  onNavigateAnnotation?: (annotationId: string, direction: AnnotationNavigationDirection) => void;
  onOpenAnnotationDiscussion?: (annotationId: string, sourceRect?: ReaderWindowSourceRect) => void;
  onResolveAnnotationNavigation?: (
    request: AnnotationNavigationRequest,
  ) => AnnotationNavigationState;
  onScrollToHighlight: (annotationId: string) => void;
};

export type ReaderSelectionActions = {
  onCancelComposer: () => void;
  onClearSelection: () => void;
  onCloseHighlightChoice: () => void;
  onCopySelection: (action: SelectionAction) => void | Promise<void>;
  onHighlightSelection?: (action: SelectionAction) => void | Promise<void>;
  onMouseUp: (event: React.MouseEvent<HTMLElement>) => void;
  onAskSelection?: (action: SelectionAction) => void;
  onFindRelated?: (anchor: Annotation['anchor']) => void;
  onSelectionHandleDrag?: (point: SelectionAdjustmentPointer) => void;
  onSelectionHandleDragEnd?: (point: SelectionAdjustmentPointer) => void;
  onSelectionHandleDragStart?: (point: SelectionAdjustmentPointer) => void;
  onOpenComposer: (action: SelectionAction) => void;
};

export type ReaderChatActions = {
  onClearDraftContext?: () => void;
  onClearSession?: () => void | Promise<void>;
  onClose: () => void;
  onNewSession?: () => void | Promise<void>;
  onOpen: () => void;
  onOpenReference?: (href: string) => boolean;
  onOpenSettings?: () => void;
  onRetry?: () => void | Promise<void>;
  onRevealContext?: (context: ReaderQuestionContext) => void | Promise<void>;
  onSelectAssistant?: (assistantId: string) => void;
  onSelectSession?: (sessionId: string) => void | Promise<void>;
  onStop?: () => void | Promise<void>;
  onSubmit: (content: string) => void | Promise<void>;
};

export type ReaderShellActions = {
  onClose: () => void;
  onCloseFloatingPanels: () => void;
  onCloseResponsivePanels: () => void;
  onToggleSettings: () => void;
  onUpdateReaderSettings: (settings: ReaderSettings) => void | Promise<void>;
};

export type ReaderTocActions = {
  onScrollToHeading: (item: TocItem) => void;
  onToggleToc: () => void;
};

export type ReaderAppViewActions = {
  annotation: ReaderAnnotationActions;
  chat?: ReaderChatActions;
  selection: ReaderSelectionActions;
  shell: ReaderShellActions;
  toc: ReaderTocActions;
};

export type ReaderAppViewProps = {
  actions: ReaderAppViewActions;
  agents: ReaderAgentModel;
  annotations: ReaderAnnotationModel;
  article: ReaderArticleModel;
  chat?: ReaderChatModel;
  labels?: ReaderUiLabels;
  options?: ReaderShellOptions;
  overlays?: React.ReactNode;
  ref?: React.Ref<ReaderSurfaceHandle>;
  viewportOverlay?: React.ReactNode;
  selection: ReaderSelectionModel;
  settings: ReaderSettingsModel;
  toc: ReaderTocModel;
  toolbar?: ReaderToolbarModel;
  userProfile: UserProfile;
};
