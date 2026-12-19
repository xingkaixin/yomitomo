import {
  Popover,
  PopoverSurface,
  PopoverTrigger,
  type PopoverSurfaceProps,
} from '@yomitomo/reader-ui/ui-popover';

type PopoverContentProps = Omit<PopoverSurfaceProps, 'baseClassName' | 'baseStyle'>;

function PopoverContent({ positionerStyle, ref, ...props }: PopoverContentProps) {
  return (
    <PopoverSurface
      align="start"
      baseClassName="ui-popup-content ui-popover-content t-dropdown z-[var(--app-z-popover)] rounded-xl border border-[color:var(--app-edge)] bg-[image:var(--app-card-surface)] text-[hsl(var(--foreground))] shadow-[var(--app-float-shadow)] p-4 outline-none"
      positionerStyle={{ zIndex: 'var(--app-z-popover, 160)', ...positionerStyle }}
      ref={ref}
      sideOffset={8}
      {...props}
    />
  );
}

export { Popover, PopoverContent, PopoverTrigger };
