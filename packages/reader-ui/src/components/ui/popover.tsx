import { Popover as PopoverPrimitive } from '@base-ui/react/popover';
import React from 'react';
import { composePopupClassName } from './popup-class-name';

export function Popover(props: React.ComponentPropsWithoutRef<typeof PopoverPrimitive.Root>) {
  return <PopoverPrimitive.Root modal={false} {...props} />;
}

type PopoverTriggerProps = React.ComponentProps<typeof PopoverPrimitive.Trigger> & {
  asChild?: boolean;
};

export function PopoverTrigger({ asChild, children, ref, ...props }: PopoverTriggerProps) {
  return (
    <PopoverPrimitive.Trigger
      ref={ref}
      render={asChild && React.isValidElement(children) ? children : undefined}
      {...props}
    >
      {asChild ? undefined : children}
    </PopoverPrimitive.Trigger>
  );
}

export type PopoverSurfaceProps = Omit<
  React.ComponentProps<typeof PopoverPrimitive.Popup>,
  'style'
> & {
  baseClassName: string;
  baseStyle?: React.CSSProperties;
  positionerStyle?: React.CSSProperties;
  style?: React.CSSProperties;
} & Pick<
    React.ComponentProps<typeof PopoverPrimitive.Positioner>,
    'align' | 'collisionPadding' | 'side' | 'sideOffset'
  >;

export function PopoverSurface({
  align,
  baseClassName,
  baseStyle,
  className,
  collisionPadding,
  positionerStyle,
  ref,
  side,
  sideOffset,
  style,
  ...props
}: PopoverSurfaceProps) {
  return (
    <PopoverPrimitive.Portal>
      <PopoverPrimitive.Positioner
        align={align}
        collisionPadding={collisionPadding}
        side={side}
        sideOffset={sideOffset}
        style={positionerStyle}
      >
        <PopoverPrimitive.Popup
          className={composePopupClassName(baseClassName, className)}
          ref={ref}
          style={baseStyle || style ? { ...baseStyle, ...style } : undefined}
          {...props}
        />
      </PopoverPrimitive.Positioner>
    </PopoverPrimitive.Portal>
  );
}

type PopoverContentProps = Omit<
  PopoverSurfaceProps,
  'baseClassName' | 'baseStyle' | 'positionerStyle'
>;

export function PopoverContent({ ref, ...props }: PopoverContentProps) {
  return (
    <PopoverSurface
      align="center"
      baseClassName="reader-popup-content reader-popover-content t-dropdown"
      baseStyle={{ position: 'static' }}
      collisionPadding={10}
      positionerStyle={{ zIndex: 'var(--reader-z-popover, var(--app-z-popover, 160))' }}
      ref={ref}
      side="bottom"
      sideOffset={8}
      {...props}
    />
  );
}
