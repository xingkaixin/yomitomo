import {
  useCallback,
  useReducer,
  type KeyboardEvent,
  type RefObject,
  type SyntheticEvent,
} from 'react';
import { getMentionQuery } from '@yomitomo/core';
import {
  matchesAgentMentionQuery,
  mentionDraftWithAgent,
} from '@yomitomo/reader-ui/reader-mention-utils';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import type { PublicAgent } from '@yomitomo/shared';
import { insertMentionAtCaret, insertMentionAtSelection } from './app-annotation-discussion-utils';

/** Returns a ref callback that reports whether the element is at most `threshold` wide. */
export function useElementWidthBelowRef(threshold: number, onChange: (isBelow: boolean) => void) {
  const reportWidth = useStableCallback((width: number) => {
    if (width > 0) onChange(width <= threshold);
  });

  return useCallback((element: HTMLElement | null) => {
    if (!element) return;

    if (typeof ResizeObserver !== 'undefined') {
      const observer = new ResizeObserver((entries) => {
        const entry = entries[0];
        if (!entry) return;
        reportWidth(entry.contentRect.width);
      });
      observer.observe(element);
      reportWidth(element.getBoundingClientRect().width);
      return () => observer.disconnect();
    }

    const handleResize = () => reportWidth(element.getBoundingClientRect().width);
    handleResize();
    window.addEventListener('resize', handleResize);
    return () => window.removeEventListener('resize', handleResize);
  }, []);
}

type MentionInsertionMode = 'caret' | 'selection';

type UseMentionAutocompleteOptions = {
  agents: PublicAgent[];
  caretIndex: number;
  draft: string;
  insertionMode: MentionInsertionMode;
  onCaretChange: (value: number) => void;
  onDraftChange: (value: string) => void;
  onUnhandledKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void;
  textareaRef: RefObject<HTMLTextAreaElement | null>;
};

export function useMentionAutocomplete({
  agents,
  caretIndex,
  draft,
  insertionMode,
  onCaretChange,
  onDraftChange,
  onUnhandledKeyDown,
  textareaRef,
}: UseMentionAutocompleteOptions) {
  const [mentionHighlight, dispatchMentionHighlight] = useReducer(mentionHighlightReducer, {
    index: 0,
    query: null,
  });
  const mentionQuery = getMentionQuery(draft, caretIndex);
  const matchedAgents =
    mentionQuery === null
      ? []
      : agents.filter((agent) => matchesAgentMentionQuery(agent, mentionQuery.query));
  const selectedMentionIndex =
    mentionHighlight.query === (mentionQuery?.query ?? null) &&
    mentionHighlight.index < matchedAgents.length
      ? mentionHighlight.index
      : 0;

  function updateCaret(element: HTMLTextAreaElement) {
    onCaretChange(element.selectionStart);
    const query = getMentionQuery(element.value, element.selectionStart)?.query ?? null;
    dispatchMentionHighlight({ type: 'caretMoved', query });
  }

  function highlightMention(index: number) {
    dispatchMentionHighlight({
      type: 'mentionHighlighted',
      index,
      query: mentionQuery?.query ?? null,
    });
  }

  function applyMentionDraft(next: { content: string; caretIndex: number }) {
    onDraftChange(next.content);
    onCaretChange(next.caretIndex);
    requestAnimationFrame(() => {
      textareaRef.current?.focus();
      textareaRef.current?.setSelectionRange(next.caretIndex, next.caretIndex);
    });
  }

  function selectMentionAgent(agent: PublicAgent) {
    applyMentionDraft(mentionDraftWithAgent(draft, agent.username, mentionQuery));
  }

  function insertAgentMention(agent: PublicAgent) {
    if (insertionMode === 'selection') {
      const element = textareaRef.current;
      const selectionStart = element?.selectionStart ?? caretIndex;
      const selectionEnd = element?.selectionEnd ?? selectionStart;
      applyMentionDraft(
        insertMentionAtSelection(draft, agent.username, selectionStart, selectionEnd, mentionQuery),
      );
      return;
    }

    applyMentionDraft(insertMentionAtCaret(draft, agent.username, caretIndex, mentionQuery));
  }

  function handleMentionKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (matchedAgents.length > 0 && event.key === 'ArrowDown') {
      event.preventDefault();
      highlightMention((selectedMentionIndex + 1) % matchedAgents.length);
      return;
    }
    if (matchedAgents.length > 0 && event.key === 'ArrowUp') {
      event.preventDefault();
      highlightMention((selectedMentionIndex - 1 + matchedAgents.length) % matchedAgents.length);
      return;
    }
    if (
      matchedAgents.length > 0 &&
      (event.key === 'Tab' ||
        (event.key === 'Enter' &&
          !event.metaKey &&
          !event.ctrlKey &&
          !event.altKey &&
          !event.shiftKey &&
          !event.nativeEvent.isComposing))
    ) {
      event.preventDefault();
      const agent = matchedAgents[selectedMentionIndex] || matchedAgents[0];
      if (agent) selectMentionAgent(agent);
      return;
    }
    onUnhandledKeyDown(event);
  }

  function handleMentionKeyUp(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === 'Tab' || event.key === 'ArrowDown' || event.key === 'ArrowUp') return;
    updateCaret(event.currentTarget);
  }

  function handleMentionCaretSync(event: SyntheticEvent<HTMLTextAreaElement>) {
    updateCaret(event.currentTarget);
  }

  return {
    mentionQuery,
    matchedAgents,
    selectedMentionIndex,
    updateCaret,
    highlightMention,
    selectMentionAgent,
    insertAgentMention,
    scrollMentionCandidateIntoView,
    handleMentionKeyDown,
    handleMentionKeyUp,
    handleMentionCaretSync,
  };
}

type MentionHighlight = { index: number; query: string | null };

type MentionHighlightEvent =
  | { type: 'caretMoved'; query: string | null }
  | { type: 'mentionHighlighted'; index: number; query: string | null };

function mentionHighlightReducer(
  state: MentionHighlight,
  event: MentionHighlightEvent,
): MentionHighlight {
  switch (event.type) {
    case 'caretMoved':
      return state.query === event.query ? state : { index: 0, query: event.query };
    case 'mentionHighlighted':
      return { index: event.index, query: event.query };
  }
}

function scrollMentionCandidateIntoView(element: HTMLButtonElement | null) {
  element?.scrollIntoView?.({ block: 'nearest' });
}
