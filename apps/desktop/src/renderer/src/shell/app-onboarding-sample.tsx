import { Fragment, useReducer } from 'react';
import { HugeiconsIcon } from '@hugeicons/react';
import { ArrowRight01Icon, PencilEdit01Icon, Tick01Icon } from '@hugeicons/core-free-icons';
import type { UiLanguage } from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import rabbit from '../assets/onboarding/rabbit-peek.webp';
import { Button } from '../components/ui/button';
import { Textarea } from '../components/ui/textarea';
import { resolveAgentPersonaAssets } from '../settings/agent-persona-assets';
import { personalitiesForKind } from '../settings/app-settings';
import { SettingsConfirmDialog } from '../settings/app-settings-confirm-dialog';

const paragraphs = [
  ['moon', 'friend'],
  ['awake', 'walk'],
  ['water'],
  ['night', 'trees', 'leisure'],
] as const;
type Passage = (typeof paragraphs)[number][number];
type Note = { saved?: string; draft?: string };
type State = {
  selected?: Passage;
  notes: Partial<Record<Passage, Note>>;
  example: boolean;
  confirming: boolean;
};
type Event =
  | { type: 'mark'; passage: Passage }
  | { type: 'write'; text: string }
  | {
      type:
        | 'edit'
        | 'cancel'
        | 'save'
        | 'toggleExample'
        | 'requestRemoval'
        | 'cancelRemoval'
        | 'remove';
    };

function reducer(state: State, event: Event): State {
  if (event.type === 'mark') {
    const selected = event.passage;
    return {
      ...state,
      selected,
      example: false,
      notes: { ...state.notes, [selected]: state.notes[selected] ?? {} },
    };
  }
  const { selected } = state;
  if (!selected) return state;
  const note = state.notes[selected];
  const update = (next: Note) => ({ ...state, notes: { ...state.notes, [selected]: next } });
  switch (event.type) {
    case 'edit':
      return update({ ...note, draft: note?.saved });
    case 'write':
      return update({ ...note, draft: event.text });
    case 'save':
      return update({ saved: note?.draft });
    case 'cancel':
      return update({ saved: note?.saved });
    case 'toggleExample':
      return { ...state, example: !state.example };
    case 'requestRemoval':
      return { ...state, confirming: true };
    case 'cancelRemoval':
      return { ...state, confirming: false };
    case 'remove': {
      const notes = { ...state.notes };
      delete notes[selected];
      return { notes, example: false, confirming: false };
    }
  }
}

export function OnboardingSample({ active, language }: { active: boolean; language: UiLanguage }) {
  const { t } = useTranslation();
  const [{ selected, notes, example, confirming }, dispatch] = useReducer(reducer, {
    notes: {},
    example: false,
    confirming: false,
  });
  if (!active) return null;
  const note = selected ? notes[selected] : undefined;
  const assistant = personalitiesForKind('annotation', language).find(
    ({ id }) => id === 'reading-partner',
  );
  const avatar = (
    <img
      width={26}
      height={26}
      className="rounded-full"
      alt=""
      src={resolveAgentPersonaAssets(language, 'reading-partner')?.avatar}
    />
  );

  return (
    <main className="onboarding-reader">
      <article className="onboarding-page">
        <h1>{t('onboarding.book')}</h1>
        <p className="onboarding-author">{t('onboarding.author')}</p>
        <div className="onboarding-text">
          {paragraphs.map((group) => (
            <p key={group[0]}>
              {group.map((id, index) => (
                <Fragment key={id}>
                  {language === 'en' && index > 0 ? ' ' : null}
                  <span
                    role="button"
                    tabIndex={0}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter' || event.key === ' ') {
                        event.preventDefault();
                        dispatch({ type: 'mark', passage: id });
                      }
                    }}
                    aria-pressed={Boolean(notes[id])}
                    aria-current={id === selected}
                    onClick={() => dispatch({ type: 'mark', passage: id })}
                  >
                    {t(`onboarding.passages.${id}.text`)}
                  </span>
                </Fragment>
              ))}
            </p>
          ))}
        </div>
        <div className="onboarding-folio" aria-hidden="true">
          1
        </div>
      </article>
      <aside>
        {!selected ? (
          <div className="onboarding-hint">
            <img src={rabbit} alt="" />
            <h2>{t('onboarding.mark')}</h2>
            <p>{t('onboarding.hint')}</p>
            <Button
              variant="secondary"
              onClick={() => dispatch({ type: 'mark', passage: 'awake' })}
            >
              <HugeiconsIcon icon={PencilEdit01Icon} size={18} />
              {t('onboarding.try')}
            </Button>
          </div>
        ) : (
          <>
            <section className="onboarding-note">
              <div className="flex items-center justify-between">
                <span className="onboarding-marked">
                  <HugeiconsIcon icon={Tick01Icon} size={17} />
                  {t('onboarding.marked')}
                </span>
                <Button
                  variant="ghost"
                  onClick={() =>
                    dispatch({ type: note?.saved || note?.draft ? 'requestRemoval' : 'remove' })
                  }
                >
                  {t('onboarding.remove')}
                </Button>
              </div>
              <blockquote>{t(`onboarding.passages.${selected}.text`)}</blockquote>
              {note?.saved && note.draft === undefined ? (
                <>
                  <p className="onboarding-saved">{note.saved}</p>
                  <div className="flex items-center justify-between">
                    <span role="status">{t('onboarding.saved')}</span>
                    <Button variant="ghost" onClick={() => dispatch({ type: 'edit' })}>
                      {t('onboarding.edit')}
                    </Button>
                  </div>
                </>
              ) : (
                <>
                  <Textarea
                    key={selected}
                    aria-label={t('onboarding.write')}
                    rows={2}
                    placeholder={t('onboarding.write')}
                    value={note?.draft ?? ''}
                    onChange={(e) => dispatch({ type: 'write', text: e.target.value })}
                  />
                  <div className="mt-3 flex justify-end gap-2">
                    {note?.saved && (
                      <Button variant="ghost" onClick={() => dispatch({ type: 'cancel' })}>
                        {t('common.cancel')}
                      </Button>
                    )}
                    <Button
                      disabled={!note?.draft?.trim()}
                      onClick={() => dispatch({ type: 'save' })}
                    >
                      {t('onboarding.save')}
                    </Button>
                  </div>
                </>
              )}
              <div className="onboarding-example">
                {example ? (
                  <div className="flex items-center justify-between">
                    <span className="flex items-center gap-2">
                      {avatar}
                      {assistant?.name}
                      <small>{t('onboarding.example')}</small>
                    </span>
                    <Button variant="ghost" onClick={() => dispatch({ type: 'toggleExample' })}>
                      {t('onboarding.hide')}
                    </Button>
                  </div>
                ) : (
                  <Button variant="secondary" onClick={() => dispatch({ type: 'toggleExample' })}>
                    {avatar}
                    {t('onboarding.show')}
                    <HugeiconsIcon icon={ArrowRight01Icon} size={16} />
                  </Button>
                )}
                {example && (
                  <>
                    <p className="mb-2 mt-3 font-medium">
                      {t(`onboarding.passages.${selected}.question`)}
                    </p>
                    <p>{t(`onboarding.passages.${selected}.answer`)}</p>
                  </>
                )}
              </div>
            </section>
            {example && <p className="onboarding-explain">{t('onboarding.aiNote')}</p>}
            <SettingsConfirmDialog
              open={confirming}
              cancelLabel={t('common.cancel')}
              confirmLabel={t('onboarding.remove')}
              title={t('readerUi.deleteAnnotationConfirmTitle')}
              description={t('onboarding.removeNote')}
              onCancel={() => dispatch({ type: 'cancelRemoval' })}
              onConfirm={() => dispatch({ type: 'remove' })}
            />
          </>
        )}
      </aside>
    </main>
  );
}
