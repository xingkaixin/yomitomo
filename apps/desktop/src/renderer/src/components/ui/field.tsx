import React from 'react';
import { cn } from '../../lib/utils';
import { Label } from './label';

type FieldChildren = React.ReactNode | ((controlId: string) => React.ReactNode);

export function Field({
  id,
  label,
  labelHidden = false,
  description,
  descriptionId,
  className = '',
  children,
}: {
  id?: string;
  label: string;
  labelHidden?: boolean;
  description?: string;
  descriptionId?: string;
  className?: string;
  children: FieldChildren;
}) {
  const fallbackId = React.useId();
  const controlId = id ?? fallbackId;
  const labelId = `${controlId}-label`;
  const resolvedDescriptionId =
    descriptionId || (description ? `${controlId}-description` : undefined);
  const renderedChildren =
    typeof children === 'function'
      ? children(controlId)
      : !id && React.isValidElement<{ id?: string }>(children) && children.props.id == null
        ? React.cloneElement(children, { id: controlId })
        : children;
  const hideCopyWrapper = labelHidden && !description;

  return (
    <div className={cn('grid', hideCopyWrapper ? 'relative' : 'gap-2', className)}>
      {hideCopyWrapper ? (
        <Label htmlFor={controlId} id={labelId} className="sr-only">
          {label}
        </Label>
      ) : (
        <div className="field-copy">
          <Label htmlFor={controlId} id={labelId} className={labelHidden ? 'sr-only' : undefined}>
            {label}
          </Label>
          {description ? <p id={resolvedDescriptionId}>{description}</p> : null}
        </div>
      )}
      {renderedChildren}
    </div>
  );
}
