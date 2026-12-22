import type { AnchorHTMLAttributes } from "react";
import { isPlainClick, type Params, type Screen, screenToPath, useNav } from "../nav";

type Props = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href" | "onClick"> & {
  to: Screen;
  params?: Params;
};

// Ссылка на экран с настоящим адресом: её можно открыть в новой вкладке или скопировать.
// Обычный клик переключает экран без перезагрузки страницы.
export function NavLink({ to, params, ...rest }: Props) {
  const go = useNav((s) => s.go);
  return (
    <a
      {...rest}
      href={screenToPath(to, params ?? {})}
      onClick={(e) => {
        if (!isPlainClick(e)) return;
        e.preventDefault();
        go(to, params);
      }}
    />
  );
}
