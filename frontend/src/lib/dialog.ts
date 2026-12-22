import { create } from "zustand";

export interface Dialog {
  title: string;
  body?: string;
  confirm?: string; // подпись кнопки действия; по умолчанию «Продолжить»
  danger?: boolean;
  notice?: boolean; // только сообщение: одна кнопка «Закрыть»
}

interface Pending extends Dialog {
  id: number;
  done: (ok: boolean) => void;
}

// Очередь: вопросы показываются по одному, поэтому второй не вытесняет ещё не отвеченный первый.
export const useDialogs = create<{ queue: Pending[] }>(() => ({ queue: [] }));

let seq = 0;

function open(dialog: Dialog): Promise<boolean> {
  return new Promise((resolve) => {
    const id = ++seq;
    const done = (ok: boolean) => {
      useDialogs.setState((s) => ({ queue: s.queue.filter((d) => d.id !== id) }));
      resolve(ok);
    };
    useDialogs.setState((s) => ({ queue: [...s.queue, { ...dialog, id, done }] }));
  });
}

// Замена window.confirm: false — отмена, Esc или клик мимо окна.
export const ask = (dialog: Omit<Dialog, "notice">): Promise<boolean> => open(dialog);

// Замена window.alert.
export const notify = async (dialog: Pick<Dialog, "title" | "body">): Promise<void> => {
  await open({ ...dialog, notice: true });
};
