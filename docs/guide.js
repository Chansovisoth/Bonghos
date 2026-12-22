"use strict";

for (const pixels of document.querySelectorAll(".loader-pixels")) {
  const topCorner = pixels.classList.contains("loader-pixels-top");
  for (let row = 0; row < 5; row++) {
    for (let column = 0; column < 8; column++) {
      const pixel = document.createElement("i");
      const distance = topCorner ? (4 - row) + (7 - column) : row + column;
      const level = Math.max(0, distance - 6);
      pixel.style.setProperty("--pixel-opacity", (level * .017).toFixed(3));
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
const navLinks = [...nav.querySelectorAll("a")];
const sections = [...document.querySelectorAll("main section[id]")];
const searchToggle = document.querySelector(".search-toggle");
const dialog = document.querySelector(".search-dialog");
const search = document.querySelector("#search-query");
const results = document.querySelector(".search-results");
const searchStatus = document.querySelector(".search-status");

document.documentElement.classList.add("enhanced");
navToggle.hidden = false;

let replayingActivation = false;
document.addEventListener("click", (event) => {
  const button = event.target.closest(".start-links a, .search-toggle, .nav-toggle");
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

for (const heading of document.querySelectorAll("main section h2, main section h3")) {
  const section = heading.closest("section");
  if (heading.tagName === "H2") {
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

function showContents(open) {
  navToggle.setAttribute("aria-expanded", String(open));
  sidebar.classList.toggle("is-open", open);
}

navToggle.addEventListener("click", () => showContents(!sidebar.classList.contains("is-open")));
nav.addEventListener("click", (event) => {
  if (event.target.closest("a")) showContents(false);
});

let scrollFrame = null;
function updateCurrentSection() {
  scrollFrame = null;
  const headerBottom = document.querySelector(".topbar").getBoundingClientRect().bottom;
  const current = sections.findLast((section) => section.getBoundingClientRect().top <= headerBottom + 40);
  for (const link of navLinks) {
    if (link.hash === "#" + current?.id) link.setAttribute("aria-current", "location");
    else link.removeAttribute("aria-current");
  }
}

function scheduleSectionUpdate() {
  if (scrollFrame === null) scrollFrame = requestAnimationFrame(updateCurrentSection);
}

document.addEventListener("scroll", scheduleSectionUpdate, { passive: true });
window.addEventListener("resize", scheduleSectionUpdate);
scheduleSectionUpdate();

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

const pages = sections.map((section) => {
  const title = section.querySelector("h2").textContent;
  const excerpts = [...section.querySelectorAll("h3, p, dt, dd, li, td, pre")]
    .map((element) => element.textContent.replace(/\s+/g, " ").trim());
  return {
    id: section.id,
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
  dialog.addEventListener("close", () => {
    dialog.style.removeProperty("top");
    dialog.style.removeProperty("bottom");
    dialog.style.removeProperty("margin-block");
  });
  dialog.querySelector(".search-close").addEventListener("click", () => dialog.close());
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
