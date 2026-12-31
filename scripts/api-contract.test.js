// Demo routes must have a real backend route, and every literal api()
// path in the frontend must resolve to one with the same HTTP method.
// This catches demo-only endpoints that silently return SPA HTML in
// production, and calls using a method the backend never registered.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const root = path.join(__dirname, "..");
const app = fs.readFileSync(path.join(root, "source/web/src/app.js"), "utf8");

// Backend routes: explicit mux patterns plus serverRoute legacy paths
// and their /api/servers/{serverID}/<endpoint> forms, each with its
// registered method.
const backend = new Set(); // "METHOD /api/..."
const goDir = path.join(root, "source/internal/app");
for (const file of fs.readdirSync(goDir)) {
  if (!file.endsWith(".go") || file.endsWith("_test.go")) continue;
  const src = fs.readFileSync(path.join(goDir, file), "utf8");
  for (const m of src.matchAll(/HandleFunc\("([A-Z]+) (\/api[^"]*)"/g)) {
    backend.add(m[1] + " " + m[2]);
  }
  for (const m of src.matchAll(/serverRoute\(mux, "([A-Z]+)", "(\/api[^"]*)", "([^"]*)"/g)) {
    backend.add(m[1] + " " + m[2]);
    backend.add(m[1] + " /api/servers/{serverID}/" + m[3]);
  }
}
assert.ok(backend.size > 80, "backend route extraction looks broken: " + backend.size);

const normalize = (p) => (p.split("?")[0].replace(/\/+$/, "") || "/")
  .replace(/\/\d+(?=\/|$)/g, "/{id}")
  .replace(/\$\{[^}]*\}/g, "{id}");
const routeMatches = (method, candidate) => {
  const c = normalize(candidate).split("/");
  for (const route of backend) {
    const [routeMethod, routePath] = route.split(" ");
    if (method && routeMethod !== method) continue;
    const r = routePath.split("/");
    if (r.length !== c.length) continue;
    if (r.every((seg, i) => seg.startsWith("{") || c[i] === "{id}" || seg === c[i])) return true;
  }
  return false;
};

// Demo switch cases are paths without the /api prefix. /server/... is
// the legacy alias the frontend rewrites to /servers/{id}/...
// Demo cases dispatch on path and check the method inside the case,
// so only the path is checked here; method coverage comes from the
// api() call sites below.
const demoCases = [...app.matchAll(/^\s+case "(\/[^"]*)":/gm)].map((m) => m[1]);
assert.ok(demoCases.length > 20, "demo case extraction looks broken");
const missingDemo = demoCases.filter((p) => {
  if (routeMatches(null, "/api" + p)) return false;
  if (p.startsWith("/server/") && routeMatches(null, "/api/servers/{serverID}/" + p.slice(8))) return false;
  return true;
});
assert.deepEqual(missingDemo, [], "demo routes with no backend route: " + missingDemo);

// Literal api("...") and api(`...`) call sites, with the method from
// the options object when it is a literal. api() defaults to GET.
// A variable method ({ method, json }) cannot be checked statically;
// those calls fall back to a path-only check and are counted.
const calls = new Map(); // "METHOD path" -> true, method "" = unknown
let unknownMethod = 0;
// The method lives at depth 1 of the options object; a method key
// nested in json/headers must not count, and headers may precede it.
const extractMethod = (tail) => {
  const statement = tail.split(";")[0];
  const options = statement.match(/,\s*\{/);
  if (!options) return "GET";
  let depth = 0;
  let quote = "";
  for (let i = options.index + options[0].length - 1; i < statement.length; i++) {
    const ch = statement[i];
    if (quote) {
      if (ch === quote && statement[i - 1] !== "\\") quote = "";
      continue;
    }
    if (ch === '"' || ch === "'" || ch === "`") { quote = ch; continue; }
    if (ch === "{") depth++;
    else if (ch === "}") { depth--; if (depth === 0) break; }
    else if (depth === 1 && statement.startsWith("method", i)
        && !/[\w$]/.test(statement[i - 1] || "")) {
      const rest = statement.slice(i + "method".length);
      const literal = rest.match(/^\s*:\s*"([A-Z]+)"/);
      if (literal) return literal[1];
      if (/^\s*[,}]/.test(rest)) return ""; // { method, json } variable
    }
  }
  return "GET";
};
const callPattern = /\bapi\(\s*(["`])(\/[^"`]*)\1/g;
for (const m of app.matchAll(callPattern)) {
  const tail = app.slice(m.index + m[0].length, m.index + m[0].length + 400);
  const method = extractMethod(tail);
  if (method === "") unknownMethod++;
  // "/imports/hytale/" + id and "/operations/" + id + "/cancel"
  // concatenate an id segment, optionally with a literal suffix.
  let callPath = m[2];
  if (callPath.endsWith("/") && /^\s*\+/.test(tail)) {
    const suffix = tail.match(/^\s*\+[^+;]*\+\s*"(\/[^"]*)"/);
    callPath += "{id}" + (suffix ? suffix[1] : "");
  }
  calls.set(method + " " + callPath, true);
}
// api(configPath("/jvm"), { method: "POST", ... }) is the legacy
// /configuration/jvm route with a server_id query parameter.
for (const m of app.matchAll(/\bapi\(configPath\("([^"]*)"\)/g)) {
  const tail = app.slice(m.index + m[0].length, m.index + m[0].length + 400);
  calls.set(extractMethod(tail) + " /configuration" + m[1], true);
}
assert.ok(calls.size > 40, "api() call extraction looks broken: " + calls.size);
const missingCalls = [...calls.keys()].filter((key) => {
  const splitAt = key.indexOf(" ");
  const method = key.slice(0, splitAt);
  const p = key.slice(splitAt + 1);
  if (/[^/]\$\{/.test(p)) return false; // interpolated mid-segment
  if (routeMatches(method || null, "/api" + p)) return false;
  // selectedServerAPIPath rewrites these to /servers/{id}/...
  const endpoint = p.replace(/^\/server\//, "/");
  if (routeMatches(method || null, "/api/servers/{serverID}" + endpoint)) return false;
  return true;
});
assert.deepEqual(missingCalls, [], "api() calls with no backend route for their method: " + missingCalls);
console.log(`api contract tests passed (${backend.size} backend routes, ${demoCases.length} demo cases, ${calls.size} api calls, ${unknownMethod} variable-method)`);
