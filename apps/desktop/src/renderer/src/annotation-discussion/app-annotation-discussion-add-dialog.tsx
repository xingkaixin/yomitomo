import { HugeiconsIcon } from '@hugeicons/react';
import { Add01Icon, Cancel01Icon } from '@hugeicons/core-free-icons';
import { useCallback, useRef } from 'react';
import type { MessageSendShortcut, PublicAgent } from '@yomitomo/shared';
import { normalizeMessageSendShortcut } from '@yomitomo/shared';
import { findMentionedAgents } from '@yomitomo/core';
import { useTranslation } from 'react-i18next';
import { FloatingComposer } from '@yomitomo/reader-ui/floating-composer';
import {
  AgentAvatarStack,
  AvatarBadge,
  ReaderTooltipProvider,
  ReaderTooltip,
  ShortcutTooltipContent,
  SubmitShortcutTooltipContent,
} from '@yomitomo/reader-ui/reader-component-primitives';
import { getShortcutModifier } from '@yomitomo/reader-ui/reader-shortcuts';
import { useCompositionSubmit } from '@yomitomo/reader-ui/use-composition-submit';
import {
  AddThoughtAssistantRunPanel,
  type AddThoughtAgentRun,
} from './app-annotation-discussion-add-run';
import { useMentionAutocomplete } from './app-annotation-discussion-hooks';
import { Dialog, DialogContent, DialogOverlay, DialogPortal } from '../components/ui/dialog';

export function AddThoughtDialog({
  agents,
  caretIndex,
  celebrating,
  draft,
  messageSendShortcut,
  mode,
  onCancel,
  onCaretChange,
  onDraftChange,
  onModeChange,
  onRetry,
  onRetryAll,
  onSubmit,
  runningAgents,
  submitting,
}: {
  agents: PublicAgent[];
  caretIndex: number;
  celebrating: boolean;
  draft: string;
  messageSendShortcut?: MessageSendShortcut;
  mode: 'self' | 'assistant';
  onCancel: () => void;
  onCaretChange: (value: number) => void;
  onDraftChange: (value: string) => void;
  onModeChange: (value: 'self' | 'assistant') => void;
  onRetry: (agentId: string) => void;
  onRetryAll: () => void;
  onSubmit: () => void;
  runningAgents: AddThoughtAgentRun[];
  submitting: boolean;
}) {
  const { t } = useTranslation();
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const shortcutModifier = getShortcutModifier();
  const sendShortcut = normalizeMessageSendShortcut(messageSendShortcut);
  const mentionedAgents = findMentionedAgents(draft, agents);
  const canSubmit =
    Boolean(draft.trim()) && !submitting && (mode === 'self' || mentionedAgents.length > 0);
  const showingAssistantRun = mode === 'assistant' && runningAgents.length > 0;
  const runIsActive = runningAgents.some((run) => run.status === 'active');
  // The submission closes the dialog itself; closing early lets it close a reopened dialog.
  const canCancel = !submitting && (!showingAssistantRun || !runIsActive);
  const handleSubmitKeyDown = useCompositionSubmit({
    messageSendShortcut: sendShortcut,
    onCancel,
    onSubmit,
  });
  const {
    matchedAgents,
    selectedMentionIndex,
    updateCaret,
    selectMentionAgent,
    insertAgentMention,
    scrollMentionCandidateIntoView,
    handleMentionKeyDown,
    handleMentionKeyUp,
    handleMentionCaretSync,
  } = useMentionAutocomplete({
    agents,
    caretIndex,
    draft,
    insertionMode: 'caret',
    onCaretChange,
    onDraftChange,
    onUnhandledKeyDown: handleSubmitKeyDown,
    textareaRef,
  });

  // The marker renders after the composer and its key changes with the draft and mode, so this
  // runs after each change with the textarea ref already set.
  const draftMarkerRef = useCallback((element: HTMLSpanElement | null) => {
    if (element) resizeAddThoughtTextarea(textareaRef.current);
  }, []);

  return (
    <ReaderTooltipProvider>
      <Dialog
        open
        disablePointerDismissal
        onOpenChange={(nextOpen) => {
          if (!nextOpen && canCancel) onCancel();
        }}
      >
        <DialogPortal>
          <DialogOverlay className="annotation-discussion-modal-backdrop">
            <DialogContent
              className="annotation-discussion-add-modal"
              aria-labelledby="annotation-discussion-add-title"
            >
              <header>
                <HugeiconsIcon icon={Add01Icon} size={19} />
                <h2 id="annotation-discussion-add-title">{t('discussion.addThought.title')}</h2>
                <ReaderTooltip
                  content={<ShortcutTooltipContent keys={['Esc']} label={t('discussion.close')} />}
                >
                  <button
                    className="annotation-discussion-add-close"
                    type="button"
                    aria-label={t('discussion.addThought.close')}
                    disabled={!canCancel}
                    onClick={onCancel}
                  >
                    <HugeiconsIcon icon={Cancel01Icon} size={15} />
                  </button>
                </ReaderTooltip>
              </header>
              {showingAssistantRun ? (
                <AddThoughtAssistantRunPanel
                  celebrating={celebrating}
                  runs={runningAgents}
                  onClose={onCancel}
                  onRetry={onRetry}
                  onRetryAll={onRetryAll}
                />
              ) : (
                <FloatingComposer
                  ref={textareaRef}
                  className="annotation-discussion-add-editor"
                  accessory={
                    <div className="annotation-discussion-add-composer-accessory">
                      <div
                        className="annotation-discussion-add-mode"
                        role="tablist"
                        aria-label={t('discussion.addThought.mode')}
                      >
                        <button
                          type="button"
                          role="tab"
                          aria-selected={mode === 'self'}
                          className={mode === 'self' ? 'is-active' : ''}
                          onClick={() => onModeChange('self')}
                        >
                          {t('discussion.addThought.selfMode')}
                        </button>
                        <button
                          type="button"
                          role="tab"
                          aria-selected={mode === 'assistant'}
                          className={mode === 'assistant' ? 'is-active' : ''}
                          onClick={() => onModeChange('assistant')}
                        >
                          {t('discussion.addThought.assistantMode')}
                        </button>
                      </div>
                      {agents.length > 0 ? (
                        <div className="annotation-discussion-add-agents">
                          <AgentAvatarStack
                            agents={agents}
                            ariaLabel={t('discussion.addThought.insertMention')}
                            onAgentClick={insertAgentMention}
                          />
                        </div>
                      ) : null}
                    </div>
                  }
                  mentionMenu={
                    matchedAgents.length > 0 ? (
                      <div className="reader-agent-menu annotation-discussion-mention-menu annotation-discussion-add-mention-menu">
                        {matchedAgents.map((agent, index) => (
                          <button
                            className={index === selectedMentionIndex ? 'is-active' : ''}
                            key={agent.id}
                            ref={
                              index === selectedMentionIndex
                                ? scrollMentionCandidateIntoView
                                : undefined
                            }
                            type="button"
                            onMouseDown={(event) => event.preventDefault()}
                            onClick={() => selectMentionAgent(agent)}
                          >
                            <AvatarBadge
                              avatar={agent.avatar}
                              fallback={agent.nickname.slice(0, 1)}
                            />
                            <span>
                              <strong>{agent.nickname}</strong>
                              <em>@{agent.username}</em>
                            </span>
                          </button>
                        ))}
                      </div>
                    ) : null
                  }
                  mentionAgents={agents}
                  submitBusy={submitting}
                  submitBusyLabel={t('discussion.addThought.adding')}
                  submitDisabled={!canSubmit}
                  submitIcon={<HugeiconsIcon icon={Add01Icon} size={14} />}
                  submitLabel={t('discussion.addThought.add')}
                  submitTooltip={
                    <SubmitShortcutTooltipContent
                      label={t('discussion.addThought.add')}
                      shortcut={sendShortcut}
                      shortcutModifier={shortcutModifier}
                    />
                  }
                  textarea={{
                    'aria-label':
                      mode === 'self'
                        ? t('discussion.addThought.selfTextarea')
                        : t('discussion.addThought.assistantTextarea'),
                    value: draft,
                    placeholder:
                      mode === 'self'
                        ? t('discussion.addThought.selfPlaceholder')
                        : t('discussion.addThought.assistantPlaceholder'),
                    rows: 1,
                    disabled: submitting,
                    autoFocus: true,
                    onChange: (event) => {
                      onDraftChange(event.currentTarget.value);
                      updateCaret(event.currentTarget);
                      requestAnimationFrame(() => resizeAddThoughtTextarea(textareaRef.current));
                    },
                    onClick: handleMentionCaretSync,
                    onKeyDown: handleMentionKeyDown,
                    onKeyUp: handleMentionKeyUp,
                    onSelect: handleMentionCaretSync,
                  }}
                  onSubmit={onSubmit}
                />
              )}
              <span hidden key={`${mode}:${draft}`} ref={draftMarkerRef} />
            </DialogContent>
          </DialogOverlay>
        </DialogPortal>
      </Dialog>
    </ReaderTooltipProvider>
  );
}

function resizeAddThoughtTextarea(element: HTMLTextAreaElement | null) {
  if (!element) return;
  element.style.height = 'auto';
  const maxHeight = 320;
  const nextHeight = Math.min(element.scrollHeight, maxHeight);
  element.style.height = `${nextHeight}px`;
  element.style.overflowY = element.scrollHeight > maxHeight ? 'auto' : 'hidden';
}
