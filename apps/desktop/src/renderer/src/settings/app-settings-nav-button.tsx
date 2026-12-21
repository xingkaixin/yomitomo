import type { ReactNode } from 'react';

export function SettingsNavButton({
  active,
  badge,
  icon,
  label,
  onClick,
}: {
  active: boolean;
  badge?: ReactNode;
  icon?: ReactNode;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      aria-current={active ? 'page' : undefined}
      className={active ? 'settings-nav-item is-active' : 'settings-nav-item'}
      type="button"
      onClick={onClick}
    >
      {icon ? icon : null}
      <span>{label}</span>
      {badge ? <span className="settings-nav-item-badge">{badge}</span> : null}
    </button>
  );
}
