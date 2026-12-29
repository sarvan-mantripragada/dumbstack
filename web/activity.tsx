import { useState } from "react";
import { Tabs } from "radix-ui";
import {
  CircleAlert,
  CircleCheck,
  Activity,
  Server,
  Shield,
  List,
  Funnel,
  Clock,
  Download,
  Play,
  Terminal,
  Layers,
} from "lucide-react";
import { date, type State } from "./model";

export function ActivityLog({ events, vms }: Pick<State, "events" | "vms">) {
  const [view, selectView] = useState("Machines");
  const [machine, selectMachine] = useState("");
  const [failed, failuresOnly] = useState(false);
  const [limit, show] = useState(15);
  const rows = events.map(({ at, event }) => {
    const match = /^([a-z][a-z0-9-]{0,29}[a-z0-9]) · (.+)$/.exec(event);
    return {
      at,
      name: match?.[1],
      text: match?.[2] ?? event,
      bad: /failed|denied|needs review/i.test(event),
    };
  });
  const current = new Set(vms.map((v) => v.name));
  const names = [
    ...new Set([...current, ...rows.flatMap((r) => (r.name ? [r.name] : []))]),
  ];
  const selected = machine || names[0];
  const filtered = rows.filter(
    (r) =>
      (!failed || r.bad) &&
      (view === "All" ||
        (view === "Machines" ? !!selected && r.name === selected : !r.name)),
  );
  return (
    <section className="activity-log">
      <Tabs.Root
        value={view}
        onValueChange={(value) => {
          selectView(value);
          show(15);
        }}
      >
        <Tabs.List aria-label="Activity filters">
          {["Machines", "Admin", "All"].map((label) => (
            <Tabs.Trigger key={label} value={label}>
              {label === "Machines" ? (
                <Server />
              ) : label === "Admin" ? (
                <Shield />
              ) : (
                <List />
              )}
              {label}
            </Tabs.Trigger>
          ))}
        </Tabs.List>
        <Tabs.Content value={view} key={view}>
          <div className="log-tools">
            {view === "Machines" && names.length > 0 && (
              <select
                aria-label="Machine"
                value={selected}
                onChange={(e) => {
                  selectMachine(e.target.value);
                  show(15);
                }}
              >
                {names.map((name) => (
                  <option key={name} value={name}>
                    {name}
                    {current.has(name) ? "" : " (historical)"}
                  </option>
                ))}
              </select>
            )}
            <button
              aria-pressed={failed}
              onClick={() => {
                failuresOnly(!failed);
                show(15);
              }}
            >
              <Funnel />
              Failures only
            </button>
            <small>
              {filtered.length} {filtered.length === 1 ? "event" : "events"}
            </small>
          </div>
          {!filtered.length && (
            <p>
              {failed
                ? "No failures in recent activity."
                : "No recent activity here."}
            </p>
          )}
          {filtered.slice(0, limit).map(({ at, name, text, bad }, i) => {
            const done = /^(Ready|Deleted)$/.test(text);
            const Icon = bad
              ? CircleAlert
              : done
                ? CircleCheck
                : /^Waiting/.test(text)
                  ? Clock
                  : /^Installing/.test(text)
                    ? Terminal
                    : /^Booting/.test(text)
                      ? Play
                      : /^Download/.test(text)
                        ? Download
                        : /^Checking VM image/.test(text)
                          ? Layers
                          : text === "Queued"
                            ? Server
                            : Activity;
            return (
              <div key={i} className="log-entry">
                <Icon className={bad ? "red" : done ? "green" : "blue"} />
                <span>
                  {view === "All" && <b>{name ?? "Admin"} · </b>}
                  {text}
                </span>
                <small>{date(at)}</small>
              </div>
            );
          })}
          {filtered.length > limit && (
            <button className="link" onClick={() => show(limit + 15)}>
              Show more
            </button>
          )}
        </Tabs.Content>
      </Tabs.Root>
    </section>
  );
}
