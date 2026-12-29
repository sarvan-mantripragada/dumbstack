import { Tabs } from "radix-ui";
import { useValidation } from "./feedback";
import { useEffect, useState } from "react";
import { siAlpinelinux, siUbuntu, siDebian, siFedora } from "simple-icons";
import {
  Plus,
  Minus,
  Server,
  KeyRound,
  Layers,
  FileText,
  HardDrive,
  Cpu,
  MemoryStick,
  Rocket,
  Info,
  Eye,
  EyeOff,
  Disc,
  UserRound,
} from "lucide-react";
import type { State, VM } from "./model";
import { Button } from "./button";
import { gib } from "./dashboard";
export const osName = (name: string) =>
  name + (/^Ubuntu (22|24|26)\.04$/.test(name) ? " LTS" : "");
export function profile(image: string, half = false) {
  const cpu = half ? 0.5 : 1;
  if (/^(Debian|Alpine) /.test(image))
    return { min: [cpu, 512, 4], usage: "Very low" };
  if (image.startsWith("Fedora"))
    return { min: [2, 2048, 20], usage: "Moderate" };
  return { min: [cpu, 1024, 5], usage: "Low" };
}
export function OS({ name }: { name: string }) {
  const ubuntu = name.startsWith("Ubuntu");
  const fedora = name.startsWith("Fedora");
  const alpine = name.startsWith("Alpine");
  if (!alpine && !ubuntu && !fedora && !name.startsWith("Debian"))
    return <Disc />;
  return (
    <svg
      aria-hidden
      className={
        "os " +
        (alpine ? "alpine" : ubuntu ? "ubuntu" : fedora ? "fedora" : "debian")
      }
      viewBox="0 0 24 24"
    >
      <path
        fill="currentColor"
        d={
          (alpine
            ? siAlpinelinux
            : ubuntu
              ? siUbuntu
              : fedora
                ? siFedora
                : siDebian
          ).path
        }
      />
    </svg>
  );
}
function PasswordNotice({ id }: { id: string }) {
  return (
    <small id={id} className="password-note">
      Save this password now. dumbstack won’t store it or show it again.
    </small>
  );
}

export function Password({
  optional = false,
  label = "VM password",
}: {
  optional?: boolean;
  label?: string;
}) {
  const [show, reveal] = useState(false);
  return (
    <label>
      {label}
      <span className="password">
        <input
          name="password"
          aria-describedby="reinstall-password-note"
          type={show ? "text" : "password"}
          required={!optional}
          minLength={8}
          maxLength={128}
          autoComplete="new-password"
          placeholder={
            optional ? "Blank for key-only access" : "At least 8 characters"
          }
        />
        <button
          type="button"
          aria-label={show ? "Hide password" : "Show password"}
          onClick={() => reveal(!show)}
        >
          {show ? <EyeOff /> : <Eye />}
        </button>
      </span>
      <PasswordNotice id="reinstall-password-note" />
    </label>
  );
}
export function Resources({
  state,
  v,
  image,
  values,
  set,
}: {
  state: State;
  v?: VM;
  image: string;
  values: number[];
  set: (n: number[]) => void;
}) {
  return (
    <>
      <div className="sizes">
        {["vCPU", "RAM (GiB)", "Storage (GiB)"].map((label, i) => {
          const I = [Cpu, MemoryStick, HardDrive][i],
            min = Math.max(
              profile(image, state.host.half_cpu).min[i],
              i === 2 && v ? v.disk : 0,
            ),
            available =
              state.host.free[i] + (v ? [v.cpu, v.ram, v.disk][i] : 0),
            scale = i === 1 ? 1024 : 1,
            cpuStep = state.host.half_cpu ? 0.5 : 1,
            max =
              i === 0
                ? Math.floor(
                    Math.min(state.host.threads ?? available, available) /
                      cpuStep,
                  ) * cpuStep
                : available,
            step = [cpuStep, 256, 5][i];
          const ceiling = Math.floor((max / scale) * 100) / 100;
          const update = (n: number) =>
            set(values.map((x, j) => (i === j ? n : x)));
          return (
            <div key={label}>
              <label htmlFor={"sz" + i}>
                <I />
                {label}
              </label>
              <small>
                {max < min
                  ? ceiling + " available"
                  : min / scale + "–" + ceiling}
              </small>
              <div className="step">
                <button
                  type="button"
                  aria-label={"Decrease " + label}
                  disabled={values[i] <= min}
                  onClick={() => update(Math.max(min, values[i] - step))}
                >
                  <Minus />
                </button>
                <input
                  id={"sz" + i}
                  name={["cpu", "ram", "disk"][i]}
                  type="number"
                  min={min / scale}
                  step={i === 0 ? step : 1 / scale}
                  max={max / scale}
                  value={values[i] / scale || ""}
                  required
                  onChange={(e) => update(Number(e.target.value) * scale)}
                  onBlur={(e) => {
                    const n = Number(e.currentTarget.value) * scale;
                    if (n < min) update(min);
                  }}
                />
                <button
                  type="button"
                  aria-label={"Increase " + label}
                  disabled={max < min || values[i] >= max}
                  onClick={() =>
                    update(Math.max(min, Math.min(max, values[i] + step)))
                  }
                >
                  <Plus />
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </>
  );
}
export function Create({
  retry,
  state,
  send,
  add,
  busy,
  added,
}: {
  retry?: VM;
  state: State;
  send: (data: object) => void;
  add: () => void;
  busy: boolean;
  added: string;
}) {
  const [image, pick] = useState(
      retry?.image ??
        Object.keys(state.images).find((o) => o.startsWith("Ubuntu ")) ??
        Object.keys(state.images)[0],
    ),
    [name, rename] = useState(retry?.name ?? ""),
    [username, user] = useState(
      retry && retry.username !== "root" ? retry.username : "",
    ),
    [access, setAccess] = useState(
      retry?.username === "root"
        ? "root"
        : retry?.key && state.guest_tailscale !== false
          ? "ssh"
          : "guest",
    ),
    [key, choose] = useState<string | undefined>(retry?.key ?? undefined),
    [sizes, resize] = useState(
      retry ? [retry.cpu, retry.ram, retry.disk] : profile(image).min,
    );
  const { issue, validation } = useValidation();
  useEffect(() => {
    if (added) choose(added);
  }, [added]);
  const root = access === "root",
    login = root ? "root" : username || "clouduser";
  const selected = key ?? added,
    available = state.keys.some((k) => k.name === selected) ? selected : "";
  const shortages = sizes.flatMap((n, i) => {
    const free = state.host.free[i];
    if (n <= free) return [];
    if (i === 0 && !free)
      return [
        "Shared vCPU budget reached. Stopped VMs still count toward the budget.",
      ];
    const unit = ["vCPU", "GiB RAM", "GiB storage"][i];
    const scale = i === 1 ? 1024 : 1;
    return [
      n / scale +
        " " +
        unit +
        " requested, " +
        Math.floor((free / scale) * 100) / 100 +
        " available.",
    ];
  });
  const usernameField = (
    <input
      name="username"
      aria-label="Username"
      placeholder="Username"
      value={username}
      onChange={(e) => user(e.target.value)}
      pattern="(?!root$)[a-z][a-z0-9_]{0,30}"
      autoComplete="off"
    />
  );
  const problem = !state.enabled
    ? "VM management is disabled."
    : !Object.prototype.hasOwnProperty.call(state.images, image)
      ? "Select an available operating system."
      : state.vms.some((v) => v.name === name && v.uid !== retry?.uid)
        ? "Name already in use. Choose a different name or remove the failed record."
        : access === "ssh" && !available
          ? "Select or add an SSH public key to deploy."
          : shortages.join(" ");
  return (
    <form
      className="builder"
      {...validation}
      onSubmit={(ev) => {
        ev.preventDefault();
        if (problem) return;
        const fields = Object.fromEntries(new FormData(ev.currentTarget));
        const password = ev.currentTarget.querySelector<HTMLInputElement>(
          'input[name="password"]',
        );
        if (password) password.value = "";
        send({
          ...fields,
          retry: retry?.uid,
          ram: sizes[1],
          access: root ? "root" : "guest",
          username: login,
          image,
        });
      }}
    >
      <div className="stack">
        {issue && (
          <div className="notice bad formerror" role="alert">
            {issue}
          </div>
        )}
        <section>
          <div className="title">
            <Layers />
            <div>
              <h2>Operating system</h2>
              <p>Choose an operating system for your instance.</p>
            </div>
          </div>
          <div className="systems">
            {Object.keys(state.images)
              .sort()
              .map((o) => (
                <button
                  type="button"
                  key={o}
                  aria-pressed={image === o}
                  onClick={() => {
                    if (o === image) return;
                    const previous = profile(image).min;
                    resize(
                      profile(o).min.map((n, i) =>
                        i === 0 && sizes[i] === 0.5 && state.host.half_cpu
                          ? 0.5
                          : sizes[i] === previous[i]
                            ? n
                            : Math.max(n, sizes[i]),
                      ),
                    );
                    pick(o);
                  }}
                >
                  <OS name={o} />
                  <b>{osName(o)}</b>
                </button>
              ))}
          </div>
        </section>
        <section>
          <div className="title">
            <Server />
            <div>
              <h2>Instance details</h2>
              <p>Configure the name, compute, memory and storage.</p>
            </div>
          </div>
          <label>
            Instance name
            <input
              name="name"
              readOnly={!!retry}
              value={name}
              onChange={(e) => rename(e.target.value)}
              placeholder="web-01"
              required
              pattern="[a-z][a-z0-9\-]{0,29}[a-z0-9]"
              maxLength={31}
              title="2–31 lowercase letters, digits or hyphens. Start with a letter and end with a letter or number."
            />
          </label>
          <Resources image={image} state={state} values={sizes} set={resize} />
        </section>
        <section>
          <div className="title">
            <KeyRound />
            <div>
              <h2>Access</h2>
              <p>Choose how to access your instance.</p>
            </div>
          </div>
          <Tabs.Root value={access} onValueChange={setAccess}>
            <Tabs.List className="seg access-tabs" aria-label="VM access">
              <Tabs.Trigger value="root">Root</Tabs.Trigger>
              <Tabs.Trigger value="guest">Guest</Tabs.Trigger>
              {state.guest_tailscale !== false && (
                <Tabs.Trigger value="ssh">SSH key</Tabs.Trigger>
              )}
            </Tabs.List>
            <Tabs.Content value="root">
              <input
                name="password"
                type="password"
                aria-label="Root password"
                aria-describedby="vm-password-note"
                placeholder="Password"
                required
                minLength={8}
                maxLength={128}
                autoComplete="new-password"
              />
            </Tabs.Content>
            <Tabs.Content value="guest">
              <div className="pair">
                {usernameField}
                <input
                  name="password"
                  type="password"
                  aria-label="Password"
                  aria-describedby="vm-password-note"
                  placeholder="Password"
                  required
                  minLength={8}
                  maxLength={128}
                  autoComplete="new-password"
                />
              </div>
            </Tabs.Content>
            <Tabs.Content value="ssh">
              {usernameField}
              <div className="keyrow">
                <label>
                  <select
                    aria-label="SSH public key"
                    name="key"
                    required
                    value={available}
                    onChange={(e) => choose(e.target.value)}
                  >
                    <option value="">Select an SSH public key</option>
                    {state.keys.map((k) => (
                      <option key={k.name}>{k.name}</option>
                    ))}
                  </select>
                </label>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    add();
                  }}
                >
                  <Plus />
                  Add key
                </Button>
              </div>
            </Tabs.Content>
          </Tabs.Root>
          {access !== "ssh" && <PasswordNotice id="vm-password-note" />}
        </section>
      </div>
      <section className="summary">
        <div className="title">
          <FileText />
          <div>
            <h2>Instance summary</h2>
            <p>Review your instance configuration.</p>
          </div>
        </div>
        {[
          "Operating system",
          "Instance name",
          "vCPU",
          "RAM",
          "Storage",
          "Username",
          "SSH key",
        ].map((x, i) => {
          const I = [
            Disc,
            Server,
            Cpu,
            MemoryStick,
            HardDrive,
            UserRound,
            KeyRound,
          ][i];
          return (
            <div className="summaryline" key={x}>
              <I />
              {x}
              <b>
                {
                  [
                    osName(image),
                    name || "—",
                    sizes[0],
                    gib(sizes[1]),
                    sizes[2] + " GiB",
                    login,
                    access === "ssh" ? available || "Select a key" : "None",
                  ][i]
                }
              </b>
            </div>
          );
        })}
        {problem && (
          <div className="notice bad" role="alert">
            <Info />
            {problem}
          </div>
        )}
        <Button disabled={busy || !!problem}>
          <Rocket />
          {busy ? "Deploying…" : retry ? "Try again" : "Deploy Instance"}
        </Button>
      </section>
    </form>
  );
}
