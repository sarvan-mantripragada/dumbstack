import { useId, useState } from "react";
import {
  Server,
  Layers3,
  Play,
  Square,
  Cpu,
  MemoryStick,
  HardDrive,
  ArrowDownUp,
  ArrowDown,
  ArrowUp,
  type LucideIcon,
} from "lucide-react";
import type { State } from "./model";
export const gib = (n: number) => Number((n / 1024).toFixed(2)) + " GiB";
export function Chart({
  lines,
  labels,
  ceiling,
  unit = "",
  violet = false,
}: {
  lines: number[][];
  labels: string[];
  ceiling?: number;
  unit?: string;
  violet?: boolean;
}) {
  const id = useId().replace(/[^a-z0-9]/gi, ""),
    [pos, set] = useState<number>();
  const max =
    ceiling || Math.max(1, Math.ceil(Math.max(0, ...lines.flat()) * 1.1));
  const count = labels.length;
  if (count < 2) return <div className="waiting">Collecting live samples…</div>;
  const x = (i: number) => (i / (count - 1)) * 500;
  const y = (n: number) => 149 - 148 * Math.min(1, Math.max(0, n) / max);
  const sel = pos === undefined ? undefined : Math.min(pos, count - 1);
  const colors = violet ? ["#a155ff"] : ["#2688ff", "#a155ff"];
  const ticks = Array.from({ length: Math.min(4, count) }, (_, i) =>
    Math.round((i * (count - 1)) / Math.min(3, count - 1)),
  );
  return (
    <div className="chart">
      <div className="ys">
        {[4, 3, 2, 1, 0].map((i) => (
          <span key={i}>
            {Number(((i * max) / 4).toFixed(2))}
            {unit === "%" ? "%" : ""}
          </span>
        ))}
      </div>
      <div
        className="plot"
        role="img"
        aria-label={
          "History, latest " + lines.map((l) => l.at(-1) + unit).join(", ")
        }
        onPointerMove={(ev) => {
          const b = ev.currentTarget.getBoundingClientRect();
          set(
            Math.max(
              0,
              Math.round(((ev.clientX - b.left) / b.width) * (count - 1)),
            ),
          );
        }}
        onPointerLeave={() => set(undefined)}
      >
        <svg viewBox="0 0 500 150" preserveAspectRatio="none">
          {[1, 38, 75, 112, 149].map((t) => (
            <path key={t} d={"M0 " + t + "H500"} stroke="var(--line)" />
          ))}
          {lines.map((line, k) => {
            const d = line
              .map((n, i) =>
                i
                  ? " C" +
                    (x(i) + x(i - 1)) / 2 +
                    " " +
                    y(line[i - 1]) +
                    " " +
                    (x(i) + x(i - 1)) / 2 +
                    " " +
                    y(n) +
                    " " +
                    x(i) +
                    " " +
                    y(n)
                  : "M0 " + y(n),
              )
              .join("");
            const grad = id + k;
            return (
              <g key={k}>
                <defs>
                  <linearGradient id={grad} x1="0" x2="0" y1="0" y2="1">
                    <stop stopColor={colors[k]} stopOpacity=".44" />
                    <stop offset="1" stopColor={colors[k]} stopOpacity=".02" />
                  </linearGradient>
                </defs>
                <path d={d + " L500 150 H0 Z"} fill={"url(#" + grad + ")"} />
                <path
                  d={d}
                  stroke={colors[k]}
                  strokeWidth="2.8"
                  vectorEffect="non-scaling-stroke"
                  fill="none"
                />
                <circle
                  cx={x(sel ?? count - 1)}
                  cy={y(line[sel ?? count - 1])}
                  r="4"
                  stroke={colors[k]}
                  strokeWidth="2"
                  fill="white"
                />
              </g>
            );
          })}
        </svg>
        <div className="xs">
          {ticks.map((i) => (
            <span key={i}>{labels[i]}</span>
          ))}
        </div>
        {sel !== undefined && (
          <output
            style={{ left: Math.max(19, Math.min(81, x(sel) / 5)) + "%" }}
          >
            {labels[sel]}
            <br />
            {lines.map((l) => Number(l[sel].toFixed(2)) + unit).join(" / ")}
          </output>
        )}
      </div>
    </div>
  );
}
const speed = (value: number | null | undefined) =>
  value == null ? "—" : Number(value.toFixed(2));
export function Dashboard({ state }: { state: State }) {
  const { host: h } = state,
    v = state.vms.filter((v) => v.stage !== "Failed"),
    [cores, ram, disk] = h.total;
  const [cpu, mem] = h.allocated;
  const [range, change] = useState(60);
  const samples = (h.samples || []).filter(
    (s) => s[0] >= (h.samples?.at(-1)?.[0] ?? 0) - 60 * range - 1,
  );
  const net = samples.filter((s) => s[3] != null && s[4] != null);
  const labels = (rows: typeof samples) =>
    rows.map((s, i) =>
      i === rows.length - 1
        ? "Now"
        : new Date(s[0] * 1000).toLocaleTimeString([], {
            hour: "2-digit",
            minute: "2-digit",

            hour12: false,
          }),
    );
  const used = Math.round((h.disk * disk) / 100),
    ramUsed = ((h.ram * ram) / 102400).toFixed(1);
  const metrics: [LucideIcon, string, string | number, string, string][] = [
    [Cpu, "vCPUs", cpu, " / " + (h.cpu_budget ?? cores), "purple"],
    [
      MemoryStick,
      "Memory",
      (mem / 1024).toFixed(mem % 512 === 0 ? 1 : 2),
      " / " + gib(ram),
      "purple",
    ],
    [HardDrive, "Storage", used, " / " + disk + " GiB", "purple"],
  ];
  const fill = [cpu / (h.cpu_budget ?? cores), mem / ram, h.disk / 100];
  return (
    <>
      <div className="between range">
        <h2>Host usage</h2>
        <div className="seg">
          {[5, 15, 60].map((m) => (
            <button
              key={m}
              aria-pressed={range === m}
              onClick={() => change(m)}
            >
              {m === 60 ? "1 hour" : m + " min"}
            </button>
          ))}
        </div>
      </div>
      <div className="host-grid">
        <div className="metrics">
          <article className="vm-counts">
            <a
              href={state.enabled ? "#instances" : undefined}
              aria-label="View instances"
            >
              <span>
                <Server className="purple" />
                <Layers3 className="stack-art" aria-hidden="true" />
                Instances
              </span>
              <strong>{state.enabled ? v.length : "—"}</strong>
            </a>
            <div className="count-links">
              {(["Running", "Stopped"] as const).map((label) => {
                const running = label === "Running";
                const Icon = running ? Play : Square;
                return (
                  <a
                    key={label}
                    href={
                      state.enabled
                        ? "#instances/" + label.toLowerCase()
                        : undefined
                    }
                    aria-label={"View " + label.toLowerCase() + " instances"}
                  >
                    <Icon className={running ? "green" : "slate"} />
                    {label}
                    <b>
                      {state.enabled
                        ? v.filter((vm) => vm.status === label).length
                        : "—"}
                    </b>
                  </a>
                );
              })}
            </div>
          </article>
          {metrics.map(([Icon, label, n, total, color], index) => (
            <article key={label}>
              <span>
                <Icon className={color} />
                {label}
              </span>
              <div>
                <strong>
                  {!state.enabled && label !== "Storage" ? "—" : n}
                </strong>
                {state.enabled || label === "Storage" ? total : ""}
              </div>
              {state.enabled && (
                <div className="allocation">
                  <progress
                    className={color}
                    value={Math.min(1, fill[index] || 0)}
                    aria-label={label}
                  />
                  <b>{Math.round(100 * (fill[index] || 0))}%</b>
                </div>
              )}
            </article>
          ))}
        </div>
        <div className="charts">
          <article>
            <div className="charthead">
              <i>
                <Cpu />
              </i>
              <h2>CPU Usage</h2>
              <div>
                <strong>{Math.round(samples.at(-1)?.[1] ?? h.cpu)}%</strong>
                <small>
                  {cores} cores{h.threads ? " · " + h.threads + " threads" : ""}
                </small>
              </div>
            </div>
            <Chart
              labels={labels(samples)}
              lines={[samples.map((s) => s[1])]}
              ceiling={100}
              unit="%"
            />
          </article>
          <article>
            <div className="charthead">
              <i className="purple">
                <MemoryStick />
              </i>
              <h2>Memory Usage</h2>
              <div>
                <strong>{ramUsed} GiB</strong> / {gib(ram)}
                <small>({Math.round(h.ram)}%)</small>
              </div>
            </div>
            <Chart
              violet
              labels={labels(samples)}
              lines={[samples.map((s) => s[2])]}
              ceiling={100}
              unit="%"
            />
          </article>
          <article>
            <div className="charthead">
              <i className="purple">
                <HardDrive />
              </i>
              <h2>Storage Usage</h2>
            </div>
            <div className="disk-breakdown">
              <div
                className="disk-ring"
                style={{
                  background:
                    "conic-gradient(var(--violet) " +
                    h.disk +
                    "%,var(--track) 0)",
                }}
              >
                <strong>{Math.round(h.disk)}%</strong>
              </div>
              <dl>
                <dt>Used</dt>
                <dd>{used} GiB</dd>
                <dt>Free</dt>
                <dd>{disk - used} GiB</dd>
              </dl>
            </div>
          </article>
          <article>
            <div className="charthead">
              <i className="purple">
                <ArrowDownUp />
              </i>
              <h2>Network Traffic</h2>
              <div className="traffic">
                <strong
                  aria-label={"Download " + speed(net.at(-1)?.[3]) + " MB/s"}
                >
                  <ArrowDown className="blue" />
                  {speed(net.at(-1)?.[3])} MB/s
                </strong>
                <small
                  aria-label={"Upload " + speed(net.at(-1)?.[4]) + " MB/s"}
                >
                  <ArrowUp className="purple" />
                  {speed(net.at(-1)?.[4])} MB/s
                </small>
              </div>
            </div>
            <Chart
              labels={labels(net)}
              lines={[net.map((s) => s[3]!), net.map((s) => s[4]!)]}
              unit=" MB/s"
            />
            <div className="legend">
              <span>
                <b className="dot blue" />
                Download
              </span>
              <span>
                <b className="dot purple" />
                Upload
              </span>
            </div>
          </article>
        </div>
      </div>
    </>
  );
}
