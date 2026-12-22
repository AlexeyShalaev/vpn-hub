import { useMutation } from "@tanstack/react-query";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import { useStore } from "../store";
import { Btn, Icon, Spinner } from "./ui";

// Пауза или запуск одного конфига. Команда идёт на сервер по SSH и занимает секунды, поэтому ожидание
// показывает только эта кнопка, а остальные строки остаются доступны.
export function PauseBtn({
  active,
  serverId,
  configId,
  disabled,
  onDone,
}: {
  active: boolean;
  serverId: string;
  configId: string;
  disabled?: boolean;
  onDone: () => unknown;
}) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const run = useMutation({
    mutationFn: async () => {
      await (active ? q.pauseServerClient(serverId, configId) : q.resumeServerClient(serverId, configId));
      toast(active ? t("mon.configPaused") : t("mon.configResumed"));
      await onDone();
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  return (
    <Btn
      variant="ghost"
      icon
      disabled={disabled || run.isPending}
      title={active ? t("mon.pauseConfig") : t("mon.resumeConfig")}
      onClick={() => run.mutate()}
    >
      {run.isPending ? <Spinner /> : <Icon name={active ? "pause" : "play"} size={16} />}
    </Btn>
  );
}
