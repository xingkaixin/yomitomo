import { Dialog as DialogPrimitive } from '@base-ui/react/dialog';
import React from 'react';

export const Dialog = DialogPrimitive.Root;
export const DialogPortal = DialogPrimitive.Portal;
export const DialogTitle = DialogPrimitive.Title;
export const DialogDescription = DialogPrimitive.Description;

type DialogTriggerProps = React.ComponentProps<typeof DialogPrimitive.Trigger> & {
  asChild?: boolean;
};

export function DialogTrigger({ asChild, children, ref, ...props }: DialogTriggerProps) {
  return (
    <DialogPrimitive.Trigger
      ref={ref}
      render={asChild && React.isValidElement(children) ? children : undefined}
      {...props}
    >
      {asChild ? undefined : children}
    </DialogPrimitive.Trigger>
  );
}

export function DialogOverlay({
  className,
  ref,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Backdrop>) {
  return (
    <DialogPrimitive.Backdrop
      data-ui-dialog-overlay=""
      className={className}
      ref={ref}
      {...props}
    />
  );
}

export function DialogContent({
  className,
  ref,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Popup>) {
  return (
    <DialogPrimitive.Popup data-ui-dialog-content="" className={className} ref={ref} {...props} />
  );
}

type DialogCloseProps = React.ComponentProps<typeof DialogPrimitive.Close> & {
  asChild?: boolean;
};

export function DialogClose({ asChild, children, ref, ...props }: DialogCloseProps) {
  return (
    <DialogPrimitive.Close
      ref={ref}
      render={asChild && React.isValidElement(children) ? children : undefined}
      {...props}
    >
      {asChild ? undefined : children}
    </DialogPrimitive.Close>
  );
}
