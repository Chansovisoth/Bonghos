"use strict";

for (const pixels of document.querySelectorAll(".loader-pixels")) {
  const topCorner = pixels.classList.contains("loader-pixels-top");
  for (let row = 0; row < 5; row++) {
    for (let column = 0; column < 8; column++) {
      const pixel = document.createElement("i");
      const distance = topCorner ? (4 - row) + (7 - column) : row + column;
      const level = Math.max(0, distance - 6);
      pixel.style.setProperty("--pixel-opacity", (level * .017).toFixed(3));
      pixel.style.setProperty("--mobile-pixel-opacity", (level === 1 ? .003 : level * .017 * .55).toFixed(4));
      pixels.append(pixel);
    }
  }
}

const splashAnimations = document.querySelector(".loader-plane").getAnimations();
const fontsReady = Promise.all([
  document.fonts.load('400 1rem "Projekt Blackbird"'),
  document.fonts.load('400 1rem "Jersey 10"'),
  document.fonts.load('400 1rem "JetBrains Mono"'),
  document.fonts.load('600 1rem "Space Grotesk"'),
]).catch(() => {});
Promise.all([
  Promise.race([fontsReady, new Promise((resolve) => setTimeout(resolve, 4500))]),
  ...splashAnimations.map((animation) => animation.finished.catch(() => {})),
]).then(() => {
  document.documentElement.classList.add("splash-fading");
  const fadeTime = matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 250;
  setTimeout(() => document.documentElement.classList.remove("fonts-loading", "splash-fading"), fadeTime);
});

const nav = document.querySelector("#guide-nav");
const sidebar = nav.closest(".sidebar");
const navToggle = document.querySelector(".nav-toggle");
const navLinks = [...nav.querySelectorAll('a[href^="#"]')];
const sections = [...document.querySelectorAll("main > .intro, main > section[id]")];
const guideTitle = document.title;
const searchToggle = document.querySelector(".search-toggle");
const dialog = document.querySelector(".search-dialog");
const search = document.querySelector("#search-query");
const results = document.querySelector(".search-results");
const searchStatus = document.querySelector(".search-status");

document.documentElement.classList.add("enhanced");
navToggle.hidden = false;

let replayingActivation = false;
document.addEventListener("click", (event) => {
  const button = event.target.closest(".start-links a, .page-pagination a, .search-toggle, .nav-toggle");
  if (!button || replayingActivation || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  event.stopImmediatePropagation();
  if (button.classList.contains("is-activation-pressed")) return;
  button.classList.add("is-activation-pressed");
  const pressTime = matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 100;
  setTimeout(() => {
    if (button.isConnected) {
      replayingActivation = true;
      try {
        button.click();
      } finally {
        replayingActivation = false;
      }
    }
    button.classList.remove("is-activation-pressed");
  }, pressTime);
}, true);

for (const heading of document.querySelectorAll("main section :is(h2, h3), main article :is(h1, h2)")) {
  const section = heading.closest("section, article");
  if (heading === section.firstElementChild) {
    heading.dataset.linkTarget = section.id;
  } else {
    const slug = heading.textContent.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    heading.id ||= section.id + "-" + slug;
    heading.dataset.linkTarget = heading.id;
  }
  const link = document.createElement("a");
  link.className = "heading-link";
  link.href = "#" + heading.dataset.linkTarget;
  link.setAttribute("aria-label", "Link to " + heading.textContent.trim());
  link.title = "Copy link to this heading";
  link.innerHTML = '<svg viewBox="0 0 16 16" aria-hidden="true" fill="currentColor"><path d="m7.775 3.275 1.25-1.25a3.5 3.5 0 1 1 4.95 4.95l-2.5 2.5a3.5 3.5 0 0 1-4.95 0 .751.751 0 0 1 .018-1.042.751.751 0 0 1 1.042-.018 1.998 1.998 0 0 0 2.83 0l2.5-2.5a2.002 2.002 0 0 0-2.83-2.83l-1.25 1.25a.751.751 0 0 1-1.042-.018.751.751 0 0 1-.018-1.042Zm-4.69 9.64a1.998 1.998 0 0 0 2.83 0l1.25-1.25a.751.751 0 0 1 1.042.018.751.751 0 0 1 .018 1.042l-1.25 1.25a3.5 3.5 0 1 1-4.95-4.95l2.5-2.5a3.5 3.5 0 0 1 4.95 0 .751.751 0 0 1-.018 1.042.751.751 0 0 1-1.042.018 1.998 1.998 0 0 0-2.83 0l-2.5 2.5a1.998 1.998 0 0 0 0 2.83Z"></path></svg>';
  link.addEventListener("click", (event) => {
    event.preventDefault();
    if (navigator.clipboard?.writeText) {
      navigator.clipboard.writeText(link.href).catch(() => {});
    }
  });
  heading.append(link);
}

function expandGroup(group, expanded) {
  group.querySelector(":scope > a").setAttribute("aria-expanded", String(expanded));
  group.querySelector(".subtabs").hidden = !expanded;
}

for (const group of nav.querySelectorAll(".nav-group")) {
  const parent = group.querySelector("a");
  const children = group.querySelector(".subtabs");
  parent.setAttribute("aria-controls", children.id);
  parent.addEventListener("click", () => {
    expandGroup(group, children.hidden);
    if (!children.hidden) revealNavItem(parent);
  });
  parent.addEventListener("keydown", (event) => {
    if (event.key === " ") {
      event.preventDefault();
      parent.click();
    }
  });
  expandGroup(group, parent.hash === "#quickstart");
}

function showContents(open) {
  navToggle.setAttribute("aria-expanded", String(open));
  sidebar.classList.toggle("is-open", open);
  if (open) revealNavItem(nav.querySelector("[aria-current]"));
}

navToggle.addEventListener("click", () => showContents(!sidebar.classList.contains("is-open")));
nav.addEventListener("click", (event) => {
  if (event.target.closest("a") && !event.target.closest(".nav-group > a")) showContents(false);
});

const pageLinks = [...nav.querySelectorAll(":scope > a, :scope > .nav-group > a")].filter((link) => {
  const page = document.getElementById(link.hash.slice(1));
  return page?.id === "quickstart" || page?.tagName === "ARTICLE";
});
for (const [index, pageLink] of pageLinks.entries()) {
  const page = document.getElementById(pageLink.hash.slice(1));
  if (!page) continue;
  const pagination = document.createElement("nav");
  pagination.className = "page-pagination";
  pagination.setAttribute("aria-label", "Page navigation");
  for (const [offset, label] of [[-1, "Prev"], [1, "Next"]]) {
    const destination = pageLinks[index + offset];
    if (!destination) continue;
    const link = document.createElement("a");
    link.href = destination.hash;
    link.className = offset < 0 ? "page-prev" : "page-next";
    link.setAttribute("aria-label", label + ": " + destination.textContent.trim());
    const arrow = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    arrow.setAttribute("viewBox", "0 0 24 24");
    arrow.setAttribute("aria-hidden", "true");
    arrow.setAttribute("fill", "none");
    arrow.setAttribute("stroke", "currentColor");
    arrow.setAttribute("stroke-width", "2");
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("d", offset < 0 ? "M19 12H5m0 0 6-6m-6 6 6 6" : "M5 12h14m0 0-6-6m6 6-6 6");
    arrow.append(path);
    if (offset < 0) link.append(arrow, document.createTextNode(label));
    else link.append(document.createTextNode(label), arrow);
    pagination.append(link);
  }
  const topPagination = pagination.cloneNode(true);
  topPagination.setAttribute("aria-label", "Page navigation at start");
  page.prepend(topPagination);
  if (page.id === "quickstart") document.getElementById("troubleshooting").append(pagination);
  else page.append(pagination);
}

let scrollFrame = null;
let currentArticle = null;
let currentTopic = null;
function updatePage() {
  const target = document.getElementById(location.hash.slice(1));
  currentArticle = target?.closest("article");
  currentTopic = target?.closest(".topic")?.querySelector("h2");
  document.title = currentArticle ? currentArticle.querySelector("h1").textContent + " · " + guideTitle : guideTitle;
  for (const link of document.querySelectorAll(".skip-link, .back-to-top")) {
    link.hash = currentArticle?.id ?? "main";
  }
  scheduleSectionUpdate();
}

function revealNavItem(link) {
  if (!link) return;
  const bounds = nav.getBoundingClientRect();
  const group = link.closest(".nav-group")?.getBoundingClientRect();
  const row = group && group.height <= bounds.height ? group : link.getBoundingClientRect();
  if (row.bottom > bounds.bottom) nav.scrollTop += row.bottom - bounds.bottom;
  if (row.top < bounds.top) nav.scrollTop -= bounds.top - row.top;
}

function updateCurrentSection() {
  scrollFrame = null;
  const headerBottom = document.querySelector(".topbar").getBoundingClientRect().bottom;
  const current = currentTopic ?? currentArticle
    ?? sections.findLast((section) => section.getBoundingClientRect().top <= headerBottom + 40)
    ?? sections[0];
  const active = navLinks.find((link) => link.hash === "#" + current?.id);
  const previous = nav.querySelector("[aria-current]");
  if (active === previous) return;
  previous?.removeAttribute("aria-current");
  active?.setAttribute("aria-current", "location");
  const group = active?.closest(".nav-group");
  if (group) expandGroup(group, true);
  revealNavItem(active);
}

function scheduleSectionUpdate() {
  if (scrollFrame === null) scrollFrame = requestAnimationFrame(updateCurrentSection);
}

document.addEventListener("scroll", scheduleSectionUpdate, { passive: true });
window.addEventListener("resize", scheduleSectionUpdate);
window.addEventListener("hashchange", updatePage);
updatePage();

async function copyText(code) {
  const value = code.textContent;
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      return true;
    } catch {
      // Local previews can require the selection-based clipboard fallback.
    }
  }
  const selection = window.getSelection();
  const range = new Range();
  range.selectNodeContents(code);
  selection.removeAllRanges();
  selection.addRange(range);
  if (!document.execCommand("copy")) return false;
  selection.removeAllRanges();
  return true;
}

const copyButtonTemplate = document.querySelector("#copy-command-button");
for (const block of document.querySelectorAll(".code-block")) {
  const code = block.querySelector("code");
  block.querySelector("pre").tabIndex = 0;
  const tools = document.createElement("div");
  tools.className = "code-tools";
  const button = copyButtonTemplate.content.firstElementChild.cloneNode(true);
  const status = document.createElement("span");
  status.setAttribute("role", "status");
  status.className = "sr-only";
  let reset;
  button.addEventListener("click", async () => {
    const copied = await copyText(code);
    button.title = copied ? "Copied" : "Command selected";
    button.classList.toggle("is-copied", copied);
    status.textContent = copied ? "Command copied." : "Command selected. Use your system copy shortcut.";
    clearTimeout(reset);
    reset = setTimeout(() => {
      button.title = "Copy command";
      button.classList.remove("is-copied");
    }, 1700);
  });
  tools.append(button, status);
  block.prepend(tools);
}

const pages = navLinks.map((link) => {
  const id = link.hash.slice(1);
  const target = document.getElementById(id);
  const section = target.closest(".topic") ?? target;
  const parent = link.closest(".subtabs")?.parentElement.querySelector("a");
  const title = parent ? parent.textContent + " · " + link.textContent : link.textContent;
  const excerpts = [...section.querySelectorAll("h2, h3, p, dt, dd, li, th, td, pre, summary")]
    .filter((element) => !element.closest(".topic") || section.classList.contains("topic"))
    .map((element) => element.textContent.replace(/\s+/g, " ").trim());
  return {
    id,
    title,
    excerpts,
    keywords: [title, ...excerpts].join(" ").toLowerCase(),
  };
});

function appendMatches(element, text, terms) {
  if (!terms.length) {
    element.textContent = text;
    return;
  }
  const escaped = terms.map((term) => term.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const pattern = new RegExp(escaped.sort((a, b) => b.length - a.length).join("|"), "gi");
  let position = 0;
  for (const match of text.matchAll(pattern)) {
    element.append(document.createTextNode(text.slice(position, match.index)));
    const highlight = document.createElement("mark");
    highlight.textContent = match[0];
    element.append(highlight);
    position = match.index + match[0].length;
  }
  element.append(document.createTextNode(text.slice(position)));
}

let selectedResult = -1;

function selectSearchResult(index, scroll = false) {
  const links = [...results.querySelectorAll("a")];
  selectedResult = links.length ? (index + links.length) % links.length : -1;
  for (const [i, link] of links.entries()) {
    link.setAttribute("aria-selected", String(i === selectedResult));
  }
  if (selectedResult < 0) {
    search.removeAttribute("aria-activedescendant");
    return;
  }
  const active = links[selectedResult];
  search.setAttribute("aria-activedescendant", active.id);
  if (scroll) active.scrollIntoView({ block: "nearest" });
}

function updateSearch() {
  const query = search.value.trim().toLowerCase();
  const terms = query.split(/\s+/).filter(Boolean);
  const matches = pages.filter((page) => terms.every((word) => page.keywords.includes(word)));
  if (query) {
    matches.sort((a, b) => Number(b.title.toLowerCase().includes(query)) - Number(a.title.toLowerCase().includes(query)));
  }
  searchStatus.textContent = query ? `${matches.length} matching ${matches.length === 1 ? "section" : "sections"}` : "Browse sections or type a keyword";
  results.replaceChildren();
  for (const page of matches) {
    const li = document.createElement("li");
    const link = document.createElement("a");
    link.href = "#" + page.id;
    link.id = "search-result-" + page.id;
    link.setAttribute("role", "option");
    link.setAttribute("tabindex", "-1");
    appendMatches(link, page.title, terms);
    if (query) {
      const excerpt = page.excerpts.find((line) => line.toLowerCase().includes(query))
        ?? page.excerpts.find((line) => terms.some((word) => line.toLowerCase().includes(word)));
      if (excerpt) {
        const snippet = document.createElement("span");
        appendMatches(snippet, excerpt.length > 120 ? excerpt.slice(0, 117) + "…" : excerpt, terms);
        link.append(snippet);
      }
    }
    li.append(link);
    results.append(li);
  }
  selectSearchResult(matches.length ? 0 : -1);
}

if (typeof dialog.showModal === "function") {
  searchToggle.hidden = false;
  let shortcutPending = false;
  const openSearch = () => {
    showContents(false);
    updateSearch();
    dialog.showModal();
    dialog.style.top = dialog.getBoundingClientRect().top + "px";
    dialog.style.bottom = "auto";
    dialog.style.marginBlock = "0";
    search.focus();
  };
  searchToggle.addEventListener("click", openSearch);
  search.addEventListener("input", updateSearch);
  search.addEventListener("keydown", (event) => {
    if (event.isComposing) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      if (results.querySelector("a")) {
        event.preventDefault();
        selectSearchResult(selectedResult + (event.key === "ArrowDown" ? 1 : -1), true);
      }
      return;
    }
    if (event.key === "Enter" && !event.isComposing) {
      const activeResult = results.querySelector('a[aria-selected="true"]');
      if (activeResult) {
        event.preventDefault();
        activeResult.click();
      }
    }
  });
  dialog.addEventListener("close", () => {
    dialog.style.removeProperty("top");
    dialog.style.removeProperty("bottom");
    dialog.style.removeProperty("margin-block");
  });
  dialog.querySelector(".search-close").addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", (event) => {
    if (event.target !== dialog) return;
    const box = dialog.getBoundingClientRect();
    if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) dialog.close();
  });
  results.addEventListener("pointermove", (event) => {
    const link = event.target.closest("a");
    if (link) selectSearchResult([...results.querySelectorAll("a")].indexOf(link));
  });
  dialog.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      dialog.close();
    }
  });
  results.addEventListener("click", (event) => {
    if (event.target.closest("a")) dialog.close();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && sidebar.classList.contains("is-open")) {
      showContents(false);
      navToggle.focus();
    }
    const editable = event.target.closest("input, textarea, select, [contenteditable]");
    if (event.key === "/" && !editable && !dialog.open && !shortcutPending && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      shortcutPending = true;
      searchToggle.classList.add("is-shortcut-pressed");
      const pressTime = matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 140;
      setTimeout(() => {
        searchToggle.classList.remove("is-shortcut-pressed");
        shortcutPending = false;
        if (!dialog.open) openSearch();
      }, pressTime);
    }
  });
}
