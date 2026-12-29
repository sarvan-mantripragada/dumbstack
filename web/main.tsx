import { Operations } from "./operations";
import { Backups } from "./backups";
import { ActivityLog } from "./activity";
import { Hosts, laptop, hostName, hostQuery } from "./hosts";
import { Progress } from "./feedback";
import { useState, useEffect, useRef, lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { DropdownMenu as Menu, Dialog } from "radix-ui";
import {
  Search,
  ListChecks,
  Eye,
  EyeOff,
  ChartColumn,
  Server,
  Plus,
  KeyRound,
  Archive,
  Activity,
  Settings,
  Copy,
  Cpu,
  MemoryStick,
  HardDrive,
  ArrowRight,
  Terminal,
  Ellipsis,
  Menu as Hamburger,
  X,
  Check,
  Network,
  ChevronLeft,
  Play,
  RotateCw,
  Square,
  Trash2,
  Pencil,
  Info,
  LoaderCircle,
} from "lucide-react";
import "@fontsource-variable/inter/index.css";
import { Button } from "./button";
import { Dashboard, Chart, gib } from "./dashboard";
import { Create, OS, osName } from "./create";
import { Modal, titles, type RequestAction } from "./dialogs";
import { SettingsPage } from "./settings";
import { date, type State, type VM } from "./model";
import "./style.css";
function LoginPassword() {
  const [visible, setVisible] = useState(false);
  return (
    <div className="signin-field">
      <label htmlFor="admin-password">Website password</label>
      <span className="password">
        <input
          id="admin-password"
          required
          name="password"
          type={visible ? "text" : "password"}
          autoComplete="current-password"
        />
        <button
          type="button"
          aria-label={visible ? "Hide password" : "Show password"}
          onClick={() => setVisible(!visible)}
        >
          {visible ? <EyeOff /> : <Eye />}
        </button>
      </span>
    </div>
  );
}
const Console = lazy(() => import("./console"));
const pages = [
  "Dashboard",
  "Instances",
  "Create Instance",
  "SSH Keys",
  "Backups",
  "Activity",
  "Settings",
  "Operations",
];
const icons = [
  ChartColumn,
  Server,
  Plus,
  KeyRound,
  Archive,
  Activity,
  Settings,
  ListChecks,
];
const route = () => location.hash.slice(1).split("/");
const command = (v: VM) => "ssh " + v.username + "@" + v.ip;
function status(v: VM) {
  return v.stage === "Ready" ? v.status : v.stage;
}
function Badge({ v }: { v: VM }) {
  const s = status(v);
  return (
    <span
      className={
        "badge " +
        (s === "Running"
          ? "good"
          : s === "Stopped" || s === "Unknown"
            ? "neutral"
            : s === "Failed" || /review/.test(s)
              ? "bad"
              : "pending")
      }
    >
      <b className="dot" />
      {s}
    </span>
  );
}
function App() {
  const [path, setPath] = useState(route),
    [state, load] = useState<State>(),
    [login, auth] = useState(false),
    [error, warn] = useState(""),
    [terminal, toggle] = useState(false),
    [drawer, open] = useState(false),
    [busy, wait] = useState(false),
    [added, keyAdded] = useState(""),
    [offline, disconnect] = useState(false);
  const opening = useRef(false);
  const [mode, theme] = useState(localStorage.theme || "Dark"),
    [system, systemDark] = useState(
      matchMedia("(prefers-color-scheme: dark)").matches,
    );
  const [prefs, pref] = useState(
    [0, 1, 2].map((i) => localStorage["notify" + i] !== "off"),
  );
  const [modal, show] = useState<RequestAction>(),
    [toast, announce] = useState(""),
    [query, filter] = useState("");
  const previous = useRef<Record<string, string>>({}),
    serial = useRef(0);
  const page =
    path[0] === "instance"
      ? 8
      : Math.max(
          0,
          pages.findIndex((x) => x.toLowerCase().replace(" ", "-") === path[0]),
        );
  const dark =
    mode === "Dark" || mode === "dark" || (mode === "System" && system);
  useEffect(() => {
    document.documentElement.dataset.theme = dark ? "dark" : "light";
  }, [dark]);
  useEffect(() => {
    const m = matchMedia("(prefers-color-scheme: dark)");
    function sync() {
      systemDark(m.matches);
    }
    function hash() {
      setPath(route());
      toggle(opening.current);
      opening.current = false;
      show(undefined);
      warn("");
      open(false);
      if (route()[0] !== "instances") filter("");
      keyAdded("");
      window.scrollTo(0, 0);
    }
    window.addEventListener("hashchange", hash);
    m.addEventListener("change", sync);
    return () => {
      window.removeEventListener("hashchange", hash);
      m.removeEventListener("change", sync);
    };
  }, []);
  useEffect(() => {
    if (toast) {
      const t = setTimeout(() => announce(""), 3600);
      return () => clearTimeout(t);
    }
  }, [toast]);
  function go(i: number, v?: VM) {
    open(false);
    location.hash =
      i === 8 ? "instance/" + v!.uid : pages[i].toLowerCase().replace(" ", "-");
  }
  function change(x: string) {
    theme(x);
    localStorage.theme = x;
  }
  function ask(a: string, v?: VM, target?: string) {
    warn("");
    show({
      a: a === "delete" && v?.stage === "Failed" ? "remove" : a,
      v,
      target,
    });
  }
  const supportsWatch = useRef(false);
  async function api(url: string, data?: object, method = "POST") {
    const res = await fetch(
      "/api/" + url + hostQuery,
      data
        ? {
            method,
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(data),
          }
        : {},
    );
    if (res.status === 401) {
      load(undefined);
      auth(true);
      show(undefined);
      if (!data) {
        disconnect(false);
        return;
      }
    }
    if (!res.ok)
      throw Error(
        (await res.json().catch(() => null))?.detail ||
          (res.status === 429
            ? "Too many requests. Wait one minute and try again."
            : "Request failed (" + res.status + ")"),
      );
    if (url === "state")
      supportsWatch.current = res.headers.get("X-Dumbstack-Watch") === "1";
    return res.json();
  }
  async function refresh() {
    const ticket = ++serial.current;
    try {
      const s: State = await api("state");
      if (!s || ticket !== serial.current) return;
      acceptState(s);
    } catch {
      if (ticket === serial.current) disconnect(true);
    }
  }
  function acceptState(s: State) {
    load(s);
    auth(false);
    disconnect(false);
    for (const x of s.vms) {
      const old = previous.current[x.uid],
        current = status(x);
      if (
        old &&
        old !== current &&
        prefs[
          current === "Failed" || current.includes("review")
            ? 2
            : x.stage === "Ready" && ["Stopped", "Running"].includes(old)
              ? 1
              : 0
        ]
      )
        announce(x.name + " · " + current);
      previous.current[x.uid] = current;
    }
  }
  useEffect(() => {
    let stopped = false,
      socket: WebSocket | undefined,
      timer: number;
    let generation = 0;
    function pause() {
      generation++;
      window.clearTimeout(timer);
      if (socket) {
        socket.onclose = null;
        socket.onmessage = null;
        socket.close();
        socket = undefined;
      }
    }
    async function connect() {
      pause();
      if (document.hidden || login || stopped) return;
      const current = generation;
      await refresh();
      if (stopped || generation !== current) return;
      const retry = () => {
        timer = window.setTimeout(connect, 4000);
      };
      if (!supportsWatch.current) {
        retry();
        return;
      }
      socket = new WebSocket(
        (location.protocol === "http:" ? "ws://" : "wss://") +
          location.host +
          "/api/watch" +
          hostQuery,
      );
      socket.onmessage = (ev) => {
        if (stopped || generation !== current) return;
        try {
          acceptState(JSON.parse(ev.data));
        } catch {
          socket?.close();
        }
      };
      socket.onclose = retry;
    }
    connect();
    document.addEventListener("visibilitychange", connect);
    return () => {
      stopped = true;
      pause();
      document.removeEventListener("visibilitychange", connect);
    };
  }, [prefs, login]);
  async function submit(
    url: string,
    data: object,
    next?: number,
    method?: string,
  ) {
    if (busy) return;
    if (offline && url.startsWith("vm")) {
      warn("Wait for the host to reconnect before changing instances.");
      return;
    }
    wait(true);
    warn("");
    try {
      const result = await api(url, data, method);
      show(undefined);
      if (url === "logout") {
        load(undefined);
        auth(true);
        serial.current++;
        go(0);
        announce("");
        return;
      }
      if (url === "keys") {
        keyAdded((data as { name: string }).name);
        announce("Public key saved");
      }
      if (url.startsWith("keys/")) announce("Saved key removed");
      if (url.startsWith("vm/")) announce("Request accepted");
      await refresh();
      if (
        url === "vm" ||
        (data as { action?: string }).action === "recover-new"
      )
        go(8, { uid: result } as VM);
      else if (next !== undefined) go(next);
    } catch (e) {
      warn((e as Error).message);
      if (!modal) window.scrollTo(0, 0);
    } finally {
      wait(false);
    }
  }
  function act(x: VM, a: string, target?: string) {
    if (a === "schedule" || a === "export") {
      location.hash = "backups/" + x.uid;
      return;
    }
    if (a === "console") {
      if (page === 8) toggle(!terminal);
      else {
        opening.current = true;
        go(8, x);
      }
      return;
    }
    if (["start", "snapshot"].includes(a))
      submit("vm/" + x.uid, {
        action: a,
        confirm: x.name,
        target: a === "snapshot" ? "snap-" + Date.now() : undefined,
      });
    else ask(a, x, target);
  }
  async function copy(value: string, message = "Copied to clipboard") {
    try {
      await navigator.clipboard.writeText(value);
      announce(message);
    } catch {
      warn("Clipboard unavailable. Select and copy the text instead.");
    }
  }
  function credentialsButton(vm: VM) {
    const value = vm.ip ? command(vm) : vm.username;
    return (
      <Button
        className="copy"
        title={vm.ip ? value : "Copy console username"}
        onClick={() =>
          copy(value, vm.ip ? "SSH command copied" : "Console username copied")
        }
      >
        <Copy aria-hidden="true" />
        Copy credentials
      </Button>
    );
  }
  const brand = (
    <div className="brand">
      <img src="/assets/dumbstack.svg" alt="" />
      <div>dumbstack</div>
    </div>
  );
  const message = error && !modal && (
    <div className="notice bad" role="alert">
      <Info />
      {error}
      <button aria-label="Dismiss" onClick={() => warn("")}>
        <X />
      </button>
    </div>
  );
  if (!state || (offline && laptop))
    return (
      <div className="login">
        <section>
          {brand}
          {!login && offline && <Hosts />}
          {login ? (
            <form
              onSubmit={(ev) => {
                ev.preventDefault();
                submit(
                  "login",
                  Object.fromEntries(new FormData(ev.currentTarget)),
                );
              }}
            >
              <h1>Welcome back</h1>
              <LoginPassword />
              <Button disabled={busy}>
                {busy ? "Signing in…" : "Sign in"}
                <ArrowRight />
              </Button>
            </form>
          ) : (
            <p>
              {offline
                ? "Unable to reach " + hostName + ". Retrying…"
                : "Connecting to dumbstack…"}
            </p>
          )}
          {message}
        </section>
      </div>
    );
  const { vms, keys, events } = state,
    v = vms.find((x) => x.uid === path[1]);
  const navigation = (
    <>
      {brand}
      <nav>
        {pages.map((p, i) => {
          if (state?.guest_tailscale === false && p === "SSH Keys") return null;
          const I = icons[i];
          return (
            <button
              key={p}
              aria-current={(page === 8 ? 1 : page) === i ? "page" : undefined}
              onClick={() => go(i)}
            >
              <I />
              {p}
            </button>
          );
        })}
      </nav>
    </>
  );
  const create = (
    <Button onClick={() => go(2)}>
      <Plus />
      Create Instance
    </Button>
  );
  function actions(x: VM) {
    return x.stage === "Failed"
      ? ["remove"]
      : x.stage !== "Ready"
        ? []
        : x.status === "Running"
          ? ["console", "restart", "stop", "rename", "force", "delete"]
          : x.status === "Stopped"
            ? ["start", "resize", "clone", "delete"]
            : ["console"];
  }
  function menu(x: VM) {
    return (
      <Menu.Root>
        <Menu.Trigger className="iconbtn" aria-label={"Actions for " + x.name}>
          <Ellipsis />
        </Menu.Trigger>
        <Menu.Portal>
          <Menu.Content className="popup" align="end" sideOffset={6}>
            <Menu.Item onSelect={() => go(8, x)}>
              <Server />
              View details
            </Menu.Item>
            {actions(x).map((a) => {
              const I =
                (
                  {
                    start: Play,
                    stop: Square,
                    rename: Pencil,
                    console: Terminal,
                    restart: RotateCw,
                    delete: Trash2,
                    remove: Trash2,
                  } as Record<string, typeof Play>
                )[a] || ArrowRight;
              return (
                <Menu.Item
                  key={a}
                  className={
                    ["force", "delete", "remove"].includes(a) ? "red" : ""
                  }
                  onSelect={() => act(x, a)}
                >
                  <I />
                  {titles[a] || "Console"}
                </Menu.Item>
              );
            })}
          </Menu.Content>
        </Menu.Portal>
      </Menu.Root>
    );
  }
  const scope =
    page === 1 && ["running", "stopped", "failed"].includes(path[1])
      ? path[1]
      : "";
  const matches = vms.filter(
    (x) =>
      (!scope || status(x)?.toLowerCase() === scope) &&
      [x.name, x.ip, x.image, status(x)]
        .join(" ")
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  );
  return (
    <>
      <aside className="desktop">{navigation}</aside>
      <div className="mobile">
        <Dialog.Root open={drawer} onOpenChange={open}>
          <Dialog.Trigger className="iconbtn" aria-label="Open navigation">
            <Hamburger />
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className="overlay" />
            <Dialog.Content className="drawer" aria-describedby={undefined}>
              <Dialog.Title className="sr-only">Navigation</Dialog.Title>
              <Dialog.Close className="close" aria-label="Close">
                <X />
              </Dialog.Close>
              {navigation}
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        {brand}
      </div>
      <main>
        <header className="page-head">
          <div className="page-title">
            {page === 8 && (
              <button onClick={() => go(1)} className="link">
                <ChevronLeft />
                Instances
              </button>
            )}
            <h1>
              {page === 8
                ? v?.name || "Instance details"
                : page === 2
                  ? "Create Instance"
                  : pages[page]}
            </h1>
          </div>
          <Hosts busy={busy} />
          {page === 1 && vms.length > 0 && (
            <div className="vmfilter">
              <label className="searchbox">
                <Search />
                <input
                  type="search"
                  aria-label="Filter instances"
                  placeholder="Search instances…"
                  value={query}
                  onChange={(ev) => filter(ev.target.value)}
                />
              </label>
              <select
                aria-label="Instance status"
                value={scope}
                onChange={(ev) => {
                  location.hash =
                    "instances" +
                    (ev.target.value ? "/" + ev.target.value : "");
                }}
              >
                <option value="">All states</option>
                <option value="running">Running</option>
                <option value="stopped">Stopped</option>
                <option value="failed">Failed</option>
              </select>
              <div className="tools">{create}</div>
            </div>
          )}
        </header>
        {offline && (
          <div className="notice bad">
            Connection lost. Showing last known data. Retrying…
          </div>
        )}
        {message}
        {!state.enabled && (
          <div className="notice">
            Dashboard setup · VM management is disabled. Host usage remains
            live.
          </div>
        )}
        <div key={path.join("/")} className="stack">
          {page === 0 && (
            <>
              <Dashboard state={state} />
              <section className="updates">
                <h2>Instance updates</h2>
                <p>Recent activity for your instances.</p>
                {vms
                  .filter((x) => x.stage !== "Ready")
                  .map((x) => (
                    <button
                      className="row w-full"
                      key={x.uid}
                      onClick={() => go(8, x)}
                    >
                      <Server />
                      {x.name}
                      <Badge v={x} />
                      <ArrowRight />
                    </button>
                  ))}
                {events
                  .filter(
                    ({ event }) =>
                      /^[a-z][a-z0-9-]* · /.test(event) &&
                      !vms.some(
                        (x) =>
                          x.stage !== "Ready" &&
                          event.startsWith(x.name + " · "),
                      ),
                  )
                  .slice(0, 3)
                  .map(({ event, at }, i) => (
                    <div className="row" key={i}>
                      <Activity />
                      {event}
                      <small>{date(at)}</small>
                    </div>
                  ))}
                {!vms.some((x) => x.stage !== "Ready") &&
                  !events.some(({ event }) =>
                    /^[a-z][a-z0-9-]* · /.test(event),
                  ) && (
                    <div className="empty-note">
                      <Info />
                      No instance updates yet.
                    </div>
                  )}
              </section>
            </>
          )}
          {page === 1 && (
            <>
              {!matches.length && (
                <section className="empty">
                  <i>
                    <Server />
                  </i>
                  <h2>
                    {query || scope
                      ? "No matching instances"
                      : "Create your first instance"}
                  </h2>
                  {query || scope ? (
                    <Button
                      variant="outline"
                      onClick={() => {
                        filter("");
                        go(1);
                      }}
                    >
                      Clear filters
                    </Button>
                  ) : (
                    create
                  )}
                </section>
              )}
              {matches.map((x) => (
                <section className="instance" key={x.uid}>
                  <button className="vmname" onClick={() => go(8, x)}>
                    <i className="slate">
                      <Server />
                    </i>
                    <div>
                      <h2>{x.name}</h2>
                      <span>
                        <OS name={x.image} />
                        {osName(x.image)}
                      </span>
                    </div>
                    <Badge v={x} />
                  </button>
                  <div className="address">
                    <small>
                      <Network />
                      {state.guest_tailscale === false
                        ? "Access"
                        : "Tailscale IP"}
                    </small>
                    {x.ip ? (
                      <button onClick={() => copy(x.ip)} title="Copy IP">
                        {x.ip} <Copy aria-hidden="true" />
                      </button>
                    ) : (
                      <span>
                        {x.stage === "Failed"
                          ? "Removed"
                          : state.guest_tailscale === false
                            ? "Host only"
                            : "Pending"}
                      </span>
                    )}
                  </div>
                  <div className="vmtools">
                    {x.username &&
                    x.stage !== "Failed" &&
                    (x.ip || x.stage === "Ready") ? (
                      credentialsButton(x)
                    ) : (
                      <Button variant="outline" onClick={() => go(8, x)}>
                        View details
                      </Button>
                    )}
                    {menu(x)}
                  </div>
                </section>
              ))}
            </>
          )}
          {page === 2 && (
            <Create
              state={state}
              busy={busy}
              added={added}
              send={(data) => submit("vm", data)}
              add={() => ask("add")}
            />
          )}
          {page === 3 && (
            <section>
              <div className="between key-title">
                <h2>
                  Saved keys <small>{keys.length}</small>
                </h2>
                <Button onClick={() => ask("add")}>
                  <Plus /> Add SSH key
                </Button>
              </div>
              {!keys.length && <p>No keys saved.</p>}
              {keys.map((k) => (
                <div className="row" key={k.name}>
                  <KeyRound className="purple" />
                  <b>{k.name}</b>
                  <Button
                    variant="outline"
                    onClick={() => ask("forget", undefined, k.name)}
                  >
                    Remove
                  </Button>
                </div>
              ))}
            </section>
          )}
          {page === 4 && (
            <Backups state={state} uid={path[1]} busy={busy} send={submit} />
          )}
          {page === 5 && <ActivityLog events={events} vms={vms} />}
          {page === 6 && (
            <SettingsPage
              copy={copy}
              signOut={() => ask("logout")}
              theme={
                mode === "dark" ? "Dark" : mode === "light" ? "Light" : mode
              }
              change={change}
              prefs={prefs}
              toggle={(i) => {
                const p = [...prefs];
                p[i] = !p[i];
                localStorage["notify" + i] = p[i] ? "on" : "off";
                pref(p);
              }}
            />
          )}
          {page === 7 && <Operations state={state} busy={busy} send={submit} />}
          {page === 8 &&
            (!v ? (
              <section>
                Instance unavailable.{" "}
                <button className="link" onClick={() => go(1)}>
                  Return to instances
                </button>
              </section>
            ) : (
              <>
                <section>
                  <div className="between">
                    <div className="title">
                      <OS name={v.image} />
                      <h2>{osName(v.image)}</h2>
                      <Badge v={v} />
                    </div>
                    {v.stage === "Ready" && menu(v)}
                  </div>
                  <p>
                    Created {date(v.created)}
                    {v.uptime != null
                      ? " · Uptime " + Math.floor(v.uptime / 60) + " min"
                      : ""}
                  </p>
                  <div className="chips">
                    <span>
                      <Cpu />
                      {v.cpu} vCPU
                    </span>
                    <span>
                      <MemoryStick />
                      {gib(v.ram)} RAM
                    </span>
                    <span>
                      <HardDrive />
                      {v.disk} GiB disk{" "}
                      {v.storage != null && v.storage >= 0
                        ? " · " + (v.storage / 2 ** 30).toFixed(1) + " GiB used"
                        : ""}
                    </span>
                  </div>
                  <Progress v={v} remote={state.guest_tailscale !== false} />
                  {!v.ip && v.stage === "Ready" && v.username && (
                    <div className="row">
                      <Terminal />
                      <code>{v.username}</code>
                      {credentialsButton(v)}
                    </div>
                  )}
                  {v.ip && (
                    <>
                      <div className="row">
                        <Network />
                        {v.online
                          ? "Connected"
                          : "Offline or unverified"} · {v.dns}
                        <button className="link" onClick={() => copy(v.ip)}>
                          {v.ip} <Copy />
                        </button>
                      </div>
                      <div className="row">
                        <Terminal />
                        <code>{command(v)}</code>
                        {credentialsButton(v)}
                      </div>
                    </>
                  )}
                  <div className="actions">
                    {actions(v)
                      .filter((a) => !["force", "rename", "delete"].includes(a))
                      .map((a) => (
                        <Button
                          key={a}
                          disabled={busy}
                          variant={
                            a === "console" || a === "start"
                              ? "default"
                              : a === "delete" || a === "remove"
                                ? "destructive"
                                : "outline"
                          }
                          onClick={() => act(v, a)}
                        >
                          {a === "console"
                            ? terminal
                              ? "Close console"
                              : "Console"
                            : titles[a]}
                        </Button>
                      ))}
                  </div>
                </section>
                {terminal && v.stage === "Ready" && (
                  <Suspense fallback={<p>Connecting…</p>}>
                    <Console id={v.uid} />
                  </Suspense>
                )}
                {v.history && (
                  <div className="mini">
                    {["CPU", "Memory", "Network"].map((name, i) => {
                      const pts = v.history!.map((p) =>
                          i === 1 ? Number((p[i] / 1024).toFixed(2)) : p[i],
                        ),
                        unit = ["%", " GiB", " KiB/s"][i];
                      return (
                        <article key={name}>
                          <h2>
                            {name} · {pts.at(-1)}
                            {unit}
                          </h2>
                          <Chart
                            lines={[pts]}
                            labels={pts.map((_, j) =>
                              j === pts.length - 1
                                ? "Now"
                                : "−" + (pts.length - 1 - j),
                            )}
                            unit={unit}
                            violet={i === 1}
                            ceiling={i === 0 ? 100 : undefined}
                          />
                        </article>
                      );
                    })}
                  </div>
                )}
                {v.stage === "Ready" && (
                  <section>
                    <h2>Storage and recovery</h2>
                    <p>
                      Stop the instance before changing disks, taking or
                      restoring snapshots, or reinstalling. Exports exclude
                      extra disks.
                    </p>
                    {v.volumes.map((d) => (
                      <p key={d.name}>
                        {d.name} · {d.gb} GiB
                      </p>
                    ))}
                    <div className="actions">
                      {["snapshot", "disk", "schedule", "reinstall"].map(
                        (a) => (
                          <Button
                            variant="outline"
                            key={a}
                            disabled={
                              busy ||
                              (["snapshot", "disk", "reinstall"].includes(a) &&
                                v.status !== "Stopped")
                            }
                            onClick={() => act(v, a)}
                          >
                            {a === "schedule" ? "Manage backups" : titles[a]}
                          </Button>
                        ),
                      )}
                    </div>
                    {v.snaps.map((s) => (
                      <div key={s} className="row">
                        {s}
                        <button
                          disabled={v.status !== "Stopped"}
                          onClick={() => act(v, "restore", s)}
                        >
                          Restore
                        </button>
                        <button
                          className="red"
                          onClick={() => act(v, "discard", s)}
                        >
                          Delete snapshot
                        </button>
                      </div>
                    ))}
                  </section>
                )}
              </>
            ))}
        </div>
      </main>
      {modal && (
        <Modal
          request={modal}
          state={state}
          close={() => {
            show(undefined);
            warn("");
          }}
          send={submit}
          busy={busy}
          error={error}
        />
      )}
      {toast && (
        <button className="toast" role="status" onClick={() => announce("")}>
          <Check />
          {toast}
          <X />
        </button>
      )}
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
