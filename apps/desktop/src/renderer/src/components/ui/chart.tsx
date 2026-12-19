import React from 'react';
import { ResponsiveContainer, Tooltip } from 'recharts';
import { cn } from '../../lib/utils';

export type ChartConfig = Record<
  string,
  {
    label?: React.ReactNode;
    color?: string;
  }
>;

type ChartContainerProps = React.ComponentProps<'div'> & {
  config: ChartConfig;
  children: React.ComponentProps<typeof ResponsiveContainer>['children'];
};

export function ChartContainer({
  className,
  children,
  config,
  ref,
  style,
  ...props
}: ChartContainerProps) {
  const colorVars = Object.entries(config).reduce(
    (vars, [key, value]) => {
      if (value.color) vars[`--color-${key}`] = value.color;
      return vars;
    },
    {} as Record<string, string>,
  );

  return (
    <div
      className={cn(
        'flex aspect-video justify-center text-xs [&_.recharts-cartesian-axis-tick_text]:fill-muted-foreground [&_.recharts-cartesian-grid_line]:stroke-border [&_.recharts-curve.recharts-tooltip-cursor]:stroke-border [&_.recharts-dot[stroke="#fff"]]:stroke-transparent [&_.recharts-layer]:outline-none [&_.recharts-sector]:outline-none [&_.recharts-surface]:outline-none',
        className,
      )}
      ref={ref}
      style={{ ...colorVars, ...style }}
      {...props}
    >
      <ResponsiveContainer>{children}</ResponsiveContainer>
    </div>
  );
}

export const ChartTooltip = Tooltip;
