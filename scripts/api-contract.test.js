// Demo routes must have a real backend route, and every literal api()
// path in the frontend must resolve to one. This catches demo-only
// endpoints that silently return SPA HTML in production.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const root = path.join(__dirname, "..");
const app = fs.readFileSync(path.join(root, "source/web/src/app.js"), "utf8");

// Backend routes: explicit mux patterns plus serverRoute legacy paths
// and their /api/servers/{serverID}/<endpoint> forms.
const backend = new Set();
const goDir = path.join(root, "source/internal/app");
for (const file of fs.readdirSync(goDir)) {
  if (!file.endsWith(".go") || file.endsWith("_test.go")) continue;
  const src = fs.readFileSync(path.join(goDir, file), "utf8");
  for (const m of src.matchAll(/HandleFunc\("[A-Z]+ (\/api[^"]*)"/g)) backend.add(m[1]);
  for (const m of src.matchAll(/serverRoute\(mux, "[A-Z]+", "(\/api[^"]*)", "([^"]*)"/g)) {
    backend.add(m[1]);
    backend.add("/api/servers/{serverID}/" + m[2]);
  }
}
assert.ok(backend.size > 80, "backend route extraction looks broken: " + backend.size);

const normalize = (p) => (p.split("?")[0].replace(/\/+$/, "") || "/")
  .replace(/\/\d+(?=\/|$)/g, "/{id}")
  .replace(/\$\{[^}]*\}/g, "{id}");
const routeMatches = (candidate) => {
  const c = normalize(candidate).split("/");
  for (const route of backend) {
    const r = route.split("/");
    if (r.length !== c.length) continue;
    if (r.every((seg, i) => seg.startsWith("{") || c[i] === "{id}" || seg === c[i])) return true;
  }
  return false;
};

// Demo switch cases are paths without the /api prefix. /server/... is
// the legacy alias the frontend rewrites to /servers/{id}/...
const demoCases = [...app.matchAll(/^\s+case "(\/[^"]*)":/gm)].map((m) => m[1]);
assert.ok(demoCases.length > 20, "demo case extraction looks broken");
const missingDemo = demoCases.filter((p) => {
  if (routeMatches("/api" + p)) return false;
  if (p.startsWith("/server/") && routeMatches("/api/servers/{serverID}/" + p.slice(8))) return false;
  return true;
});
assert.deepEqual(missingDemo, [], "demo routes with no backend route: " + missingDemo);

// Literal api("...") and api(`...`) call sites.
const calls = new Set();
for (const m of app.matchAll(/\bapi\(\s*"(\/[^"]*)"/g)) calls.add(m[1]);
for (const m of app.matchAll(/\bapi\(\s*`(\/[^`]*)`/g)) calls.add(m[1]);
assert.ok(calls.size > 40, "api() call extraction looks broken: " + calls.size);
const missingCalls = [...calls].filter((p) => !/[^/]\$\{/.test(p)).filter((p) => {
  if (routeMatches("/api" + p)) return false;
  // selectedServerAPIPath rewrites these to /servers/{id}/...
  const endpoint = p.replace(/^\/server\//, "/");
  if (routeMatches("/api/servers/{serverID}" + endpoint)) return false;
  return true;
});
assert.deepEqual(missingCalls, [], "api() paths with no backend route: " + missingCalls);
console.log(`api contract tests passed (${backend.size} backend routes, ${demoCases.length} demo cases, ${calls.size} api calls)`);
