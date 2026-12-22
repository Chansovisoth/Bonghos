"use strict";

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

function updateSearch() {
  const query = search.value.trim().toLowerCase();
  const terms = query.split(/\s+/).filter(Boolean);
  const matches = pages.filter((page) => terms.every((word) => page.keywords.includes(word)));
  if (query) {
    matches.sort((a, b) => Number(b.title.toLowerCase().includes(query)) - Number(a.title.toLowerCase().includes(query)));
  }
  searchStatus.textContent = query ? `${matches.length} matching ${matches.length === 1 ? "section" : "sections"}` : "Browse sections or type a search.";
  results.replaceChildren();
  for (const page of matches) {
    const li = document.createElement("li");
    const link = document.createElement("a");
    link.href = "#" + page.id;
    link.textContent = page.title;
    if (query) {
      const excerpt = page.excerpts.find((line) => line.toLowerCase().includes(query))
        ?? page.excerpts.find((line) => terms.some((word) => line.toLowerCase().includes(word)));
      if (excerpt) {
        const snippet = document.createElement("span");
        snippet.textContent = excerpt.length > 120 ? excerpt.slice(0, 117) + "…" : excerpt;
        link.append(snippet);
      }
    }
    li.append(link);
    results.append(li);
  }
}

if (typeof dialog.showModal === "function") {
  searchToggle.hidden = false;
  const openSearch = () => {
    showContents(false);
    updateSearch();
    dialog.showModal();
    search.focus();
  };
  searchToggle.addEventListener("click", openSearch);
  search.addEventListener("input", updateSearch);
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
    if (event.key === "/" && !editable && !dialog.open && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      openSearch();
    }
  });
}
