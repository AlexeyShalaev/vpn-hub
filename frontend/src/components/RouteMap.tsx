import { useT } from "../lib/i18n";
import { isOutdated, type RouteView } from "../lib/route";
import type { Device } from "../lib/types";
import { Icon } from "./ui";

// Высота строки и промежуток те же, что в .route-row (styles.css): по ним считаются концы линий.
const ROW = 66;
const STEP = ROW + 10;

/** Устройства слева, города справа, между ними линии: через какой город идёт каждое устройство. */
export function RouteMap({ view, onDevice }: { view: RouteView; onDevice: (d: Device) => void }) {
  const t = useT();
  const { devices, cities, lines } = view;
  const rows = Math.max(devices.length, cities.length);
  const height = rows * STEP - (STEP - ROW);
  // короткая колонка стоит по середине длинной
  const top = (n: number) => ((rows - n) * STEP) / 2;
  const y = (i: number, n: number) => top(n) + i * STEP + ROW / 2;
  const cityOf = (d: Device) => cities.find((c) => c.id === d.via)?.name;

  return (
    <div className="route" style={{ minHeight: height }}>
      <ul style={{ paddingTop: top(devices.length) }}>
        {devices.map((d) => (
          <li key={d.id}>
            <button type="button" className="route-row route-device" onClick={() => onDevice(d)}>
              <Icon name={d.platform} size={22} />
              <span className="route-text">
                <b>{d.name}</b>
                <span className={d.via ? "route-on" : isOutdated(d) ? "route-down" : ""}>
                  {d.via
                    ? t("myVpn.via", { city: cityOf(d) || "—" })
                    : isOutdated(d)
                      ? t("myVpn.newFile")
                      : d.app
                        ? t(d.app.seen ? "myVpn.offline" : "myVpn.notYet")
                        : t(d.configs.length ? "myVpn.offline" : "myVpn.notYet")}
                </span>
              </span>
            </button>
          </li>
        ))}
      </ul>
      <svg viewBox={`0 0 100 ${height}`} preserveAspectRatio="none" style={{ height }} aria-hidden="true">
        {lines.map((l) => {
          const [a, b] = [y(l.device, devices.length), y(l.city, cities.length)];
          return <path key={l.device} d={`M2 ${a} C55 ${a} 45 ${b} 98 ${b}`} />;
        })}
      </svg>
      <ul style={{ paddingTop: top(cities.length) }}>
        {cities.map((c, i) => (
          <li key={c.id} className={`route-row route-city${lines.some((l) => l.city === i) ? " on" : ""}`}>
            <span className="route-text">
              <b>{c.name}</b>
              <span className={c.down ? "route-down" : ""}>{c.down ? t("myVpn.cityDown") : c.location}</span>
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
