import { useState } from "react";
import {
  Archive,
  Lock,
  CircleAlert,
  Download,
  Settings,
  RotateCcw,
  Copy,
  HardDrive,
} from "lucide-react";
import { Dialog } from "radix-ui";
import { Button } from "./button";
import { hostName, hostQuery } from "./hosts";
import { date, type State } from "./model";
import { useValidation } from "./feedback";

type RecordFile = NonNullable<State["archives"]>[number];
type Choice = {
  mode: "schedule" | "export" | "recover" | "recover-new";
  record?: RecordFile;
};
function Retrieve({ file }: { file: string }) {
  const [message, set] = useState("");
  const url = "/api/backup/" + encodeURIComponent(file) + hostQuery;
  const picker = (
    window as Window & {
      showSaveFilePicker?: (opts: {
        suggestedName: string;
      }) => Promise<{ createWritable: () => Promise<WritableStream> }>;
    }
  ).showSaveFilePicker;
  async function save() {
    try {
      const handle = await picker!.call(window, { suggestedName: file });
      set("Downloading…");
      const result = await fetch(url);
      if (
        !result.ok ||
        !result.body ||
        result.headers.get("content-type")?.includes("json")
      )
        throw Error();
      await result.body.pipeTo(await handle.createWritable());
      set("Saved");
    } catch (err) {
      set(
        err instanceof DOMException && err.name === "AbortError"
          ? ""
          : "Download failed. Please retry.",
      );
    }
  }
  return (
    <div>
      {picker ? (
        <Button
          variant="outline"
          disabled={message === "Downloading…"}
          onClick={save}
        >
          <Download />
          Retrieve backup
        </Button>
      ) : (
        <Button asChild variant="outline">
          <a href={url} download={file}>
            <Download />
            Retrieve backup
          </a>
        </Button>
      )}
      <small role="status">{message}</small>
    </div>
  );
}
export function Backups({
  state,
  uid,
  send,
  busy,
}: {
  state: State;
  uid?: string;
  send: (url: string, data: object) => void;
  busy: boolean;
}) {
  const [choice, open] = useState<Choice>();
  const [daily, enable] = useState(false);
  const [days, keep] = useState(0);
  const [typed, type] = useState("");
  const { issue, validation, set } = useValidation();
  const records = state.archives ?? [];
  const names = new Map(state.vms.map((v) => [v.uid, v.name]));
  for (const r of records)
    if (r.uid && !names.has(r.uid))
      names.set(r.uid, r.file.replace(/-\d+\.tar\.gz$/, "") + " · archived");
  const id = uid || names.keys().next().value;
  const v = state.vms.find((x) => x.uid === id);
  const files = records.filter((r) => r.uid === id);
  const legacy = state.archives
    ? records.filter((r) => !r.uid).map((r) => r.file)
    : state.backups;
  const mode = choice?.mode;
  const replace = mode === "recover";
  const policy = mode === "schedule";
  const title = policy
    ? "Backup settings"
    : replace
      ? "Replace stopped VM"
      : mode === "recover-new"
        ? "Restore as new VM"
        : "Back up now";
  const ready = v?.stage === "Ready" && !busy;
  function start(c: Choice) {
    type("");
    set("");
    enable(!!v?.scheduled);
    keep(v?.retention ?? 0);
    open(c);
  }
  return (
    <>
      <section className="backup-page">
        <div className="between">
          <div>
            <h2>Machine</h2>
            <p>{hostName} · Root disk only</p>
          </div>
          {names.size > 0 && (
            <select
              aria-label="Backup machine"
              value={id}
              onChange={(e) => (location.hash = "backups/" + e.target.value)}
            >
              {[...names].map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
          )}
        </div>
        {!id && <p>No machines yet.</p>}
        {v && (
          <div className="row">
            <div>
              <b>Daily backups · {v.scheduled ? "On" : "Off"}</b>
              <p>
                {v.folder || "default"} ·{" "}
                {v.retention
                  ? "Keep " + v.retention + " days"
                  : "Keep indefinitely"}
              </p>
              {!ready && (
                <small className={v.stage === "Failed" ? "failure" : ""}>
                  {v.stage === "Failed" && <CircleAlert />}
                  {v.stage}
                </small>
              )}
            </div>
            <div className="actions">
              <Button
                variant="outline"
                disabled={!ready || !state.archives}
                onClick={() => start({ mode: "schedule" })}
              >
                <Settings />
                Settings
              </Button>
              <Button
                disabled={!ready || !state.archives}
                onClick={() => start({ mode: "export" })}
              >
                <Archive />
                Back up now
              </Button>
            </div>
          </div>
        )}
      </section>
      {id && (
        <section>
          <h2>Saved backups</h2>
          <p>
            <Lock className="inline mr-2" />
            Downloads contain private keys, password hashes and machine
            identity. Store them securely.
          </p>
          {!files.length && <p>No backups yet for this machine.</p>}
          {files.map((r) => (
            <div className="row backup-entry" key={r.file}>
              <div>
                <b>{date(r.created)}</b>
                <small>
                  {r.scheduled ? "Daily" : "Manual"} ·{" "}
                  {r.location.replace("folder:", "")} ·{" "}
                  {(r.bytes / 1048576).toFixed(1)} MiB
                </small>
              </div>
              <div className="actions">
                <Retrieve file={r.file} />
                <Button
                  variant="outline"
                  disabled={busy}
                  onClick={() => start({ mode: "recover-new", record: r })}
                >
                  <Copy />
                  Restore as new VM
                </Button>
                {v && (
                  <Button
                    disabled={!ready || v.status !== "Stopped"}
                    variant="outline"
                    onClick={() => start({ mode: "recover", record: r })}
                  >
                    <RotateCcw />
                    Replace stopped VM
                  </Button>
                )}
              </div>
            </div>
          ))}
          {!!files.length && v && v.status !== "Stopped" && (
            <p>Stop this VM to replace its root disk.</p>
          )}
        </section>
      )}
      {!!legacy.length && (
        <section>
          <h2>Earlier exports</h2>
          <p>
            These files have no verified machine ID. They are excluded from
            automatic deletion.
          </p>
          {legacy.map((f) => (
            <div className="row backup-entry" key={f}>
              <span>{f}</span>
              <Retrieve file={f} />
            </div>
          ))}
        </section>
      )}
      <Dialog.Root
        open={!!choice}
        onOpenChange={(o) => {
          if (!o) open(undefined);
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="overlay" />
          <Dialog.Content className="modal">
            <HardDrive />
            <Dialog.Title>
              {title} · {names.get(id || "")}
            </Dialog.Title>
            <Dialog.Description>
              {policy
                ? "Runs every 24 hours when the host is available. Manual backups are kept."
                : replace
                  ? "This permanently replaces the root disk and login credentials. The machine will remain stopped."
                  : "recover-new" === mode
                    ? state.guest_tailscale === false
                      ? "Creates a new VM with the saved login and new SSH host keys."
                      : "Creates a new VM with the saved login, new SSH host keys and a separate Tailscale identity."
                    : "Save a root disk export on " +
                      hostName +
                      ". Stop the VM first for a consistent backup."}
            </Dialog.Description>
            {choice?.record && <p>{date(choice.record.created)}</p>}
            <form
              {...validation}
              onSubmit={(ev) => {
                ev.preventDefault();
                const data = Object.fromEntries(new FormData(ev.currentTarget));
                if (!id || !mode) return;
                send("vm/" + id, {
                  action: mode,
                  confirm:
                    mode === "recover-new" ? choice?.record?.file : v?.name,
                  archive: choice?.record?.file,
                  ...data,
                  ...(policy
                    ? {
                        daily,
                        retention: days,
                        confirm_retention: data.confirm_retention === "on",
                      }
                    : {}),
                });
                open(undefined);
              }}
            >
              {(policy || mode === "export") && (
                <label>
                  Save folder on {hostName}
                  <input
                    name="folder"
                    required
                    defaultValue={v?.folder || "default"}
                    pattern="[a-zA-Z0-9][a-zA-Z0-9_\-]{0,47}"
                  />
                  <small>
                    Private folder under /var/lib/dumbstack-helper/backups/
                  </small>
                </label>
              )}
              {policy && (
                <>
                  <label className="between">
                    Daily backups
                    <button
                      type="button"
                      role="switch"
                      aria-checked={daily}
                      onClick={() => enable(!daily)}
                    />
                  </label>
                  <label>
                    Keep daily backups for (days)
                    <input
                      required
                      type="number"
                      min="0"
                      max="3650"
                      value={days}
                      onChange={(e) => keep(Number(e.target.value))}
                    />
                    <small>0 keeps backups indefinitely.</small>
                  </label>
                  {daily && days > 0 && (
                    <label className="retention-confirm">
                      <input
                        name="confirm_retention"
                        type="checkbox"
                        required
                      />
                      Delete this VM’s daily backups older than {days} days
                      after a successful daily backup.
                    </label>
                  )}
                </>
              )}
              {replace && (
                <label>
                  Type {v?.name} to confirm
                  <input
                    name="typed"
                    required
                    value={typed}
                    onChange={(e) => type(e.target.value)}
                  />
                </label>
              )}
              {mode === "recover-new" && (
                <label>
                  New instance name
                  <input
                    name="target"
                    required
                    pattern="[a-z][a-z0-9\-]{0,29}[a-z0-9]"
                  />
                </label>
              )}
              {issue && <p role="alert">{issue}</p>}
              <footer>
                <Dialog.Close asChild>
                  <Button variant="outline" type="button">
                    Cancel
                  </Button>
                </Dialog.Close>
                <Button
                  variant={replace ? "destructive" : "default"}
                  disabled={busy || (replace && typed !== v?.name)}
                >
                  {policy ? "Save settings" : title}
                </Button>
              </footer>
            </form>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </>
  );
}
