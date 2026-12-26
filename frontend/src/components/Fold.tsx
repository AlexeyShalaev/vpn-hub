import type { ReactNode } from "react";
import { Icon } from "./ui";

/** Строка списка, которая раскрывается на месте: заголовок, пояснение и содержимое под ними. */
export function Fold({
  title,
  sub,
  icon,
  open,
  children,
}: {
  title: string;
  sub?: ReactNode;
  icon?: string;
  open?: boolean;
  children: ReactNode;
}) {
  return (
    <details className="setting-fold" open={open}>
      <summary className="setting">
        {icon && <Icon name={icon} size={20} />}
        <span className="setting-text">
          <b>{title}</b>
          {sub && <span>{sub}</span>}
        </span>
      </summary>
      <div className="setting-more">{children}</div>
    </details>
  );
}

/** Шаги по порядку. */
export function Steps({ items }: { items: ReactNode[] }) {
  return (
    <ol className="steps">
      {items.map((it, i) => (
        <li key={i}>{it}</li>
      ))}
    </ol>
  );
}
