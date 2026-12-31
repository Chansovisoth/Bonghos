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
  assert.match(html, /id="demo-banner"[^>]*>Demo mode\. Sample data only\./);
  // Config partial save reports saved steps and advances baseline.
  assert.match(src, /Saved \$\{\[\.\.\.new Set\(savedSteps\)\]/);
  assert.match(src, /baseline\.limits = \{ \.\.\.next\.limits \}/);
  assert.match(src, /baseline\.properties\[key\] = value/);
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
  console.log("frontend workflow tests passed");
})().catch((error) => { console.error(error); process.exit(1); });
