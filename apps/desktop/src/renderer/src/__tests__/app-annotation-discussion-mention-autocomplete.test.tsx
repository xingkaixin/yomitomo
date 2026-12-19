// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PublicAgent, UserProfile } from '@yomitomo/shared';
import { AddThoughtDialog } from '../annotation-discussion/app-annotation-discussion-add-dialog';
import { DiscussionThreadView } from '../annotation-discussion/app-annotation-discussion-thread-view';
import type { DiscussionThread } from '../annotation-discussion/app-annotation-discussion-utils';
import { initializeAppI18n } from '../i18n/app-i18n';

const now = '2026-05-31T06:00:00.000Z';

const testAgents: PublicAgent[] = [
  {
    id: 'agent_1',
    kind: 'annotation',
    nickname: '周现',
    username: 'zhou',
    avatar: '',
    annotationColor: '#f4c95d',
    annotationDensity: 'medium',
    temperature: 0.5,
    enabled: true,
    personalityName: '周现',
  },
  {
    id: 'agent_2',
    kind: 'annotation',
    nickname: '林深',
    username: 'lin',
    avatar: '',
    annotationColor: '#6aa8ff',
    annotationDensity: 'medium',
    temperature: 0.5,
    enabled: true,
    personalityName: '林深',
  },
];

const testUserProfile: UserProfile = {
  id: 'user_1',
  nickname: '读者',
  username: 'reader',
  avatar: '',
  annotationColor: '#999999',
  updatedAt: now,
};

function testThread(): DiscussionThread {
  return {
    isPinned: false,
    pending: false,
    replies: [],
    replyCount: 0,
    root: {
      id: 'thought_1',
      author: { kind: 'user', userId: 'user_1', username: 'reader' },
      content: '一条值得继续讨论的想法',
      createdAt: now,
    },
    updatedAt: now,
  };
}

function AddThoughtHarness({
  initialDraft = '',
  initialCaret = initialDraft.length,
  onCancel = vi.fn(),
  onSubmit = vi.fn(),
}: {
  initialDraft?: string;
  initialCaret?: number;
  onCancel?: () => void;
  onSubmit?: () => void;
}) {
  const [draft, setDraft] = useState(initialDraft);
  const [caretIndex, setCaretIndex] = useState(initialCaret);

  return (
    <AddThoughtDialog
      agents={testAgents}
      caretIndex={caretIndex}
      celebrating={false}
      draft={draft}
      messageSendShortcut="enter"
      mode="self"
      runningAgents={[]}
      submitting={false}
      onCancel={onCancel}
      onCaretChange={setCaretIndex}
      onDraftChange={setDraft}
      onModeChange={vi.fn()}
      onRetry={vi.fn()}
      onRetryAll={vi.fn()}
      onSubmit={onSubmit}
    />
  );
}

function ThreadViewHarness({
  initialDraft = '',
  initialCaret = initialDraft.length,
  onSubmitReply = vi.fn(),
}: {
  initialDraft?: string;
  initialCaret?: number;
  onSubmitReply?: () => void;
}) {
  const [replyDraft, setReplyDraft] = useState(initialDraft);
  const [replyCaretIndex, setReplyCaretIndex] = useState(initialCaret);

  return (
    <DiscussionThreadView
      annotationAgents={testAgents}
      articleId="article_1"
      deletingCommentId={null}
      layoutMode="left"
      messageSendShortcut="enter"
      personaAgents={testAgents}
      replyCaretIndex={replyCaretIndex}
      replyDraft={replyDraft}
      sendFailures={[]}
      sendingReply={false}
      thread={testThread()}
      userProfile={testUserProfile}
      onDelete={vi.fn()}
      onEdit={vi.fn()}
      onReplyCaretChange={setReplyCaretIndex}
      onReplyDraftChange={setReplyDraft}
      onSubmitReply={onSubmitReply}
    />
  );
}

beforeEach(() => {
  initializeAppI18n('zh-CN');
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function mockAnimationFrames() {
  const callbacks: FrameRequestCallback[] = [];
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((callback) => {
    callbacks.push(callback);
    return callbacks.length;
  });
  return () => {
    while (callbacks.length > 0) {
      const callback = callbacks.shift();
      callback?.(0);
    }
  };
}

describe('discussion composer mention autocomplete', () => {
  it('cycles and inserts mentions with keyboard navigation while respecting IME composition in AddThoughtDialog', () => {
    const onSubmit = vi.fn();
    const onCancel = vi.fn();
    const flushFrames = mockAnimationFrames();

    render(<AddThoughtHarness initialDraft="请问 @" onCancel={onCancel} onSubmit={onSubmit} />);

    const textarea = screen.getByRole<HTMLTextAreaElement>('textbox');
    textarea.setSelectionRange(textarea.value.length, textarea.value.length);
    expect(screen.getByText('@zhou')).not.toBeNull();
    expect(screen.getByText('@lin')).not.toBeNull();

    // IME composing Enter must neither pick a mention nor submit the composer.
    const composingEnter = new KeyboardEvent('keydown', {
      bubbles: true,
      cancelable: true,
      key: 'Enter',
      isComposing: true,
    });
    textarea.dispatchEvent(composingEnter);
    expect(textarea.value).toBe('请问 @');
    expect(onSubmit).not.toHaveBeenCalled();

    // ArrowDown moves highlight to the second candidate (@lin); Tab inserts it and moves caret.
    fireEvent.keyDown(textarea, { key: 'ArrowDown' });
    fireEvent.keyDown(textarea, { key: 'Tab' });
    flushFrames();
    expect(textarea.value).toBe('请问 @lin ');
    expect(textarea.selectionStart).toBe('请问 @lin '.length);
    expect(textarea.selectionEnd).toBe('请问 @lin '.length);

    // With no active mention menu, Enter forwards to useCompositionSubmit -> onSubmit.
    fireEvent.keyDown(textarea, { key: 'Enter' });
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });

  it('inserts mentions at caret without replacing selected text in AddThoughtDialog', () => {
    const flushFrames = mockAnimationFrames();

    render(<AddThoughtHarness initialDraft="你好世界" initialCaret={2} />);

    const textarea = screen.getByRole<HTMLTextAreaElement>('textbox');
    textarea.setSelectionRange(2, 4);

    fireEvent.click(screen.getByRole('button', { name: '@周现' }));
    flushFrames();
    expect(textarea.value).toBe('你好 @zhou 世界');
    expect(textarea.selectionStart).toBe('你好 @zhou '.length);
  });

  it('cycles mentions with ArrowUp/Enter and replaces the selected range in DiscussionThreadView', () => {
    const onSubmitReply = vi.fn();
    const flushFrames = mockAnimationFrames();

    render(<ThreadViewHarness initialDraft="聊聊 @" onSubmitReply={onSubmitReply} />);

    const textarea = screen.getByRole<HTMLTextAreaElement>('textbox');
    textarea.setSelectionRange(textarea.value.length, textarea.value.length);

    // ArrowUp wraps from index 0 to the last candidate (@lin); non-composing Enter inserts it.
    fireEvent.keyDown(textarea, { key: 'ArrowUp' });
    fireEvent.keyDown(textarea, { key: 'Enter' });
    flushFrames();
    expect(textarea.value).toBe('聊聊 @lin ');
    expect(textarea.selectionStart).toBe('聊聊 @lin '.length);
    expect(onSubmitReply).not.toHaveBeenCalled();

    // Selecting "聊聊" and clicking @周现 replaces the selection via insertMentionAtSelection.
    textarea.setSelectionRange(0, 2);
    fireEvent.click(screen.getByRole('button', { name: '@周现' }));
    flushFrames();
    expect(textarea.value).toBe('@zhou @lin ');
    expect(textarea.selectionStart).toBe('@zhou '.length);

    // With no active mention menu, Enter forwards to useCompositionSubmit -> onSubmitReply.
    fireEvent.keyDown(textarea, { key: 'Enter' });
    expect(onSubmitReply).toHaveBeenCalledTimes(1);
  });
});
