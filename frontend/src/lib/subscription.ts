export function installUrl(link: string, name: string): string {
  return `clash://install-config?url=${encodeURIComponent(link)}&name=${encodeURIComponent(name)}`;
}

/** Адрес идёт как есть: INCY берёт всё, что стоит после add/. */
export const incyUrl = (link: string) => `incy://add/${link}`;

/** Строки из поля ввода: по одной на сайт, запятые и пробелы тоже разделяют. */
export function parseSites(text: string): string[] {
  return text.split(/[\s,;]+/).filter(Boolean);
}
