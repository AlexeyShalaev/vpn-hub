import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { type TKey, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { AddressAnswer, HubAddresses } from "../lib/types";
import { useStore } from "../store";
import { Btn, Icon, Spinner } from "./ui";

const ANSWER: Record<AddressAnswer, { key: TKey; tone: string }> = {
  ok: { key: "hubAddress.ok", tone: "ok" },
  silent: { key: "hubAddress.silent", tone: "warn" },
  other: { key: "hubAddress.other", tone: "danger" },
};

/** Запасные адреса хаба: приложения переходят на них сами, никому не нужно входить заново. */
export function HubAddressesCard() {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const { data } = useQuery({ queryKey: ["hubAddresses"], queryFn: q.hubAddresses });
  const all = data ? [...(data.main ? [data.main] : []), ...data.items] : [];
  const answers = useQueries({
    // без запасного адреса и проверять нечего: приложения остаются там, где есть
    queries: (data?.items.length ? all : []).map((url) => ({
      queryKey: ["hubAddress", url],
      queryFn: () => q.checkHubAddress(url),
      staleTime: 5 * 60_000,
      retry: false,
    })),
  });
  const save = useMutation({
    mutationFn: q.saveHubAddresses,
    onSuccess: (next) => {
      qc.setQueryData(["hubAddresses"], next);
      toast(t("hubAddress.saved"));
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  if (!data) return null;
  return (
    <HubAddressesView
      key={data.items.join()}
      data={data}
      answers={Object.fromEntries(all.map((url, i) => [url, answers[i]?.data?.answer]))}
      busy={save.isPending}
      onSave={(items) => save.mutate(items)}
    />
  );
}

export function HubAddressesView({
  data,
  answers,
  busy,
  onSave,
}: {
  data: HubAddresses;
  answers: Record<string, AddressAnswer | undefined>;
  busy?: boolean;
  onSave: (items: string[]) => void;
}) {
  const t = useT();
  const [url, setUrl] = useState("");
  const row = (address: string, main: boolean) => {
    const answer = answers[address] && ANSWER[answers[address]];
    return (
      <div key={address} className="rowflex" style={{ justifyContent: "space-between", gap: 10 }}>
        <span className="stack" style={{ gap: 2, minWidth: 0 }}>
          <span className="mono" style={{ overflowWrap: "anywhere" }}>
            {address.replace("https://", "")}
          </span>
          <span className="muted-3 small">{t(main ? "hubAddress.main" : "hubAddress.spare")}</span>
        </span>
        <span className="rowflex" style={{ gap: 8, flex: "none" }}>
          {answer && <span className={`badge ${answer.tone}`}>{t(answer.key)}</span>}
          {!main && (
            <Btn
              sm
              icon
              variant="ghost"
              title={t("hubAddress.remove", { address })}
              disabled={busy}
              onClick={() => onSave(data.items.filter((one) => one !== address))}
            >
              <Icon name="trash" size={16} />
            </Btn>
          )}
        </span>
      </div>
    );
  };
  return (
    <section className="card stack" aria-label={t("hubAddress.title")}>
      <h3 className="section-label" style={{ margin: 0 }}>
        {t("hubAddress.title")}
      </h3>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5 }}>
        {t("hubAddress.hint")}
      </p>
      {data.main && row(data.main, true)}
      {data.items.map((address) => row(address, false))}
      {!data.main ? (
        <p className="muted small">{t("hubAddress.noMain")}</p>
      ) : (
        data.items.length < data.max && (
          <form
            className="form-row"
            onSubmit={(e) => {
              e.preventDefault();
              if (url.trim()) onSave([...data.items, url]);
            }}
          >
            <label>
              <span>{t("hubAddress.new")}</span>
              <input
                className="input"
                inputMode="url"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                placeholder="hub.example.com"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
              />
            </label>
            <Btn type="submit" disabled={busy || !url.trim()}>
              {busy ? <Spinner /> : <Icon name="plus" size={16} />}
              {t("hubAddress.add")}
            </Btn>
          </form>
        )
      )}
    </section>
  );
}
