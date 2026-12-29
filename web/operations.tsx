import { ListChecks } from "lucide-react";
import { Button } from "./button";
import { date, type State } from "./model";

export function Operations({
  state,
  busy,
  send,
}: {
  state: State;
  busy: boolean;
  send: (url: string, data: object) => void;
}) {
  const jobs = state.operations;
  if (!jobs?.length)
    return (
      <section className="card empty-note">
        <ListChecks />
        {jobs
          ? "No operations yet"
          : "Operation history unavailable on this host"}
      </section>
    );
  const seen = new Set<string>();
  return (
    <section className="card" aria-label="Operation history">
      {jobs.map((j) => {
        const current = !seen.has(j.uid);
        seen.add(j.uid);
        const power = ["start", "stop", "restart", "force"].includes(j.kind);
        const check =
          power &&
          current &&
          ["interrupted", "recovery required"].includes(j.status);
        const cancel = power && j.status === "queued";
        const vm = state.vms.find((v) => v.uid === j.uid);
        return (
          <div className="operation-row" key={j.id}>
            <div>
              {vm ? <a href={"#instance/" + j.uid}>{j.name}</a> : j.name} ·{" "}
              <strong>{j.kind}</strong>
              <small>{date(j.created)}</small>
            </div>
            <div>
              <strong>{j.status}</strong>
              <small>
                {j.error || (j.status === "running" ? j.progress : "")}
              </small>
              {j.recovery && <small>{j.recovery}</small>}
            </div>
            {vm && (check || cancel) && (
              <Button
                variant="outline"
                disabled={busy}
                onClick={() =>
                  send("vm/" + j.uid, {
                    action: cancel ? "cancel-job" : "check-job",
                    operation: j.id,
                  })
                }
              >
                {cancel ? "Cancel request" : "Check power state"}
              </Button>
            )}
          </div>
        );
      })}
    </section>
  );
}
