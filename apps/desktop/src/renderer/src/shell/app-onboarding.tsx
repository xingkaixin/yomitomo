import { useReducer } from 'react';
import { HugeiconsIcon } from '@hugeicons/react';
import {
  Add01Icon,
  ArrowLeft01Icon,
  ArrowRight01Icon,
  Book02Icon,
  BookOpen01Icon,
  Cancel01Icon,
  Globe02Icon,
  Link01Icon,
  LockKeyIcon,
  Moon02Icon,
  Pdf01Icon,
  Sun03Icon,
  VolumeHighIcon,
  VolumeOffIcon,
} from '@hugeicons/core-free-icons';
import {
  errorMessageOrFallback,
  normalizeUiLanguage,
  type AppSettingsPatch,
  type DesktopStore,
  type ResolvedAppSettings,
} from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import type { AppMenuCommand } from '../../../app-menu-types';
import rabbit from '../assets/onboarding/rabbit-peek.webp';
import { Button } from '../components/ui/button';
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
  DialogTrigger,
} from '../components/ui/dialog';
import { IconButton } from '../components/ui/icon-button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../components/ui/select';
import { useOnboardingMusic } from '../sound/onboarding-music';
import { useReaderThemeController } from '../theme/use-reader-theme-controller';
import { OnboardingSample } from './app-onboarding-sample';

const languages = { 'zh-CN': '简体中文', en: 'English', ja: '日本語' };
const sources = [
  { command: 'import-ebook', label: 'ebookTitle', icon: Book02Icon },
  { command: 'import-pdf', label: 'pdfTitle', icon: Pdf01Icon },
  { command: 'import-web', label: 'webTitle', icon: Link01Icon },
] as const;

type State = { reading: boolean; busy: boolean; error: string };
type Event = { type: 'open' | 'back' | 'saving' | 'saved' } | { type: 'failed'; error: string };

function reducer(state: State, event: Event): State {
  switch (event.type) {
    case 'open':
      return { ...state, reading: true };
    case 'back':
      return { ...state, reading: false };
    case 'saving':
      return { ...state, busy: true, error: '' };
    case 'saved':
      return { ...state, busy: false };
    case 'failed':
      return { ...state, busy: false, error: event.error };
  }
}

export function OnboardingFlow({
  onSaveSettings,
  onStartReading,
  settings,
}: {
  onSaveSettings: (settings: AppSettingsPatch) => Promise<DesktopStore>;
  onStartReading: (command?: AppMenuCommand) => void;
  settings: ResolvedAppSettings;
}) {
  const { i18n, t } = useTranslation();
  const language = normalizeUiLanguage(i18n.resolvedLanguage);
  const [{ reading, busy, error }, dispatch] = useReducer(reducer, {
    reading: false,
    busy: false,
    error: '',
  });
  const music = useOnboardingMusic(settings);
  const theme = useReaderThemeController();
  const dark = theme.tone === 'dark';

  async function save(patch: AppSettingsPatch, command?: AppMenuCommand) {
    dispatch({ type: 'saving' });
    try {
      await onSaveSettings(patch);
      if (patch.onboardingCompletedAt) onStartReading(command);
      else dispatch({ type: 'saved' });
    } catch (cause) {
      dispatch({
        type: 'failed',
        error: errorMessageOrFallback(
          cause,
          t(patch.uiLanguage ? 'onboarding.languageFailed' : 'onboarding.enterFailed'),
        ),
      });
    }
  }

  function finish(command?: AppMenuCommand) {
    void save({ onboardingCompletedAt: new Date().toISOString() }, command);
  }

  const imports = (
    <div className="onboarding-imports">
      {sources.map(({ command, label, icon }) => (
        <Button key={command} variant="ghost" disabled={busy} onClick={() => finish(command)}>
          <HugeiconsIcon icon={icon} size={20} />
          <span className="mr-auto">{t(`library.empty.entry.${label}`)}</span>
          {command === 'import-ebook' && <small>EPUB / AZW3 / MOBI</small>}
          <HugeiconsIcon icon={ArrowRight01Icon} size={16} />
        </Button>
      ))}
    </div>
  );
  const message = error && (
    <p role="alert" className="text-sm text-destructive">
      {error}
    </p>
  );

  return (
    <section className="onboarding-screen" lang={language} aria-label={t('onboarding.ariaLabel')}>
      <header className="onboarding-header">
        {reading ? (
          <div className="flex items-center gap-4">
            <Button variant="ghost" onClick={() => dispatch({ type: 'back' })}>
              <HugeiconsIcon icon={ArrowLeft01Icon} size={18} />
              {t('onboarding.back')}
            </Button>
            <span className="onboarding-caption">Yomitomo　/　{t('onboarding.sample')}</span>
          </div>
        ) : (
          <span className="onboarding-brand">Yomitomo</span>
        )}
        <div className="onboarding-tools">
          {music.enabled && (
            <IconButton
              aria-label={t(music.playing ? 'onboarding.muteMusic' : 'onboarding.unmuteMusic')}
              onClick={music.toggle}
            >
              <HugeiconsIcon icon={music.playing ? VolumeHighIcon : VolumeOffIcon} size={18} />
            </IconButton>
          )}
          <IconButton
            aria-label={t(dark ? 'onboarding.light' : 'onboarding.dark')}
            onClick={() => void theme.selectThemePreference(dark ? 'light' : 'dark')}
          >
            <HugeiconsIcon icon={dark ? Sun03Icon : Moon02Icon} size={18} />
          </IconButton>
          <span className="onboarding-divider" />
          <Select
            value={language}
            items={languages}
            disabled={busy}
            onValueChange={(value) => void save({ uiLanguage: normalizeUiLanguage(value) })}
          >
            <SelectTrigger aria-label={t('settings.general.languageTitle')}>
              <HugeiconsIcon icon={Globe02Icon} size={18} />
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end">
              {Object.entries(languages).map(([id, name]) => (
                <SelectItem key={id} value={id}>
                  {name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </header>
      {!reading && (
        <main className="onboarding-desk">
          <div className="onboarding-stage">
            <button
              type="button"
              className="onboarding-book"
              aria-label={t('onboarding.open')}
              onClick={() => dispatch({ type: 'open' })}
            >
              <img src={rabbit} alt="" />
              <span className="onboarding-tail" />
              <span className="onboarding-cover" lang="zh-CN">
                <span>记承天寺夜游</span>
                <span>苏轼</span>
                <span>Yomitomo</span>
              </span>
            </button>
          </div>
          <section>
            <h1>{t('onboarding.title')}</h1>
            <p className="onboarding-intro">{t('onboarding.description')}</p>
            <Button className="onboarding-open" onClick={() => dispatch({ type: 'open' })}>
              <HugeiconsIcon icon={BookOpen01Icon} size={21} />
              {t('onboarding.open')}
            </Button>
            <div className="onboarding-alt">{t('onboarding.orImport')}</div>
            {imports}
          </section>
        </main>
      )}
      <OnboardingSample active={reading} language={language} />
      <footer className="onboarding-footer">
        <span className="flex items-center gap-2">
          <HugeiconsIcon icon={LockKeyIcon} size={17} />
          {t(reading ? 'onboarding.temporary' : 'onboarding.local')}
        </span>
        {message}
        <div className="flex items-center gap-3">
          {reading && (
            <Dialog>
              <DialogTrigger asChild>
                <Button variant="ghost" disabled={busy}>
                  <HugeiconsIcon icon={Add01Icon} size={18} />
                  {t('onboarding.import')}
                </Button>
              </DialogTrigger>
              <DialogPortal>
                <DialogOverlay className="settings-confirm-dialog-overlay">
                  <DialogContent className="onboarding-source-dialog" lang={language}>
                    <div className="flex items-center justify-between">
                      <DialogTitle>{t('onboarding.import')}</DialogTitle>
                      <DialogClose asChild>
                        <IconButton aria-label={t('common.cancel')}>
                          <HugeiconsIcon icon={Cancel01Icon} size={18} />
                        </IconButton>
                      </DialogClose>
                    </div>
                    {imports}
                    {message}
                  </DialogContent>
                </DialogOverlay>
              </DialogPortal>
            </Dialog>
          )}
          <Button
            variant={reading ? 'default' : 'ghost'}
            busy={busy}
            busyLabel={t('onboarding.entering')}
            disabled={busy}
            onClick={() => finish()}
          >
            {t(reading ? 'onboarding.library' : 'onboarding.enter')}
            {!reading && <HugeiconsIcon icon={ArrowRight01Icon} size={18} />}
          </Button>
        </div>
      </footer>
    </section>
  );
}
