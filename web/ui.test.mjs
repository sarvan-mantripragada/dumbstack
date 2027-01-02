import { chromium } from "playwright-core";
import chrome from "@sparticuz/chromium";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
const browser = await chromium.launch({
  args: ["--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage"],
  executablePath: await chrome.executablePath(),
  headless: true,
});
try {
  const page = await browser.newPage({
    viewport: { width: 1500, height: 970 },
  });
  page.setDefaultTimeout(10000);
  let errors = [],
    posts = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("dialog", async (d) => {
    errors.push(d.message());
    await d.dismiss();
  });
  page.on("console", (m) => {
    if (m.type() === "error") console.warn(m.text().slice(0, 180));
  });
  const vms = ["web-01", "dev-01"].map((name, i) => ({
    name,
    username: "clouduser",
    image: i ? "Debian 13" : "Ubuntu 26.04",
    status: i ? "Stopped" : "Running",
    stage: "Ready",
    uid: String(i).repeat(32),
    cpu: 1,
    ram: 1536,
    disk: 20,
    ip: "192.0.2." + (i + 12),
    created: Date.now() / 1000,
    volumes: [],
    snaps: [],
    history: [
      [12, 400, 12],
      [13.26952, 256, 0.1505859375],
    ],
  }));
  const state = {
    vms,
    enabled: true,
    keys: [{ name: "desktop" }],
    events: [
      "web-01 · Ready",
      "dev-01 · Failed · Booting",
      "dev-01 · Queued",
      "Administrator signed in",
      "old-01 · Deleted",
    ].map((event) => ({ event, at: Math.floor(Date.now() / 1000) })),
    backups: [],
    archives: vms.map((v, i) => ({
      uid: v.uid,
      file: v.name + "-123.tar.gz",
      location: "folder:lab" + i,
      bytes: 3000000,
      created: 1700000000,
      scheduled: i,
    })),
    images: Object.fromEntries(
      ["Ubuntu 26.10", "Debian 13", "Alpine 3.25"].map((n) => [n, n]),
    ),
    host: {
      threads: 4,
      cpu_budget: 8,
      half_cpu: true,
      cpu: 22,
      ram: 38,
      disk: 20,
      total: [4, 8192, 233],
      allocated: [2, 3072, 40],
      free: [6, 2956, 167],
      samples: Array.from({ length: 61 }, (_, i) => [
        Date.now() / 1000 - 60 * (60 - i),
        23 + 8 * Math.sin(i / 2),
        35 + i / 5 + 3 * Math.cos(i / 3),
        12 + 4 * Math.sin(i / 1.7),
        4 + Math.sin(i / 2),
      ]),
    },
  };
  let laptopOffline = false,
    signedOut = false;
  await page.route("**/*", async (r) => {
    const url = new URL(r.request().url());
    if (signedOut && url.pathname === "/api/state")
      return r.fulfill({ status: 401, json: { detail: "Sign in" } });
    if (url.hostname !== "dumbstack.test") return r.abort();
    if (
      url.pathname === "/api/state" &&
      url.searchParams.get("host") === "laptop"
    )
      return laptopOffline
        ? r.fulfill({ status: 503, json: { detail: "Offline" } })
        : r.fulfill({
            json: { ...state, vms: [{ ...vms[0], name: "laptop-only" }] },
          });
    if (url.pathname === "/api/state") return r.fulfill({ json: state });
    if (url.pathname.startsWith("/api/")) {
      posts.push(r.request().postDataJSON());
      return r.fulfill({ json: vms[0].uid });
    }
    if (url.pathname === "/" && url.searchParams.has("local"))
      return r.fulfill({
        contentType: "text/html",
        body: readFileSync("dist/index.html", "utf8").replace(
          '<html lang="en">',
          '<html lang="en"><meta name="dumbstack-host" content="local">',
        ),
      });
    return r.fulfill({
      path: path.join(
        "dist",
        url.pathname === "/" ? "index.html" : url.pathname,
      ),
    });
  });
  async function snap(name) {
    await page.waitForTimeout(170);
    console.log(name);
    if (name.endsWith("dashboard")) {
      for (const [selector, count] of [
        [".metrics article", 4],
        [".charts article", 4],
      ]) {
        const boxes = await page
          .locator(selector)
          .evaluateAll((cards) =>
            cards.map((card) => [
              card.offsetWidth,
              card.offsetHeight,
              getComputedStyle(card.querySelector("strong")).fontSize,
            ]),
          );
        assert.equal(boxes.length, count);
        for (const [w, h, font] of boxes) {
          assert.ok(
            Math.abs(w - boxes[0][0]) <= 1 && h === boxes[0][1],
            name + selector + JSON.stringify(boxes),
          );
          assert.ok(parseFloat(font) >= 12);
          if (selector === ".metrics article")
            assert.ok(
              Math.abs(parseFloat(font) - parseFloat(boxes[0][2])) < 0.1,
            );
        }
      }
    }
    assert.equal(await page.locator(".health").count(), 0);
    const aligned = await page
      .locator("main header.page-head")
      .evaluate((header) => {
        const title = header.querySelector("h1").getBoundingClientRect();
        const tabs = header.querySelector(".hosts").getBoundingClientRect();
        const bounds = header.getBoundingClientRect();
        const action = header.querySelector(".tools button");
        if (action && action.getBoundingClientRect().top - tabs.bottom < 20)
          return false;
        return (
          Math.abs(title.left - bounds.left) < 1 &&
          Math.abs(tabs.right - bounds.right) < 1 &&
          title.right <= tabs.left
        );
      });
    assert.ok(aligned, name + " header alignment");
    await page.screenshot({
      path: "/tmp/dumbstack-" + name + ".png",
      fullPage: true,
    });
    const diff = await page.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    );
    if (diff > 0) errors.push(name + " overflow " + diff);
  }
  const show = async (route) => {
    await page.goto("https://dumbstack.test/#" + route);
    await page.locator("main h1").waitFor();
  };
  const button = (name) =>
    page.getByRole("button", { name, exact: true }).first();
  await show("dashboard");
  assert.equal(await page.title(), "dumbstack · VM Manager");
  assert.match(
    await page.locator(".brand:visible").first().innerText(),
    /dumbstack/,
  );
  await page
    .locator(".brand:visible img")
    .first()
    .evaluate((img) => img.decode());
  assert.equal(await page.locator(".page-head .hosts").count(), 1);
  assert.equal(
    await page.getByRole("heading", { name: "Instance updates" }).count(),
    0,
  );
  assert.equal(await page.locator("header button").count(), 0);
  await snap("dashboard");
  assert.equal(await page.locator(".host-grid article").count(), 8);
  assert.ok(
    await page
      .locator(".metrics article")
      .first()
      .evaluate(
        (el) =>
          el.offsetHeight <
          document.querySelector(".charts article").offsetHeight,
      ),
  );
  assert.deepEqual(await page.locator(".allocation b").allTextContents(), [
    "25%",
    "38%",
    "20%",
  ]);
  assert.equal(await page.locator(".disk-ring").textContent(), "20%");
  assert.deepEqual(await page.locator(".disk-breakdown dd").allTextContents(), [
    "47 GiB",
    "186 GiB",
  ]);
  await page.setViewportSize({ width: 1280, height: 800 });
  await snap("1280-dashboard");
  await page.setViewportSize({ width: 1500, height: 970 });
  assert.deepEqual(
    await page
      .locator(".vm-counts a")
      .evaluateAll((links) =>
        links.map((a) => [a.hash, a.querySelector("strong,b").textContent]),
      ),
    [
      ["#instances", "2"],
      ["#instances/running", "1"],
      ["#instances/stopped", "1"],
    ],
  );
  await page.getByRole("link", { name: "View running instances" }).click();
  await page.locator(".vmfilter").waitFor();
  assert.equal(await page.locator(".instance").count(), 1);
  await page
    .getByLabel("Instance status", { exact: true })
    .selectOption("stopped");
  await page.waitForURL("**/#instances/stopped");
  await page.getByLabel("Filter instances").fill("unknown");
  await button("Clear filters").click();
  await page.waitForURL("**/#instances");
  await page.locator(".instance").nth(1).waitFor();
  assert.equal(await page.locator(".instance").count(), 2);
  await show("instances");
  await snap("instances");
  const checkSSH = async (index) => {
    await page.evaluate(() => {
      navigator.clipboard.writeText = async (text) => {
        window.copied = text;
      };
    });
    await page
      .getByRole("button", { name: "Copy credentials" })
      .nth(index)
      .click();
    assert.equal(
      await page.evaluate(() => window.copied),
      "ssh clouduser@192.0.2.13",
    );
  };
  state.operations = [
    {
      id: "a".repeat(32),
      uid: vms[0].uid,
      name: "web-01",
      kind: "stop",
      created: Date.now() / 1000,
      status: "queued",
    },
  ];
  await show("activity");
  await page.reload();
  await page.locator(".job-history summary").click();
  await button("Cancel request").waitFor();
  await show("operations");
  await page.reload();
  await button("Cancel request").click();
  await page.waitForTimeout(250);
  assert.deepEqual(posts.pop(), {
    action: "cancel-job",
    operation: "a".repeat(32),
  });
  await show("instances");
  await checkSSH(1);
  await show("instance/" + vms[1].uid);
  await checkSSH(0);
  await page.locator(".mini h2").first().waitFor();
  assert.deepEqual(await page.locator(".mini h2").allTextContents(), [
    "CPU · 13.3%", "Memory · 0.25 GiB", "Network · 0.15 KiB/s",
  ]);
  const remoteVMs = state.vms;
  state.guest_tailscale = false;
  state.vms = [{ ...vms[0], ip: "", username: "root" }];
  for (const route of ["instances", "instance/" + vms[0].uid]) {
    await show(route);
    await page.reload();
    await page.evaluate(() => {
      window.copied = null;
      navigator.clipboard.writeText = async (text) => {
        window.copied = text;
      };
    });
    await button("Copy credentials").click();
    assert.equal(await page.evaluate(() => window.copied), "root");
  }
  delete state.guest_tailscale;
  state.vms = remoteVMs;
  await page.reload();
  await show("instances");
  await button("Actions for web-01").click();
  await page.getByRole("menuitem", { name: "Delete instance" }).click();
  await page.getByRole("dialog").waitFor();
  await snap("delete");
  await page.keyboard.press("Escape");
  assert.equal(posts.length, 0);
  await show("create-instance");
  const reminder = page.locator("#vm-password-note");
  await reminder.waitFor();
  assert.match(await reminder.innerText(), /won’t store it/);
  await snap("create");
  assert.equal(await page.locator("[name=cpu]").inputValue(), "1");
  assert.equal(await page.locator("[name=cpu]").getAttribute("max"), "4");
  const sizes = () =>
    page
      .locator(".sizes input")
      .evaluateAll((inputs) => inputs.map((i) => Number(i.value)));
  assert.deepEqual(await sizes(), [1, 1, 5]);
  await button("Decrease vCPU").click();
  assert.equal(await button("Decrease vCPU").isDisabled(), true);
  await page.getByRole("button", { name: "Debian 13" }).click();
  assert.equal(await page.locator(".requirements, .brand small").count(), 0);
  assert.equal(
    await page.getByText(/CPU time is shared|CPU time capped/).count(),
    0,
  );
  assert.equal(
    await page.getByRole("button", { name: "Images", exact: true }).count(),
    0,
  );
  assert.deepEqual(await sizes(), [0.5, 0.5, 4]);
  await button("Alpine 3.25").click();
  assert.deepEqual(await sizes(), [0.5, 0.5, 4]);
  assert.equal(await page.locator(".systems button").count(), 3);
  assert.equal(await page.getByText(/Fedora/).count(), 0);
  for (const label of ["vCPU", "RAM (GiB)", "Storage (GiB)"]) {
    assert.equal(await button("Decrease " + label).isDisabled(), true);
    await button("Increase " + label).click();
    await button("Decrease " + label).click();
  }
  for (const input of await page.locator(".sizes input").all()) {
    await input.fill("0");
    await input.blur();
  }
  assert.deepEqual(await sizes(), [0.5, 0.5, 4]);
  await button("Deploy Instance").click();
  await page.locator(".formerror").waitFor({ timeout: 2000 });
  assert.equal(posts.length, 0);
  await page.locator("[name=name]").fill("try-01");
  await page.locator("[name=password]").fill("browser-test-only");
  assert.equal(
    await page.getByPlaceholder("Username", { exact: true }).inputValue(),
    "",
  );
  await page.getByPlaceholder("Password", { exact: true }).waitFor();
  assert.equal(
    await page
      .getByRole("tab", { name: "Guest", exact: true })
      .getAttribute("aria-selected"),
    "true",
  );
  assert.equal(await page.locator("[name=key]").count(), 0);
  await button("Deploy Instance").click();
  await page.waitForTimeout(160);
  assert.equal(Number(posts[0]?.cpu), 0.5);
  assert.equal(posts[0]?.image, "Alpine 3.25");
  assert.equal(posts[0]?.ram, 512);
  assert.equal(posts[0]?.username, "clouduser");
  assert.equal(posts[0]?.key, undefined);
  await snap("details");
  await show("create-instance");
  await page.locator("[name=name]").fill("root-demo");
  await page.locator("[name=password]").fill("discard-this-password");
  await page.getByRole("tab", { name: "Root", exact: true }).click();
  assert.equal(await page.locator("[name=username], [name=key]").count(), 0);
  assert.equal(await page.getByLabel("Root password").inputValue(), "");
  await page.getByLabel("Root password").fill("browser-test-only");
  assert.equal(await reminder.count(), 1);
  await snap("root-access");
  await button("Deploy Instance").click();
  await page.waitForTimeout(160);
  assert.equal(posts[1]?.access, "root");
  assert.equal(posts[1]?.username, "root");
  assert.equal(posts[1]?.key, undefined);
  await show("create-instance");
  await page.locator("[name=name]").fill("ssh-demo");
  await page.locator("[name=password]").fill("discard-this-password");
  await page.getByRole("tab", { name: "SSH key", exact: true }).click();
  assert.equal(await page.locator("[name=password]").count(), 0);
  assert.equal(await button("Deploy Instance").isDisabled(), true);
  await button("Add key").click();
  await page.getByRole("dialog").waitFor();
  await button("Cancel").click();
  assert.equal(await page.locator("[name=name]").inputValue(), "ssh-demo");
  await page.locator("[name=key]").selectOption("desktop");
  assert.equal(await reminder.count(), 0);
  await snap("ssh-access");
  await button("Deploy Instance").click();
  await page.waitForTimeout(160);
  assert.equal(posts[2]?.access, "guest");
  assert.equal(posts[2]?.username, "clouduser");
  assert.equal(posts[2]?.key, "desktop");
  assert.equal(posts[2]?.password, undefined);
  await show("instances");
  await button("Actions for dev-01").click();
  await page.getByRole("menuitem", { name: /Resize/ }).click();
  assert.deepEqual(await sizes(), [1, 1.5, 20]);
  await page.locator("#sz1").fill("0.1");
  await page.locator("#sz1").blur();
  assert.deepEqual(await sizes(), [1, 0.5, 20]);
  assert.equal(await button("Decrease Storage (GiB)").isDisabled(), true);
  await button("Cancel").click();
  await show("backups");
  assert.equal(await page.getByText("Instance exports").count(), 0);
  await button("Retrieve backup").waitFor();
  assert.equal(await button("Replace stopped VM").isDisabled(), true);
  await page.getByLabel("Backup machine").selectOption(vms[1].uid);
  await page.getByText(/lab1/).waitFor();
  await snap("backup-machine");
  await button("Replace stopped VM").click();
  const dialog = page.getByRole("dialog");
  const replace = dialog.getByRole("button", { name: "Replace stopped VM" });
  assert.equal(await replace.isDisabled(), true);
  await dialog.locator("[name=typed]").fill("dev-01");
  assert.equal(await replace.isEnabled(), true);
  await button("Cancel").click();
  await button("Restore as new VM").click();
  await dialog.locator("[name=target]").fill("recovered");
  await button("Cancel").click();
  await page
    .locator(".backup-page")
    .getByRole("button", { name: "Settings" })
    .click();
  await dialog.getByRole("switch").click();
  await dialog.locator("[type=number]").fill("7");
  await dialog.locator("[name=folder]").fill("lab-daily");
  await dialog.getByRole("checkbox").check();
  await snap("backup-policy");
  await button("Save settings").click();
  await dialog.waitFor({ state: "hidden" });
  assert.equal(posts.at(-1).retention, 7);
  assert.equal(posts.at(-1).confirm_retention, true);
  assert.equal(posts.at(-1).folder, "lab-daily");
  await show("activity");
  const entries = page.locator(".log-entry");
  assert.equal(await entries.count(), 1);
  await page.getByLabel("Machine", { exact: true }).selectOption("dev-01");
  assert.equal(await entries.count(), 2);
  await button("Failures only").click();
  assert.equal(await entries.count(), 1);
  assert.match(await entries.innerText(), /Failed/);
  await button("Failures only").click();
  await page.getByRole("tab", { name: "Admin" }).click();
  assert.match(await entries.innerText(), /Administrator signed in/);
  await page.getByRole("tab", { name: "All", exact: true }).click();
  assert.equal(await entries.count(), 5);
  await show("settings");
  assert.equal(await page.locator(".subnav").count(), 0);
  assert.equal(await page.locator(".settings section").count(), 4);
  const alerts = page.getByRole("switch", { name: "Deployment updates" });
  await alerts.click();
  assert.equal(await alerts.getAttribute("aria-checked"), "false");
  await alerts.click();
  await button("Sign out").click();
  await page.getByRole("dialog").waitFor();
  await button("Cancel").click();
  await snap("settings");
  assert.equal(await page.locator(".desktop nav button").count(), 7);
  assert.equal(
    await page.locator(".desktop nav [aria-current]").innerText(),
    "Settings",
  );
  await button("Instances").waitFor();
  assert.equal(await button("Copy portal URL").count(), 1);
  await button("Light").click();
  await snap("light");
  await button("Dark").click();
  for (const width of [1180, 820, 390, 350]) {
    await page.setViewportSize({ width, height: 850 });
    for (const route of [
      "dashboard",
      "ssh-keys",
      "activity",
      "backups",
      "create-instance",
      "instances",
      "settings",
      "instance/" + vms[1].uid,
    ]) {
      await show(route);
      await snap(width + "-" + route.split("/")[0]);
    }
  }
  await button("Open navigation").click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Dashboard" })
    .click();
  await page.getByRole("dialog").waitFor({ state: "hidden", timeout: 2000 });
  assert.equal(await page.getByRole("link", { name: "All hosts" }).count(), 0);
  await page.getByRole("link", { name: "Laptop", exact: true }).click();
  await page.waitForURL("**/?host=laptop#dashboard");
  await page.goto("https://dumbstack.test/?host=laptop#instances");
  await page.getByText("laptop-only", { exact: true }).first().waitFor();
  assert.equal(await page.getByText("web-01", { exact: true }).count(), 0);
  laptopOffline = true;
  await page.reload();
  await page.getByText(/Unable to reach Laptop/).waitFor();
  await page.getByRole("link", { name: "server", exact: true }).click();
  await page.locator("main h1").waitFor();
  await page.waitForURL("**/?host=server#instances");
  state.guest_tailscale = false;
  state.operations = [];
  state.vms = [];
  state.events = [];
  state.host.allocated = [0, 0, 0];
  await page.setViewportSize({ width: 1500, height: 970 });
  await page.goto("https://dumbstack.test/?local#dashboard");
  await page.getByText("This computer", { exact: true }).waitFor();
  assert.equal(await page.getByText("No instance updates yet.").count(), 0);
  await snap("local-dashboard");
  assert.equal(await button("Operations").count(), 0);
  await button("Settings").click();
  await page.getByText("Local administrator").waitFor();
  await snap("local-settings");
  state.vms = [
    {
      ...vms[0],
      stage: "Failed",
      retryable: true,
      failure: "Updating guest package lists — guest DNS lookup failed",
      image: "Debian 13",
      ip: "",
    },
  ];
  await page.reload();
  await button("Instances").click();
  await page.locator(".vmfilter select").selectOption("failed");
  await button("View details").waitFor();
  await snap("local-instances");
  await button("View details").click();
  await page.getByText(/Check DNS on the VM bridge/).waitFor();
  await button("Try again").click();
  await page.getByRole("heading", { name: "Retry deployment" }).waitFor();
  assert.equal(await page.locator("[name=name]").inputValue(), "web-01");
  assert.equal(await page.locator("[name=password]").inputValue(), "");
  await page.locator("[name=password]").fill("browser-test-only");
  await button("Try again").click();
  await page.waitForURL(/#instance\//);
  const retry = posts.at(-1);
  assert.equal(retry.retry, vms[0].uid);
  assert.equal(retry.image, "Debian 13");
  assert.equal(retry.ram, 1536);
  signedOut = true;
  await page.reload();
  await button("Show password").click();
  assert.equal(
    await page.locator("#admin-password").getAttribute("type"),
    "text",
  );
  await button("Hide password").click();
  assert.equal(
    await page.locator("#admin-password").getAttribute("type"),
    "password",
  );
  await page.screenshot({ path: "/tmp/x-signin.png" });
  assert.deepEqual(errors, []);
  console.log("Browser checks passed");
} finally {
  await browser.close();
}
