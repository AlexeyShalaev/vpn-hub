const SETS = ["abcdefghjkmnpqrstuvwxyz", "ABCDEFGHJKLMNPQRSTUVWXYZ", "23456789"];
const LETTERS = SETS.join("");

/** Число от 0 до n-1 без перекоса: байты за последней целой порцией отбрасываются. */
function below(n: number): number {
  const byte = new Uint8Array(1);
  const limit = 256 - (256 % n);
  do crypto.getRandomValues(byte);
  while (byte[0] >= limit);
  return byte[0] % n;
}

/** Пароль: 4 группы по 5 знаков без похожих букв и цифр (около 115 бит). Любые правила систем
 * требуют строчную, заглавную, цифру и знак, поэтому каждая группа начинается с разного набора. */
export function generatePassword(): string {
  return Array.from({ length: 4 }, (_, group) =>
    Array.from({ length: 5 }, (_, i) => {
      const from = i === 0 ? SETS[group % SETS.length] : LETTERS;
      return from[below(from.length)];
    }).join(""),
  ).join("-");
}
