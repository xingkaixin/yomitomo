import { HugeiconsIcon } from '@hugeicons/react';
import {
  Add01Icon,
  Copy01Icon,
  Delete02Icon,
  MoreHorizontalIcon,
  PencilIcon,
} from '@hugeicons/core-free-icons';
import { useReducer, type KeyboardEvent } from 'react';
import { isChatGptOAuthProvider, type LlmProvider } from '@yomitomo/shared';
import { providerLogoMap } from './app-settings-provider-assets';
import { useTranslation } from 'react-i18next';
import { providerDisplayName } from '../i18n/app-i18n-labels';
import { SettingsConfirmDialog } from './app-settings-confirm-dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '../components/ui/dropdown-menu';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { IconButton } from '../components/ui/icon-button';
import { MiddleEllipsisText } from '../components/ui/middle-ellipsis';

export function ProviderList({
  providers,
  usedProviderIds,
  onClone,
  onCreate,
  onDelete,
  onEdit,
}: {
  providers: LlmProvider[];
  usedProviderIds: ReadonlySet<string>;
  onClone: (provider: LlmProvider) => void;
  onCreate: () => void;
  onDelete: (id: string) => void;
  onEdit: (provider: LlmProvider) => void;
}) {
  const { t } = useTranslation();
  return (
    <section className="provider-card-section" aria-label={t('settings.models.listAria')}>
      <div className="provider-card-grid">
        {providers.map((provider) => (
          <ProviderCard
            key={provider.id}
            provider={provider}
            used={usedProviderIds.has(provider.id)}
            onClone={onClone}
            onDelete={onDelete}
            onEdit={onEdit}
          />
        ))}
        <CreateProviderCard onCreate={onCreate} />
      </div>
    </section>
  );
}

function CreateProviderCard({ onCreate }: { onCreate: () => void }) {
  const { t } = useTranslation();
  function createFromKeyboard(event: KeyboardEvent<HTMLElement>) {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    event.preventDefault();
    onCreate();
  }

  return (
    <article
      className="provider-card provider-create-card"
      role="button"
      tabIndex={0}
      aria-label={t('settings.models.addProviderAria')}
      onClick={onCreate}
      onKeyDown={createFromKeyboard}
    >
      <header className="provider-card-header">
        <div className="provider-card-identity">
          <span className="provider-create-logo">
            <HugeiconsIcon icon={Add01Icon} size={18} />
          </span>
          <h4>{t('settings.models.addProvider')}</h4>
        </div>
      </header>
      <footer className="provider-card-footer">
        <span className="provider-card-footnote">{t('settings.models.addProviderFootnote')}</span>
      </footer>
    </article>
  );
}

function ProviderCard({
  provider,
  used,
  onClone,
  onDelete,
  onEdit,
}: {
  provider: LlmProvider;
  used: boolean;
  onClone: (provider: LlmProvider) => void;
  onDelete: (id: string) => void;
  onEdit: (provider: LlmProvider) => void;
}) {
  const { t } = useTranslation();
  const [{ confirmOpen, menuOpen }, dispatch] = useReducer(providerCardReducer, {
    confirmOpen: false,
    menuOpen: false,
  });
  const logo =
    providerLogoMap[provider.logo || 'anthropic.png'] || providerLogoMap['anthropic.png'];
  const displayName = providerDisplayName(provider);

  function editProvider() {
    dispatch({ type: 'menuOpenChanged', open: false });
    onEdit(provider);
  }

  function cloneProvider() {
    dispatch({ type: 'menuOpenChanged', open: false });
    onClone(provider);
  }

  function confirmDelete() {
    dispatch({ type: 'deleteDismissed' });
    onDelete(provider.id);
  }

  function editFromKeyboard(event: KeyboardEvent<HTMLElement>) {
    if (event.target !== event.currentTarget) return;
    if (event.key !== 'Enter' && event.key !== ' ') return;
    event.preventDefault();
    onEdit(provider);
  }

  return (
    <article
      className={
        menuOpen ? 'provider-card is-interactive is-menu-open' : 'provider-card is-interactive'
      }
      role="button"
      tabIndex={0}
      onClick={() => onEdit(provider)}
      onKeyDown={editFromKeyboard}
    >
      <header className="provider-card-header">
        <div className="provider-card-identity">
          <img className="provider-card-logo" src={logo} alt="" />
          <ReaderTooltip align="start" content={displayName} onlyWhenTruncated>
            <h4>{displayName}</h4>
          </ReaderTooltip>
        </div>
        {used ? <span className="provider-used-label">{t('settings.models.used')}</span> : null}
      </header>
      <footer className="provider-card-footer">
        <MiddleEllipsisText
          className="provider-card-model"
          mode="identifier"
          value={provider.modelName}
        />
        <DropdownMenu
          open={menuOpen}
          onOpenChange={(open) => dispatch({ type: 'menuOpenChanged', open })}
        >
          <div className="provider-card-actions" onClick={(event) => event.stopPropagation()}>
            <DropdownMenuTrigger asChild>
              <IconButton
                className="provider-card-menu-button"
                aria-label={t('settings.models.openProviderMenu', { name: displayName })}
              >
                <HugeiconsIcon icon={MoreHorizontalIcon} size={16} />
              </IconButton>
            </DropdownMenuTrigger>
            <DropdownMenuContent className="provider-card-menu">
              <DropdownMenuItem asChild>
                <button type="button" onClick={editProvider}>
                  <HugeiconsIcon icon={PencilIcon} size={14} />
                  {t('settings.models.edit')}
                </button>
              </DropdownMenuItem>
              <DropdownMenuItem asChild>
                <button type="button" onClick={cloneProvider}>
                  <HugeiconsIcon icon={Copy01Icon} size={14} />
                  {t('settings.models.cloneProvider')}
                </button>
              </DropdownMenuItem>
              <DropdownMenuItem asChild>
                <button
                  className="provider-delete-menu-item"
                  type="button"
                  aria-label={t('settings.models.deleteProviderAria', { name: displayName })}
                  onClick={() => dispatch({ type: 'deleteRequested' })}
                >
                  <HugeiconsIcon icon={Delete02Icon} size={14} />
                  {t('settings.models.deleteProvider')}
                </button>
              </DropdownMenuItem>
            </DropdownMenuContent>
          </div>
        </DropdownMenu>
      </footer>
      <div onClick={(event) => event.stopPropagation()}>
        <SettingsConfirmDialog
          cancelLabel={t('settings.confirm.cancel')}
          confirmLabel={t('settings.models.deleteProviderConfirm')}
          description={
            isChatGptOAuthProvider(provider)
              ? t('settings.models.deleteChatGptProviderConfirmDescription')
              : t('settings.models.deleteProviderConfirmDescription')
          }
          open={confirmOpen}
          title={t('settings.models.deleteProviderConfirmTitle', { name: displayName })}
          onCancel={() => dispatch({ type: 'deleteDismissed' })}
          onConfirm={confirmDelete}
        />
      </div>
    </article>
  );
}

type ProviderCardState = { confirmOpen: boolean; menuOpen: boolean };

type ProviderCardEvent =
  | { type: 'deleteDismissed' }
  | { type: 'deleteRequested' }
  | { type: 'menuOpenChanged'; open: boolean };

function providerCardReducer(state: ProviderCardState, event: ProviderCardEvent) {
  switch (event.type) {
    case 'deleteDismissed':
      return { ...state, confirmOpen: false };
    case 'deleteRequested':
      return { confirmOpen: true, menuOpen: false };
    case 'menuOpenChanged':
      return { ...state, menuOpen: event.open };
  }
}
