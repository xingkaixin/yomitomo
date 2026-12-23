import { HugeiconsIcon } from '@hugeicons/react';
import {
  Cancel01Icon,
  MessageQuestionIcon,
  RotateLeft01Icon,
  ViewIcon,
} from '@hugeicons/core-free-icons';
import { useMemo, useRef } from 'react';
import {
  ConversationTurnRail,
  type ConversationTurnMarker,
} from '@yomitomo/reader-ui/scroll-enhancements';
import type {
  AnnotationDistillationProposal,
  AnnotationDistillationReviewItem,
  AnnotationDistillationReviewSession,
  PublicAgent,
  UserProfile,
} from '@yomitomo/shared';
import i18next from 'i18next';
import { useTranslation } from 'react-i18next';
import { renderSafeMarkdown } from '@yomitomo/core/safe-markdown';
import { formatAbsoluteTime, formatRelativeTime } from './app-annotation-discussion-utils';
import { AvatarBadge, ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { AssistantRuntimeProgressList } from '../shell/app-assistant-runtime-progress';
import { AssistantReferenceText } from '../shell/app-assistant-references';
import {
  pendingReviewProposals,
  reviewTimelineMessages,
  type ReviewTimelineItem,
} from './app-annotation-sedimentation-state';

export function SedimentationReviewTimeline({
  agents,
  onProposalAnchorEnter,
  onProposalAnchorLeave,
  onProposalIgnore,
  onProposalPreview,
  onProposalRestore,
  pendingProposalIds,
  sessions,
  userProfile,
}: {
  agents: PublicAgent[];
  onProposalAnchorEnter: (proposal: AnnotationDistillationProposal) => void;
  onProposalAnchorLeave: () => void;
  onProposalPreview: (
    messageId: string,
    proposals: AnnotationDistillationProposal[],
    proposalId?: string,
  ) => void | Promise<void>;
  onProposalIgnore: (messageId: string, proposalId: string) => void | Promise<void>;
  onProposalRestore: (messageId: string, proposalId: string) => void | Promise<void>;
  pendingProposalIds: string[];
  sessions: AnnotationDistillationReviewSession[];
  userProfile: UserProfile;
}) {
  const { t } = useTranslation();
  const listRef = useRef<HTMLElement | null>(null);
  const messages = reviewTimelineMessages(sessions, agents);
  const reviewTurns = useMemo<ConversationTurnMarker[]>(() => {
    const turns: ConversationTurnMarker[] = [];
    for (let index = 0; index < messages.length; index += 1) {
      const entry = messages[index];
      if (!entry || entry.message.author.kind !== 'user') continue;
      const nextReply =
        messages[index + 1]?.message.author.kind !== 'user'
          ? messages[index + 1]?.message
          : undefined;
      const proposalCount = nextReply?.proposals?.length ?? 0;
      turns.push({
        id: entry.key,
        question: entry.message.content.replace(/\s+/g, ' ').trim().slice(0, 100),
        answerSnippet: nextReply?.content.replace(/\s+/g, ' ').trim().slice(0, 90),
        badge: proposalCount > 0 ? `${t('sedimentation.proposals')} · ${proposalCount}` : undefined,
      });
    }
    return turns;
  }, [messages]);
  const scrollSignal = messages
    .map(
      (item) =>
        `${item.key}:${item.message.content.length}:${item.message.items?.length || 0}:${
          item.message.proposals?.length || 0
        }`,
    )
    .join('|');

  if (sessions.length === 0) {
    return (
      <section className="annotation-sedimentation-review-empty">
        <HugeiconsIcon icon={MessageQuestionIcon} size={22} />
        <strong>{t('sedimentation.noReviewTitle')}</strong>
        <p>{t('sedimentation.noReviewDescription')}</p>
      </section>
    );
  }

  return (
    <div className="ym-turn-rail-host">
      <section
        ref={listRef}
        className={[
          'annotation-sedimentation-review-list',
          'annotation-discussion-messages',
          'is-left-aligned',
        ].join(' ')}
        aria-label={t('sedimentation.reviewSessions')}
      >
        {messages.map((message) => (
          <ReviewTimelineMessage
            item={message}
            key={message.key}
            agents={agents}
            userProfile={userProfile}
            onProposalAnchorEnter={onProposalAnchorEnter}
            onProposalAnchorLeave={onProposalAnchorLeave}
            onProposalIgnore={onProposalIgnore}
            onProposalPreview={onProposalPreview}
            onProposalRestore={onProposalRestore}
            pendingProposalIds={pendingProposalIds}
          />
        ))}
        <span hidden key={scrollSignal} ref={scrollListToEnd} />
      </section>
      <ConversationTurnRail scrollContainerRef={listRef} turns={reviewTurns} />
    </div>
  );
}

function ReviewTimelineMessage({
  agents,
  item,
  onProposalAnchorEnter,
  onProposalAnchorLeave,
  onProposalIgnore,
  onProposalPreview,
  onProposalRestore,
  pendingProposalIds,
  userProfile,
}: {
  agents: PublicAgent[];
  item: ReviewTimelineItem;
  onProposalAnchorEnter: (proposal: AnnotationDistillationProposal) => void;
  onProposalAnchorLeave: () => void;
  onProposalPreview: (
    messageId: string,
    proposals: AnnotationDistillationProposal[],
    proposalId?: string,
  ) => void | Promise<void>;
  onProposalIgnore: (messageId: string, proposalId: string) => void | Promise<void>;
  onProposalRestore: (messageId: string, proposalId: string) => void | Promise<void>;
  pendingProposalIds: string[];
  userProfile: UserProfile;
}) {
  const { t } = useTranslation();
  const { message } = item;
  const author = message.author;
  const isUser = author.kind === 'user';
  const agent =
    author.kind === 'agent'
      ? agents.find((candidate) => candidate.id === author.agentId)
      : undefined;
  const avatar = isUser ? userProfile.avatar : agent?.avatar || author.avatar;
  const nickname = isUser
    ? userProfile.nickname
    : agent?.nickname || author.nickname || author.username || t('sedimentation.reviewAssistant');
  const isFailed = message.status === 'failed';
  const fallback = isUser
    ? userProfile.nickname.slice(0, 1) || t('common.me')
    : nickname.slice(0, 1) || t('sedimentation.reviewAssistantFallback');
  const className = [
    'annotation-discussion-message',
    'annotation-sedimentation-review-message',
    isUser ? 'is-user' : 'is-assistant',
    isFailed ? 'is-failed' : '',
  ]
    .filter(Boolean)
    .join(' ');
  const reviewingLabel = t('sedimentation.reviewing');
  const errorMessage = message.errorMessage || t('sedimentation.reviewFailed');
  const structuredItems = (message.items || []).filter(
    (reviewItem) => reviewItem.type !== 'proposal',
  );
  const html = useMemo(
    () => renderSafeMarkdown(message.content || (isFailed ? errorMessage : reviewingLabel)),
    [errorMessage, isFailed, message.content, reviewingLabel],
  );

  return (
    <article className={className} data-turn-id={isUser ? item.key : undefined}>
      <AvatarBadge avatar={avatar} fallback={fallback} />
      <div className="annotation-discussion-message-bubble">
        <header>
          <strong>{nickname}</strong>
          <ReaderTooltip content={formatAbsoluteTime(message.createdAt)}>
            <time dateTime={message.createdAt} tabIndex={0}>
              {formatRelativeTime(message.createdAt)}
            </time>
          </ReaderTooltip>
        </header>
        <AssistantRuntimeProgressList progress={message.assistantProgress} />
        {structuredItems.length > 0 ? (
          <StructuredReviewItems items={structuredItems} />
        ) : (
          <div
            className="annotation-discussion-markdown"
            dangerouslySetInnerHTML={{
              __html: html,
            }}
          />
        )}
        {isFailed && message.content ? (
          <p className="annotation-sedimentation-review-error">{errorMessage}</p>
        ) : null}
        {!isUser && message.proposals?.length ? (
          <ReviewProposalList
            messageId={message.id}
            proposals={message.proposals}
            pendingProposalIds={pendingProposalIds}
            onAnchorEnter={onProposalAnchorEnter}
            onAnchorLeave={onProposalAnchorLeave}
            onIgnore={onProposalIgnore}
            onPreview={onProposalPreview}
            onRestore={onProposalRestore}
          />
        ) : null}
      </div>
    </article>
  );
}

// Attached to a marker keyed by the messages, so it runs after every timeline change.
function scrollListToEnd(marker: HTMLSpanElement | null) {
  const list = marker?.parentElement;
  if (!list) return;
  if (typeof list.scrollTo === 'function') {
    list.scrollTo({ top: list.scrollHeight, behavior: 'smooth' });
  } else {
    list.scrollTop = list.scrollHeight;
  }
}

export function StructuredReviewItems({ items }: { items: AnnotationDistillationReviewItem[] }) {
  const visibleItems = items.filter((item) => item.type !== 'proposal');
  if (visibleItems.length === 0) return null;
  return (
    <div className="annotation-sedimentation-review-items">
      {visibleItems.map((item) => {
        if (item.type === 'overview') {
          return (
            <article
              className={`annotation-sedimentation-review-item is-overview is-${item.stance}`}
              key={item.id}
            >
              <span>{reviewStanceLabel(item.stance)}</span>
              <p>
                <AssistantReferenceText text={item.content} />
              </p>
            </article>
          );
        }
        return (
          <article
            className={`annotation-sedimentation-review-item is-finding is-${item.severity}`}
            key={item.id}
          >
            <header>
              <span>
                {reviewFindingCategoryLabel(item.category)} ·{' '}
                {reviewFindingSeverityLabel(item.severity)}
              </span>
              <strong>
                <AssistantReferenceText text={item.title} />
              </strong>
            </header>
            <p>
              <AssistantReferenceText text={item.content} />
            </p>
            {item.draftTargetText ? <blockquote>{item.draftTargetText}</blockquote> : null}
          </article>
        );
      })}
    </div>
  );
}

function ReviewProposalList({
  messageId,
  onAnchorEnter,
  onAnchorLeave,
  onIgnore,
  onPreview,
  onRestore,
  pendingProposalIds,
  proposals,
}: {
  messageId: string;
  onAnchorEnter: (proposal: AnnotationDistillationProposal) => void;
  onAnchorLeave: () => void;
  onPreview: (
    messageId: string,
    proposals: AnnotationDistillationProposal[],
    proposalId?: string,
  ) => void | Promise<void>;
  onIgnore: (messageId: string, proposalId: string) => void | Promise<void>;
  onRestore: (messageId: string, proposalId: string) => void | Promise<void>;
  pendingProposalIds: string[];
  proposals: AnnotationDistillationProposal[];
}) {
  const { t } = useTranslation();
  const pendingProposals = pendingReviewProposals(proposals);
  return (
    <section
      className="annotation-sedimentation-proposals"
      aria-label={t('sedimentation.proposals')}
    >
      {proposals.map((proposal) => {
        const previewing = pendingProposalIds.includes(proposal.id);
        return (
          <article
            className={[
              'annotation-sedimentation-proposal',
              `is-${proposal.status}`,
              `is-${proposal.kind}`,
            ].join(' ')}
            key={proposal.id}
            onBlur={(event) => {
              if (!focusStayedInside(event.currentTarget, event.relatedTarget)) {
                onAnchorLeave();
              }
            }}
            onFocus={() => onAnchorEnter(proposal)}
            onMouseEnter={() => onAnchorEnter(proposal)}
            onMouseLeave={onAnchorLeave}
          >
            <div className="annotation-sedimentation-proposal-main">
              <header>
                <span>{proposalKindLabel(proposal.kind)}</span>
                <strong>
                  <AssistantReferenceText text={proposal.title} />
                </strong>
              </header>
              {proposal.rationale ? (
                <p>
                  <AssistantReferenceText text={proposal.rationale} />
                </p>
              ) : null}
              {!previewing && proposal.status === 'pending' ? (
                <ProposalDiffPreview proposal={proposal} />
              ) : null}
            </div>
            <div className="annotation-sedimentation-proposal-actions">
              {proposal.status === 'pending' ? (
                previewing ? (
                  <button
                    className="is-secondary"
                    type="button"
                    onClick={() => void onPreview(messageId, pendingProposals, proposal.id)}
                  >
                    <HugeiconsIcon icon={ViewIcon} size={14} />
                    <span>{t('sedimentation.locateChange')}</span>
                  </button>
                ) : (
                  <>
                    <button
                      type="button"
                      onClick={() => void onPreview(messageId, pendingProposals, proposal.id)}
                    >
                      <HugeiconsIcon icon={ViewIcon} size={14} />
                      <span>{t('sedimentation.previewProposal')}</span>
                    </button>
                    <button
                      className="is-secondary"
                      type="button"
                      onClick={() => void onIgnore(messageId, proposal.id)}
                    >
                      <HugeiconsIcon icon={Cancel01Icon} size={14} />
                      <span>{t('sedimentation.ignoreProposal')}</span>
                    </button>
                  </>
                )
              ) : null}
              {proposal.status === 'ignored' ? (
                <button
                  className="is-secondary"
                  type="button"
                  onClick={() => void onRestore(messageId, proposal.id)}
                >
                  <HugeiconsIcon icon={RotateLeft01Icon} size={14} />
                  <span>{t('sedimentation.restoreProposal')}</span>
                </button>
              ) : null}
              {proposal.status === 'accepted' ? (
                <span className="annotation-sedimentation-proposal-state">
                  {t('sedimentation.acceptedProposal')}
                </span>
              ) : null}
            </div>
          </article>
        );
      })}
    </section>
  );
}

function reviewStanceLabel(
  value: Extract<AnnotationDistillationReviewItem, { type: 'overview' }>['stance'],
) {
  if (i18next.language.startsWith('zh')) {
    if (value === 'solid') return '基本站得住';
    if (value === 'weak') return '仍需补强';
    return '有亮点也有缺口';
  }
  if (value === 'solid') return 'Solid';
  if (value === 'weak') return 'Needs work';
  return 'Mixed';
}

function reviewFindingCategoryLabel(
  value: Extract<AnnotationDistillationReviewItem, { type: 'finding' }>['category'],
) {
  const zh = i18next.language.startsWith('zh');
  if (value === 'evidence') return zh ? '证据' : 'Evidence';
  if (value === 'logic') return zh ? '逻辑' : 'Logic';
  if (value === 'coverage') return zh ? '覆盖' : 'Coverage';
  if (value === 'clarity') return zh ? '表达' : 'Clarity';
  return zh ? '行动' : 'Action';
}

function reviewFindingSeverityLabel(
  value: Extract<AnnotationDistillationReviewItem, { type: 'finding' }>['severity'],
) {
  const zh = i18next.language.startsWith('zh');
  if (value === 'high') return zh ? '关键' : 'High';
  if (value === 'low') return zh ? '轻微' : 'Low';
  return zh ? '一般' : 'Medium';
}

export function proposalKindLabel(kind: AnnotationDistillationProposal['kind']) {
  if (kind === 'insert') return i18next.t('sedimentation.proposalKind.insert');
  if (kind === 'replace') return i18next.t('sedimentation.proposalKind.replace');
  return i18next.t('sedimentation.proposalKind.delete');
}

export function ProposalDiffPreview({ proposal }: { proposal: AnnotationDistillationProposal }) {
  if (proposal.kind === 'insert') {
    return (
      <blockquote className="proposal-diff">
        <ins className="proposal-diff-insert">
          <AssistantReferenceText text={proposal.content || ''} />
        </ins>
      </blockquote>
    );
  }
  if (proposal.kind === 'replace') {
    return (
      <blockquote className="proposal-diff">
        <del className="proposal-diff-delete">
          <AssistantReferenceText text={proposal.targetText || ''} />
        </del>
        <ins className="proposal-diff-insert">
          <AssistantReferenceText text={proposal.replacementText || ''} />
        </ins>
      </blockquote>
    );
  }
  return (
    <blockquote className="proposal-diff">
      <del className="proposal-diff-delete">
        <AssistantReferenceText text={proposal.targetText || ''} />
      </del>
    </blockquote>
  );
}

function focusStayedInside(currentTarget: EventTarget, relatedTarget: EventTarget | null) {
  return relatedTarget instanceof Node && currentTarget instanceof Node
    ? currentTarget.contains(relatedTarget)
    : false;
}
