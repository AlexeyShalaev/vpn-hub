import { useT } from "../lib/i18n";
import { screenAfterRoleSwitch, useNav, type ViewRole } from "../nav";
import { useStore } from "../store";
import { Icon } from "./ui";

const ROLES: readonly ViewRole[] = ["owner", "member"];
const ROLE_LABEL = { owner: "profile.roleOwner", member: "profile.roleMember" } as const;
const SWITCH_LABEL = { owner: "nav.switchToOwner", member: "nav.switchToMember" } as const;

// Смена режима из навигации: общий экран (главная, профиль) остаётся открытым,
// раздел другого режима сменяется основным разделом выбранного.
export function useSwitchRole(): (role: ViewRole) => void {
  const setViewRole = useStore((s) => s.setViewRole);
  const screen = useNav((s) => s.screen);
  const go = useNav((s) => s.go);
  return (role) => {
    setViewRole(role);
    const next = screenAfterRoleSwitch(screen, role);
    if (next) go(next);
  };
}

// Сегментный переключатель в боковой панели. Активный режим отмечен галочкой и aria-pressed,
// а не только цветом.
export function RoleSwitch({ viewRole, onSwitch }: { viewRole: ViewRole; onSwitch: (role: ViewRole) => void }) {
  const t = useT();
  return (
    <div className="role-switch" role="group" aria-label={t("profile.mode")}>
      {ROLES.map((role) => {
        const active = role === viewRole;
        return (
          <button
            key={role}
            type="button"
            className={active ? "active" : ""}
            aria-pressed={active}
            onClick={() => !active && onSwitch(role)}
          >
            {active && <Icon name="check" size={14} />}
            {t(ROLE_LABEL[role])}
          </button>
        );
      })}
    </div>
  );
}

// Кнопка нижней навигации на узком экране: одно нажатие переключает в другой режим.
// Подпись — целевой режим, полное действие — в aria-label.
export function RoleToggle({ viewRole, onSwitch }: { viewRole: ViewRole; onSwitch: (role: ViewRole) => void }) {
  const t = useT();
  const target: ViewRole = viewRole === "owner" ? "member" : "owner";
  return (
    <button
      type="button"
      aria-label={t(SWITCH_LABEL[target])}
      title={t(SWITCH_LABEL[target])}
      onClick={() => onSwitch(target)}
    >
      <Icon name="swap" size={22} />
      {t(ROLE_LABEL[target])}
    </button>
  );
}
