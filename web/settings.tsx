import type { ReactNode } from "react";
import {
  Copy,
  Network,
  LogOut,
  Bell,
  ShieldCheck,
  Layers,
  Sun,
  Moon,
  Monitor,
  ExternalLink,
  type LucideIcon,
} from "lucide-react";
import { Button } from "./button";

const preferences = [
  "Deployment updates",
  "Instance status changes",
  "Operation failures",
];

function Setting({
  icon: Icon,
  title,
  hint,
  children,
}: {
  icon: LucideIcon;
  title: string;
  hint: string;
  children: ReactNode;
}) {
  return (
    <section className="setting">
      <div className="title">
        <i>
          <Icon />
        </i>
        <div>
          <h2>{title}</h2>
          <p>{hint}</p>
        </div>
      </div>
      <div className="settingbody">{children}</div>
    </section>
  );
}

export function SettingsPage({
  copy,
  signOut,
  theme,
  change,
  prefs,
  toggle,
}: {
  copy: (value: string) => void;
  signOut: () => void;
  theme: string;
  change: (s: string) => void;
  prefs: boolean[];
  toggle: (i: number) => void;
}) {
  const local =
    document
      .querySelector('meta[name="dumbstack-host"]')
      ?.getAttribute("content") === "local" ||
    location.hostname === "localhost";
  return (
    <div className="settings">
      <Setting
        icon={Monitor}
        title="Appearance"
        hint="Choose a theme for this browser."
      >
        <div className="seg" role="group" aria-label="Theme">
          {(["Light", "Dark", "System"] as const).map((mode, i) => {
            const Icon = [Sun, Moon, Monitor][i];
            return (
              <button
                key={mode}
                aria-pressed={theme === mode}
                onClick={() => change(mode)}
              >
                <Icon />
                {mode}
              </button>
            );
          })}
        </div>
      </Setting>
      <Setting
        icon={Bell}
        title="Notifications"
        hint="Choose which alerts appear in this browser."
      >
        {preferences.map((label, i) => (
          <label className="between" key={label}>
            {label}
            <button
              role="switch"
              aria-label={label}
              aria-checked={prefs[i]}
              onClick={() => toggle(i)}
            />
          </label>
        ))}
      </Setting>
      <Setting
        icon={ShieldCheck}
        title="Account & security"
        hint={
          local
            ? "Local administrator"
            : location.port === "9443"
              ? "LAN administrator"
              : "Signed in as Administrator via Tailscale."
        }
      >
        <div className="between">
          Session duration<b>8 hours</b>
        </div>
        <div className="between">
          Sign-in limit<b>5 attempts per minute</b>
        </div>
        <Button className="signout" variant="outline" onClick={signOut}>
          <LogOut />
          Sign out
        </Button>
      </Setting>
      <Setting
        icon={local ? Layers : Network}
        title={
          local
            ? "Local dashboard"
            : location.port === "9443"
              ? "Private LAN"
              : "Tailscale"
        }
        hint={
          local ? "This computer only" : "Private HTTPS access to this portal."
        }
      >
        <div className="portal-address">
          <div>
            <span>{location.host}</span>
          </div>
          <Button
            aria-label="Copy portal URL"
            onClick={() => copy(location.origin)}
          >
            <Copy />
            Copy
          </Button>
          {!local && location.port !== "9443" && (
            <Button asChild variant="outline">
              <a
                href="https://console.tailscale.com/admin/machines"
                target="_blank"
                rel="noreferrer"
              >
                <ExternalLink />
                Manage devices
              </a>
            </Button>
          )}
        </div>
      </Setting>
    </div>
  );
}
