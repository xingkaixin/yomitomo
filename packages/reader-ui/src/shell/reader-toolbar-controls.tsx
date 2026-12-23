import { HugeiconsIcon } from '@hugeicons/react';
import {
  Add01Icon,
  ArrowHorizontalIcon,
  CaseSensitiveIcon,
  MinusSignIcon,
  PaintBoardIcon,
} from '@hugeicons/core-free-icons';
import type React from 'react';
import { useId, useReducer, useRef } from 'react';
import { SlideNumber } from '../components/ui/animated-number';
import {
  readerBackgroundOptions,
  readerBackgroundTone,
  readerLineColorOptions,
} from '../reader-settings';
import type { ReaderSettings } from '../reader-types';
import { Popover, PopoverContent, PopoverTrigger } from '../components/ui/popover';
import { Radio } from '@base-ui/react/radio';
import { RadioGroup } from '@base-ui/react/radio-group';
import { ReaderTooltip } from '../shared/reader-component-primitives';

export type ReaderAnnotationLineControl = {
  colors: readonly string[];
  value: string;
  onChange: (color: string) => void;
};

export function ReaderSettingsToolbarControls({
  annotationLine,
  labels = defaultToolbarLabels,
  settings,
  onChange,
}: {
  annotationLine?: ReaderAnnotationLineControl;
  labels?: ReaderToolbarLabels;
  settings: ReaderSettings;
  onChange: (settings: ReaderSettings) => void;
}) {
  return (
    <>
      <ReaderToolbarSliderPopover
        icon={<HugeiconsIcon icon={CaseSensitiveIcon} size={17} />}
        label={labels.fontSize}
        max={28}
        min={16}
        step={1}
        unit="px"
        value={settings.fontSize}
        onChange={(fontSize) => onChange({ ...settings, fontSize })}
      />
      <ReaderToolbarSliderPopover
        icon={<HugeiconsIcon icon={ArrowHorizontalIcon} size={16} />}
        label={labels.articleWidth}
        max={1080}
        min={600}
        step={40}
        unit="px"
        value={settings.contentWidth}
        onChange={(contentWidth) => onChange({ ...settings, contentWidth })}
      />
      <ReaderToolbarAppearancePopover
        annotationLine={annotationLine}
        labels={labels}
        settings={settings}
        onChange={onChange}
      />
    </>
  );
}

export type ReaderToolbarLabels = {
  annotationColor: string;
  appearance: string;
  articleWidth: string;
  distillationColor: string;
  fontSize: string;
  paper: string;
  paperName?: (label: string) => string;
};

const defaultToolbarLabels: ReaderToolbarLabels = {
  annotationColor: '批注划线',
  appearance: '阅读外观',
  articleWidth: '文章宽度',
  distillationColor: '沉淀划线',
  fontSize: '字号',
  paper: '纸张',
};

export function ReaderToolbarAppearancePopover({
  annotationLine,
  extraSections,
  labels = defaultToolbarLabels,
  showPaper = true,
  settings,
  onChange,
}: {
  annotationLine?: ReaderAnnotationLineControl;
  extraSections?: React.ReactNode;
  labels?: ReaderToolbarLabels;
  showPaper?: boolean;
  settings: ReaderSettings;
  onChange: (settings: ReaderSettings) => void;
}) {
  const [open, dispatch] = useReducer(sliderPopoverReducer, false);
  const popoverId = useId();
  const tone = readerBackgroundTone(settings.backgroundColor);
  const paperName = labels.paperName ?? ((label: string) => label);

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen) => dispatch({ type: 'openChanged', open: nextOpen })}
    >
      <ReaderTooltip content={labels.appearance} side="bottom">
        <PopoverTrigger asChild>
          <button
            aria-controls={popoverId}
            aria-expanded={open}
            aria-label={labels.appearance}
            className={open ? 'reader-icon-button is-active' : 'reader-icon-button'}
            type="button"
          >
            <HugeiconsIcon icon={PaintBoardIcon} size={16} />
          </button>
        </PopoverTrigger>
      </ReaderTooltip>
      <PopoverContent className="reader-toolbar-popover reader-appearance-popover" id={popoverId}>
        {showPaper ? (
          <div className="reader-appearance-section">
            <span className="reader-appearance-label">{labels.paper}</span>
            <RadioGroup
              aria-label={labels.paper}
              className="reader-appearance-swatches"
              value={settings.backgroundColor}
              onValueChange={(backgroundColor) => {
                if (typeof backgroundColor === 'string') {
                  onChange({ ...settings, backgroundColor });
                }
              }}
            >
              {readerBackgroundOptions
                .filter((paper) => paper.tone === tone)
                .map((paper) => (
                  <Radio.Root
                    aria-label={paperName(paper.label)}
                    className="reader-appearance-paper"
                    key={paper.value}
                    style={{ background: paper.value, color: paper.ink }}
                    value={paper.value}
                  >
                    文
                  </Radio.Root>
                ))}
            </RadioGroup>
          </div>
        ) : null}
        {annotationLine ? (
          <ReaderLineColorSection
            colors={annotationLine.colors}
            label={labels.annotationColor}
            value={annotationLine.value}
            onChange={annotationLine.onChange}
          />
        ) : null}
        <ReaderLineColorSection
          colors={readerLineColorOptions}
          label={labels.distillationColor}
          value={settings.distillationColor}
          onChange={(distillationColor) => onChange({ ...settings, distillationColor })}
        />
        {extraSections}
      </PopoverContent>
    </Popover>
  );
}

function ReaderLineColorSection({
  colors,
  label,
  value,
  onChange,
}: {
  colors: readonly string[];
  label: string;
  value: string;
  onChange: (color: string) => void;
}) {
  return (
    <div className="reader-appearance-section">
      <span className="reader-appearance-label">{label}</span>
      <RadioGroup
        aria-label={label}
        className="reader-appearance-swatches"
        value={value}
        onValueChange={(color) => {
          if (typeof color === 'string') {
            onChange(color);
          }
        }}
      >
        {colors.map((color, index) => (
          <Radio.Root
            aria-label={`${label} ${index + 1}`}
            className="reader-appearance-line"
            key={color}
            style={{ '--reader-swatch': color } as React.CSSProperties}
            value={color}
          />
        ))}
      </RadioGroup>
    </div>
  );
}

export function ReaderToolbarSliderPopover({
  footer,
  icon,
  label,
  max,
  min,
  step,
  unit = '',
  value,
  onChange,
}: {
  footer?: React.ReactNode;
  icon: React.ReactNode;
  label: string;
  max: number;
  min: number;
  step: number;
  unit?: string;
  value: number;
  onChange: (value: number) => void;
}) {
  const [open, dispatch] = useReducer(sliderPopoverReducer, false);
  const draggingRef = useRef(false);
  const popoverId = useId();
  const percent = ((value - min) / Math.max(1, max - min)) * 100;
  const roundedValue = Math.round(value);

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) draggingRef.current = false;
        dispatch({ type: 'openChanged', open: nextOpen });
      }}
    >
      <ReaderTooltip content={label} side="bottom">
        <PopoverTrigger asChild>
          <button
            aria-controls={popoverId}
            aria-expanded={open}
            aria-label={label}
            className={open ? 'reader-icon-button is-active' : 'reader-icon-button'}
            type="button"
          >
            {icon}
          </button>
        </PopoverTrigger>
      </ReaderTooltip>
      <PopoverContent className="reader-toolbar-popover" id={popoverId}>
        <div className="reader-toolbar-popover-slider-row">
          <button
            aria-label={`减少${label}`}
            className="reader-toolbar-popover-step"
            type="button"
            onClick={() => {
              draggingRef.current = false;
              onChange(Math.max(min, value - step));
            }}
          >
            <HugeiconsIcon icon={MinusSignIcon} size={16} />
          </button>
          <input
            aria-label={label}
            className="reader-toolbar-popover-slider"
            max={max}
            min={min}
            step={step}
            style={{ '--reader-toolbar-slider-percent': `${percent}%` } as React.CSSProperties}
            type="range"
            value={value}
            onPointerDown={() => {
              draggingRef.current = true;
            }}
            onPointerUp={() => {
              draggingRef.current = false;
            }}
            onBlur={() => {
              draggingRef.current = false;
            }}
            onChange={(event) => {
              draggingRef.current = true;
              onChange(Number(event.currentTarget.value));
            }}
          />
          <button
            aria-label={`增加${label}`}
            className="reader-toolbar-popover-step"
            type="button"
            onClick={() => {
              draggingRef.current = false;
              onChange(Math.min(max, value + step));
            }}
          >
            <HugeiconsIcon icon={Add01Icon} size={16} />
          </button>
          <strong>
            <SlideNumber instant={draggingRef.current} value={roundedValue} />
            {unit}
          </strong>
        </div>
        {footer}
      </PopoverContent>
    </Popover>
  );
}

type SliderPopoverEvent = { type: 'openChanged'; open: boolean };

function sliderPopoverReducer(_open: boolean, event: SliderPopoverEvent) {
  return event.open;
}
