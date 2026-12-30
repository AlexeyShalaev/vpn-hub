import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useT } from "../lib/i18n";
import { answered, canCheck, cityName, countNets, targetLines } from "../lib/outside";
import * as q from "../lib/queries";
import type { OutsideNet, OutsideResult, Server } from "../lib/types";
import { useStore } from "../store";
import { Fold } from "./Fold";
import { Btn, Icon, Spinner } from "./ui";

/** Спросить о сервере чужие сети: кнопка, что при этом уйдёт наружу, и ответ каждой сети под складкой. */
export function OutsideCheck({ server, date }: { server: Server; date: (at: number) => string }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const start = useMutation({
    mutationFn: () => q.checkOutside(server.id),
    onError: (e) => toast(e instanceof Error ? e.message : t("srvDetail.operationError")),
    onSettled: () => qc.invalidateQueries({ queryKey: ["server", server.id] }),
  });
  const outside = server.outside;
  if (!outside) return null;
  const running = outside.running || start.isPending;
  const failed = !running && outside.failed;
  // отказ по лимиту перестаёт быть новостью, когда лимит кончился
  const full = !!failed && failed.until !== undefined && failed.until * 1000 > Date.now();

  return (
    <div className="stack" style={{ gap: 10 }}>
      <div>
        <Btn
          sm
          variant={server.status === "offline" && !outside.result?.fresh ? "primary" : "default"}
          disabled={running || !canCheck(server) || full}
          onClick={() => start.mutate()}
        >
          {running ? <Spinner /> : <Icon name="globe" size={15} />}
          {t(running ? "outside.running" : "outside.check")}
        </Btn>
      </div>
      {failed && (full || failed.code !== "limit") && (
        <p className="reach warn" role="alert">
          {failed.until ? t("outside.failed.limit", { at: date(failed.until) }) : t("outside.failed.unavailable")}
        </p>
      )}
      <p className="muted small">
        {targetLines(t, server, outside.target)}{" "}
        {t("outside.sent", { ip: server.ip, port: String(outside.target.port) })}
      </p>
      {outside.result && <Answers result={outside.result} date={date} />}
    </div>
  );
}

function Answers({ result, date }: { result: OutsideResult; date: (at: number) => string }) {
  const t = useT();
  const { russia, abroad } = countNets(result.nets);
  const [here, there] = [answered(russia), answered(abroad)];
  const at = date(result.at);
  return (
    <Fold
      title={t(result.fresh ? "outside.answers" : "outside.answersOld")}
      sub={`${t("outside.count", { ok: here.ok, of: here.of, abroad: there.ok, abroadOf: there.of })} ${at}`}
    >
      <div className="stack">
        <Nets title={t("outside.russia")} nets={russia} />
        <Nets title={t("outside.abroad")} nets={abroad} abroad />
        <p className="muted small">{t("outside.blind")}</p>
      </div>
    </Fold>
  );
}

function Nets({ title, nets, abroad }: { title: string; nets: OutsideNet[]; abroad?: boolean }) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const country = new Intl.DisplayNames([lang], { type: "region" });
  if (!nets.length) return null;
  return (
    <div className="stack" style={{ gap: 8 }}>
      <b>{title}</b>
      <ul className="plain">
        {nets.map((n) => (
          <li key={`${n.country}${n.city}${n.network}${n.home}`}>
            <span className="rowflex" style={{ gap: 8, flexWrap: "nowrap", marginTop: 0 }}>
              <span className={`dot ${n.ok ? "online" : n.ok === null ? "unknown" : "offline"}`} />
              <span style={{ minWidth: 0, overflowWrap: "anywhere" }}>{n.network}</span>
            </span>
            <span className="muted small">
              {[cityName(n.city, lang), abroad && country.of(n.country), t(n.home ? "outside.home" : "outside.dc")]
                .filter(Boolean)
                .join(", ")}
              : <Word net={n} />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Word({ net }: { net: OutsideNet }) {
  const t = useT();
  if (net.ok) return t("outside.net.ok", { ms: Math.max(1, Math.round(net.ms ?? 0)) });
  return t(net.ok === null ? "outside.net.lost" : net.refused ? "outside.net.refused" : "outside.net.silent");
}
