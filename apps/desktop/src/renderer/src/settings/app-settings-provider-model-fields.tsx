import { HugeiconsIcon } from '@hugeicons/react';
import {
  Add01Icon,
  ArrowDown01Icon,
  Delete02Icon,
  KeyboardIcon,
  PencilIcon,
  Refresh01Icon,
  Tick01Icon,
  ViewIcon,
  ViewOffIcon,
} from '@hugeicons/core-free-icons';
import { useMemo, useReducer, useRef } from 'react';
import type { ProviderDraft } from './app-settings';
import { Button } from '../components/ui/button';
import { Field } from '../components/ui/field';
import { Input } from '../components/ui/input';
import { Popover, PopoverContent, PopoverTrigger } from '../components/ui/popover';
import { SearchInput } from '../components/ui/search-input';
import { useTranslation } from 'react-i18next';

export function ProviderModelFields({
  className,
  draft,
  modelError,
  modelLoading,
  modelNotice,
  presetModels,
  visibleModels,
  onChange,
  onFetchModels,
}: {
  className?: string;
  draft: ProviderDraft;
  modelError: string;
  modelLoading: boolean;
  modelNotice: string;
  presetModels: string[];
  visibleModels: string[];
  onChange: (draft: ProviderDraft) => void;
  onFetchModels: () => void;
}) {
  const { t } = useTranslation();

  function updateModels(nextModels: string[], preferredModelName?: string) {
    const modelNames = mergeModelNames(nextModels);
    const currentModelName = preferredModelName || draft.modelName || '';
    onChange({
      ...draft,
      modelInputMode: 'list',
      modelName: modelNames.includes(currentModelName) ? currentModelName : modelNames[0] || '',
      modelNames,
    });
  }

  function selectModel(modelName: string) {
    updateModels(visibleModels, modelName);
  }

  function addCustomModel(modelName: string) {
    updateModels(mergeModelNames(visibleModels, [modelName]), modelName);
  }

  function updateCustomModel(modelName: string, nextModelName: string) {
    if (presetModels.includes(modelName)) return;
    const normalizedModelName = nextModelName.trim();
    if (!normalizedModelName) {
      deleteCustomModel(modelName);
      return;
    }
    const nextModels = mergeModelNames(
      visibleModels.map((item) => (item === modelName ? normalizedModelName : item)),
    );
    updateModels(nextModels, draft.modelName === modelName ? normalizedModelName : draft.modelName);
  }

  function deleteCustomModel(modelName: string) {
    if (presetModels.includes(modelName)) return;
    if (visibleModels.length <= 1) return;
    updateModels(
      visibleModels.filter((item) => item !== modelName),
      draft.modelName === modelName ? undefined : draft.modelName,
    );
  }

  function hidePresetModel(modelName: string) {
    if (!presetModels.includes(modelName)) return;
    if (visibleModels.length <= 1) return;
    updateModels(
      visibleModels.filter((item) => item !== modelName),
      draft.modelName === modelName ? undefined : draft.modelName,
    );
  }

  function showPresetModel(modelName: string) {
    if (!presetModels.includes(modelName)) return;
    updateModels(
      restorePresetModel(visibleModels, presetModels, modelName),
      draft.modelName || modelName,
    );
  }

  return (
    <Field id="provider-model" className={className} label={t('settings.models.model')}>
      <div className="provider-model-field">
        <ProviderModelPicker
          id="provider-model"
          labelledBy="provider-model-label"
          modelLoading={modelLoading}
          modelName={draft.modelName || ''}
          models={visibleModels}
          presetModels={presetModels}
          onAddCustomModel={addCustomModel}
          onChange={selectModel}
          onDeleteCustomModel={deleteCustomModel}
          onFetchModels={onFetchModels}
          onHidePresetModel={hidePresetModel}
          onShowPresetModel={showPresetModel}
          onUpdateCustomModel={updateCustomModel}
        />
      </div>
      {modelNotice ? <p className="field-inline-note">{modelNotice}</p> : null}
      {modelError ? <p className="field-inline-error">{modelError}</p> : null}
    </Field>
  );
}

function ProviderModelPicker({
  id,
  labelledBy,
  modelLoading,
  modelName,
  models,
  presetModels,
  onAddCustomModel,
  onChange,
  onDeleteCustomModel,
  onFetchModels,
  onHidePresetModel,
  onShowPresetModel,
  onUpdateCustomModel,
}: {
  id: string;
  labelledBy: string;
  modelLoading: boolean;
  modelName: string;
  models: string[];
  presetModels: string[];
  onAddCustomModel: (modelName: string) => void;
  onChange: (modelName: string) => void;
  onDeleteCustomModel: (modelName: string) => void;
  onFetchModels: () => void;
  onHidePresetModel: (modelName: string) => void;
  onShowPresetModel: (modelName: string) => void;
  onUpdateCustomModel: (modelName: string, nextModelName: string) => void;
}) {
  const { t } = useTranslation();
  const [{ customModel, editingModel, open, query }, dispatch] = useReducer(
    providerModelPickerReducer,
    initialProviderModelPickerState,
  );
  const searchRef = useRef<HTMLInputElement>(null);
  const normalizedModels = useMemo(() => mergeModelNames(models), [models]);
  const normalizedQuery = query.trim().toLowerCase();
  const filteredModels = useMemo(
    () => normalizedModels.filter((model) => model.toLowerCase().includes(normalizedQuery)),
    [normalizedModels, normalizedQuery],
  );
  const hiddenPresetModels = useMemo(
    () =>
      presetModels.filter(
        (model) =>
          !normalizedModels.includes(model) && model.toLowerCase().includes(normalizedQuery),
      ),
    [normalizedModels, normalizedQuery, presetModels],
  );

  function submitCustomModel() {
    const nextModel = customModel.trim();
    if (!nextModel) return;
    if (editingModel) onUpdateCustomModel(editingModel, nextModel);
    else onAddCustomModel(nextModel);
    dispatch({ type: 'customModelSubmitted' });
  }

  return (
    <div className="provider-model-picker">
      <Popover
        open={open}
        onOpenChange={(nextOpen) => dispatch({ type: nextOpen ? 'opened' : 'closed' })}
      >
        <PopoverTrigger asChild>
          <button
            id={id}
            aria-labelledby={labelledBy}
            className={
              open ? 'provider-model-select-trigger is-open' : 'provider-model-select-trigger'
            }
            type="button"
          >
            {modelName ? (
              <span className="provider-model-value">{modelName}</span>
            ) : (
              <span className="provider-model-placeholder">{t('settings.models.chooseModel')}</span>
            )}
            <HugeiconsIcon
              icon={ArrowDown01Icon}
              className="provider-model-trigger-icon"
              size={16}
            />
          </button>
        </PopoverTrigger>
        <PopoverContent
          align="start"
          aria-labelledby={labelledBy}
          className="provider-model-menu theme-select-content"
          collisionPadding={16}
          initialFocus={searchRef}
          positionerStyle={{ zIndex: 'var(--app-z-tooltip)' }}
          side="bottom"
          sideOffset={8}
        >
          <SearchInput
            ref={searchRef}
            containerClassName="provider-model-search"
            iconSize={14}
            label={t('settings.models.searchModel')}
            labelHidden
            value={query}
            placeholder={t('settings.models.searchModel')}
            onChange={(event) => dispatch({ type: 'queryChanged', query: event.target.value })}
          />
          <div className="provider-model-scroll">
            {filteredModels.length > 0 ? (
              <ul className="provider-model-options" aria-labelledby={labelledBy}>
                {filteredModels.map((model) => {
                  const isPreset = presetModels.includes(model);
                  const selected = modelName === model;
                  const canRemove = normalizedModels.length > 1;
                  return (
                    <li
                      className={
                        selected ? 'provider-model-option is-selected' : 'provider-model-option'
                      }
                      key={model}
                    >
                      <button
                        aria-pressed={selected}
                        className="provider-model-option-main"
                        type="button"
                        onClick={() => {
                          onChange(model);
                          dispatch({ type: 'closed' });
                        }}
                      >
                        <span className="provider-model-radio">
                          {selected ? <HugeiconsIcon icon={Tick01Icon} size={12} /> : null}
                        </span>
                        <span className="provider-model-option-name">{model}</span>
                        <span className="provider-model-option-tag">
                          {isPreset
                            ? t('settings.models.presetModelTag')
                            : t('settings.models.customModelTag')}
                        </span>
                      </button>
                      {isPreset ? (
                        <button
                          className="provider-model-row-action"
                          disabled={!canRemove}
                          type="button"
                          aria-label={t('settings.models.hidePresetModel', { model })}
                          onClick={() => onHidePresetModel(model)}
                        >
                          <HugeiconsIcon icon={ViewOffIcon} size={14} />
                        </button>
                      ) : (
                        <>
                          <button
                            className="provider-model-row-action"
                            type="button"
                            aria-label={t('settings.models.editCustomModel', { model })}
                            onClick={() => dispatch({ type: 'customModelEditStarted', model })}
                          >
                            <HugeiconsIcon icon={PencilIcon} size={14} />
                          </button>
                          <button
                            className="provider-model-row-action"
                            disabled={!canRemove}
                            type="button"
                            aria-label={t('settings.models.deleteCustomModel', { model })}
                            onClick={() => onDeleteCustomModel(model)}
                          >
                            <HugeiconsIcon icon={Delete02Icon} size={14} />
                          </button>
                        </>
                      )}
                    </li>
                  );
                })}
              </ul>
            ) : (
              <span className="provider-model-empty">
                {query.trim()
                  ? t('settings.models.noMatchedModelWithQuery', { query: query.trim() })
                  : t('settings.models.noModelsYet')}
              </span>
            )}
            {hiddenPresetModels.length > 0 ? (
              <div className="provider-model-hidden-presets">
                <span>{t('settings.models.hiddenPresetModels')}</span>
                <div>
                  {hiddenPresetModels.map((model) => (
                    <button key={model} type="button" onClick={() => onShowPresetModel(model)}>
                      <HugeiconsIcon icon={ViewIcon} size={13} />
                      {model}
                    </button>
                  ))}
                </div>
              </div>
            ) : null}
          </div>
          <div className="provider-model-menu-footer">
            <label className="provider-model-custom-input">
              <HugeiconsIcon icon={KeyboardIcon} size={15} />
              <Input
                aria-label={t('settings.models.customModelName')}
                autoComplete="off"
                placeholder={t('settings.models.customModelName')}
                value={customModel}
                onChange={(event) =>
                  dispatch({ type: 'customModelChanged', customModel: event.target.value })
                }
                onKeyDown={(event) => {
                  if (event.key === 'Enter') submitCustomModel();
                  if (event.key === 'Escape' && editingModel) {
                    event.stopPropagation();
                    dispatch({ type: 'customModelEditCancelled' });
                  }
                }}
              />
            </label>
            <Button
              className="action-button provider-model-footer-button"
              disabled={!customModel.trim()}
              size="sm"
              type="button"
              variant="secondary"
              onClick={submitCustomModel}
            >
              {editingModel ? (
                <HugeiconsIcon icon={PencilIcon} size={14} />
              ) : (
                <HugeiconsIcon icon={Add01Icon} size={14} />
              )}
              {editingModel
                ? t('settings.models.updateCustomModel')
                : t('settings.models.useCustomModel')}
            </Button>
            {editingModel ? (
              <Button
                className="action-button provider-model-footer-button"
                size="sm"
                type="button"
                variant="secondary"
                onClick={() => dispatch({ type: 'customModelEditCancelled' })}
              >
                {t('settings.models.cancelCustomModelEdit')}
              </Button>
            ) : null}
            <Button
              className="action-button provider-model-footer-button"
              disabled={modelLoading}
              size="sm"
              type="button"
              variant="secondary"
              onClick={onFetchModels}
            >
              <HugeiconsIcon icon={Refresh01Icon} size={14} />
              {modelLoading ? t('settings.models.fetchingModel') : t('settings.models.fetchModel')}
            </Button>
          </div>
        </PopoverContent>
      </Popover>
    </div>
  );
}

type ProviderModelPickerState = {
  customModel: string;
  editingModel: string;
  open: boolean;
  query: string;
};

type ProviderModelPickerEvent =
  | { type: 'closed' }
  | { type: 'customModelChanged'; customModel: string }
  | { type: 'customModelEditCancelled' }
  | { type: 'customModelEditStarted'; model: string }
  | { type: 'customModelSubmitted' }
  | { type: 'opened' }
  | { type: 'queryChanged'; query: string };

const initialProviderModelPickerState: ProviderModelPickerState = {
  customModel: '',
  editingModel: '',
  open: false,
  query: '',
};

function providerModelPickerReducer(
  state: ProviderModelPickerState,
  event: ProviderModelPickerEvent,
): ProviderModelPickerState {
  switch (event.type) {
    case 'closed':
      return { ...state, open: false };
    case 'customModelChanged':
      return { ...state, customModel: event.customModel };
    case 'customModelEditCancelled':
      return { ...state, customModel: '', editingModel: '' };
    case 'customModelEditStarted':
      return { ...state, customModel: event.model, editingModel: event.model };
    case 'customModelSubmitted':
      return { ...state, customModel: '', editingModel: '', open: false };
    case 'opened':
      return { ...state, open: true, query: '' };
    case 'queryChanged':
      return { ...state, query: event.query };
  }
}

function mergeModelNames(...groups: Array<readonly string[]>) {
  const names: string[] = [];
  for (const group of groups) {
    for (const item of group) {
      const modelName = item.trim();
      if (!modelName || names.includes(modelName)) continue;
      names.push(modelName);
    }
  }
  return names;
}

function restorePresetModel(
  visibleModels: readonly string[],
  presetModels: readonly string[],
  modelName: string,
) {
  const customModels = visibleModels.filter((item) => !presetModels.includes(item));
  const visiblePresetModels = presetModels.filter(
    (item) => item === modelName || visibleModels.includes(item),
  );
  return mergeModelNames(visiblePresetModels, customModels);
}
