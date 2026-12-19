import { Menu as MenuPrimitive } from '@base-ui/react/menu';
import React from 'react';
import { composePopupClassName } from './popup-class-name';

export function DropdownMenu(props: React.ComponentPropsWithoutRef<typeof MenuPrimitive.Root>) {
  return <MenuPrimitive.Root modal={false} {...props} />;
}

type DropdownMenuTriggerProps = React.ComponentProps<typeof MenuPrimitive.Trigger> & {
  asChild?: boolean;
};

export function DropdownMenuTrigger({
  asChild,
  children,
  ref,
  ...props
}: DropdownMenuTriggerProps) {
  return (
    <MenuPrimitive.Trigger
      ref={ref}
      render={asChild && React.isValidElement(children) ? children : undefined}
      {...props}
    >
      {asChild ? undefined : children}
    </MenuPrimitive.Trigger>
  );
}

export type DropdownMenuSurfaceProps = Omit<
  React.ComponentProps<typeof MenuPrimitive.Popup>,
  'style'
> & {
  baseClassName: string;
  positionerStyle?: React.CSSProperties;
  style?: React.CSSProperties;
} & Pick<React.ComponentProps<typeof MenuPrimitive.Positioner>, 'align' | 'side' | 'sideOffset'>;

export function DropdownMenuSurface({
  align,
  baseClassName,
  className,
  positionerStyle,
  ref,
  side,
  sideOffset,
  style,
  ...props
}: DropdownMenuSurfaceProps) {
  return (
    <MenuPrimitive.Portal>
      <MenuPrimitive.Positioner
        align={align}
        side={side}
        sideOffset={sideOffset}
        style={positionerStyle}
      >
        <MenuPrimitive.Popup
          className={composePopupClassName(baseClassName, className)}
          ref={ref}
          style={{ position: 'static', ...style }}
          {...props}
        />
      </MenuPrimitive.Positioner>
    </MenuPrimitive.Portal>
  );
}

type DropdownMenuContentProps = Omit<DropdownMenuSurfaceProps, 'baseClassName' | 'positionerStyle'>;

export function DropdownMenuContent({ ref, ...props }: DropdownMenuContentProps) {
  return (
    <DropdownMenuSurface
      align="end"
      baseClassName="reader-popup-content reader-dropdown-content t-dropdown"
      positionerStyle={{ zIndex: 'var(--reader-z-popover, var(--app-z-popover, 160))' }}
      ref={ref}
      side="bottom"
      sideOffset={6}
      {...props}
    />
  );
}

type DropdownMenuItemProps = React.ComponentProps<typeof MenuPrimitive.Item> & {
  asChild?: boolean;
};

export function DropdownMenuItem({
  asChild,
  children,
  nativeButton,
  ref,
  ...props
}: DropdownMenuItemProps) {
  return (
    <MenuPrimitive.Item
      nativeButton={asChild ? true : nativeButton}
      ref={ref}
      render={asChild && React.isValidElement(children) ? children : undefined}
      {...props}
    >
      {asChild ? undefined : children}
    </MenuPrimitive.Item>
  );
}
