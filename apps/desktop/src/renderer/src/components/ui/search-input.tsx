import { HugeiconsIcon } from '@hugeicons/react';
import { Search01Icon } from '@hugeicons/core-free-icons';
import React from 'react';
import { cn } from '../../lib/utils';
import { Input, type InputProps } from './input';
import { Label } from './label';

export type SearchInputProps = Omit<InputProps, 'type'> & {
  label: string;
  labelHidden?: boolean;
  labelClassName?: string;
  containerClassName?: string;
  wrapperClassName?: string;
  iconSize?: number;
  type?: 'text' | 'search';
};

export function SearchInput({
  id,
  label,
  labelHidden = false,
  labelClassName,
  containerClassName,
  wrapperClassName,
  iconSize = 15,
  ref,
  type = 'text',
  className,
  ...props
}: SearchInputProps) {
  const generatedId = React.useId();
  const inputId = id ?? generatedId;

  if (labelHidden) {
    return (
      <div className={cn('relative', containerClassName)}>
        <Label htmlFor={inputId} className={cn('sr-only', labelClassName)}>
          {label}
        </Label>
        <HugeiconsIcon aria-hidden="true" icon={Search01Icon} size={iconSize} />
        <Input id={inputId} ref={ref} type={type} className={className} {...props} />
      </div>
    );
  }

  return (
    <div className={cn('grid gap-2', wrapperClassName)}>
      <Label htmlFor={inputId} className={labelClassName}>
        {label}
      </Label>
      <div className={cn('relative', containerClassName)}>
        <HugeiconsIcon aria-hidden="true" icon={Search01Icon} size={iconSize} />
        <Input id={inputId} ref={ref} type={type} className={className} {...props} />
      </div>
    </div>
  );
}
