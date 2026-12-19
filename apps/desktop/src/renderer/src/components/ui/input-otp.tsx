import React from 'react';
import { OTPInput, OTPInputContext, REGEXP_ONLY_DIGITS } from 'input-otp';
import { cn } from '../../lib/utils';

export function InputOTP({
  className,
  containerClassName,
  ref,
  ...props
}: React.ComponentProps<typeof OTPInput>) {
  return (
    <OTPInput
      ref={ref}
      containerClassName={cn('input-otp', containerClassName)}
      className={cn('input-otp-native', className)}
      pattern={REGEXP_ONLY_DIGITS}
      {...props}
    />
  );
}

export function InputOTPGroup({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn('input-otp-group', className)} {...props} />;
}

export function InputOTPSlot({
  index,
  className,
  masked = true,
  ...props
}: React.HTMLAttributes<HTMLDivElement> & { index: number; masked?: boolean }) {
  const inputContext = React.useContext(OTPInputContext);
  const slot = inputContext.slots[index];
  const visibleChar = slot?.char ? (masked ? '•' : slot.char) : '';

  return (
    <div
      className={cn(
        'input-otp-slot',
        slot?.isActive && 'is-active',
        slot?.hasFakeCaret && 'has-caret',
        className,
      )}
      {...props}
    >
      {visibleChar}
      {slot?.hasFakeCaret ? <span className="input-otp-caret" /> : null}
    </div>
  );
}
