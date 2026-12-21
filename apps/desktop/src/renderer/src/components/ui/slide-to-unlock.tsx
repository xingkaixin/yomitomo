import React from 'react';
import {
  animate,
  motion,
  useMotionValue,
  useReducedMotion,
  useTransform,
  type MotionValue,
} from 'framer-motion';

import { cn } from '../../lib/utils';

type SlideToUnlockContextValue = {
  x: MotionValue<number>;
  trackRef: React.RefObject<HTMLDivElement | null>;
  handleRef: React.RefObject<HTMLButtonElement | null>;
  isDragging: boolean;
  handleWidth: number;
  textOpacity: MotionValue<number>;
  onActivate: () => void;
  onDragStart: () => void;
  onDragEnd: () => void;
};

const SlideToUnlockContext = React.createContext<SlideToUnlockContextValue | null>(null);

function useSlideToUnlock() {
  const context = React.useContext(SlideToUnlockContext);
  if (!context) {
    throw new Error('SlideToUnlock components must be used within SlideToUnlock');
  }
  return context;
}

export type SlideToUnlockRootProps = React.ComponentProps<'div'> & {
  handleWidth?: number;
  onUnlock?: () => void;
};

export function SlideToUnlock({
  className,
  handleWidth = 56,
  children,
  onUnlock,
  ...props
}: SlideToUnlockRootProps) {
  const trackRef = React.useRef<HTMLDivElement>(null);
  const handleRef = React.useRef<HTMLButtonElement>(null);
  const unlockedRef = React.useRef(false);
  const shouldReduceMotion = useReducedMotion() ?? false;
  const [isDragging, dispatch] = React.useReducer(dragReducer, false);
  const x = useMotionValue(0);
  const textOpacity = useTransform(x, [0, handleWidth], [1, 0]);

  const handleActivate = React.useCallback(() => {
    if (unlockedRef.current) return;
    unlockedRef.current = true;

    const track = trackRef.current;
    const handle = handleRef.current;
    const trackInnerWidth = track ? track.clientWidth || track.offsetWidth : 0;
    const handleInset = handle?.offsetLeft ?? 0;
    const maxX = Math.max(0, trackInnerWidth - handleWidth - handleInset * 2);

    if (maxX > 0 && !shouldReduceMotion) {
      void animate(x, maxX, { bounce: 0, duration: 0.16, type: 'spring' }).then(() => onUnlock?.());
      return;
    }

    onUnlock?.();
  }, [handleWidth, onUnlock, shouldReduceMotion, x]);

  const handleDragStart = React.useCallback(() => {
    dispatch({ type: 'dragStarted' });
  }, []);

  const handleDragEnd = React.useCallback(() => {
    dispatch({ type: 'dragEnded' });
    if (unlockedRef.current) return;

    const track = trackRef.current;
    const handle = handleRef.current;
    const trackWidth = track?.offsetWidth ?? 0;
    const maxX = Math.max(0, trackWidth - handleWidth);

    if (maxX > 0 && handleIsAtTrackEnd(track, handle)) {
      unlockedRef.current = true;
      void animate(x, x.get(), { bounce: 0, duration: 0.16, type: 'spring' }).then(() =>
        onUnlock?.(),
      );
      return;
    }

    void animate(x, 0, { bounce: 0, duration: 0.25, type: 'spring' });
  }, [handleWidth, onUnlock, x]);

  return (
    <SlideToUnlockContext.Provider
      value={{
        handleWidth,
        handleRef,
        isDragging,
        onActivate: handleActivate,
        onDragEnd: handleDragEnd,
        onDragStart: handleDragStart,
        textOpacity,
        trackRef,
        x,
      }}
    >
      <div className={cn('slide-to-unlock', className)} data-slot="slide-to-unlock" {...props}>
        {children}
      </div>
    </SlideToUnlockContext.Provider>
  );
}

export type SlideToUnlockTrackProps = React.ComponentProps<'div'>;

export function SlideToUnlockTrack({ className, children, ...props }: SlideToUnlockTrackProps) {
  const { trackRef } = useSlideToUnlock();

  return (
    <div
      ref={trackRef}
      className={cn('slide-to-unlock-track', className)}
      data-slot="track"
      {...props}
    >
      {children}
    </div>
  );
}

export type SlideToUnlockTextProps = Omit<
  React.ComponentPropsWithoutRef<typeof motion.div>,
  'children'
> & {
  children: React.JSX.Element | ((props: { isDragging: boolean }) => React.JSX.Element);
};

export function SlideToUnlockText({
  className,
  children,
  style,
  ...props
}: SlideToUnlockTextProps) {
  const { handleWidth, isDragging, textOpacity } = useSlideToUnlock();

  return (
    <motion.div
      className={cn('slide-to-unlock-text', className)}
      data-dragging={isDragging || undefined}
      data-slot="text"
      style={{ marginLeft: handleWidth, opacity: textOpacity, ...style }}
      {...props}
    >
      {typeof children === 'function' ? children({ isDragging }) : children}
    </motion.div>
  );
}

export type SlideToUnlockHandleProps = React.ComponentPropsWithoutRef<typeof motion.button>;

export function SlideToUnlockHandle({
  className,
  children,
  onClick,
  onDragEnd: onHandleDragEnd,
  onDragStart: onHandleDragStart,
  onKeyDown,
  onPointerDown,
  style,
  type = 'button',
  ...props
}: SlideToUnlockHandleProps) {
  const { handleRef, handleWidth, onActivate, onDragEnd, onDragStart, trackRef, x } =
    useSlideToUnlock();
  const didDragRef = React.useRef(false);
  const dragResetTimerRef = React.useRef<number | null>(null);

  const clearDragResetTimer = () => {
    if (dragResetTimerRef.current !== null) {
      window.clearTimeout(dragResetTimerRef.current);
      dragResetTimerRef.current = null;
    }
  };

  return (
    <motion.button
      ref={handleRef}
      className={cn('slide-to-unlock-handle', className)}
      data-slot="handle"
      drag="x"
      dragConstraints={trackRef}
      dragElastic={0}
      dragMomentum={false}
      onClick={(event) => {
        clearDragResetTimer();
        onClick?.(event);
        if (event.defaultPrevented) {
          didDragRef.current = false;
          return;
        }
        if (didDragRef.current) {
          didDragRef.current = false;
          return;
        }
        onActivate();
      }}
      onDragEnd={(event, info) => {
        clearDragResetTimer();
        // Reset on the next macrotask so a canceled drag released outside the handle
        // does not swallow a later programmatic or assistive-tech click.
        dragResetTimerRef.current = window.setTimeout(() => {
          dragResetTimerRef.current = null;
          didDragRef.current = false;
        }, 0);
        onDragEnd();
        onHandleDragEnd?.(event, info);
      }}
      onDragStart={(event, info) => {
        clearDragResetTimer();
        didDragRef.current = true;
        onDragStart();
        onHandleDragStart?.(event, info);
      }}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        if (event.defaultPrevented) return;
        if (
          event.altKey ||
          event.ctrlKey ||
          event.metaKey ||
          event.shiftKey ||
          event.nativeEvent.isComposing
        ) {
          return;
        }
        if (event.key === 'Enter' || event.key === ' ') {
          clearDragResetTimer();
          didDragRef.current = false;
          event.preventDefault();
          onActivate();
        }
      }}
      onPointerDown={(event) => {
        clearDragResetTimer();
        didDragRef.current = false;
        onPointerDown?.(event);
      }}
      style={{ width: handleWidth, x, ...style }}
      type={type}
      {...props}
    >
      {children ?? (
        <svg aria-hidden="true" viewBox="0 0 24 24">
          <path d="M24 12 12.75 3v4.696H0v8.608h12.75V21z" fill="currentColor" />
        </svg>
      )}
    </motion.button>
  );
}

function dragReducer(_isDragging: boolean, event: { type: 'dragStarted' | 'dragEnded' }) {
  return event.type === 'dragStarted';
}

function handleIsAtTrackEnd(track: HTMLDivElement | null, handle: HTMLButtonElement | null) {
  if (!track || !handle) return false;
  const trackRect = track.getBoundingClientRect();
  const handleRect = handle.getBoundingClientRect();
  return handleRect.right >= trackRect.right - 5;
}
