const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const src = fs.readFileSync(path.join(__dirname, "../source/web/src/app.js"), "utf8");
const html = fs.readFileSync(path.join(__dirname, "../source/web/src/index.html"), "utf8");
const css = fs.readFileSync(path.join(__dirname, "../source/web/src/style.css"), "utf8");

// confirmPromise: every dismissal route resolves, never hangs.
const match = src.match(/function confirmPromise\(title, message, confirmLabel\) \{[\s\S]*?\n\}/);
assert.ok(match, "confirmPromise must exist");
async function simulate(action) {
  let captured;
  const el = () => ({});
  const modal = (title, body, actions, onClose) => { captured = { actions, onClose }; };
  const confirmPromise = eval("(" + match[0] + ")");
  const promise = confirmPromise("T", "M", "Apply anyway");
  const close = () => captured.onClose();
  if (action === "confirm") captured.actions[1][2](close);
  else if (action === "cancel") captured.actions[0][2](close);
  else captured.onClose(); // Escape, backdrop and close button
  return Promise.race([promise, new Promise((r) => setTimeout(() => r("hung"), 200))]);
}
(async () => {
  assert.equal(await simulate("confirm"), true);
  assert.equal(await simulate("cancel"), false);
  assert.equal(await simulate("escape"), false);
  // Limits save uses the helper, not a bare promise.
  assert.match(src, /confirmPromise\("Resource limits"/);
  // Server list error is distinct from empty, with retry and no wizard.
  assert.match(src, /serversError/);
  assert.match(src, /Could not refresh servers\. Showing the last loaded list\./);
  assert.match(src, /!S\.serversError && can\("server\.import\.manage"\)/);
  // Security fetch failures are unavailable, generate disabled.
  assert.match(src, /api\("\/passkeys"\)\.catch\(\(\) => null\)/);
  assert.match(src, /api\("\/account\/recovery-codes"\)\.catch\(\(\) => null\)/);
  assert.match(src, /Recovery codes unavailable/);
  assert.match(src, /S\.page !== "security"\) return/);
  // Settings sections fail independently, bots included.
  assert.match(src, /api\("\/bots"\)\.catch\(\(\) => null\)/);
  for (const title of ["Playit.gg", "Bots", "Login protection", "Memory admission", "Resource limits"]) {
    assert.ok(src.includes(`"${title}"`), "settings unavailable section: " + title);
  }
  // Panel-wide roles and demo label.
  assert.match(src, /Roles are panel-wide\. They apply to all servers/);
  assert.match(src, /This role is panel-wide and applies to all servers/);
  assert.match(html, /id="demo-banner"[^>]*><span class="demo-banner-text">Demo mode\. Sample data only\./);
  // Config partial save reports saved steps and advances baseline.
  assert.match(src, /Saved \$\{\[\.\.\.new Set\(savedSteps\)\]/);
  assert.match(src, /baseline\.limits = \{ \.\.\.next\.limits \}/);
  assert.match(src, /baseline\.properties\[key\] = value/);
  // Partial-save restart warning survives retries, behaviourally:
  // attempt 1 lands a restart-required step then fails, attempt 2
  // (confirmed-limits path) succeeds without marking again, and the
  // final success must still warn exactly once.
  const pendingMatch = src.match(/function createPendingRestartWarning\(\) \{[\s\S]*?\n\}/);
  assert.ok(pendingMatch, "createPendingRestartWarning must exist");
  const createPendingRestartWarning = eval("(" + pendingMatch[0] + ")");
  const pendingRestart = createPendingRestartWarning();
  assert.equal(pendingRestart.consume(), false, "no warning before any save");
  pendingRestart.mark(); // Java memory saved, then a later step fails
  assert.equal(pendingRestart.pending, true, "warning pending after partial save");
  // Retry succeeds; nothing new marks, consume still reports it.
  assert.equal(pendingRestart.consume(), true, "retry success keeps restart warning");
  assert.equal(pendingRestart.consume(), false, "warning shown once only");
  // Server-settings PATCH: the restart warning marks only after
  // the PATCH succeeds. Behaviourally run the real instanceChanges
  // block: a failed PATCH must leave nothing pending, so Discard
  // (which consumes the warning) stays silent, and a successful
  // restart-policy PATCH warns exactly once. A successful PATCH
  // without a restart-policy change must not warn.
  const patchMatch = src.match(/const instanceChanges = \{\};[\s\S]*?savedSteps\.push\("server settings"\);\n      \}/);
  assert.ok(patchMatch, "server-settings PATCH block must exist");
  const runPatchBlock = eval(
    "(async (next, baseline, inst, api, pendingRestart, savedSteps) => { " + patchMatch[0] + " })");
  const patchState = (restartPolicy) => ({
    javaSelection: "auto", autostartEnabled: false,
    recoverAfterUncleanShutdown: false, bootDelaySeconds: "0", restartPolicy,
  });
  {
    const pending = createPendingRestartWarning();
    const baseline = patchState("never");
    const savedSteps = [];
    await assert.rejects(
      runPatchBlock(patchState("on-crash"), baseline, { id: 7 },
        async () => { throw new Error("PATCH failed"); }, pending, savedSteps),
      /PATCH failed/);
    assert.equal(pending.pending, false, "failed PATCH must not mark restart warning");
    assert.equal(pending.consume(), false, "Discard after failed PATCH must not warn");
    assert.deepEqual(savedSteps, [], "failed PATCH saves no step");
    assert.equal(baseline.restartPolicy, "never", "failed PATCH leaves baseline alone");
  }
  {
    const pending = createPendingRestartWarning();
    const baseline = patchState("never");
    const savedSteps = [];
    let sent = null;
    await runPatchBlock(patchState("on-crash"), baseline, { id: 7 },
      async (url, options) => { sent = { url, options }; }, pending, savedSteps);
    assert.equal(sent.options.method, "PATCH");
    assert.equal(sent.options.json.restart_policy, "on-crash");
    assert.equal(pending.consume(), true, "successful restart-policy PATCH warns");
    assert.equal(pending.consume(), false, "warning shown once only");
    assert.deepEqual(savedSteps, ["server settings"]);
  }
  {
    const pending = createPendingRestartWarning();
    const baseline = patchState("never");
    const next = patchState("never");
    next.javaSelection = "java-21";
    await runPatchBlock(next, baseline, { id: 7 }, async () => {}, pending, []);
    assert.equal(pending.pending, false, "non-restart PATCH must not warn");
  }
  // Confirmed-limits path marks through the shared result handler.
  assert.match(src, /applyLimitsResult\(await postLimits\(confirmFlags\)\)/);
  assert.match(src, /confirmFlags\[flag\] = true/);
  assert.match(src, /result\?\.applied === "restart-required"\) pendingRestart\.mark\(\)/);
  assert.match(src, /pendingRestart\.consume\(\) \? " - restart required/);
  // Solar icons are versioned by their own content hash, injected
  // by the server, not by the app.js hash.
  assert.match(src, /meta\[name="bonghos-solar-icons-version"\]/);
  assert.match(html, /name="bonghos-solar-icons-version" content="__SOLAR_ICONS_VERSION__"/);
  // Stale-request guard, behaviourally: a slow earlier response
  // resolving after a newer one must not apply.
  const guardMatch = src.match(/function createLatestRequestGuard\(\) \{[\s\S]*?\n\}/);
  assert.ok(guardMatch, "createLatestRequestGuard must exist");
  const createLatestRequestGuard = eval("(" + guardMatch[0] + ")");
  const guard = createLatestRequestGuard();
  const applied = [];
  const load = (label, delay) => {
    const seq = guard.next();
    return new Promise((resolve) => setTimeout(() => {
      if (guard.isCurrent(seq)) applied.push(label);
      resolve();
    }, delay));
  };
  await Promise.all([load("stale", 30), load("fresh", 5)]);
  assert.deepEqual(applied, ["fresh"], "stale response must not overwrite newer");
  assert.match(src, /requests\.isCurrent\(seq\)/);
  // Overview events target the selected server explicitly.
  assert.match(src, /api\(`\/servers\/\$\{selectedId\}\/events\?limit=25`\)/);
  // Polish: Solar icons only, console not live-announced, tickers stop
  // under reduced motion, highlight loads lazily.
  assert.doesNotMatch(src, /button-plus/);
  assert.match(src, /solarIcon\("add-circle-linear"\)/);
  assert.match(src, /"aria-live": "off"/);
  assert.doesNotMatch(html, /<script src="\/highlight\.min\.js">/);
  assert.match(src, /loadHighlight\(\)/);
  assert.match(css, /prefers-reduced-motion: reduce\)\{[\s\S]*?\.server-name\.is-overflowing \.server-name-track,[\s\S]*?animation: none !important/);
  assert.match(src, /Unknown Solar icon:/);
  assert.match(src, /minecraft-java-paper", "minecraft-bedrock-vanilla"/);
  assert.doesNotMatch(src, /member: \["server\.view", "Servers"/);
  assert.match(src, /viewer: \["server\.view", "server\.players\.view", "server\.console\.view"\]/);
  // Operation poll 404, behaviourally: the instance is gone (for
  // example a failed setup deleted its unpublished project), so
  // dropping the stale card must reload the page, which refetches
  // recent_failed and shows the failure card. Five ordinary poll
  // failures drop the card without reloading, so a scoped-endpoint
  // outage cannot rebuild the page in a loop.
  const watchMatch = src.match(/function watchServerOperation\(op, reveal = false\) \{[\s\S]*?\n\}/);
  assert.ok(watchMatch, "watchServerOperation must exist");
  {
    const S = { me: {}, page: "servers" };
    const cards = new Map();
    const host = {
      querySelector: (sel) => cards.get(sel.match(/data-op="([^"]+)"/)[1]),
      prepend: (card) => cards.set(card.id, card),
    };
    const $ = () => host;
    const CSS = { escape: (id) => id };
    const activeOperations = new Map();
    const watchedServerOperations = new Map();
    const operationCardUpdates = new WeakMap();
    const trackActiveOperation = (op) => activeOperations.set(op.id, op);
    const operationDone = (stage) => ["completed", "failed", "cancelled"].includes(stage);
    const isUpdateOperation = (op) => ["update-server", "rollback-server-update"].includes(op.kind);
    const opCard = (op) => ({ id: op.id, remove: () => cards.delete(op.id) });
    const clearScreenCaption = () => {};
    const renderGlobalOpsTray = () => {};
    const updateOperation = () => {};
    const rerenderServerDirectories = async () => {};
    let refreshes = 0;
    const renderPage = () => { refreshes++; };
    let apiError = null;
    const api = async () => { throw apiError; };
    const timers = [];
    const realSetTimeout = global.setTimeout;
    global.setTimeout = (fn) => { timers.push(fn); return timers.length; };
    try {
      const watchServerOperation = eval("(" + watchMatch[0] + ")");
      const runPolls = async (n) => {
        for (let i = 0; i < n; i++) {
          assert.ok(timers.length, "poll must be scheduled");
          await timers.shift()();
        }
      };
      apiError = Object.assign(new Error("instance missing"), { status: 404 });
      watchServerOperation({ id: "gone", kind: "move-server", stage: "queued", instance_id: 7 });
      assert.equal(cards.has("gone"), true);
      await runPolls(1);
      assert.equal(cards.has("gone"), false, "404 drops the stale card");
      assert.equal(watchedServerOperations.has("gone"), false);
      assert.equal(activeOperations.has("gone"), false);
      assert.equal(refreshes, 1, "404 reloads recent failures");
      apiError = Object.assign(new Error("boom"), { status: 500 });
      watchServerOperation({ id: "flaky", kind: "move-server", stage: "queued", instance_id: 8 });
      await runPolls(5);
      assert.equal(cards.has("flaky"), false, "five failures drop the stale card");
      assert.equal(watchedServerOperations.has("flaky"), false);
      assert.equal(refreshes, 1, "ordinary poll failures do not reload the page");
    } finally {
      global.setTimeout = realSetTimeout;
    }
  }
  console.log("frontend workflow tests passed");
})().catch((error) => { console.error(error); process.exit(1); });
