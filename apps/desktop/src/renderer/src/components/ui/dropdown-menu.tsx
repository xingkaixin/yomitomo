import {
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSurface,
  DropdownMenuTrigger,
  type DropdownMenuSurfaceProps,
} from '@yomitomo/reader-ui/ui-dropdown-menu';

type DropdownMenuContentProps = Omit<DropdownMenuSurfaceProps, 'baseClassName' | 'positionerStyle'>;

function DropdownMenuContent({ ref, ...props }: DropdownMenuContentProps) {
  return (
    <DropdownMenuSurface
      align="end"
      baseClassName="ui-popup-content ui-dropdown-content t-dropdown"
      positionerStyle={{ zIndex: 'var(--app-z-popover, 160)' }}
      ref={ref}
      side="bottom"
      sideOffset={6}
      {...props}
    />
  );
}

export { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger };
