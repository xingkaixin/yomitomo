import React from 'react';
import { cn } from '../../lib/utils';

export type LabelProps = React.ComponentProps<'label'>;

export function Label({ className, ref, ...props }: LabelProps) {
  return (
    <label
      className={cn('text-xs font-bold uppercase tracking-normal text-muted-foreground', className)}
      ref={ref}
      {...props}
    />
  );
}
