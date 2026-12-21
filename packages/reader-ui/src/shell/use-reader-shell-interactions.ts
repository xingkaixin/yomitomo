import React from 'react';
import { useStableCallback } from '../hooks/use-stable-callback';
import type { SelectionActionShortcuts } from '@yomitomo/shared';
import type {
  HighlightChoice,
  PendingComposer,
  ReaderChatActivationSource,
  SelectionAction,
} from './reader-app-view-types';
import { useHotkey, useHotkeys, type UseHotkeyDefinition } from '@tanstack/react-hotkeys';
import { selectionActionHotkeys } from '../reader-shortcuts';

const activeAnnotationPreserveSelector = [
  'button',
  'textarea',
  'input',
  'select',
  'a',
  '[contenteditable="true"]',
  '[role="button"]',
  '[role="link"]',
  '[data-reader-floating-panel]',
  '[data-reader-popover-anchor]',
  '.reader-floating-toolbar',
  '.reader-toolbar',
  '.reader-toc',
  '.reader-note',
  '.reader-highlight',
  '.reader-selection-menu',
  '.reader-selection-handle',
  '.reader-composer',
  '.reader-highlight-choice-menu',
].join(',');

export type UseReaderShellInteractionsOptions = {
  activeId: string | null;
  composer: PendingComposer | null;
  highlightChoice: HighlightChoice | null;
  selectionAction: SelectionAction | null;
  selectionActionShortcuts?: Partial<SelectionActionShortcuts>;
  settingsOpen: boolean;
  visibleAnnotationIds: Set<string>;
  onCancelComposer: () => void;
  onClearActiveAnnotation: () => void;
  onClearSelection: () => void;
  onCloseFloatingPanels: () => void;
  onCloseHighlightChoice: () => void;
  onCloseReaderChat?: (source: ReaderChatActivationSource) => void;
  onAskSelection?: (action: SelectionAction, source: ReaderChatActivationSource) => void;
  onCopySelection: (action: SelectionAction) => void | Promise<void>;
  onOpenReaderChat?: (source: ReaderChatActivationSource) => void;
  onOpenComposer: (action: SelectionAction) => void;
  onOpenSearch?: () => void;
  onToggleSettings: () => void;
  readerChatOpen?: boolean;
  shouldPreserveActiveAnnotationOnPointerDown?: (
    event: React.PointerEvent<HTMLDivElement>,
  ) => boolean;
};

export type ReaderShellInteractions = {
  /** Clears the active annotation when filters hide it; call it after commits that change either input. */
  clearHiddenActiveAnnotation: () => void;
  handleReaderPointerDownCapture: (event: React.PointerEvent<HTMLDivElement>) => void;
  toggleSettings: () => void;
};

export function useReaderShellInteractions({
  activeId,
  composer,
  highlightChoice,
  selectionAction,
  selectionActionShortcuts,
  settingsOpen,
  visibleAnnotationIds,
  onCancelComposer,
  onClearActiveAnnotation,
  onClearSelection,
  onCloseFloatingPanels,
  onCloseHighlightChoice,
  onCloseReaderChat,
  onAskSelection,
  onCopySelection,
  onOpenReaderChat,
  onOpenComposer,
  onOpenSearch,
  onToggleSettings,
  readerChatOpen = false,
  shouldPreserveActiveAnnotationOnPointerDown,
}: UseReaderShellInteractionsOptions): ReaderShellInteractions {
  const clearActiveAnnotation = useStableCallback(() => {
    onCloseHighlightChoice();
    onClearActiveAnnotation();
  });

  const clearHiddenActiveAnnotation = React.useCallback(() => {
    if (!activeId || visibleAnnotationIds.has(activeId)) return;
    clearActiveAnnotation();
  }, [activeId, visibleAnnotationIds]);

  useHotkey(
    'Mod+F',
    () => {
      onOpenSearch?.();
    },
    {
      enabled: Boolean(onOpenSearch),
      ignoreDefaultPrevented: true,
    },
  );

  const selectionHotkeys = selectionActionHotkeys(selectionActionShortcuts);
  const singleKeyHotkeys: UseHotkeyDefinition[] = [];
  if (selectionAction && !composer) {
    if (selectionHotkeys.copy) {
      singleKeyHotkeys.push({
        hotkey: selectionHotkeys.copy,
        callback: (event) => {
          if (event.repeat) return;
          void onCopySelection(selectionAction);
        },
      });
    }
    if (selectionHotkeys.annotate) {
      singleKeyHotkeys.push({
        hotkey: selectionHotkeys.annotate,
        callback: (event) => {
          if (event.repeat) return;
          onOpenComposer(selectionAction);
        },
      });
    }
    if (onAskSelection && selectionHotkeys.ask) {
      singleKeyHotkeys.push({
        hotkey: selectionHotkeys.ask,
        callback: (event: KeyboardEvent) => {
          if (event.repeat) return;
          onAskSelection(selectionAction, 'keyboard');
        },
      });
    }
  } else if (
    onOpenReaderChat &&
    onCloseReaderChat &&
    !selectionAction &&
    !composer &&
    selectionHotkeys.readerChat
  ) {
    singleKeyHotkeys.push({
      hotkey: selectionHotkeys.readerChat,
      callback: (event) => {
        if (event.repeat) return;
        if (readerChatOpen) {
          onCloseReaderChat('keyboard');
          return;
        }
        onOpenReaderChat('keyboard');
      },
    });
  }

  useHotkeys(singleKeyHotkeys, {
    ignoreDefaultPrevented: true,
    ignoreInputs: true,
  });

  const toggleSettings = React.useCallback(() => {
    onToggleSettings();
  }, [onToggleSettings]);

  const handleReaderPointerDownCapture = React.useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      if (!(event.target instanceof Element)) return;
      const target = event.target;

      if (settingsOpen) {
        if (!target.closest('[data-reader-floating-panel],[data-reader-popover-anchor]')) {
          onCloseFloatingPanels();
        }
      }

      if (composer && !target.closest('.reader-composer')) {
        onCancelComposer();
      }

      if (highlightChoice && !target.closest('.reader-highlight-choice-menu,.reader-highlight')) {
        onCloseHighlightChoice();
      }

      if (selectionAction && !target.closest('.reader-selection-menu,.reader-selection-handle')) {
        onClearSelection();
      }

      if (!activeId) return;
      if (target.closest(activeAnnotationPreserveSelector)) return;
      if (shouldPreserveActiveAnnotationOnPointerDown?.(event)) return;

      onCloseHighlightChoice();
      onClearActiveAnnotation();
    },
    [
      activeId,
      composer,
      highlightChoice,
      onCancelComposer,
      onClearActiveAnnotation,
      onClearSelection,
      onCloseFloatingPanels,
      onCloseHighlightChoice,
      settingsOpen,
      shouldPreserveActiveAnnotationOnPointerDown,
      selectionAction,
    ],
  );

  return {
    clearHiddenActiveAnnotation,
    handleReaderPointerDownCapture,
    toggleSettings,
  };
}
