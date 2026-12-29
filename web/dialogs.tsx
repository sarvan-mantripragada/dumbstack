import { useValidation } from "./feedback";
import { useState } from "react";
import { Dialog } from "radix-ui";
import { X, TriangleAlert, KeyRound, Server } from "lucide-react";
import { Button } from "./button";
import { profile, Resources, Password, osName } from "./create";
import type { State, VM } from "./model";
export type RequestAction = { a: string; v?: VM; target?: string };
export const titles: Record<string, string> = {
  add: "Add SSH key",
  forget: "Remove SSH key",
  delete: "Delete instance",
  retry: "Try again",
  remove: "Remove record",
  stop: "Stop instance",
  restart: "Restart instance",
  force: "Force shutdown",
  rename: "Rename instance",
  clone: "Clone instance",
  disk: "Add disk",
  resize: "Resize instance",
  restore: "Restore snapshot",
  discard: "Delete snapshot",
  reinstall: "Reinstall OS",
  schedule: "Daily backup",
  start: "Start instance",
  snapshot: "Create snapshot",
  export: "Export backup",
  logout: "Sign out",
};
export function Modal({
  request,
  state,
  close,
  send,
  busy,
  error,
}: {
  request: RequestAction;
  state: State;
  close: () => void;
  send: (url: string, body: object, next?: number, method?: string) => void;
  busy: boolean;
  error: string;
}) {
  const { v, a, target } = request,
    [values, resize] = useState(() =>
      v
        ? [v.cpu, v.ram, v.disk].map((n, i) =>
            Math.max(n, profile(v.image, state.host.half_cpu).min[i]),
          )
        : [],
    );
  const { issue, set, validation } = useValidation();
  const danger = [
    "delete",
    "force",
    "restore",
    "discard",
    "reinstall",
    "forget",
    "remove",
  ].includes(a);
  const title =
    a === "schedule"
      ? (v?.scheduled ? "Disable" : "Enable") + " daily backup"
      : titles[a];
  const details: Record<string, string> = {
    add: "Paste an OpenSSH public key. Your private key stays on your device.",
    forget:
      "Remove " +
      target +
      " from saved keys? Existing VMs will keep their access.",
    remove:
      "This only removes the failed record. You can reuse the name afterward.",
    delete:
      state.guest_tailscale === false
        ? "Permanently erase this VM, its disks and snapshots. This cannot be undone."
        : "Permanently erase this VM, all its disks and snapshots, and remove its Tailscale device. This cannot be undone.",
    stop: "Shut down the guest gracefully. Services will be offline until you start it again.",
    restart: "Active connections will close while the VM reboots.",
    force: "The VM will power off immediately. Unsaved changes may be lost.",
    rename:
      state.guest_tailscale === false
        ? "Rename and restart this VM."
        : "This changes the Tailscale hostname and restarts the VM.",
    clone:
      state.guest_tailscale === false
        ? "Copy the root disk, including application data and login access."
        : "Copy the root disk, including application data and login access, with a new tailnet identity.",
    disk: "Attach a blank disk. Extra disks are excluded from snapshots and exports.",
    resize:
      "Disk capacity can only increase. Remove snapshots before resizing.",
    restore:
      "Replace the root disk with " +
      target +
      ". Changes made since this snapshot will be lost.",
    discard:
      "Permanently remove " +
      target +
      ". The current VM disk will stay intact.",
    reinstall:
      state.guest_tailscale === false
        ? "Erase the root disk and reinstall the operating system."
        : "Erase the root disk and replace the tailnet identity. Your username and any original SSH key will stay the same.",
    schedule: v?.scheduled
      ? "Existing exports will be kept."
      : "Create a daily root disk export. Backups use local disk space and are kept until manually removed.",
    logout: "End your dashboard session. Your VMs will continue running.",
  };
  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open && !busy) close();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content
          className="modal"
          onOpenAutoFocus={(e) => {
            const el = e.currentTarget as HTMLElement;
            const first = el.querySelector<HTMLElement>(
              "input,textarea,select,footer button",
            );
            if (first) {
              e.preventDefault();
              first.focus();
            }
          }}
        >
          <Dialog.Close disabled={busy} aria-label="Close" className="close">
            <X />
          </Dialog.Close>
          <i className={danger ? "red" : ""}>
            {danger ? (
              <TriangleAlert />
            ) : a === "add" ? (
              <KeyRound />
            ) : (
              <Server />
            )}
          </i>
          <Dialog.Title>
            {title}
            {v ? " · " + v.name : ""}
          </Dialog.Title>
          <Dialog.Description>{details[a]}</Dialog.Description>
          <form
            {...validation}
            onSubmit={(ev) => {
              ev.preventDefault();
              const data = Object.fromEntries(new FormData(ev.currentTarget));
              const password = ev.currentTarget.querySelector<HTMLInputElement>(
                'input[name="password"]',
              );
              if (password) password.value = "";
              if (a === "logout") return send("logout", {}, 0);
              if (a === "add")
                return send("keys", {
                  name: data.name,
                  public: String(data.public)
                    .trim()
                    .split(/\s+/)
                    .slice(0, 2)
                    .join(" "),
                });
              if (a === "forget")
                return send(
                  "keys/" + target,
                  { action: "delete", confirm: target },
                  undefined,
                  "DELETE",
                );
              if (!v) return;
              const body = {
                action: a === "remove" ? "delete" : a,
                confirm: v.name,
                target,
                ...(a === "resize"
                  ? { size: { ...data, ram: values[1] } }
                  : data),
              };
              send(
                "vm/" + v.uid + (a === "clone" ? "/clone" : ""),
                body,
                ["clone", "remove", "delete"].includes(a) ? 1 : undefined,
              );
            }}
          >
            {["rename", "clone", "add"].includes(a) && (
              <label>
                {a === "add" ? "Key name" : "New instance name"}
                <input
                  name={a === "add" ? "name" : "target"}
                  required
                  placeholder={a === "add" ? "my-laptop" : "web-02"}
                  pattern="[a-z][a-z0-9\-]{0,29}[a-z0-9]"
                  maxLength={31}
                />
                <small>
                  2–31 characters. Start with a lowercase letter. Use lowercase
                  letters, digits or internal hyphens.
                </small>
              </label>
            )}
            {a === "add" && (
              <label>
                Public key
                <textarea
                  name="public"
                  required
                  placeholder="ssh-ed25519 …"
                  onPaste={(ev) => {
                    if (
                      ev.clipboardData.getData("text").includes("PRIVATE KEY")
                    ) {
                      ev.preventDefault();
                      ev.currentTarget.setCustomValidity(
                        "Private key blocked. Use a .pub file.",
                      );
                      set("Private key blocked. Use a .pub file.");
                    }
                  }}
                  onInput={(ev) => ev.currentTarget.setCustomValidity("")}
                />
              </label>
            )}
            {a === "disk" && (
              <label>
                Size (GiB)
                <input
                  name="gb"
                  type="number"
                  defaultValue={10}
                  min={1}
                  max={state.host.free[2]}
                  required
                />
              </label>
            )}
            {a === "resize" && v && (
              <Resources
                image={v.image}
                v={v}
                state={state}
                values={values}
                set={resize}
              />
            )}
            {a === "reinstall" && (
              <>
                <label>
                  Operating system
                  <select
                    name="image"
                    required
                    defaultValue={
                      v?.image && Object.hasOwn(state.images, v.image)
                        ? v.image
                        : ""
                    }
                  >
                    <option disabled value="">
                      Select an operating system
                    </option>
                    {Object.keys(state.images).map((o) => (
                      <option value={o} key={o}>
                        {osName(o)}
                      </option>
                    ))}
                  </select>
                </label>
                {!!v?.password_login && <Password label="New VM password" />}
              </>
            )}
            {issue && (
              <p className="notice bad" role="alert">
                {issue}
              </p>
            )}
            {error && (
              <p className="notice bad" role="alert">
                {error}
              </p>
            )}
            <footer>
              <Dialog.Close asChild>
                <Button variant="outline" type="button" disabled={busy}>
                  Cancel
                </Button>
              </Dialog.Close>
              <Button
                variant={danger ? "destructive" : "default"}
                disabled={busy}
              >
                {busy ? "Working…" : title}
              </Button>
            </footer>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
