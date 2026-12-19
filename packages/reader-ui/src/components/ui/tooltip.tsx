import React from 'react';
import { Tooltip as TooltipPrimitive } from '@base-ui/react/tooltip';

type TooltipProviderProps = React.ComponentPropsWithoutRef<typeof TooltipPrimitive.Provider> & {
  delayDuration?: number;
  skipDelayDuration?: number;
};

export function TooltipProvider({
  delayDuration,
  skipDelayDuration,
  delay = delayDuration,
  timeout = skipDelayDuration,
  ...props
}: TooltipProviderProps) {
  return <TooltipPrimitive.Provider delay={delay} timeout={timeout} {...props} />;
}

export const Tooltip = TooltipPrimitive.Root;

type TooltipTriggerProps = React.ComponentPropsWithoutRef<typeof TooltipPrimitive.Trigger> & {
  asChild?: boolean;
  ref?: React.Ref<HTMLElement>;
};

export function TooltipTrigger({ asChild, children, ref, ...props }: TooltipTriggerProps) {
  return (
    <TooltipPrimitive.Trigger
      ref={ref as React.Ref<HTMLButtonElement>}
      render={asChild && React.isValidElement(children) ? children : undefined}
      {...props}
    >
      {asChild ? undefined : children}
    </TooltipPrimitive.Trigger>
  );
}

export type TooltipContentProps = React.ComponentProps<typeof TooltipPrimitive.Popup> &
  Pick<
    React.ComponentProps<typeof TooltipPrimitive.Positioner>,
    'align' | 'collisionPadding' | 'side' | 'sideOffset'
  >;

export function TooltipContent({
  align,
  className,
  ref,
  side,
  sideOffset = 7,
  collisionPadding = 10,
  ...props
}: TooltipContentProps) {
  return (
    <TooltipPrimitive.Portal>
      <TooltipPrimitive.Positioner
        align={align}
        collisionPadding={collisionPadding}
        side={side}
        sideOffset={sideOffset}
        style={{ zIndex: 'var(--reader-z-tooltip, var(--app-z-tooltip, 340))' }}
      >
        <TooltipPrimitive.Popup
          className={['reader-tooltip-content', className].filter(Boolean).join(' ')}
          ref={ref}
          render={(popupProps, state) => (
            <div
              {...popupProps}
              data-state={state.open ? (state.instant ? 'instant-open' : 'delayed-open') : 'closed'}
            />
          )}
          {...props}
        />
      </TooltipPrimitive.Positioner>
    </TooltipPrimitive.Portal>
  );
}
