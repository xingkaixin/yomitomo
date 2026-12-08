import {
  useReducer,
  useRef,
  type ComponentPropsWithoutRef,
  type CSSProperties,
  type MouseEvent,
  type PointerEvent,
  type ReactElement,
  type ReactNode,
} from 'react';
import type { MessageSendShortcut, PublicAgent } from '@yomitomo/shared';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '../components/ui/dropdown-menu';
import { Kbd } from '../components/ui/kbd';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '../components/ui/tooltip';
import { messageSendShortcutKeys } from '../reader-shortcuts';
const readerTooltipDelayDuration = 360;
const readerTooltipSkipDelayDuration = 380;
const defaultMaxVisibleAgents = 5;

export function AvatarBadge({ avatar, fallback = 'AI' }: { avatar?: string; fallback?: string }) {
  const value = avatar || fallback;
  const image = isImageAvatar(value);
  const svg = isSvgAvatar(value);
  const classes = ['reader-avatar-badge', image ? 'is-image' : '', svg ? 'is-svg' : '']
    .filter(Boolean)
    .join(' ');
  return <span className={classes}>{image ? <img alt="" src={value} /> : value}</span>;
}

type AgentAvatarStackProps = {
  agents: PublicAgent[];
  activeAgentIds?: Set<string> | string[];
  ariaLabel?: string;
  className?: string;
  maxVisible?: number;
  revealLabelOnDoubleClick?: boolean;
  itemClassName?: string;
  onAgentClick?: (agent: PublicAgent) => void;
};
type AgentAvatarStackStyle = CSSProperties & { '--reader-avatar-color': string };

function readAvatarNumber(name: string, fallback: number) {
  const value = parseFloat(getComputedStyle(document.documentElement).getPropertyValue(name));
  return Number.isFinite(value) ? value : fallback;
}

function readAvatarEase(name: string, fallback: string) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback;
}

export function AgentAvatarStack({
  agents,
  activeAgentIds,
  ariaLabel,
  className,
  maxVisible = defaultMaxVisibleAgents,
  revealLabelOnDoubleClick = true,
  itemClassName,
  onAgentClick,
}: AgentAvatarStackProps) {
  const stackRef = useRef<HTMLSpanElement | null>(null);
  const [revealedAgentId, dispatch] = useReducer(revealedAgentReducer, null);
  if (agents.length === 0) return null;

  const activeIds = activeAgentIds instanceof Set ? activeAgentIds : new Set(activeAgentIds || []);
  const orderedAgents =
    agents.length > maxVisible
      ? [
          ...agents.filter((agent) => activeIds.has(agent.id)),
          ...agents.filter((agent) => !activeIds.has(agent.id)),
        ]
      : agents;
  const visibleAgents =
    orderedAgents.length > maxVisible ? orderedAgents.slice(0, maxVisible) : orderedAgents;
  const overflowAgents = orderedAgents.length > maxVisible ? orderedAgents.slice(maxVisible) : [];

  function revealAgent(event: MouseEvent<HTMLElement>, agentId: string) {
    if (!revealLabelOnDoubleClick) return;
    event.preventDefault();
    event.stopPropagation();
    dispatch({ type: 'agentRevealToggled', agentId });
  }

  function setAvatarProximity(activeIndex: number | null, phase: 'in' | 'out') {
    if (!stackRef.current) return;

    const lift = readAvatarNumber('--avatar-lift', -4);
    const falloff = readAvatarNumber('--avatar-falloff', 0.45);
    const scale = readAvatarNumber('--avatar-scale', 1.05);
    const timing =
      phase === 'out'
        ? readAvatarEase('--avatar-ease-out', 'cubic-bezier(0.34, 3.85, 0.64, 1)')
        : readAvatarEase('--avatar-ease-in', 'cubic-bezier(0.22, 1, 0.36, 1)');

    stackRef.current
      .querySelectorAll<HTMLElement>('.reader-agent-avatar-stack-item')
      .forEach((element, index) => {
        element.style.transitionTimingFunction = timing;
        if (activeIndex === null) {
          element.style.setProperty('--avatar-shift', '0px');
          element.style.setProperty('--avatar-scale-active', '1');
          return;
        }

        const distance = Math.abs(index - activeIndex);
        element.style.setProperty(
          '--avatar-shift',
          `${(lift * Math.pow(falloff, distance)).toFixed(3)}px`,
        );
        element.style.setProperty(
          '--avatar-scale-active',
          index === activeIndex ? String(scale) : '1',
        );
      });
  }

  function updateAvatarProximity(event: PointerEvent<HTMLSpanElement>) {
    if (!stackRef.current) return;

    const items = Array.from(
      stackRef.current.querySelectorAll<HTMLElement>('.reader-agent-avatar-stack-item'),
    );
    if (items.length === 0) return;

    const pointerX = event.clientX;
    const nearestIndex = items.reduce(
      (nearest, item, index) => {
        const rect = item.getBoundingClientRect();
        const distance = Math.abs(pointerX - (rect.left + rect.width / 2));
        return distance < nearest.distance ? { index, distance } : nearest;
      },
      { index: 0, distance: Number.POSITIVE_INFINITY },
    ).index;

    setAvatarProximity(nearestIndex, 'in');
  }

  return (
    <span
      ref={stackRef}
      className={['reader-agent-avatar-stack', className || ''].filter(Boolean).join(' ')}
      aria-label={ariaLabel || agents.map((agent) => agent.nickname).join('、')}
      onPointerMove={updateAvatarProximity}
      onPointerLeave={() => setAvatarProximity(null, 'out')}
    >
      {visibleAgents.map((agent, index) => {
        const active = activeIds.has(agent.id);
        const classes = [
          'reader-agent-avatar-stack-item',
          active ? 'is-active' : '',
          revealedAgentId === agent.id ? 'is-revealed' : '',
          itemClassName || '',
        ]
          .filter(Boolean)
          .join(' ');
        const content = (
          <>
            <AvatarBadge avatar={agent.avatar} fallback={agent.nickname.slice(0, 1)} />
            {revealLabelOnDoubleClick && revealedAgentId === agent.id ? (
              <b className="reader-agent-avatar-stack-label">{agent.nickname}</b>
            ) : null}
          </>
        );
        const style: AgentAvatarStackStyle = { '--reader-avatar-color': agent.annotationColor };
        const triggerProps = {
          className: classes,
          style,
          onDoubleClick: (event: MouseEvent<HTMLElement>) => revealAgent(event, agent.id),
          onFocus: () => setAvatarProximity(index, 'in'),
          onBlur: () => setAvatarProximity(null, 'out'),
        };
        const trigger = onAgentClick ? (
          <button
            {...triggerProps}
            type="button"
            aria-label={`@${agent.nickname}`}
            onClick={() => onAgentClick(agent)}
          >
            {content}
          </button>
        ) : (
          <span {...triggerProps}>{content}</span>
        );

        return (
          <ReaderTooltip content={agent.nickname} key={agent.id}>
            {trigger}
          </ReaderTooltip>
        );
      })}
      {overflowAgents.length > 0 ? (
        onAgentClick ? (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="reader-agent-avatar-stack-more"
                aria-label={`+${overflowAgents.length}`}
              >
                +{overflowAgents.length}
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="reader-chat-session-menu">
              {overflowAgents.map((agent) => (
                <DropdownMenuItem
                  key={agent.id}
                  className={
                    activeIds.has(agent.id)
                      ? 'reader-chat-session-option is-active'
                      : 'reader-chat-session-option'
                  }
                  onClick={() => onAgentClick(agent)}
                >
                  <AvatarBadge avatar={agent.avatar} fallback={agent.nickname.slice(0, 1)} />
                  <span>{agent.nickname}</span>
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : (
          <ReaderTooltip content={overflowAgents.map((agent) => agent.nickname).join('、')}>
            <span className="reader-agent-avatar-stack-more">+{overflowAgents.length}</span>
          </ReaderTooltip>
        )
      ) : null}
    </span>
  );
}

type RevealedAgentEvent = { type: 'agentRevealToggled'; agentId: string };

function revealedAgentReducer(revealedAgentId: string | null, event: RevealedAgentEvent) {
  return revealedAgentId === event.agentId ? null : event.agentId;
}

export function SubmitShortcutKeys({
  shortcut,
  shortcutModifier,
}: {
  shortcut: MessageSendShortcut;
  shortcutModifier: string;
}) {
  return (
    <>
      {messageSendShortcutKeys(shortcut, shortcutModifier).map((key) => (
        <Kbd className={key.length === 1 ? 'reader-kbd reader-kbd-symbol' : 'reader-kbd'} key={key}>
          {key}
        </Kbd>
      ))}
    </>
  );
}

export function ShortcutKeys({ keys }: { keys: string[] }) {
  return (
    <>
      {keys.map((key) => (
        <Kbd className={key.length === 1 ? 'reader-kbd reader-kbd-symbol' : 'reader-kbd'} key={key}>
          {key}
        </Kbd>
      ))}
    </>
  );
}

export function ShortcutTooltipContent({ label, keys }: { label: string; keys: string[] }) {
  return (
    <span className="reader-shortcut-tooltip">
      <span>{label}</span>
      <span className="reader-shortcut-tooltip-keys">
        <ShortcutKeys keys={keys} />
      </span>
    </span>
  );
}

export function SubmitShortcutTooltipContent({
  label = '快捷键',
  shortcut,
  shortcutModifier,
}: {
  label?: string;
  shortcut: MessageSendShortcut;
  shortcutModifier: string;
}) {
  return (
    <ShortcutTooltipContent
      keys={messageSendShortcutKeys(shortcut, shortcutModifier)}
      label={label}
    />
  );
}

export function ReaderTooltipProvider({ children }: { children: ReactNode }) {
  return (
    <TooltipProvider
      delayDuration={readerTooltipDelayDuration}
      skipDelayDuration={readerTooltipSkipDelayDuration}
    >
      {children}
    </TooltipProvider>
  );
}

function isElementTruncated(root: HTMLElement | null, selector?: string) {
  if (!root) return false;
  const targets = selector ? Array.from(root.querySelectorAll<HTMLElement>(selector)) : [root];
  const elements = targets.length > 0 ? targets : [root];
  return elements.some((target) => {
    const hiddenCollapsedLabel =
      Boolean(selector) &&
      target !== root &&
      Boolean(target.textContent?.trim()) &&
      target.offsetWidth === 0 &&
      target.offsetHeight === 0;
    return (
      hiddenCollapsedLabel ||
      target.scrollWidth > target.clientWidth + 1 ||
      target.scrollHeight > target.clientHeight + 1
    );
  });
}

function tooltipOpenReducer(_open: boolean, nextOpen: boolean) {
  return nextOpen;
}

function TruncatedReaderTooltip({
  align,
  children,
  content,
  side = 'top',
  truncateSelector,
}: {
  align?: ComponentPropsWithoutRef<typeof TooltipContent>['align'];
  children: ReactElement;
  content: ReactNode;
  side?: ComponentPropsWithoutRef<typeof TooltipContent>['side'];
  truncateSelector?: string;
}) {
  const triggerRef = useRef<HTMLElement | null>(null);
  const [open, setOpen] = useReducer(tooltipOpenReducer, false);

  return (
    <Tooltip
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) {
          setOpen(false);
          return;
        }
        if (isElementTruncated(triggerRef.current, truncateSelector)) {
          setOpen(true);
        }
      }}
    >
      <TooltipTrigger asChild ref={triggerRef}>
        {children}
      </TooltipTrigger>
      <TooltipContent align={align} side={side}>
        {content}
      </TooltipContent>
    </Tooltip>
  );
}

export function ReaderTooltip({
  align,
  children,
  content,
  disabled = false,
  onlyWhenTruncated = false,
  side = 'top',
  truncateSelector,
}: {
  align?: ComponentPropsWithoutRef<typeof TooltipContent>['align'];
  children: ReactElement;
  content: ReactNode;
  disabled?: boolean;
  onlyWhenTruncated?: boolean;
  side?: ComponentPropsWithoutRef<typeof TooltipContent>['side'];
  truncateSelector?: string;
}) {
  if (disabled) return children;
  if (onlyWhenTruncated) {
    return (
      <TruncatedReaderTooltip
        align={align}
        content={content}
        side={side}
        truncateSelector={truncateSelector}
      >
        {children}
      </TruncatedReaderTooltip>
    );
  }
  return (
    <Tooltip>
      <TooltipTrigger asChild>{children}</TooltipTrigger>
      <TooltipContent align={align} side={side}>
        {content}
      </TooltipContent>
    </Tooltip>
  );
}

function isImageAvatar(value: string) {
  return (
    value.startsWith('data:image/') ||
    value.startsWith('blob:') ||
    value.startsWith('file:') ||
    value.startsWith('http') ||
    value.startsWith('/')
  );
}

function isSvgAvatar(value: string) {
  return value.startsWith('data:image/svg+xml') || value.endsWith('.svg');
}
