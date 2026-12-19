import React from 'react';
import { cn } from '../../lib/utils';

export type IconButtonProps = Omit<React.ComponentProps<'button'>, 'aria-label'> & {
  'aria-label': string;
};

export function IconButton({ className, ref, type = 'button', ...props }: IconButtonProps) {
  return <button className={cn(className)} ref={ref} type={type} {...props} />;
}
