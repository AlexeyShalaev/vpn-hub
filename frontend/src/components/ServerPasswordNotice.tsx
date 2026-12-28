import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useT } from "../lib/i18n";
import { generatePassword } from "../lib/password";
import * as q from "../lib/queries";
import type { Server } from "../lib/types";
import { copyText, useStore } from "../store";
import { Btn, Field, Icon, Modal, Spinner } from "./ui";

/** Новый сервер с одноразовым паролем: пока его не сменить, команды Hub на сервере не выполняются. */
export function ServerPasswordNotice({ server, disabled }: { server: Server; disabled?: boolean }) {
  const t = useT();
  const [password, setPassword] = useState<string | null>(null);
  if (!server.passwordExpired) return null;
  const byKey = server.auth === "key";
  return (
    <div className="reach warn">
      <b>{t("srvPassword.title")}</b>
      <p>{t("srvPassword.what")}</p>
      {byKey ? (
        <>
          <p>{t("srvPassword.byKey")}</p>
          <pre className="codebox">{`ssh -p ${server.sshPort} ${server.sshUser}@${server.ip}`}</pre>
        </>
      ) : (
        <div>
          <Btn variant="primary" disabled={disabled} onClick={() => setPassword(generatePassword())}>
            <Icon name="key" size={16} />
            {t("srvPassword.set")}
          </Btn>
        </div>
      )}
      {password !== null && (
        <NewPassword server={server} value={password} onChange={setPassword} onClose={() => setPassword(null)} />
      )}
    </div>
  );
}

function NewPassword(p: { server: Server; value: string; onChange: (v: string) => void; onClose: () => void }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: () => q.renewServerPassword(p.server.id, p.value),
    onSuccess: () => {
      p.onClose();
      toast(t("srvPassword.done"));
    },
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ["server", p.server.id] });
      qc.invalidateQueries({ queryKey: ["servers"] });
    },
  });
  return (
    <Modal
      title={t("srvPassword.set")}
      onClose={() => !save.isPending && p.onClose()}
      footer={
        <Btn variant="primary" block disabled={save.isPending || !p.value} onClick={() => save.mutate()}>
          {save.isPending ? <Spinner /> : <Icon name="check" size={16} />}
          {t(save.isPending ? "srvPassword.saving" : "srvPassword.save")}
        </Btn>
      }
    >
      <div className="stack" style={{ gap: 14 }}>
        <p>{t("srvPassword.how")}</p>
        <Field label={t("srvPassword.field")}>
          <div className="rowflex" style={{ flexWrap: "nowrap" }}>
            <input
              className="input mono"
              value={p.value}
              disabled={save.isPending}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              aria-label={t("srvPassword.field")}
              style={{ flex: 1, minWidth: 0 }}
              onChange={(e) => p.onChange(e.target.value.trim())}
            />
            <Btn icon title={t("common.copy")} onClick={() => copyText(p.value, toast, t("srvPassword.copied"))}>
              <Icon name="copy" size={16} />
            </Btn>
          </div>
        </Field>
        <p className="muted small">{t("srvPassword.keep")}</p>
        {save.error && (
          <p className="reach danger" role="alert">
            {save.error.message}
          </p>
        )}
      </div>
    </Modal>
  );
}
