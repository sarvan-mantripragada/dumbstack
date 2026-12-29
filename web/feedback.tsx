import { Check, LoaderCircle, AlertCircle } from "lucide-react";
import type { VM } from "./model";
import { useState } from "react";
import type { InvalidEvent } from "react";

export function useValidation() {
  const [issue, set] = useState("");
  function invalid(event: InvalidEvent<HTMLFormElement>) {
    event.preventDefault();
    const el = event.target as unknown as HTMLInputElement;
    if (el !== event.currentTarget.querySelector(":invalid")) return;
    const name = el.name;
    const hint: Record<string, string> = {
      name: "Use 2–31 lowercase letters, digits or hyphens. Start with a letter and end with a letter or digit.",
      target: "Enter a valid new instance name.",
      username:
        "Start with a lowercase letter and use up to 31 letters, digits or underscores.",
      password:
        "Use at least 8 characters for the VM password or choose a public key.",
      public: "Paste an OpenSSH public key.",
    };
    set(
      el.validity.customError
        ? el.validationMessage
        : hint[name] || el.validationMessage,
    );
    el.setAttribute("aria-invalid", "true");
    el.focus();
  }
  return {
    issue,
    set,
    validation: {
      onInvalid: invalid,
      onInput: (e: React.FormEvent<HTMLFormElement>) => {
        (e.target as HTMLElement).removeAttribute("aria-invalid");
        set("");
      },
    },
  };
}
const steps = [
  "Prepare disk",
  "Boot VM",
  "Guest setup",
  "Join tailnet",
  "Ready",
];
function recoveryHint(step: string) {
  if (step.endsWith("guest disk full"))
    return "Increase storage before retrying.";
  if (step.endsWith("guest DNS lookup failed"))
    return "Check DNS on the VM bridge and the host’s active network connection.";
  if (step.endsWith("package mirror unreachable"))
    return "Check VM uplinks with dumbstack doctor on the host. Verify the active adapter and guest internet access.";
  if (step.endsWith("repository verification failed"))
    return "Check the guest clock and repository signing keys before retrying.";
  if (step.endsWith("package manager busy"))
    return "Wait for package maintenance to finish before retrying.";
  if (step.endsWith("package unavailable"))
    return "Check the image’s package repositories or choose another image.";
  if (step === "Checking VM image")
    return "Check access to the Incus image server and availability of this OS version.";
  if (
    /^(Updating guest package lists|Installing Alpine packages|Installing openssh-server)/.test(
      step,
    )
  )
    return "Check the host’s network connection and guest package repositories.";
  if (step === "Waiting for Incus agent")
    return "Check that the image includes the Incus agent and has enough memory to boot.";
  return "";
}
export function Progress({ v, remote = true }: { v: VM; remote?: boolean }) {
  const failed =
    v.stage === "Failed" || v.stage.toLowerCase().includes("review");
  const current = v.failure || v.stage;
  if (current === "Ready") return null;
  const i =
    /^(Queued|Checking VM image|Downloading and preparing|Resetting identity)/.test(
      current,
    )
      ? 0
      : /^(Booting|Waiting for CPU quota|Verifying CPU quota|Waiting for Incus)/.test(
            current,
          )
        ? 1
        : /^(Waiting for cloud|Checking|Updating|Installing|Starting|Downloading Tailscale|Setting guest|Applying|Verifying)/.test(
              current,
            )
          ? 2
          : current === "Joining tailnet"
            ? 3
            : -1;
  return (
    <div aria-live="polite" className="progress">
      {i !== -1 && (
        <ol>
          {steps
            .filter((step) => remote || step !== "Join tailnet")
            .map((step, j) => (
              <li
                key={step}
                className={
                  j < i ? "done" : i === j ? (failed ? "red" : "blue") : ""
                }
                aria-current={j === i ? "step" : undefined}
              >
                <span>
                  {j < i ? (
                    <Check />
                  ) : i === j ? (
                    failed ? (
                      <AlertCircle />
                    ) : (
                      <LoaderCircle className="animate-spin" />
                    )
                  ) : (
                    j + 1
                  )}
                </span>
                {step}
              </li>
            ))}
        </ol>
      )}
      <div className={"notice " + (failed ? "bad" : "")}>
        {failed ? <AlertCircle /> : <LoaderCircle className="animate-spin" />}
        <div>
          {failed
            ? v.failure
              ? "Failed during " + current + "."
              : v.stage
            : current}
          {failed && recoveryHint(current) && <p>{recoveryHint(current)}</p>}
          {failed && (
            <p>
              {v.stage === "Failed"
                ? v.retryable
                  ? "Cleanup finished. You can retry with the same settings."
                  : "Cleanup finished. Remove the record to reuse this name."
                : "Check the activity log before making further changes."}
            </p>
          )}
        </div>
      </div>
    </div>
  );
}
