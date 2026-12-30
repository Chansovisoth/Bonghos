const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const src = fs.readFileSync(path.join(__dirname, "../source/web/src/app.js"), "utf8");
const match = src.match(/function paginationItems\(page, pages\) \{[\s\S]*?\n\}/);
assert.ok(match, "paginationItems(page, pages) must exist");
const paginationItems = eval("(" + match[0] + ")");
// Total buttons = items + prev/next arrows, never more than 9.
for (let pages = 1; pages <= 40; pages++) {
  for (let page = 0; page < pages; page++) {
    const items = paginationItems(page, pages);
    assert.ok(items.length + 2 <= 9, pages + " pages page " + page + ": " + items);
    assert.ok(items.includes(page + 1), "current visible " + items);
    assert.equal(new Set(items.filter((i) => i !== "…")).size, items.filter((i) => i !== "…").length, "no dup " + items);
  }
}
assert.deepEqual(paginationItems(0, 7), [1,2,3,4,5,6,7]);
assert.deepEqual(paginationItems(12, 17), [1,"…",12,13,"…",17]); // [<][1][...][12][13][...][17][>]
assert.deepEqual(paginationItems(0, 17), [1,2,3,4,"…",17]);
assert.deepEqual(paginationItems(16, 17), [1,"…",14,15,16,17]);
// Ellipsis is an enabled go-to-page control with numeric input.
assert.match(src, /pagination-ellipsis/);
assert.doesNotMatch(src, /pagination-ellipsis[^}]*disabled/);
assert.match(src, /inputmode: "numeric"/);
assert.match(src, /type: "number"/);
const css = fs.readFileSync(path.join(__dirname, "../source/web/src/style.css"), "utf8");
assert.match(css, /\.pagination-row\{[^}]*flex-wrap:nowrap/);
console.log("pagination tests passed");
