import { useDialogs } from "../lib/dialog";
import { useT } from "../lib/i18n";
import { Btn, Modal } from "./ui";

// Показывает первый вопрос из lib/dialog. Подключён один раз в App.
export function DialogHost() {
  const t = useT();
  const dialog = useDialogs((s) => s.queue[0]);
  if (!dialog) return null;
  const { done } = dialog;
  return (
    <Modal
      key={dialog.id}
      title={dialog.title}
      onClose={() => done(false)}
      footer={
        dialog.notice ? (
          <Btn variant="primary" autoFocus onClick={() => done(false)}>
            {t("common.close")}
          </Btn>
        ) : (
          <>
            <Btn onClick={() => done(false)}>{t("common.cancel")}</Btn>
            <Btn variant={dialog.danger ? "danger" : "primary"} autoFocus onClick={() => done(true)}>
              {dialog.confirm ?? t("common.continue")}
            </Btn>
          </>
        )
      }
    >
      {dialog.body && <p style={{ whiteSpace: "pre-line", overflowWrap: "anywhere" }}>{dialog.body}</p>}
    </Modal>
  );
}
