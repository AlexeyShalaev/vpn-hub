// Лёгкий SVG-график линий без внешних зависимостей (recharts/chart.js не подключаем).
// Корректно деградирует при 0/1 точке (без деления на ноль в масштабировании).
import { useEffect, useRef, useState } from "react";
import { locale, useT } from "../lib/i18n";
import type { MetricPoint } from "../lib/types";

export interface ChartLine {
  points: MetricPoint[];
  color: string;
  label: string;
}

const H = 160;
const FONT = 11;
const PAD = { top: 12, right: 12, bottom: 22 };

function niceMax(max: number): number {
  if (max <= 0) return 1;
  const pow = 10 ** Math.floor(Math.log10(max));
  const n = max / pow;
  const step = n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10;
  return step * pow;
}

// fmtX/fmtY — необязательные форматтеры подписей осей. По умолчанию X = время ЧЧ:ММ (мониторинг),
// Y = округление. Раздел «Финансы» передаёт даты (ДД.ММ) и деньги/байты.
export function LineChart({
  lines,
  height = H,
  fmtX,
  fmtY,
}: {
  lines: ChartLine[];
  height?: number;
  fmtX?: (at: number) => string;
  fmtY?: (v: number) => string;
}) {
  const t = useT();
  const all = lines.flatMap((l) => l.points);
  const hasData = all.length > 0;
  const minAt = hasData ? Math.min(...all.map((p) => p.at)) : 0;
  const maxAt = hasData ? Math.max(...all.map((p) => p.at)) : 1;
  const spanAt = maxAt - minAt || 1; // защита от деления на ноль (одна точка)
  const rawMax = hasData ? Math.max(...all.map((p) => p.value)) : 0;
  const yMax = niceMax(rawMax);

  // Рисуем в реальных пикселях: при растягивании viewBox подписи осей мельчали бы на узком экране.
  const box = useRef<HTMLDivElement>(null);
  const [W, setW] = useState(560);
  useEffect(() => {
    if (!box.current) return;
    const watch = new ResizeObserver(([entry]) => setW(Math.max(200, Math.round(entry.contentRect.width))));
    watch.observe(box.current);
    return () => watch.disconnect();
  }, []);
  const [hoverAt, setHoverAt] = useState<number | null>(null);

  const fmtTime =
    fmtX ?? ((at: number) => new Date(at * 1000).toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" }));
  const fmtYLabel = fmtY ?? ((v: number) => String(Math.round(v)));
  const ticks = [0, yMax / 2, yMax];
  const left = Math.max(...ticks.map((v) => fmtYLabel(v).length)) * FONT * 0.6 + 12;

  const plotW = W - left - PAD.right;
  const plotH = height - PAD.top - PAD.bottom;
  const x = (at: number) => left + ((at - minAt) / spanAt) * plotW;
  const y = (v: number) => PAD.top + plotH - (v / yMax) * plotH;
  const nearest = (points: MetricPoint[], at: number) =>
    points.reduce<MetricPoint | null>((m, p) => (!m || Math.abs(p.at - at) < Math.abs(m.at - at) ? p : m), null);
  const hover = hoverAt == null ? null : (nearest(all, hoverAt)?.at ?? null);

  return (
    <div ref={box} style={{ width: "100%", minWidth: 0 }}>
      <svg
        viewBox={`0 0 ${W} ${height}`}
        width={W}
        height={height}
        style={{ display: "block", maxWidth: "100%", touchAction: "pan-y" }}
        role="img"
        aria-label={lines.map((l) => l.label).join(", ")}
        onPointerMove={(e) => {
          const px = e.clientX - e.currentTarget.getBoundingClientRect().left;
          setHoverAt(minAt + Math.min(1, Math.max(0, (px - left) / plotW)) * spanAt);
        }}
        onPointerLeave={() => setHoverAt(null)}
      >
        {/* сетка Y (0, середина, max) */}
        {ticks.map((v) => (
          <g key={v}>
            <line x1={left} x2={W - PAD.right} y1={y(v)} y2={y(v)} stroke="var(--border)" strokeWidth={1} />
            <text x={left - 6} y={y(v) + 4} textAnchor="end" fontSize={FONT} fill="var(--text-3)">
              {fmtYLabel(v)}
            </text>
          </g>
        ))}
        {/* подписи времени: начало и конец */}
        {hasData && (
          <>
            <text x={left} y={height - 6} textAnchor="start" fontSize={FONT} fill="var(--text-3)">
              {fmtTime(minAt)}
            </text>
            <text x={W - PAD.right} y={height - 6} textAnchor="end" fontSize={FONT} fill="var(--text-3)">
              {fmtTime(maxAt)}
            </text>
          </>
        )}
        {/* линии серий */}
        {lines.map((l) =>
          l.points.length === 0 ? null : l.points.length === 1 ? (
            <circle key={l.label} cx={x(l.points[0].at)} cy={y(l.points[0].value)} r={3} fill={l.color} />
          ) : (
            <polyline
              key={l.label}
              points={l.points.map((p) => `${x(p.at)},${y(p.value)}`).join(" ")}
              fill="none"
              stroke={l.color}
              strokeWidth={2}
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          ),
        )}
        {hover != null && (
          <>
            <line x1={x(hover)} x2={x(hover)} y1={PAD.top} y2={PAD.top + plotH} stroke="var(--border-strong)" />
            {lines.map((l) => {
              const p = nearest(l.points, hover);
              return p && <circle key={l.label} cx={x(p.at)} cy={y(p.value)} r={3.5} fill={l.color} />;
            })}
          </>
        )}
        {!hasData && (
          <text x={W / 2} y={height / 2} textAnchor="middle" fontSize={12} fill="var(--text-3)">
            {t("chart.noData")}
          </text>
        )}
      </svg>
      {/* легенда */}
      <div style={{ display: "flex", gap: 16, flexWrap: "wrap", marginTop: 6 }}>
        {lines.map((l) => (
          <span key={l.label} style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 12 }}>
            <span style={{ width: 10, height: 10, borderRadius: 3, background: l.color, display: "inline-block" }} />
            <span style={{ color: "var(--text-2)" }}>{l.label}</span>
            {hover != null && <b>{fmtYLabel(nearest(l.points, hover)?.value ?? 0)}</b>}
          </span>
        ))}
        {hover != null && <span style={{ fontSize: 12, color: "var(--text-3)" }}>{fmtTime(hover)}</span>}
      </div>
    </div>
  );
}
