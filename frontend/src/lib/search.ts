/** Одна строка поиска по хабу: раздел, сервер, человек или действие. */
export interface Found {
  id: string;
  kind: "screen" | "server" | "group" | "person" | "action";
  icon: string;
  title: string;
  sub?: string;
  words?: string; // по чему ещё искать, на экран не выводится
  run: () => void;
}

const plain = (s: string) => s.toLowerCase().replaceAll("ё", "е");

/** Каждое слово запроса должно найтись; начало названия важнее середины. Без запроса — всё по порядку. */
export function search(items: Found[], query: string): Found[] {
  const words = plain(query).split(/\s+/).filter(Boolean);
  if (!words.length) return items;
  const rank = (it: Found): number => {
    const title = plain(it.title);
    const all = `${title} ${plain(it.sub ?? "")} ${plain(it.words ?? "")}`;
    if (!words.every((w) => all.includes(w))) return -1;
    if (title.startsWith(words[0])) return 0;
    return title.split(/[\s-]+/).some((part) => part.startsWith(words[0])) ? 1 : 2;
  };
  return items
    .map((it) => ({ it, r: rank(it) }))
    .filter((x) => x.r >= 0)
    .sort((a, b) => a.r - b.r)
    .map((x) => x.it);
}
