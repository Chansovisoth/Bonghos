/* Bonghos SPA: dependency-free vanilla JS */
"use strict";




const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => root.querySelectorAll(sel);

let solarIconData = {};
const INLINE_SOLAR_ICONS = {
  "power-linear": {
    body: '<g fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"><path d="M12 2v10"/><path d="M7 4.8a9 9 0 1 0 10 0"/></g>',
  },
  "alt-arrow-left-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-linejoin="miter" stroke-width="1.5" d="m15 5l-6 7l6 7"/>',
  },
  "arrow-left-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-linejoin="miter" stroke-width="1.5" d="m11 5l-7 7m0 0l7 7m-7-7h16"/>',
  },
  "alt-arrow-right-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-linejoin="miter" stroke-width="1.5" d="m9 5l6 7l-6 7"/>',
  },
  "alt-arrow-down-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-linejoin="miter" stroke-width="1.5" d="m5 9l7 6l7-6"/>',
  },
  "alt-arrow-up-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-linejoin="miter" stroke-width="1.5" d="m5 15l7-6l7 6"/>',
  },
  "close-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-width="1.5" d="m6 6l12 12M18 6L6 18"/>',
  },
  "check-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="square" stroke-width="1.5" d="m5 12l4 4L19 6"/>',
  },
  "moon-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M21.75 15.5A9.75 9.75 0 0 1 8.5 2.25A10 10 0 1 0 21.75 15.5Z"/>',
  },
  "sun-2-linear": {
    body: '<g fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"><circle cx="12" cy="12" r="4"/><path d="M12 2V1m0 22v-1m10-10h1M1 12h1m17.07-7.07l.7-.7M4.23 19.77l.7-.7m14.14 0l.7.7M4.23 4.23l.7.7"/></g>',
  },
  "storage-refresh": {
    body: '<path d="M0 0h24v24H0z" fill="none"/><path fill="currentColor" d="M12.077 19q-2.931 0-4.966-2.033q-2.034-2.034-2.034-4.964t2.034-4.966T12.077 5q1.783 0 3.339.847q1.555.847 2.507 2.365V5h1v5.23h-5.23v-1h3.7q-.782-1.495-2.198-2.363T12.077 6q-2.5 0-4.25 1.75T6.077 12t1.75 4.25t4.25 1.75q1.925 0 3.475-1.1t2.175-2.9h1.062q-.662 2.246-2.514 3.623T12.077 19"/>',
  },
  "global-linear": {
    body: '<g fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.25 2.46 3.4 5.46 3.4 9S14.25 18.54 12 21M12 3C9.75 5.46 8.6 8.46 8.6 12s1.15 6.54 3.4 9"/></g>',
  },
  "wrap-text": {
    body: '<g fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"><path d="M4 7h16M4 17h5m-5-5h13.5a2.5 2.5 0 0 1 2.5 2.5v0a2.5 2.5 0 0 1-2.5 2.5h-5"/><path d="M15 15.5L12.5 17l2.5 1.5z"/></g>',
  },
  "filter-linear": {
    body: '<path fill="none" stroke="currentColor" stroke-width="1.5" d="M19 3H5c-1.414 0-2.121 0-2.56.412S2 4.488 2 5.815v.69c0 1.037 0 1.556.26 1.986s.733.698 1.682 1.232l2.913 1.64c.636.358.955.537 1.183.735c.474.411.766.895.898 1.49c.064.284.064.618.064 1.285v2.67c0 .909 0 1.364.252 1.718c.252.355.7.53 1.594.88c1.879.734 2.818 1.101 3.486.683S15 19.452 15 17.542v-2.67c0-.666 0-1 .064-1.285a2.68 2.68 0 0 1 .899-1.49c.227-.197.546-.376 1.182-.735l2.913-1.64c.948-.533 1.423-.8 1.682-1.23c.26-.43.26-.95.26-1.988v-.69c0-1.326 0-1.99-.44-2.402C21.122 3 20.415 3 19 3Z"/>',
  },
  "laptop-linear": {
    body: '<g fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"><rect x="5" y="4" width="14" height="11" rx="1.5"/><path d="M3 19h18l-1.2-3H4.2L3 19Z"/><path d="M10.5 17.2h3"/></g>',
  },
  "question-circle-filled": {
    body: '<path fill="currentColor" fill-rule="evenodd" d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20Zm-1.35 14.65a1.35 1.35 0 1 1 2.7 0 1.35 1.35 0 0 1-2.7 0ZM12 6.2c1.9 0 3.4 1.35 3.4 3.05 0 1.25-.75 2.05-1.55 2.65-.62.46-1.05.85-1.05 1.6h-2.3c0-1.55.8-2.35 1.55-2.95.5-.4.85-.7.85-1.3 0-.55-.45-.95-1-.95s-1 .4-1.05 1H8.55C8.65 7.55 10.05 6.2 12 6.2Z"/>',
  },
  "plain-2-linear": {
    body: '<g fill="none" stroke="currentColor" stroke-width="1.5"><path d="m17.498 18.485l3.13-9.391c1.248-3.745 1.873-5.618.884-6.606c-.988-.989-2.86-.364-6.606.884l-9.331 3.11c-2.082.694-3.123 1.041-3.439 1.804q-.112.271-.133.564c-.059.824.717 1.6 2.269 3.151l.283.283c.254.254.382.382.478.523c.19.28.297.607.31.945c.008.171-.019.35-.072.705c-.196 1.304-.294 1.956-.179 2.458c.23 1 1.004 1.785 2 2.028c.5.123 1.154.034 2.46-.143l.072-.01c.368-.05.552-.075.729-.064c.32.019.63.124.898.303c.147.098.279.23.541.492l.252.252c1.51 1.51 2.265 2.265 3.066 2.226c.22-.011.438-.062.64-.152c.734-.323 1.072-1.336 1.747-3.362Z"/><path stroke-linecap="round" d="M6 18L21 3"/></g>',
  },
};
const BUTTON_ICONS = {
  "Activate": "check-circle-linear",
  "Back": "arrow-left-linear",
  "Ban": "sledgehammer-bold",
  "Cancel": "close-circle-linear",
  "Choose Archive": "folder-open-linear",
  "Clear view": "trash-bin-trash-linear",
  "Close": "close-circle-linear",
  "Continue": "play-linear",
  "Copy visible": "copy-linear",
  "Deop": "crown-broken",
  "Disable": "close-circle-linear",
  "Discard": "undo-left-linear",
  "Done": "check-circle-linear",
  "Download world": "download-linear",
  "Duplicate": "copy-linear",
  "Enable": "check-circle-linear",
  "Force stop": "danger-triangle-linear",
  "Generate authenticator secret": "key-linear",
  "Invite user": "add-circle-linear",
  "Kick": "sport-shoe-bold",
  "Make active": "check-circle-linear",
  "Op": "crown-bold",
  "Pause": "pause-linear",
  "Pause autoscroll": "pause-linear",
  "Refresh": "refresh-linear",
  "Restart Web UI": "refresh-linear",
  "Shutdown": "power-linear",
  "Apply update": "download-linear",
  "Roll back": "undo-left-linear",
  "Revoke": "close-circle-linear",
  "Unlink": "link-linear",
  "Relink agent": "link-linear",
  "Log out": "logout-2-linear",
  "Replace": "refresh-linear",
  "Replace and upload": "upload-linear",
  "Replace codes": "key-linear",
  "Generate codes": "key-linear",
  "Discard update": "trash-bin-trash-linear",
  "Show command": "copy-linear",
  "Restart": "restart-linear",
  "Resume": "play-linear",
  "Reset world": "refresh-linear",
  "Resume autoscroll": "play-linear",
  "Revoke sessions": "logout-2-linear",
  "Review & accept": "shield-check-linear",
  "Role": "key-linear",
  "Run now": "play-linear",
  "Save changes": "diskette-linear",
  "Servers": "server-square-linear",
  "Sign out": "logout-2-linear",
  "Sessions": "laptop-linear",
  "Manage sessions": "laptop-linear",
  "Sign in with a passkey": "key-linear",
  "Start": "power-linear",
  "Stop": "stop-linear",
  "Unban": "adhesive-plaster-bold",
  "Use crop": "gallery-linear",
  "Verify": "shield-check-linear",
  "Whitelist": "shield-check-linear",
  "Unwhitelist": "shield-cross-bold",
  "list": "users-group-rounded-linear",
  "save-all": "diskette-linear",
};

function buttonIconName(label) {
  if (BUTTON_ICONS[label]) return BUTTON_ICONS[label];
  if (/^Save\b/.test(label)) return "diskette-linear";
  if (/^(Delete|Remove|Clear)\b/.test(label)) return "trash-bin-trash-linear";
  if (/^(New|Create|Add)\b/.test(label)) return "add-circle-linear";
  if (/^(Upload|Import)\b/.test(label)) return "upload-linear";
  if (/^Download\b/.test(label)) return "download-linear";
  if (/^Open\b/.test(label)) return "folder-open-linear";
  if (/^Copy\b/.test(label)) return "copy-linear";
  if (/^Edit\b/.test(label)) return "pen-new-square-linear";
  if (/^Restore\b/.test(label)) return "archive-down-minimlistic-linear";
  if (/^(Protect|Accept)\b/.test(label)) return "shield-check-linear";
  if (/^Unprotect\b/.test(label)) return "shield-keyhole-linear";
  if (/^Send\b/.test(label)) return "plain-2-linear";
  if (/^Rename\b/.test(label)) return "pen-new-square-linear";
  return "";
}

const warnedSolarIcons = new Set();
function hydrateSolarIcon(svg) {
  const name = svg.dataset.solarIcon;
  const filled = !svg.dataset.solarExact && name.endsWith("-linear") && !name.startsWith("alt-arrow-") && name !== "hamburger-menu-linear"
    ? name.replace(/-linear$/, "-bold") : name;
  const data = solarIconData[filled] || solarIconData[name] || INLINE_SOLAR_ICONS[name];
  if (data) { svg.innerHTML = data.body; return; }
  if (!Object.keys(solarIconData).length) return; // catalog not loaded yet
  // Unknown name: visible fallback plus a console warning, never a
  // silently blank button.
  svg.innerHTML = INLINE_SOLAR_ICONS["question-circle-filled"].body;
  svg.dataset.solarMissing = name;
  if (!warnedSolarIcons.has(name)) {
    warnedSolarIcons.add(name);
    console.warn("Unknown Solar icon:", name);
  }
}

function solarIcon(name, className = "", exact = false) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "icon" + (className ? " " + className : ""));
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.dataset.solarIcon = name;
  if (exact) svg.dataset.solarExact = "true";
  hydrateSolarIcon(svg);
  return svg;
}

// Configuration option label with caption icons on its right: a
// filled Solar question circle (question-circle-bold) carrying the
// option description, then the Solar lock (lock-keyhole-linear,
// hydrated to the bold cut) when the option is locked. Both come
// from solar-icons.json, the sidebar icon source, and share the
// screen caption: hover, focus, or tap shows the text, a second
// tap, a tap elsewhere, or Escape dismisses it. The full text is
// the button aria-label, so it is never only in the caption.
function captionFieldIcon(className, iconName, text) {
  const icon = el("button", {
    class: className, type: "button",
    "aria-label": text, "aria-haspopup": "true",
  }, solarIcon(iconName));
  attachScreenCaption(icon, text, { tapToggle: true });
  return icon;
}
function lockedFieldLabel(label, reason = "Locked") {
  return fieldLabel(label, reason);
}
function fieldLabel(label, lockReason, helpText) {
  if (!lockReason && !helpText) return label;
  return el("span", { class: "field-label-text" }, label,
    helpText ? captionFieldIcon("help-field-icon", "question-circle-bold", helpText) : null,
    lockReason ? captionFieldIcon("locked-field-icon", "lock-keyhole-linear", lockReason) : null);
}
function headingWithHelp(tag, title, helpText) {
  return el(tag, {}, fieldLabel(title, "", helpText));
}

// Password input joined to a square eye toggle: eye shut while
// hidden, eye open while revealed. Solar icons from solar-icons.json
// (eye-closed-linear / eye-linear). Both stay in the linear cut:
// the bold closed eye reads as a shallow crescent at toggle size,
// and the linear pair keeps one consistent weight.
// onReveal may fetch the real value first (audited secret reveal);
// returning false keeps the field hidden.
function passwordField(input, { label = "password", onReveal = null } = {}) {
  const toggle = el("button", {
    class: "btn ghost password-toggle", type: "button",
    "aria-label": "Show " + label, "aria-pressed": "false", title: "Show " + label,
  }, solarIcon("eye-closed-linear", "", true));
  const sync = () => {
    const shown = input.type !== "password";
    toggle.replaceChildren(solarIcon(shown ? "eye-linear" : "eye-closed-linear", "", true));
    toggle.setAttribute("aria-label", (shown ? "Hide " : "Show ") + label);
    toggle.setAttribute("aria-pressed", String(shown));
    toggle.title = (shown ? "Hide " : "Show ") + label;
  };
  toggle.addEventListener("click", async () => {
    if (input.type === "password" && onReveal) {
      toggle.disabled = true;
      try { if (await onReveal() === false) return; }
      catch (error) { toast(error.message, "err"); return; }
      finally { toggle.disabled = false; }
    }
    input.type = input.type === "password" ? "text" : "password";
    sync();
    input.focus();
  });
  const field = el("span", { class: "password-field" });
  if (input.parentNode) input.parentNode.insertBefore(field, input);
  field.append(input, toggle);
  sync();
  return field;
}

function gameVersionIcon() {
  return solarIcon("command-linear", "game-version-icon");
}

const LIFECYCLE_LOADING_CYCLE_MS = 2000;
function lifecycleLoadingIcon(onCycleEnd = null) {
  const svg = solarIcon("refresh-linear", "lifecycle-loading-icon");
  if (onCycleEnd) {
    const tick = () => {
      if (!svg.isConnected) return;
      onCycleEnd();
      setTimeout(tick, LIFECYCLE_LOADING_CYCLE_MS);
    };
    setTimeout(tick, LIFECYCLE_LOADING_CYCLE_MS);
  }
  return svg;
}

function decorateButton(button) {
  if (button.matches(".file-open-button, .breadcrumb-item, .breadcrumb-copy, .global-ops-button")) return;
  if (button.querySelector(":scope > .icon")) return;
  const name = buttonIconName(button.textContent.trim());
  if (name) button.prepend(solarIcon(name));
}

function setButtonLabel(button, label) {
  const textNode = [...button.childNodes].find((node) => node.nodeType === Node.TEXT_NODE && node.nodeValue.trim());
  if (textNode) textNode.nodeValue = label;
  else button.append(document.createTextNode(label));
}

async function loadSolarIcons() {
  document.querySelectorAll("button").forEach(decorateButton);
  try {
    // Version the icon file with its own content hash (injected into
    // index.html by the server): an unversioned URL can serve a
    // stale cached copy (missing newly added icons) through
    // Cloudflare or the browser cache, and a foreign hash no longer
    // earns immutable caching.
    const iconsVersion = document.querySelector('meta[name="bonghos-solar-icons-version"]')?.content || "";
    const response = await fetch("/solar-icons.json" + (iconsVersion ? "?v=" + iconsVersion : ""), { credentials: "same-origin" });
    if (!response.ok) throw new Error("icon asset returned " + response.status);
    const collection = await response.json();
    solarIconData = collection.icons || {};
    document.querySelectorAll(".icon[data-solar-icon]").forEach(hydrateSolarIcon);
  } catch (error) {
    console.warn("Solar icons unavailable:", error);
  }
}

function safeElementURL(tag, attribute, value) {
  try {
    const raw = String(value).trim();
    const url = new URL(raw, location.href);
    if (url.username || url.password) return false;
    if (url.protocol === "https:" || (url.protocol === "http:" && url.origin === location.origin)) return true;
    if (url.protocol === "blob:" && url.origin === location.origin) return true;
    return tag === "img" && attribute === "src" && /^data:image\/(png|jpe?g|webp|gif);base64,/i.test(raw);
  } catch {
    return false;
  }
}

const el = (tag, attrs = {}, ...children) => {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") n.className = v;
    else if (k.startsWith("on")) n.addEventListener(k.slice(2), v);
    else if (v !== null && v !== undefined) {
      const attribute = k.toLowerCase();
      if (["href", "src", "poster", "action", "formaction"].includes(attribute)
          && !safeElementURL(tag, attribute, v)) continue;
      n.setAttribute(k, v);
    }
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined) continue;
    n.append(c.nodeType ? c : document.createTextNode(c));
  }
  if (tag === "button") decorateButton(n);
  return n;
};
loadSolarIcons();
const asText = (s) => String(s ?? "");
const fmtBytes = (b) => {
  if (b === null || b === undefined || isNaN(b)) return "-";
  const u = ["B", "KiB", "MiB", "GiB", "TiB"];
  let i = 0; b = Number(b);
  while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
  return b.toFixed(i ? 1 : 0) + " " + u[i];
};
const fmtDur = (s) => {
  if (!s && s !== 0) return "-";
  s = Math.floor(s);
  const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60);
  if (d) return `${d}d ${h}h`;
  if (h) return `${h}h ${m}m`;
  return `${m}m ${s % 60}s`;
};
const formatDateTime = (iso, seconds) => {
  if (!iso) return "-";
  const date = new Date(iso);
  return `${date.toLocaleDateString("en-GB")}, ${date.toLocaleTimeString(undefined, {
    hour: "numeric", minute: "2-digit", ...(seconds ? { second: "2-digit" } : {}),
  })}`;
};
const fmtTime = (iso) => formatDateTime(iso, true);
const fmtTimeToMinute = (iso) => formatDateTime(iso, false);

function recordMatchesSearch(record, query, ...formattedValues) {
  if (!query) return true;
  return `${JSON.stringify(record)} ${formattedValues.join(" ")}`.toLowerCase().includes(query);
}

// Numbered pagination shared by every paged list: previous arrow, page
// numbers with ellipses for skipped ranges, next arrow. At most 9 buttons
// total (arrows included) and never wrapping, so mobile shows e.g.
// [<][1][...][12][13][...][17][>]. The ellipsis is a button: it opens a
// go-to-page prompt. `page` is 0-based.
function paginationItems(page, pages) {
  if (pages <= 7) return Array.from({ length: pages }, (_, i) => i + 1);
  const current = page + 1;
  if (current <= 4) return [1, 2, 3, 4, "…", pages];
  if (current >= pages - 3) return [1, "…", pages - 3, pages - 2, pages - 1, pages];
  return [1, "…", current - 1, current, "…", pages];
}

function paginationGoToPage(pages, onPage) {
  const error = el("p", { class: "form-error pagination-goto-error", role: "alert", hidden: "" });
  const input = el("input", {
    class: "pagination-goto-input", type: "number", inputmode: "numeric",
    min: "1", max: String(pages), step: "1", placeholder: `1–${pages}`,
    "aria-label": `Page number, 1 to ${pages}`, autocomplete: "off",
  });
  const submit = (close) => {
    const raw = input.value.trim();
    const target = Number(raw);
    if (!/^\d+$/.test(raw) || !Number.isInteger(target) || target < 1 || target > pages) {
      error.textContent = `Enter a whole page number between 1 and ${pages}.`;
      error.hidden = false;
      input.setAttribute("aria-invalid", "true");
      input.focus();
      input.select();
      return;
    }
    close();
    onPage(target - 1);
  };
  input.addEventListener("input", () => {
    error.hidden = true;
    input.removeAttribute("aria-invalid");
  });
  input.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      submit(closeDialog);
    }
  });
  const closeDialog = modal("Go to page", [
    el("p", { class: "muted" }, `Enter a page number between 1 and ${pages}.`),
    input,
    error,
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Go", "primary", (close) => submit(close)],
  ], null, "pagination-goto-modal");
}

function paginationButtons(page, pages, onPage) {
  const items = paginationItems(page, pages);
  const button = (content, label, target, extra = {}) => el("button", {
    class: "btn ghost pagination-button", type: "button",
    "aria-label": label, title: label,
    onclick: () => onPage(target),
    ...extra,
  }, content);
  return [
    button(solarIcon("alt-arrow-left-linear"), "Previous page", page - 1,
      page <= 0 ? { disabled: "" } : {}),
    ...items.map((item) => item === "…"
      ? el("button", {
          class: "btn ghost pagination-button pagination-ellipsis", type: "button",
          "aria-label": "Go to page", title: "Go to page",
          onclick: () => paginationGoToPage(pages, onPage),
        }, "…")
      : button(String(item), `Page ${item}`, item - 1, item - 1 === page
          ? { class: "btn primary pagination-button is-current", "aria-current": "page" }
          : {})),
    button(solarIcon("alt-arrow-right-linear"), "Next page", page + 1,
      page >= pages - 1 ? { disabled: "" } : {}),
  ];
}

function pageSearchInput(label, onSearch) {
  const input = el("input", {
    class: "page-search",
    type: "search",
    placeholder: `Search ${label.toLowerCase()}`,
    "aria-label": `Search ${label.toLowerCase()}`,
  });
  input.addEventListener("input", () => onSearch(input.value.trim().toLowerCase()));
  return input;
}

function pageFilterMenu(label, modes, onChange, initialValue = modes[0]?.[0]) {
  let selected = initialValue;
  let control;
  const items = modes.map(([value, optionLabel]) => el("button", {
    class: "action-menu-item page-filter-option",
    type: "button", role: "menuitem",
    onclick: () => {
      selected = value;
      update();
      onChange(value);
    },
  }, solarIcon("check-circle-linear", "page-filter-selected-icon"), optionLabel));
  control = overflowActionsMenu(label, items, "page-filter-menu", solarIcon("filter-linear"));
  const update = () => {
    items.forEach((item, index) => {
      const active = modes[index][0] === selected;
      item.classList.toggle("is-active", active);
      item.setAttribute("aria-current", active ? "true" : "false");
    });
    const selectedLabel = modes.find(([value]) => value === selected)?.[1] || modes[0]?.[1] || "Filter";
    const trigger = control.querySelector(".action-menu-trigger");
    trigger.title = `${label}: ${selectedLabel}`;
    trigger.setAttribute("aria-label", `${label}: ${selectedLabel}`);
  };
  update();
  return control;
}

const liveToastTimers = new Set();
const toastInteractionHolds = new Set();
function pauseAllToasts() { liveToastTimers.forEach((item) => item.pause()); }
function resumeAllToasts() {
  if (!toastInteractionHolds.size) liveToastTimers.forEach((item) => item.resume());
}

function toast(msg, kind = "", iconName = "") {
  const message = typeof msg === "string" ? msg.trim() : msg;
  const variant = ({ ok: "success", success: "success", warn: "warning", warning: "warning", err: "error", error: "error", deny: "error", stopped: "stopped" })[kind] || "notice";
  // Info (notice) toasts carry no icon; success, warning, error and
  // stopped keep theirs. An explicitly passed icon is always shown.
  const icons = { warning: "danger-triangle-linear", success: "check-circle-linear", error: "close-circle-linear", stopped: "stop-bold" };
  const toastIcon = iconName || icons[variant] || "";
  const duration = variant === "error" || variant === "warning" ? 12000 : 6000;
  const countdown = el("span", { class: "toast-countdown", "aria-hidden": "true" }, `${duration / 1000}s`);
  const close = el("button", { type: "button", class: "toast-close", "aria-label": "Dismiss notification" }, solarIcon("close-linear"));
  const t = el("div", { class: `toast toast-notification toast-${variant}` + (toastIcon ? "" : " toast-no-icon"), role: variant === "error" ? "alert" : "status" },
    toastIcon ? solarIcon(toastIcon, "toast-icon") : null,
    el("div", { class: "toast-message" }, message || (variant === "error" ? "Something went wrong" : "Notification")),
    el("span", { class: "toast-controls" }, countdown, close));
  $("#toast-host").append(t);
  t.querySelectorAll(".toast-server-name").forEach(observeServerNameTicker);
  const state = { remaining: duration, startedAt: 0, timer: 0, ticker: 0 };
  const updateCountdown = () => { countdown.textContent = `${Math.ceil(Math.max(0, state.remaining - (state.timer ? performance.now() - state.startedAt : 0)) / 1000)}s`; };
  state.dismiss = () => {
    clearTimeout(state.timer); clearInterval(state.ticker);
    liveToastTimers.delete(state);
    toastInteractionHolds.delete(t);
    t.remove();
    resumeAllToasts();
  };
  state.resume = () => {
    if (!t.isConnected || state.timer || toastInteractionHolds.size) return;
    state.startedAt = performance.now();
    state.timer = setTimeout(state.dismiss, state.remaining);
    state.ticker = setInterval(updateCountdown, 200);
    updateCountdown();
  };
  state.pause = () => {
    if (!state.timer) return;
    clearTimeout(state.timer);
    clearInterval(state.ticker);
    state.timer = 0;
    state.remaining = Math.max(0, state.remaining - (performance.now() - state.startedAt));
    updateCountdown();
  };
  liveToastTimers.add(state);
  const hold = () => { toastInteractionHolds.add(t); pauseAllToasts(); };
  const release = () => { toastInteractionHolds.delete(t); resumeAllToasts(); };
  close.addEventListener("click", state.dismiss);
  t.addEventListener("mouseenter", hold);
  t.addEventListener("mouseleave", release);
  t.addEventListener("pointerdown", () => {
    hold();
    window.addEventListener("pointerup", release, { once: true });
    window.addEventListener("pointercancel", release, { once: true });
  });
  t.addEventListener("focusin", hold);
  t.addEventListener("focusout", () => setTimeout(() => {
    if (!t.contains(document.activeElement)) release();
  }, 0));
  state.resume();
}

function offlineWifiIcon() {
  return solarIcon("global-linear", "offline-wifi-icon");
}

let offlineWarningToast = null;

function syncConnectivityWarning() {
  if (offlineWarningToast && !offlineWarningToast.isConnected) offlineWarningToast = null;
  if (navigator.onLine !== false) {
    offlineWarningToast?.remove();
    offlineWarningToast = null;
    return;
  }
  if (offlineWarningToast) return;
  const host = $("#toast-host");
  if (!host) return;
  offlineWarningToast = el("div", { class: "toast warn offline-warning-toast", role: "alert" },
    offlineWifiIcon(),
    el("div", { class: "offline-warning-copy" },
      el("strong", {}, "No internet connection"),
      el("span", { class: "muted" }, "Bonghos will reconnect automatically when your connection returns.")));
  host.append(offlineWarningToast);
}

function startConnectivityMonitor() {
  window.addEventListener("offline", syncConnectivityWarning);
  window.addEventListener("online", syncConnectivityWarning);
  syncConnectivityWarning();
}

const modalStack = [];

function modalFocusables(overlay) {
  return [...overlay.querySelectorAll('input, select, textarea, button, a[href], [tabindex], summary')]
    .filter((element) => element.tabIndex >= 0 && !element.matches(":disabled") &&
      !element.closest("[inert]") && element.getClientRects().length > 0 && getComputedStyle(element).visibility === "visible");
}

function closeActiveModal() {
  const entry = modalStack.pop();
  if (!entry) return false;
  clearScreenCaption(entry.overlay);
  entry.overlay.remove();
  const previous = modalStack.at(-1);
  if (previous) {
    previous.overlay.inert = false;
    previous.overlay.removeAttribute("aria-hidden");
    previous.overlay.firstElementChild.setAttribute("aria-modal", "true");
  } else {
    for (const view of entry.views) view.inert = false;
  }
  if (entry.restoreFocus?.isConnected && (!previous || previous.overlay.contains(entry.restoreFocus))) {
    entry.restoreFocus.focus({ preventScroll: true });
  }
  if (previous && !previous.overlay.contains(document.activeElement)) {
    (modalFocusables(previous.overlay)[0] || previous.overlay.firstElementChild).focus({ preventScroll: true });
  }
  entry.onClose?.();
  return true;
}

function closeAllModals() {
  while (closeActiveModal()) { /* Close from the front so each dialog runs its cleanup. */ }
}


function clearScreenCaption(root) {
  const caption = $("#screen-caption");
  if (caption?._owner && root.contains(caption._owner)) {
    caption.hidden = true;
    caption._owner = null;
  }
}

function attachScreenCaption(target, text, { tapToggle = false } = {}) {
  let caption = document.getElementById("screen-caption");
  if (!caption) {
    caption = el("div", { id: "screen-caption", class: "screen-caption", hidden: "", "aria-hidden": "true" });
    document.body.append(caption);
  }
  const show = () => {
    caption.classList.toggle("screen-caption-page", !!target.closest("#app-view") && !target.closest('[role="dialog"]'));
    caption.textContent = typeof text === "function" ? text() : text;
    caption.hidden = false;
    caption._owner = target;
  };
  const hide = () => clearScreenCaption(target);
  target.removeAttribute("title");
  target.addEventListener("pointerenter", (event) => { if (event.pointerType !== "touch") show(); });
  // Touch has no hover: its pointerleave fires before the tap click,
  // which would hide the caption and make the click toggle show it
  // again, so a second tap could never dismiss it.
  target.addEventListener("pointerleave", (event) => { if (event.pointerType !== "touch") hide(); });
  target.addEventListener("focus", () => { if (target.matches(":focus-visible")) show(); });
  target.addEventListener("blur", hide);
  if (tapToggle) {
    // Tap toggles on touch (hover covers mouse): second tap, a tap
    // elsewhere, or Escape dismisses. preventDefault stops the
    // surrounding label from focusing its field.
    target.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      if (caption._owner === target && !caption.hidden) hide();
      else show();
    });
    document.addEventListener("pointerdown", (event) => {
      if (caption._owner === target && !target.contains(event.target)) hide();
    });
    target.addEventListener("keydown", (event) => {
      if (event.key === "Escape") hide();
    });
  }
  return target;
}

// Collapsibles (details/summary, Show more/less) must not scroll the page
// or modal: the toggle stays exactly where it was, content grows below it.
// A centred modal grows in both directions when content expands, which
// reads as scrolling; compensate by the toggle's movement after layout.
document.addEventListener("click", (event) => {
  const toggle = event.target.closest("summary, .bot-more-toggle");
  if (!toggle) return;
  const scroller = toggle.closest(".modal") || document.scrollingElement;
  const top = toggle.getBoundingClientRect().top;
  requestAnimationFrame(() => {
    if (!toggle.isConnected) return;
    const delta = toggle.getBoundingClientRect().top - top;
    if (delta && scroller) scroller.scrollTop += delta;
  });
}, true);

function modal(title, bodyNodes, actions, onClose = null, modalClass = "") {
  const host = $("#modal-host");
  const previous = modalStack.at(-1);
  const restoreFocus = document.activeElement;
  const views = previous ? [] : [$("#app-view"), $("#login-view")].filter((view) => view && !view.inert);
  const close = () => modalStack.at(-1) === entry && closeActiveModal();
  const confirmActions = actions.length === 2 && actions.every(Array.isArray) && actions.some(([label]) => /^(Cancel|Close)$/i.test(label));
  // Every two-button footer (confirm dialogs, Sessions, role permissions, …)
  // stays a left-right row on mobile instead of stacking full-width buttons.
  const twoActions = actions.length === 2;
  const orderedActions = confirmActions
    ? [...actions].sort(([a], [b]) => Number(!/^(Cancel|Close)$/i.test(a)) - Number(!/^(Cancel|Close)$/i.test(b)))
    : actions;
  const m = el("div", { class: "overlay", onclick: (e) => { if (e.target === m) close(); } },
    el("div", { class: `modal${modalClass ? " " + modalClass : ""}`, role: "dialog", "aria-modal": "true", "aria-label": title, tabindex: "-1" },
      el("div", { class: "modal-heading" },
        el("h2", {}, title),
        el("button", { class: "modal-close", type: "button", "aria-label": "Close dialog", onclick: close },
          solarIcon("close-linear"))),
      ...bodyNodes,
      el("div", { class: "actions" + (twoActions ? " modal-confirm-actions" : "") },
        ...orderedActions.map((action) => {
          if (action instanceof HTMLElement) return action;
          const [label, cls, fn, icon] = action;
          const bottomAction = /^(Cancel|Discard)$/i.test(label);
          return el("button", {
            class: "btn " + cls + (bottomAction ? " modal-bottom-action" : ""),
            onclick: (event) => fn(close, event),
          }, icon ? solarIcon(icon) : null, label);
        }))));
  const entry = { overlay: m, restoreFocus, onClose, views };
  if (previous) {
    clearScreenCaption(previous.overlay);
    previous.overlay.inert = true;
    previous.overlay.firstElementChild.removeAttribute("aria-modal");
  }
  for (const view of views) view.inert = true;
  modalStack.push(entry);
  host.append(m);
  requestAnimationFrame(() => {
    if (modalStack.at(-1) !== entry) return;
    const controls = modalFocusables(m);
    (controls.find((control) => !control.matches(".modal-close")) || controls[0] || m.firstElementChild).focus();
    previous?.overlay.setAttribute("aria-hidden", "true");
  });
  return close;
}

// Admission: a start past the confirm threshold returns a structured
// 409; show the estimate and retry once with explicit confirmation.
function admissionConfirmRetry(error, retry) {
  if (error?.code !== "admission_confirm_required") return false;
  const a = error.data?.admission || {};
  const gib = (n) => (Number(n || 0) / 1073741824).toFixed(1) + " GiB";
  confirmModal("Memory admission",
    `Estimated memory for running + starting servers would reach ${a.percent ?? "?"}% of host RAM ` +
    `(${gib(a.total_bytes)} of ${gib(a.host_bytes)}; this server ${gib(a.estimate_bytes)}, ${a.source || "estimate"}). ` +
    `Warn at ${a.warn_percent ?? 85}%, confirm at ${a.confirm_percent ?? 100}%. Start anyway?`,
    "Start anyway", retry, false);
  return true;
}

// confirmPromise resolves true only on the confirm button. Cancel,
// the close button, backdrop click and Escape all resolve false via
// onClose, so an awaited confirmation can never hang a save.
function confirmPromise(title, message, confirmLabel) {
  return new Promise((resolve) => {
    let settled = false;
    const settle = (value) => { if (!settled) { settled = true; resolve(value); } };
    modal(title, [el("p", {}, message)], [
      ["Cancel", "ghost", (close) => { settle(false); close(); }],
      [confirmLabel, "primary", (close) => { settle(true); close(); }],
    ], () => settle(false));
  });
}

// A configuration save is several requests. Steps that already
// landed move into the baseline, so a retry only sends what is
// left; the restart warning for the landed steps must survive
// across attempts until a save finally succeeds (or the rest is
// discarded), or the final success would silently omit it.
function createPendingRestartWarning() {
  let pending = false;
  return {
    mark() { pending = true; },
    get pending() { return pending; },
    consume() { const was = pending; pending = false; return was; },
  };
}

// Latest-request guard: only the most recently issued request may
// apply its result, so a slow earlier response cannot overwrite a
// newer one.
function createLatestRequestGuard() {
  let seq = 0;
  return {
    next() { return ++seq; },
    isCurrent(candidate) { return candidate === seq; },
  };
}

function confirmModal(title, message, confirmLabel, onConfirm, danger = true, icon = null) {
  modal(title, [el("p", {}, message)], [
    ["Cancel", "ghost", (c) => c()],
    [confirmLabel, danger ? "danger" : "primary", async (close) => {
      close();
      try { await onConfirm(); }
      catch (error) { toast(error.message, "err"); }
    }, icon],
  ]);
}

// Unsaved-changes guard: Configuration and the file editor register a dirty
// check while they are on screen. Navigation (see navigate) and page unload
// ask before discarding. The check must return false once its controls are
// disconnected, so a stale registration can never block later navigation.
let unsavedChangesGuard = null;
function setUnsavedChangesGuard(isDirty, label) {
  unsavedChangesGuard = { isDirty, label };
  return unsavedChangesGuard;
}
function clearUnsavedChangesGuard(guard = null) {
  if (!guard || unsavedChangesGuard === guard) unsavedChangesGuard = null;
}
function unsavedChangesLabel() {
  if (!unsavedChangesGuard) return "";
  try { return unsavedChangesGuard.isDirty() ? unsavedChangesGuard.label : ""; }
  catch { return ""; }
}
function confirmDiscardUnsavedChanges(onDiscard, onCancel = null) {
  const label = unsavedChangesLabel();
  if (!label) return false;
  let settled = false;
  modal("Discard unsaved changes", [
    el("p", {}, `Discard unsaved changes to ${label}?`),
  ], [
    ["Cancel", "ghost", (close) => { settled = true; close(); onCancel?.(); }],
    ["Discard", "danger", (close) => {
      settled = true;
      close();
      clearUnsavedChangesGuard();
      onDiscard();
    }],
  ], () => { if (!settled) onCancel?.(); });
  return true;
}
window.addEventListener("beforeunload", (event) => {
  if (!unsavedChangesLabel()) return;
  event.preventDefault();
  event.returnValue = "";
});

// Operations tray: queued/running operations stay visible outside the
// Servers page (where the full operation cards live) as a compact bar that
// links back to Servers. Fed by the same operation events as the cards.
const activeOperations = new Map();
function operationStageLabel(op) {
  const labels = { queued: "Queued", receiving_upload: "Receiving files", staged: "Ready to apply" };
  const stage = String(op?.stage || "running");
  return labels[stage] || stage.replace(/[-_]/g, " ").replace(/^./, (char) => char.toUpperCase());
}
function trackActiveOperation(op) {
  if (!op?.id) return;
  if (["completed", "failed", "cancelled", "update_review"].includes(op.stage)) {
    activeOperations.delete(op.id);
  } else {
    activeOperations.set(op.id, { ...activeOperations.get(op.id), ...op });
  }
  renderGlobalOpsTray();
}
function renderGlobalOpsTray() {
  const host = $("#global-ops-host");
  if (!host) return;
  const ops = [...activeOperations.values()];
  const show = !!S.me && ops.length > 0 && S.page !== "servers";
  host.dataset.page = S.page || "";
  host.hidden = !show;
  if (!show) { host.replaceChildren(); return; }
  const first = ops[0];
  const server = first.instance_id ? S.servers.find((entry) => entry.id === first.instance_id) : null;
  const name = first.display_name || server?.display_name || first.detail?.display_name
    || String(first.kind || "Operation").replace(/[-_]/g, " ");
  const queued = ops.filter((op) => op.stage === "queued").length;
  const title = ops.length === 1
    ? `${operationStageLabel(first)}: ${name}`
    : `${ops.length} operations${queued ? ` · ${queued} queued` : ""} · ${name}`;
  host.replaceChildren(el("button", {
    class: "global-ops-button", type: "button",
    "aria-label": `View operations on Servers. ${title}`,
    onclick: () => navigate("servers"),
  },
    el("span", { class: "operation-spinner", "aria-hidden": "true" }),
    el("span", { class: "global-ops-copy" },
      el("strong", {}, title),
      el("small", {}, "View on Servers")),
    solarIcon("alt-arrow-right-linear")));
}




const THEME_KEY = "bonghos.theme";
const CORNERS_KEY = "bonghos.corners";
// v2: Huge was removed and the old Compact became Comfortable, so
// the old key is ignored. With no saved choice, mobile widths start
// on Compact and PC widths on Comfortable; a saved choice always wins.
const UI_SIZE_PREF = "bonghos.ui-size.v2";

function cornersChoice() {
  return localStorage.getItem(CORNERS_KEY) === "pointy" ? "pointy" : "rounded";
}

function applyCorners(choice = cornersChoice()) {
  document.documentElement.dataset.corners = choice;
}

function setCorners(choice) {
  localStorage.setItem(CORNERS_KEY, choice);
  applyCorners(choice);
  document.querySelectorAll("[data-corners-choice]").forEach((button) => {
    const selected = button.dataset.cornersChoice === choice;
    button.classList.toggle("active", selected);
    button.setAttribute("aria-pressed", String(selected));
  });
}
function uiSizeChoice() {
  const saved = localStorage.getItem(UI_SIZE_PREF);
  if (saved === "compact" || saved === "comfortable") return saved;
  return window.matchMedia("(max-width: 980px)").matches ? "compact" : "comfortable";
}

function applyUiSize(choice = uiSizeChoice()) {
  document.documentElement.dataset.uiSize = choice;
}

function setUiSize(choice) {
  localStorage.setItem(UI_SIZE_PREF, choice);
  applyUiSize(choice);
  document.querySelectorAll("[data-ui-size-choice]").forEach((button) => {
    const selected = button.dataset.uiSizeChoice === choice;
    button.classList.toggle("active", selected);
    button.setAttribute("aria-pressed", String(selected));
  });
}
const themeQuery = window.matchMedia("(prefers-color-scheme: dark)");

function themeChoice() {
  return localStorage.getItem(THEME_KEY) || "dark";
}

function applyTheme(choice = themeChoice()) {
  const dark = choice === "dark" || (choice === "system" && themeQuery.matches);
  document.documentElement.dataset.theme = choice;
  document.documentElement.dataset.resolvedTheme = dark ? "dark" : "light";
  syncThemeToggles(dark);
}

function syncThemeToggles(dark = document.documentElement.dataset.resolvedTheme === "dark") {
  document.querySelectorAll("[data-theme-toggle]").forEach((button) => {
    const label = dark ? "Switch to light mode" : "Switch to dark mode";
    button.setAttribute("aria-label", label);
    button.setAttribute("title", label);
    button.removeAttribute("aria-pressed");
  });
}

function initializeThemeToggles() {
  document.querySelectorAll("[data-theme-toggle]").forEach((button) => {
    button.append(
      el("span", { class: "theme-toggle-icon theme-toggle-sun", "aria-hidden": "true" }, solarIcon("sun-2-linear")),
      el("span", { class: "theme-toggle-icon theme-toggle-moon", "aria-hidden": "true" }, solarIcon("moon-linear")),
    );
    button.addEventListener("click", () => {
      const dark = document.documentElement.dataset.resolvedTheme === "dark";
      setTheme(dark ? "light" : "dark");
    });
  });
  syncThemeToggles();
}

function setTheme(choice) {
  localStorage.setItem(THEME_KEY, choice);
  applyTheme(choice);
  document.querySelectorAll("[data-theme-choice]").forEach((button) => {
    const selected = button.dataset.themeChoice === choice;
    button.classList.toggle("active", selected);
    button.setAttribute("aria-pressed", String(selected));
  });
}

themeQuery.addEventListener("change", () => { if (themeChoice() === "system") applyTheme("system"); });
applyTheme();
applyCorners();
applyUiSize();
initializeThemeToggles();




const DEMO_PARAMS = new URLSearchParams(location.search);
// Screenshot mode reuses the demo data with realistic names and no demo
// chrome, so documentation captures look like a real deployment.
const SCREENSHOT_MODE = DEMO_PARAMS.has("screenshot");
const DEMO_MODE = DEMO_PARAMS.has("demo") || SCREENSHOT_MODE;
const DEMO_VIEW = (DEMO_PARAMS.get("demo") || DEMO_PARAMS.get("screenshot") || "app").toLowerCase();
const DEMO_DEBUG_BOTS = DEMO_MODE && DEMO_PARAMS.has("debug-bots");
const DEMO_ROLES = ["owner", "admin", "member", "viewer"];
const requestedDemoRole = (DEMO_PARAMS.get("demo-role") || "owner").toLowerCase();
const DEMO_INITIAL_ROLE = DEMO_ROLES.includes(requestedDemoRole) ? requestedDemoRole : "owner";
const DEMO_VIEW_ASSIGNABLE_ROLES = ["admin", "member", "viewer"];
const DEMO_ACTION_ASSIGNABLE_ROLES = ["admin", "member"];
const DEMO_PERMISSION_CATALOG = [
  ["server.view", "Servers", "View server", "See Overview, Servers, and live status.", [], DEMO_VIEW_ASSIGNABLE_ROLES],
  ["server.start", "Servers", "Start server", "Start the selected game server.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.stop", "Servers", "Stop server", "Request a clean server shutdown.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.restart", "Servers", "Restart server", "Stop and start the active server.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.force_stop", "Servers", "Force stop server", "Immediately terminate a stuck server process.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.icon.manage", "Servers", "Manage server icons", "Upload or remove project icons.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.import.manage", "Servers", "Manage projects", "Install software that runs as the service account, or duplicate, reset and delete projects.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.console.view", "Console", "View console", "Read server console output.", ["server.view"], DEMO_VIEW_ASSIGNABLE_ROLES],
  ["server.console.use", "Console", "Use console", "Send unrestricted game commands, including commands added by plugins. Grant only to trusted operators.", ["server.console.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.players.view", "Players", "View players", "See online and known players.", ["server.view"], DEMO_VIEW_ASSIGNABLE_ROLES],
  ["server.players.manage", "Players", "Manage players", "Kick, ban, whitelist, or grant operator access to players.", ["server.players.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.files.manage", "Files", "Manage files", "Change project files, including software that runs as the service account.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.configuration.manage", "Configuration", "Manage configuration", "Change server properties and select which project startup script runs.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.backups.view", "Backups", "View backups", "See backups and their storage location.", ["server.view"], DEMO_VIEW_ASSIGNABLE_ROLES],
  ["server.backups.create", "Backups", "Manage backups", "Create, verify, protect, and delete backups.", ["server.backups.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.backups.restore", "Backups", "Restore backups", "Replace project data and executable software from a backup.", ["server.backups.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.schedules.manage", "Schedules", "Manage schedules", "Create and run lifecycle, console, and backup automation.", ["server.view", "Servers", "server.stop", "server.restart", "server.console.use", "server.backups.create"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["server.performance.view", "Performance", "View performance", "Open machine and Java performance telemetry.", ["server.view"], DEMO_VIEW_ASSIGNABLE_ROLES],
  ["server.performance.test", "Performance", "Test internet speed", "Run a manual bandwidth test that can temporarily affect connected players.", ["server.performance.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["activity.view", "Activity", "View activity", "Review account and server administration history.", [], DEMO_VIEW_ASSIGNABLE_ROLES],
  ["users.manage", "Users", "Manage users", "Invite users and manage lower-role accounts and sessions.", [], ["admin", "member"]],
  ["roles.manage", "Users", "Manage role permissions", "Configure permissions for lower roles.", [], ["admin"]],
  ["playit.manage", "Settings", "Manage Playit.gg", "Manage public game server tunnels and the Playit agent.", ["server.view"], ["admin"]],
  ["bots.manage", "Settings", "Manage notification bots", "Configure Discord and Telegram bots.", ["server.view"], DEMO_ACTION_ASSIGNABLE_ROLES],
  ["security.manage", "Settings", "Manage security", "Manage host-wide login protection.", [], []],
  ["host.manage", "Settings", "Manage host", "Update and control the Bonghos panel service.", ["host.view"], []],
  ["host.view", "Settings", "View host", "See Bonghos installation, listener, and service details.", [], DEMO_VIEW_ASSIGNABLE_ROLES],
].map(([id, group, label, description, requires, assignable_roles]) => ({ id, group, label, description, requires, assignable_roles }));
const DEMO_PERMS = DEMO_PERMISSION_CATALOG.map(({ id }) => id);
const DEMO_ROLE_DEFAULTS = {
  owner: [...DEMO_PERMS],
  // Mirror the shipped backend defaults in internal/authorization.
  admin: ["server.view", "server.performance.view", "server.performance.test",
    "server.start", "server.stop", "server.restart", "server.force_stop",
    "server.console.view", "server.players.view", "server.players.manage",
    "server.icon.manage", "server.backups.view", "server.backups.create",
    "activity.view", "users.manage", "bots.manage", "host.view"],
  member: ["server.view", "server.start", "server.stop", "server.restart", "server.players.view"],
  viewer: ["server.view", "server.players.view", "server.console.view"],
};
const DEMO_ROLE_PERMISSIONS = Object.fromEntries(
  Object.entries(DEMO_ROLE_DEFAULTS).map(([role, permissions]) => [role, [...permissions]]));
const DEMO_ME = {
  id: 1,
  username: "demo-user",
  role: DEMO_INITIAL_ROLE,
  permissions: [...DEMO_ROLE_PERMISSIONS[DEMO_INITIAL_ROLE]],
};
const DEMO_ROLE_REVISIONS = { owner: 0, admin: 0, member: 0, viewer: 0 };
const DEMO_ROLE_CUSTOMIZED = { owner: false, admin: false, member: false, viewer: false };
const demoUserSnapshot = () => ({ ...DEMO_ME, permissions: [...DEMO_ME.permissions] });
const DEMO_DIRECTORIES = [{ id: 1, path: "/mnt/hdd/servers", linked: true }];
const DEMO_SERVERS = [
  { id: 1, slug: "bio1", display_name: "Bio1 Survival - Long Local Demo Server Name", provider: "curseforge", modloader: "neoforge", modloader_version: "21.1.228", minecraft_version: "1.21.1", source_type: "direct-url", server_directory: "servers/minecraft-java/modded/bio1", external_directory: false, startup_script: "run.sh", restart_policy: "on-failure", autostart_enabled: true, created_at: new Date(Date.now() - 30 * 86400000).toISOString(), updated_at: new Date(Date.now() - 2 * 3600000).toISOString(), demo_icon: "demo-server-bio1.png" },
  { id: 2, slug: "creative-lab", display_name: "Creative Lab", provider: "modrinth", modloader: "fabric", modloader_version: "0.16.10", minecraft_version: "1.21.1", source_type: "archive-upload", server_directory: "servers/minecraft-java/modded/creative-lab", external_directory: false, created_at: new Date(Date.now() - 12 * 86400000).toISOString(), updated_at: new Date(Date.now() - 86400000).toISOString(), demo_icon: "demo-server-creative-lab.png" },
  { id: 3, slug: "vanilla-survival", display_name: "Vanilla Survival", server_type: "minecraft-java-vanilla", minecraft_version: "1.21.8", server_directory: "servers/minecraft-java/vanilla/vanilla-survival", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 3 * 86400000).toISOString() },
  { id: 9, slug: "paper-plugins", display_name: "Paper Plugins", server_type: "minecraft-java-paper", modloader: "paper", modloader_version: "60", minecraft_version: "1.21.8", server_directory: "servers/minecraft-java/paper/paper-plugins", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 2 * 86400000).toISOString() },
  { id: 4, slug: "bedrock-friends", display_name: "Bedrock Friends", server_type: "minecraft-bedrock-vanilla", minecraft_version: "1.26.66.1", server_directory: "servers/minecraft-bedrock-vanilla/bedrock-friends", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 5 * 86400000).toISOString() },
  { id: 5, slug: "hytale-adventure", display_name: "Hytale Adventure", server_type: "hytale", server_directory: "servers/hytale/hytale-adventure", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 6 * 86400000).toISOString() },
  { id: 6, slug: "terraria-world", display_name: "Terraria World", game_version: "1.4.6.2", server_type: "terraria-vanilla", server_directory: "servers/terraria/vanilla/terraria-world", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 7 * 86400000).toISOString() },
  { id: 7, slug: "example-server", display_name: "Example Server", server_type: "demo-placeholder", server_directory: "servers/demo-placeholder/example-server", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 8 * 86400000).toISOString() },
  { id: 8, slug: "linked-survival", display_name: "Linked Survival", server_type: "minecraft-java-modded", modloader: "neoforge", minecraft_version: "1.21.1", external_directory: true, server_directory_id: 1, demo_folder: "linked-survival", server_directory: "/mnt/hdd/servers/linked-survival", demo_icon: "server-placeholder.png", updated_at: new Date(Date.now() - 4 * 86400000).toISOString() },
];
if (SCREENSHOT_MODE) {
  DEMO_ME.username = "klaude";
  const renames = {
    1: ["Bio Survival", "bio-survival", "servers/minecraft-java/modded/bio-survival"],
    2: ["ATM10 Skyblock", "atm10-skyblock", "servers/minecraft-java/modded/atm10-skyblock"],
    3: ["Vanilla SMP", "vanilla-smp", "servers/minecraft-java/vanilla/vanilla-smp"],
    4: ["Bedrock SMP", "bedrock-smp", "servers/minecraft-bedrock-vanilla/bedrock-smp"],
    6: ["Terraria Journey", "terraria-journey", "servers/terraria/vanilla/terraria-journey"],
    8: ["ATM10 SMP", "atm10-smp", "/mnt/hdd/servers/atm10-smp"],
  };
  for (let i = DEMO_SERVERS.length - 1; i >= 0; i--) {
    const server = DEMO_SERVERS[i];
    if (server.server_type === "demo-placeholder") { DEMO_SERVERS.splice(i, 1); continue; }
    const rename = renames[server.id];
    if (rename) [server.display_name, server.slug, server.server_directory] = rename;
    if (server.demo_folder) server.demo_folder = server.slug;
  }
}
const demoServerState = { 1: "running", 2: "running" };
let demoHytaleUpdate = { stage: "available", version: "0.8.1" };
const demoMoves = new Map();
const demoUpdateReviews = new Map();
const demoUpdateBackups = new Map();

function demoMoveOperations(serverID, activeOnly) {
  return [...demoMoves.values()].filter((op) => (!serverID || op.instance_id === serverID) &&
    (!activeOnly || op.stage !== "completed")).map((op) => ({ ...op }));
}
let demoOverviewServerId = 1;
const demoFilesByServer = new Map();
const demoBedrockProperties = {
  "server-name": "Bedrock SMP", "level-name": "Bedrock level", "level-seed": "",
  gamemode: "survival", "force-gamemode": "false", difficulty: "normal", "allow-cheats": "false",
  "max-players": "10", "allow-list": "true", "online-mode": "true",
  "default-player-permission-level": "member", "server-port": "19132", "server-portv6": "19133",
  "enable-lan-visibility": "false", "view-distance": "32", "tick-distance": "4",
  "player-idle-timeout": "30", "max-threads": "8", "texturepack-required": "false",
  "compression-threshold": "1", "compression-algorithm": "zlib",
  "server-authoritative-movement": "server-auth-with-rewind",
  "disable-persona": "false", "emit-server-telemetry": "false",
};
const demoBedrockSettings = new Map();
const demoBedrockPacks = {
  level_name: "Bedrock level", world_exists: true, system_count: 57, warnings: [],
  packs: [
    { kind: "behavior", name: "Cool Behaviour", description: "Does things", uuid: "bbbbbbbb-0000-0000-0000-000000000001", version: "1.2.3", path: "behavior_packs/cool_behaviour", source: "server", active: true, active_order: 1 },
    { kind: "resource", name: "Cool Textures", uuid: "cccccccc-0000-0000-0000-000000000001", version: "1.0.0", path: "resource_packs/cool_textures", source: "server", active: false },
    { kind: "resource", name: "Dev Textures", uuid: "dddddddd-0000-0000-0000-000000000001", version: "2.0.0", path: "development_resource_packs/dev_textures", source: "development", active: false },
  ],
};
const demoBedrockScalePresets = [
  { id: "small", label: "Small group", description: "Up to 10 players on a modest host. Shortest view distance, cheapest compression.",
    properties: { "view-distance": "10", "tick-distance": "4", "max-players": "10", "compression-threshold": "256", "compression-algorithm": "snappy" } },
  { id: "friends", label: "Friends", description: "Up to 20 players. Balanced view distance for a typical home server.",
    properties: { "view-distance": "12", "tick-distance": "4", "max-players": "20", "compression-threshold": "128", "compression-algorithm": "zlib" } },
  { id: "large", label: "Large group", description: "Up to 50 players on a strong host. Wider view and simulation radius; watch CPU.",
    properties: { "view-distance": "16", "tick-distance": "6", "max-players": "50", "compression-threshold": "1", "compression-algorithm": "zlib" } },
];
const demoHytaleFileContents = new Map();
const demoTerrariaSettings = new Map();

function demoEditorFields(bedrock) {
  const bool = (key, extra = {}) => ({ key, label: key, kind: "bool",
    options: [{ value: "true", label: "True" }, { value: "false", label: "False" }],
    capability: { state: "supported" }, ...extra });
  const text = (key, extra = {}) => ({ key, label: key, kind: "text",
    capability: { state: "supported" }, ...extra });
  const int = (key, min, max, extra = {}) => ({ key, label: key, kind: "int", min, max,
    capability: { state: "supported" }, ...extra });
  const en = (key, values, extra = {}) => ({ key, label: key, kind: "enum",
    options: values.map((v) => ({ value: v, label: v })),
    capability: { state: "supported" }, ...extra });
  if (bedrock) return [
    text("server-name"), text("level-name", { owner_only: true, locked_after_world: true }),
    text("level-seed", { locked_after_world: true }),
    en("gamemode", ["survival", "creative", "adventure"]), bool("force-gamemode"),
    en("difficulty", ["peaceful", "easy", "normal", "hard"]), bool("allow-cheats"),
    int("max-players", 1, 10000), bool("allow-list"), bool("online-mode", { owner_only: true }),
    en("default-player-permission-level", ["visitor", "member", "operator"], { owner_only: true }),
    int("server-port", 1, 65535), int("server-portv6", 1, 65535),
    bool("enable-lan-visibility", { owner_only: true }),
    { key: "transport", label: "transport", kind: "enum", owner_only: true,
      options: [{ value: "", label: "Unknown (not set, preserved)" },
        { value: "nethernet", label: "nethernet" }, { value: "raknet", label: "raknet" }],
      capability: { state: "unknown", note: "Transport is not set, so the server default applies." } },
    text("server-udp-ports", { owner_only: true }), text("server-public-ip", { owner_only: true }),
    int("view-distance", 5, 96), int("tick-distance", 4, 12),
    int("player-idle-timeout", 0, 2147483647), int("max-threads", 0, 1024),
    bool("texturepack-required"), int("compression-threshold", 0, 65535),
    en("compression-algorithm", ["zlib", "snappy"]),
    en("server-authoritative-movement", ["server-auth", "client-auth", "server-auth-with-rewind"]),
    bool("disable-persona"), bool("emit-server-telemetry"),
  ];
  return [
    text("motd"), text("level-name", { owner_only: true, locked_after_world: true }),
    text("level-seed", { locked_after_world: true }),
    en("level-type", ["minecraft:normal", "minecraft:flat", "minecraft:large_biomes", "minecraft:amplified"], { locked_after_world: true }),
    text("generator-settings", { locked_after_world: true }),
    bool("hardcore", { locked_after_world: true }), bool("generate-structures", { locked_after_world: true }),
    en("gamemode", ["survival", "creative", "adventure", "spectator"]), bool("force-gamemode"),
    en("difficulty", ["peaceful", "easy", "normal", "hard"]), bool("pvp"),
    bool("white-list"), bool("enforce-whitelist"), bool("online-mode", { owner_only: true }),
    int("server-port", 1, 65535), int("max-players", 0, 10000),
    int("view-distance", 3, 32), int("simulation-distance", 3, 32),
    int("spawn-protection", 0, 1000000), int("max-world-size", 1, 29999984),
    int("op-permission-level", 1, 4, { owner_only: true }),
    bool("allow-flight"), bool("allow-nether"), bool("spawn-monsters"),
    bool("enable-command-block"), bool("hide-online-players"),
  ];
}

function demoBedrockConfig(serverId) {
  if (!demoBedrockSettings.has(serverId)) demoBedrockSettings.set(serverId, { ...demoBedrockProperties });
  return demoBedrockSettings.get(serverId);
}

function demoTerrariaConfig(serverId) {
  if (!demoTerrariaSettings.has(serverId)) {
    demoTerrariaSettings.set(serverId, {
      world: "Worlds/world.wld", worldname: "Terraria Journey", autocreate: "1", motd: "Terraria Journey",
      port: "7777", maxplayers: "8", banlist: "banlist.txt",
    });
  }
  return demoTerrariaSettings.get(serverId);
}

function demoProjectFiles(serverId) {
  if (!demoFilesByServer.has(serverId)) {
    const gameType = serverGameType(DEMO_SERVERS.find((server) => server.id === serverId) || {});
    const bedrock = gameType === "minecraft-bedrock-vanilla";
    const entries = bedrock ? [
      ["behavior_packs", true, 0, 3600],
      ["resource_packs", true, 0, 3600],
      ["worlds", true, 0, 3600],
      ["config", true, 0, 3600],
      ["server.properties", false, 512, 7200],
      ["allowlist.json", false, 3, 7200],
      ["permissions.json", false, 3, 7200],
    ] : gameType === "hytale" ? [
      ["Server", true, 0, 3600],
      ["Server/mods", true, 0, 3600],
      ["Server/universe", true, 0, 3600],
      ["Server/config.json", false, 128, 7200],
      ["hytale-network.properties", false, 30, 7200],
    ] : gameType === "terraria-vanilla" ? [
      ["Worlds", true, 0, 3600],
      ["Worlds/world.wld", false, 3000000, 7200],
      ["Worlds/world.wld.bak", false, 2900000, 10800],
      ["serverconfig.txt", false, 151, 7200],
      ["banlist.txt", false, 0, 7200],
      ["TerrariaServer.bin.x86_64", false, 82000, 7200],
      ["changelog.txt", false, 12800, 7200],
    ] : [
      ["world", true, 0, 3600],
      ["mods", true, 0, 4200],
      ["server-icon.png", false, 12175, 4800],
      ["server.properties", false, 914, 7200],
      ["user_jvm_args.txt", false, 72, 5400],
      ["eula.txt", false, 9, 8200],
      ["ops.json", false, 328, 9200],
      ["whitelist.json", false, 2, 9200],
      ["forge-1.20.1-47.3.0.jar", false, 8427356, 10200],
      ["run.sh", false, 124, 11200],
    ];
    const files = entries.map(([path, is_dir, size, age]) => ({ path, is_dir, size, mod_time: new Date(Date.now() - age * 1000).toISOString() }));
    demoFilesByServer.set(serverId, files);
  }
  return demoFilesByServer.get(serverId);
}

function demoArchivePreview(server, kind, root = server.server_directory, directWorld = false) {
  const game = serverGameType(server);
  const entries = demoProjectFiles(server.id);
  const terraria = game === "terraria-vanilla";
  const world = terraria ? demoTerrariaConfig(server.id).world : game === "hytale" ? "Server/universe" : game === "minecraft-bedrock-vanilla" ? "worlds" : "world";
  const configs = game === "hytale"
    ? ["Server/config.json", "Server/mods", "hytale-network.properties"]
    : terraria ? ["serverconfig.txt", demoTerrariaConfig(server.id).banlist, "server-icon.png"]
    : ["server.properties", "ops.json", "whitelist.json", "allowlist.json", "permissions.json", "user_jvm_args.txt", "config", "eula.txt", "run.sh"];
  const paths = kind === "world"
    ? [world, ...(!directWorld && terraria ? entries.filter(({ path }) => path.startsWith(world + ".bak")).map(({ path }) => path) : []),
      ...(!directWorld && game.startsWith("minecraft-java-") ? ["server.properties", "ops.json", "whitelist.json"] : [])]
    : configs;
  return { root, entries: entries.filter((entry) => kind === "full" ? !entry.path.includes("/") : paths.includes(entry.path)) };
}

const DEMO_RECENT_SERVERS = [
  { id: "recent-1", display_name: "Weekend Adventure", demo_icon: "server-placeholder.png", last_online: "2 hours ago" },
  { id: "recent-2", display_name: "Skyblock World", demo_icon: "demo-server-bio1.png", last_online: "Yesterday" },
];
function demoRouteServerOptions() {
  return DEMO_SERVERS.filter((server) => server.server_type !== "demo-placeholder" &&
    (!server.server_directory_id || DEMO_DIRECTORIES.some((directory) => directory.id === server.server_directory_id && directory.linked)))
    .map((server) => ({
      id: server.id, name: server.display_name, server_type: server.server_type, demo_icon: server.demo_icon,
      created_at: server.created_at || "2026-11-28T03:12:00Z",
      events: !server.server_type || ["hytale", "terraria-vanilla"].includes(server.server_type) || server.server_type.startsWith("minecraft-java")
        ? ["server_started", "server_stopped", "player_joined", "player_left"] : ["server_started", "server_stopped"],
    }));
}

const demoDiscordGuild = "223456789012345678";
const demoDiscordChannels = ["survival", "bedrock", "hytale", "terraria", "operations"].map((name, index) => ({
  id: `12345678901234568${index}`, name, type: "channel", guild_id: demoDiscordGuild, guild_name: "Bonghos Community",
  added_at: "2026-12-01T07:28:00Z", connected: true,
}));
const demoTelegramChat = "-1001234567890";
const demoBuildChat = "-1005555555555";
const demoPlayersChat = "-1009876543210";
const demoCreativeGuild = "223456789012345679";
const demoEventsGuild = "223456789012345680";
const DEMO_BOTS = [
  {
    id: 1, name: "Server alerts", provider: "telegram", destination_id: demoTelegramChat,
    destinations: [
      { id: demoTelegramChat, name: "Server staff", type: "supergroup", connected: true,
        thread_id: 23, thread_name: "Server alerts", added_at: "2026-12-01T07:28:00Z" },
      { id: demoTelegramChat, name: "Server staff", type: "supergroup", connected: true,
        thread_id: 91, thread_name: "Admin chat", added_at: "2026-12-01T08:00:00Z" },
      { id: demoBuildChat, name: "Build Team", type: "supergroup", connected: true,
        thread_id: 31, thread_name: "Build alerts", added_at: "2026-12-02T04:10:00Z" },
      { id: demoPlayersChat, name: "Weekend Players", type: "group", connected: true,
        added_at: "2026-12-02T08:15:00Z" },
    ],
    discovered_destinations: [
      { id: demoTelegramChat, name: "Server staff", type: "supergroup",
        photo_url: "/demo-server-bio1.png", joined_at: "2026-11-28T03:12:00Z" },
      { id: demoBuildChat, name: "Build Team", type: "supergroup",
        photo_url: "/demo-server-creative-lab.png", joined_at: "2026-11-30T05:20:00Z" },
      { id: demoPlayersChat, name: "Weekend Players", type: "group", joined_at: "2026-12-01T10:00:00Z" },
    ],
    routes: [
      { id: 1, destination_id: demoTelegramChat, thread_id: 23, server_id: 1, enabled: true,
        notify_server_started: true, notify_server_stopped: true, notify_player_joined: true, notify_player_left: false },
      { id: 2, destination_id: demoTelegramChat, thread_id: 91, server_id: 0, enabled: true,
        notify_server_started: true, notify_server_stopped: true, notify_player_joined: false, notify_player_left: false },
      { id: 9, destination_id: demoBuildChat, thread_id: 31, server_id: 2, enabled: true,
        notify_server_started: false, notify_server_stopped: false, notify_player_joined: true, notify_player_left: true },
      { id: 10, destination_id: demoPlayersChat, thread_id: 0, server_id: 4, enabled: true,
        notify_server_started: true, notify_server_stopped: true, notify_player_joined: false, notify_player_left: false },
    ],
    enabled: true, notify_server_started: true, notify_server_stopped: true,
    notify_player_joined: true, notify_player_left: true, token_configured: true,
  },
  {
    id: 2, name: "Staff channel", provider: "discord", dns_server: "", destination_id: demoDiscordChannels[0].id,
    destinations: [
      ...demoDiscordChannels,
      { id: "123456789012345685", name: "build-alerts", type: "channel", guild_id: demoCreativeGuild,
        guild_name: "Creative Workshop", added_at: "2026-12-02T04:40:00Z", connected: true },
      { id: "123456789012345686", name: "announcements", type: "channel", guild_id: demoEventsGuild,
        guild_name: "Adventure Club", added_at: "2026-12-02T08:30:00Z", connected: true },
    ],
    discovered_destinations: [
      { id: demoDiscordGuild, name: "Bonghos Community", type: "guild", guild_id: demoDiscordGuild,
        guild_name: "Bonghos Community", photo_url: "/demo-server-bio1.png", joined_at: "2026-11-28T03:12:00Z" },
      { id: demoCreativeGuild, name: "Creative Workshop", type: "guild", guild_id: demoCreativeGuild,
        guild_name: "Creative Workshop", photo_url: "/demo-server-creative-lab.png", joined_at: "2026-11-30T06:30:00Z" },
      { id: demoEventsGuild, name: "Adventure Club", type: "guild", guild_id: demoEventsGuild,
        guild_name: "Adventure Club", joined_at: "2026-12-01T08:10:00Z" },
    ],
    routes: [
      ...[1, 4, 5, 6, 1, 6].map((serverID, index) => ({
        id: index + 3, destination_id: demoDiscordChannels[Math.min(index, 4)].id, thread_id: 0, server_id: serverID,
        enabled: true, notify_server_started: index !== 5, notify_server_stopped: index !== 4,
        notify_player_joined: index === 0, notify_player_left: false,
      })),
      { id: 11, destination_id: "123456789012345685", thread_id: 0, server_id: 2, enabled: true,
        notify_server_started: true, notify_server_stopped: false, notify_player_joined: true, notify_player_left: false },
      { id: 12, destination_id: "123456789012345686", thread_id: 0, server_id: 5, enabled: true,
        notify_server_started: true, notify_server_stopped: true, notify_player_joined: false, notify_player_left: false },
    ],
    enabled: true, notify_server_started: true, notify_server_stopped: true,
    notify_player_joined: false, notify_player_left: false, token_configured: true,
  },
];

function demoBotRoute(method, botID, routeID, test, payload) {
  const bot = DEMO_BOTS.find((entry) => entry.id === botID);
  if (!bot) throw new Error("Notification bot not found");
  const routes = bot.routes;
  const route = routes.find((entry) => entry.id === routeID);
  if (routeID && !route) throw new Error("Notification route not found");
  if (test) {
    const destination = bot.destinations.find((entry) => entry.id === route.destination_id && (entry.thread_id || 0) === route.thread_id);
    if (!bot.enabled || !route.enabled || !route.server_id || !destination?.connected) throw new Error("Route is unavailable");
    return { ok: true };
  }
  if (method === "DELETE") {
    bot.routes = routes.filter((entry) => entry.id !== routeID);
    return { ok: true };
  }
  const serverID = payload.server_id ?? route?.server_id;
  const server = demoRouteServerOptions().find((entry) => entry.id === serverID);
  if (payload.server_id !== undefined && !server) throw new Error("Choose an available game server");
  const destinationID = route?.destination_id ?? payload.destination_id;
  const threadID = route?.thread_id ?? payload.thread_id;
  if (routes.some((entry) => entry.id !== routeID && entry.destination_id === destinationID &&
    entry.thread_id === threadID && entry.server_id === serverID)) throw new Error("This game server already has a route");
  if (method === "PATCH") {
    for (const [field, value] of Object.entries(payload)) {
      if (field.startsWith("notify_") && value && !server?.events.includes(field.slice("notify_".length))) {
        throw new Error("This game doesn’t report this event yet");
      }
    }
    Object.assign(route, payload);
    return { ...route };
  }
  if (!bot.destinations.some((entry) => entry.id === destinationID &&
    (entry.thread_id || 0) === threadID && entry.connected)) throw new Error("Notification destination is disconnected");
  const created = { id: ++demoBotRouteID, destination_id: destinationID, thread_id: threadID, server_id: serverID, enabled: true };
  for (const [field] of BOT_EVENT_FIELDS) created[field] = !!bot[field] && server.events.includes(field.slice("notify_".length));
  routes.push(created);
  return { ...created };
}

let demoBotRouteID = Math.max(...DEMO_BOTS.flatMap((bot) => bot.routes.map((route) => route.id)));
const DEMO_PLAYIT = {
  can_manage_tunnels: true,
  enabled: false, account_mode: "guest", management_mode: "none",
  secret_configured: false, agent_id: "", agent_name: "", guest_saved: false,
  claim_pending: false, claim_account_mode: "",
  detections: [],
  daemon_available: true, notice: "",
};
const demoPlayitManaged = { guest: new Map(), account: new Map() };
const demoPlayitPortTargets = { guest: new Map(), account: new Map() };
const demoPlayitNamed = { guest: new Map(), account: new Map() };
let demoPlayitNamedID = 0;
const demoPlayitExternal = new Map();
const demoPlayitAccountTunnels = new Map([["demo-community-tunnel", {
  id: "demo-community-tunnel", name: "Community tunnel", public_address: "community.example.test:25565",
  status: "configured", assignable: true,
}]]);
function demoPlayitConfig() {
  const mode = DEMO_PLAYIT.account_mode;
  const connections = [
    ...new Map([...demoPlayitManaged[mode], ...demoPlayitExternal]).values(),
    ...demoPlayitPortTargets[mode].values(),
  ];
  const assigned = new Set(connections.map((route) => route.tunnel_id));
  return {
    ...DEMO_PLAYIT,
    agent_online: DEMO_PLAYIT.enabled && DEMO_PLAYIT.secret_configured,
    servers: DEMO_SERVERS.map((server) => ({
      id: server.id, name: server.display_name, server_type: serverGameType(server),
      local_address: serverGameType(server) === "terraria-vanilla" ? "127.0.0.1:7777" : serverGameType(server) === "hytale" ? "127.0.0.1:5520" : serverGameType(server) === "minecraft-bedrock-vanilla" ? "127.0.0.1:19132" : serverGameType(server).startsWith("minecraft-java-") ? `127.0.0.1:${25564 + server.id}` : "",
    })),
    connections,
    named_tunnels: [...demoPlayitNamed[DEMO_PLAYIT.account_mode].values()],
    tunnels: DEMO_PLAYIT.secret_configured && DEMO_PLAYIT.account_mode === "account"
      ? [...demoPlayitAccountTunnels.values()].filter((tunnel) => !assigned.has(tunnel.id)) : [],
  };
}
const DEMO_TELEGRAM_GROUPS = [
  { id: "-1001234567890", name: "Server staff", type: "supergroup", photo_url: "/demo-server-bio1.png", forum: true, topics: [{ id: 23, name: "Server alerts" }, { id: 91, name: "Admin chat" }] },
  { id: "-1009876543210", name: "Players", type: "supergroup", photo_url: "/demo-server-creative-lab.png" },
  { id: "-1005555555555", name: "Build testing", type: "group" },
];
const DEMO_PASSKEYS = [
  { id: 1, name: "Laptop passkey", rp_id: location.hostname, created_at: new Date(Date.now() - 12 * 86400000).toISOString(), last_used_at: new Date(Date.now() - 18 * 60000).toISOString(), backup_eligible: true, backed_up: true },
  { id: 2, name: "YubiKey 5", rp_id: location.hostname, created_at: new Date(Date.now() - 36 * 86400000).toISOString(), backup_eligible: false, backed_up: false },
];
let DEMO_RECOVERY_CODES = Array.from({ length: 8 }, (_, index) => ({
  id: index + 1,
  created_at: new Date(Date.now() - 30 * 86400000).toISOString(),
  used_at: index === 1 ? new Date(Date.now() - 8 * 86400000).toISOString() : null,
}));
const DEMO_CONSOLE = [
  "[19:27:36] [Server thread/INFO]: Starting minecraft server version 1.20.1",
  "[19:27:43] [Server thread/INFO]: Loading Forge mods from /home/klaude/bonghos/servers/minecraft-java/modded/bio-survival/mods",
  "[19:28:12] [Server thread/WARN]: Can't keep up! Is the server overloaded? Running 2475ms behind",
  "[19:28:40] [Server thread/INFO]: Steve joined the game",
  "[19:28:50] [Server thread/INFO]: [Server] Welcome to the server!",
  "[19:29:04] [Server thread/ERROR]: Datapack warning: recipe book entry skipped",
];
const DEMO_INVITE_TOKEN = "demo-invite";
const DEMO_INVITE_SECRET = "JBSWY3DPEHPK3PXP";
const DEMO_INVITE_QR = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120" role="img" aria-label="Demo authenticator QR code"><rect width="120" height="120" fill="#fff"/><path fill="#000" d="M8 8h32v32H8zm8 8v16h16V16zm64-8h32v32H80zm8 8v16h16V16zM8 80h32v32H8zm8 8v16h16V88zm40-72h8v8h-8zm8 8h8v16h-8zM48 40h16v8H48zm24 0h8v16h-8zM48 56h8v16h-8zm16 0h16v8H64zm24-8h16v8H88zM48 80h8v24h-8zm16-8h8v16h-8zm8 16h16v8H72zm24-24h8v16h-8zm-8 16h8v24h-8zm16 8h8v24h-8z"/></svg>';
const DEMO_METRICS = Array.from({ length: 60 }, (_, i) => ({
  collected_at: new Date(Date.now() - (59 - i) * 60000).toISOString(),
  cpu_percent: 18 + Math.sin(i / 6) * 11 + (i % 13),
  host_cpu_percent: 34 + Math.sin(i / 5) * 18 + (i % 7),
  cpu_temp_celsius: 54 + Math.sin(i / 8) * 7,
  cpu_cores: Array.from({ length: 8 }, (_, core) => ({
    index: core,
    usage_percent: Math.max(2, Math.min(100, 28 + Math.sin((i + core) / 4) * 24 + core * 3)),
    temp_celsius: 50 + Math.sin((i + core) / 9) * 7 + core * 0.6,
  })),
  rss_bytes: (2600 + Math.sin(i / 8) * 220 + i * 3) * 1024 * 1024,
  jvm_xms_bytes: 2 * 1024 * 1024 * 1024,
  jvm_xmx_bytes: 6 * 1024 * 1024 * 1024,
  host_mem_total: 32 * 1024 * 1024 * 1024,
  host_mem_avail: (18 - Math.sin(i / 9) * 1.4) * 1024 * 1024 * 1024,
  load1: 0.65 + Math.sin(i / 7) * 0.32,
  disk_total: 512 * 1024 * 1024 * 1024,
  bonghos_dir_bytes: (60.4 + i * 0.006) * 1024 * 1024 * 1024,
  server_dir_bytes: (14.2 + i * 0.005) * 1024 * 1024 * 1024,
  backup_dir_bytes: 42.6 * 1024 * 1024 * 1024,
  system_dir_bytes: 1.8 * 1024 * 1024 * 1024,
  online_players: i % 17 > 9 ? 4 : 3,
  disk_free: (186 - i * 0.08) * 1024 * 1024 * 1024,
  uptime_seconds: 86400 + i * 60,
  java_pid: 4281,
}));

const CONSOLE_LINE_LIMIT = 1000;

function demoDelay() {
  return new Promise((resolve) => setTimeout(resolve, 80));
}

async function developmentBotApi(path, opts = {}) {
  const method = opts.method || "GET";
  const response = await fetch("/__dev" + path, {
    method,
    headers: {
      "Content-Type": "application/json",
      "X-Bonghos-Dev-Relay": "1",
    },
    body: method === "GET" ? undefined : JSON.stringify(opts.json || {}),
    credentials: "same-origin",
  });
  let payload = {};
  try { payload = await response.json(); } catch { /* handled below */ }
  if (!response.ok) throw new Error(payload.error || `Development relay returned HTTP ${response.status}`);
  return payload;
}

let demoPendingInvitations = [];
let demoInvitationID = 0;
const demoAccountSessions = new Map();

const demoSchedulesByServer = new Map();
let demoScheduleId = 2;

const demoHytalePlayers = [
  { hytale: true, username: SCREENSHOT_MODE ? "Klaude" : "Rowan", uuid: "e2401943-5e90-409d-9814-f8c898a88acd", op: true, first_seen_at: new Date(Date.now() - 3 * 86400000).toISOString(), last_seen_at: new Date(Date.now() - 3600000).toISOString(), observed_playtime_seconds: 5400 },
  { hytale: true, username: "Ash", uuid: "50faa070-eb80-4797-a159-90cbd02e304f", whitelisted: true, first_seen_at: new Date(Date.now() - 2 * 86400000).toISOString(), last_seen_at: new Date(Date.now() - 86400000).toISOString(), observed_playtime_seconds: 2724 },
];

const demoTerrariaPlayers = [
  { terraria: true, username: SCREENSHOT_MODE ? "Klaude" : "Fernwick", online: true, first_seen_at: new Date(Date.now() - 9 * 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 11240,
    appearance: { hair: 2, skin_variant: 2, colors: { hair: "#4a2c17", skin: "#e8b48c", eye: "#2e5e4e", shirt: "#3f7a52", undershirt: "#e8e3d3", pants: "#5b4a68", shoes: "#6b4423" } } },
  { terraria: true, username: "Bram", online: true, first_seen_at: new Date(Date.now() - 4 * 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 5310,
    appearance: { hair: 4, skin_variant: 1, armor: [0, 0, 0, 5001], colors: { hair: "#b03a2e", skin: "#c68642", eye: "#3a2a1a", shirt: "#38618c", undershirt: "#d9d9d9", pants: "#37474f", shoes: "#263238" } } },
  { terraria: true, username: "Sable", online: false, first_seen_at: new Date(Date.now() - 15 * 86400000).toISOString(), last_seen_at: new Date(Date.now() - 2 * 86400000).toISOString(), observed_playtime_seconds: 9875,
    appearance: { hair: 5, skin_variant: 3, colors: { hair: "#22252b", skin: "#f1c27d", eye: "#5b3a8c", shirt: "#7a4a7e", undershirt: "#2e2a33", pants: "#2f3e50", shoes: "#17181c" } } },
  // No appearance data: exercises the initials-chip fallback.
  { terraria: true, username: "Pip", online: true, first_seen_at: new Date(Date.now() - 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 940 },
];

async function demoUpdateTransfer(op, stage, total, signal) {
  Object.assign(op, { stage, total_bytes: total, bytes_processed: 0,
    current_speed_bytes_per_second: stage === "downloading" ? total / 2 : 0 });
  for (let step = 0; step <= 8; step++) {
    signal?.throwIfAborted();
    if (op.kind === "hytale-update" && demoHytaleUpdate !== op) return;
    op.bytes_processed = Math.round(total * step / 8);
    if (op.kind === "hytale-update") showHytaleUpdate(op.instance_id, { ...op });
    else updateOperation({ ...op }, "operation");
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
}

function demoLimitsView() {
  return {
    settings: { cpu_mode: "priority", cpu_priority: 6, cpu_hard_cores: 2, ram_mode: "target", ram_mb: 8192,
      swap_mode: "inherit", swap_mb: 0, idle_enabled: false, idle_minutes: 30 },
    host_ram_bytes: 17179869184, host_cores: 8, safety_ceiling_mb: 14745, safety_ceiling_percent: 90,
    swap_default_mb: -1, xmx_mb: 6144, heap_overhead_mb: 1536,
    platform: "linux-systemd-scope",
    platform_note: "Priority yields under contention and bursts when idle. A RAM target squeezes first; a hard cap can kill the game. Limits need a systemd user manager, otherwise they are ignored.",
    idle_supported: true, idle: { enabled: false, state: "off", players: -1, supported: true },
    status: { state: "applied", platform: "linux-systemd-scope", memory_current_bytes: 5368709120, memory_peak_bytes: 6442450944, cpu_throttled_count: 0 },
    running: true,
  };
}

async function demoApi(path, opts = {}) {
  await demoDelay();
  const method = opts.method || "GET";
  const clean = path.split("?")[0];
  const query = new URL(path, "http://bonghos.demo").searchParams;
  const hytaleAction = clean.match(/^\/servers\/5\/hytale-update(?:\/(check|download|apply|cancel))?$/);
  if (hytaleAction) {
    const running = demoServerState[5] === "running";
    const action = hytaleAction[1];
    if (action === "check" && running) {
      if (demoHytaleUpdate.stage === "completed") demoHytaleUpdate = { stage: "up_to_date", version: "0.8.1" };
      if (demoHytaleUpdate.stage === "cancelled") demoHytaleUpdate = { stage: "available", version: "0.8.1" };
    }
    if (method === "GET" || action === "check") return { ...demoHytaleUpdate, running, supported: true, can_apply: running };
    if (!running || !action) throw new Error("Start the Hytale server first.");
    const update = { kind: "hytale-update", instance_id: 5, version: "0.8.1" };
    if (action === "cancel" && canCancelHytaleUpdate(demoHytaleUpdate)) {
      demoHytaleUpdate = { stage: "cancelled" };
    } else if (action === "download" && ["available", "cancelled"].includes(demoHytaleUpdate.stage)) {
      demoHytaleUpdate = update;
      void demoUpdateTransfer(update, "downloading", 1_650_000_000).then(() => {
        if (demoHytaleUpdate !== update) return;
        demoHytaleUpdate = { stage: "staged", version: update.version };
        showHytaleUpdate(5, demoHytaleUpdate);
      });
    } else if (action === "apply" && demoHytaleUpdate.stage === "staged") {
      demoHytaleUpdate = { stage: "applying_update", version: update.version };
      setTimeout(() => {
        const server = DEMO_SERVERS.find((entry) => entry.id === 5);
        if (server) server.game_version = update.version;
        demoHytaleUpdate = { stage: "completed" };
        showHytaleUpdate(5, demoHytaleUpdate);
      }, 1600);
    } else {
      throw new Error("Hytale is already processing the update.");
    }
    return { ...demoHytaleUpdate };
  }
  const updateRoute = clean.match(/^\/servers\/(\d+)\/update(?:\/(.+))?$/);
  if (updateRoute) {
    const id = Number(updateRoute[1]);
    const server = DEMO_SERVERS.find((entry) => entry.id === id);
    const action = updateRoute[2];
    const review = demoUpdateReviews.get(id);
    const rollback = demoUpdateBackups.get(id);
    if (!server) throw new Error("Server not found.");
    const releases = server.server_type === "terraria-vanilla" ? [] : ["1.21.11", "1.21.8"];
    const installed = releases.indexOf(server.minecraft_version);
    if (method === "GET") return {
      installed_version: server.game_version || server.minecraft_version,
      versions: installed < 0 ? releases : releases.slice(0, installed),
      review, rollback,
    };
    if (method === "DELETE" && action === review?.operation_id) {
      demoUpdateReviews.delete(id);
      return { ok: true };
    }
    if (method === "POST" && action === "prepare") {
      const vanilla = server.server_type === "minecraft-java-vanilla";
      const sourceName = opts.body?.get("archive")?.name || opts.json?.path?.split("/").filter(Boolean).pop()
        || (opts.json?.url ? new URL(opts.json.url).hostname : "");
      const prepared = {
        operation_id: `demo-update-${Date.now()}`, archive: sourceName,
        target: { minecraft_version: opts.json?.version || (vanilla ? releases[0] : server.minecraft_version),
          modloader: server.modloader, modloader_version: server.modloader_version },
        java_major: vanilla ? 21 : 0,
        added_mods: [], removed_mods: [],
      };
      const stage = opts.body ? "receiving_upload" : opts.json?.path ? "copying_update_source" : "downloading";
      const operation = { id: prepared.operation_id, instance_id: id, kind: "update-server",
        display_name: server.display_name, cancellable: true };
      demoMoves.set(operation.id, operation);
      try {
        await demoUpdateTransfer(operation, stage, opts.body?.get("archive")?.size || (vanilla ? 60_000_000 : 850_000_000), opts.signal);
        opts.signal?.throwIfAborted();
      } finally {
        demoMoves.delete(operation.id);
      }
      demoUpdateReviews.set(id, prepared);
      return prepared;
    }
    if (method === "POST" && ((review && action === `${review.operation_id}/apply`) || (rollback && action === "rollback"))) {
      const reverting = action === "rollback";
      const operation = { id: reverting ? `demo-rollback-${Date.now()}` : review.operation_id,
        instance_id: id, kind: reverting ? "rollback-server-update" : "update-server",
        display_name: server.display_name, stage: "backing_up_update" };
      demoMoves.set(operation.id, operation);
      void (async () => {
        await demoUpdateTransfer(operation, "backing_up_update", 1_500_000_000);
        await demoUpdateTransfer(operation, "applying_update", reverting ? 1_500_000_000
          : server.server_type === "minecraft-java-vanilla" ? 60_000_000 : 850_000_000);
        operation.stage = "finalizing_update";
        updateOperation({ ...operation }, "operation");
        await new Promise((resolve) => setTimeout(resolve, 1000));
        if (reverting) {
          server.minecraft_version = rollback.previous.minecraft_version;
          demoUpdateBackups.delete(id);
        } else {
          demoUpdateBackups.set(id, { created_at: new Date().toISOString(),
            previous: { minecraft_version: server.minecraft_version } });
          server.minecraft_version = review.target.minecraft_version;
          demoUpdateReviews.delete(id);
        }
        demoServerState[id] = opts.json?.start_after ? "running" : "stopped";
        Object.assign(operation, { stage: "completed", status_message: "Server files updated" });
      })();
      return { operation_id: operation.id };
    }
    throw new Error("No prepared server update is available.");
  }
  const playerActionRoute = clean.match(/^\/servers\/(\d+)\/players\/action$/);
  if (playerActionRoute && method === "POST") {
    const id = Number(playerActionRoute[1]);
    const stopped = demoServerState[id] !== "running";
    if (id === 5) {
      const { username, action } = opts.json;
      let player = demoHytalePlayers.find((p) => [p.username.toLowerCase(), p.uuid].includes(username.toLowerCase()));
      if (!player) {
        if (username.length !== 36 && (stopped || action === "op")) throw new Error("Enter a player UUID for someone who hasn't joined this server.");
        player = { hytale: true, username, uuid: username.length === 36 ? username : "" };
        demoHytalePlayers.push(player);
      }
      Object.assign(player, { ban: { banned: true, online: false }, pardon: { banned: false }, op: { op: true }, deop: { op: false },
        whitelist_add: { whitelisted: true }, whitelist_remove: { whitelisted: false }, kick: { online: false } }[action]);
      if (!player.first_seen_at && !player.op && !player.banned && !player.whitelisted) demoHytalePlayers.splice(demoHytalePlayers.indexOf(player), 1);
    }
    return { ok: true, saved_for_next_start: stopped };
  }
  const scheduleRoute = clean.match(/^\/servers\/(\d+)\/schedules(?:\/(\d+)(\/run)?)?$/);
  if (scheduleRoute) {
    const serverId = Number(scheduleRoute[1]);
    if (!demoSchedulesByServer.has(serverId)) {
      demoSchedulesByServer.set(serverId, serverId === 1 ? await demoApi("/schedules") : []);
    }
    const schedules = demoSchedulesByServer.get(serverId);
    if (method === "GET") return [...schedules];
    if (method === "POST" && !scheduleRoute[2]) {
      const schedule = { ...opts.json, id: ++demoScheduleId };
      schedules.push(schedule);
      return schedule;
    }
    const index = schedules.findIndex((schedule) => schedule.id === Number(scheduleRoute[2]));
    if (index === -1) throw new Error("Schedule not found for this server.");
    if (method === "PATCH") Object.assign(schedules[index], opts.json);
    if (method === "DELETE") schedules.splice(index, 1);
    return { ok: true };
  }
  if (method === "GET" && clean === "/game-types") return [
    { id: "minecraft-java-modded", name: "Minecraft Java Modded" },
    { id: "minecraft-java-vanilla", name: "Minecraft Java Vanilla" },
    { id: "minecraft-java-paper", name: "Paper Minecraft Java" },
    { id: "minecraft-bedrock-vanilla", name: "Minecraft Bedrock" },
    { id: "terraria-vanilla", name: "Terraria" }, { id: "hytale", name: "Hytale" },
  ];
  if (method === "GET" && clean === "/official-versions") {
    const versions = query.get("server_type") === "terraria-vanilla" ? ["1.4.6.2"] : query.get("server_type") === "minecraft-bedrock-vanilla"
      ? ["1.26.66.1", "1.26.63.1"] : ["1.21.11", "1.21.8", "1.21.1"];
    const channel = query.get("server_type") === "minecraft-java-paper" ? "stable" : "release";
    return { latest: versions[0], recommended: versions[0], versions: versions.map((id) => ({ id, channel })) };
  }
  if (method === "GET" && clean === "/java" && query.get("server_type") === "hytale") {
    return [{ path: "/usr/lib/jvm/temurin-25-jdk-amd64/bin/java", version: "25" }];
  }
  if (method === "POST" && opts.json?.server_type === "hytale" &&
      ["/imports/local-archive", "/imports/existing-directory", "/imports/url"].includes(clean)) {
    const data = opts.json;
    const external = data.mode === "link";
    const slug = String(data.display_name).trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "hytale-server";
    const server = {
      id: Math.max(...DEMO_SERVERS.map((entry) => entry.id)) + 1, slug,
      display_name: data.display_name, server_type: "hytale", external_directory: external,
      server_directory: external ? data.path : `servers/hytale/${slug}`,
      java_selection: data.settings?.java_selection || "auto", demo_hytale_port: data.settings?.port || "5520",
      created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
    };
    DEMO_SERVERS.push(server);
    S.serverType = "hytale";
    return { server, operation_id: "demo-hytale-import" };
  }
  if (method === "POST" && clean === "/servers/official") {
    const data = opts.json || {};
    const server = { id: Date.now(), slug: String(data.display_name || "demo-server").toLowerCase().replace(/[^a-z0-9]+/g, "-"),
      display_name: data.display_name, server_type: data.server_type, minecraft_version: data.version,
      created_at: new Date().toISOString(), updated_at: new Date().toISOString(), external_directory: false };
    DEMO_SERVERS.push(server);
    S.serverType = server.server_type;
    return { server, operation_id: "demo-creation" };
  }
  const demoFolders = [
    { folder: "survival", server_type: "minecraft-java-modded" },
    { folder: "bedrock-world", server_type: "minecraft-bedrock-vanilla" },
    { folder: "hytale-world", server_type: "hytale" },
    { folder: "mystery-server" },
  ];
  function addDemoLinkedServer(dir, folder, serverType) {
    const now = new Date().toISOString();
    const server = {
      id: Math.max(...DEMO_SERVERS.map((entry) => entry.id)) + 1,
      slug: `demo-${folder}-${dir.id}`, display_name: folder, server_type: serverType,
      external_directory: true, server_directory_id: dir.id, demo_folder: folder,
      server_directory: `${dir.path}/${folder}`, created_at: now, updated_at: now,
    };
    DEMO_SERVERS.push(server);
    return server;
  }
  function demoDiscoverDirectory(dir, auto) {
    const candidates = [];
    let added = 0;
    for (const item of demoFolders) {
      if (DEMO_SERVERS.some((server) => server.server_directory === `${dir.path}/${item.folder}`)) continue;
      if (auto && item.server_type) {
        addDemoLinkedServer(dir, item.folder, item.server_type);
        added++;
      } else {
        candidates.push(item);
      }
    }
    return { ...dir, candidates, added, skipped: 0, missing_projects: [] };
  }
  if (clean === "/server-directories" && method === "POST") {
    const path = String(opts.json?.path || "").trim().replace(/\/+$/, "");
    if (!absoluteHostPath(path)) throw new Error("Enter an absolute directory path.");
    let dir = DEMO_DIRECTORIES.find((entry) => entry.path === path);
    if (!dir) {
      dir = { id: Date.now(), path };
      DEMO_DIRECTORIES.push(dir);
    }
    dir.linked = true;
    dir.dismissed = false;
    return demoDiscoverDirectory(dir, !opts.json?.review_only);
  }
  const demoDirectory = clean.match(/^\/server-directories\/(\d+)(?:\/(projects|discover|dismiss))?$/);
  if (demoDirectory) {
    const dir = DEMO_DIRECTORIES.find((entry) => entry.id === Number(demoDirectory[1]));
    if (demoDirectory[2] === "dismiss" && method === "POST") {
      if (!dir || dir.linked || dir.dismissed) throw new Error("Unlinked directory notice not found.");
      dir.dismissed = true;
      return { ok: true };
    }
    if (!dir?.linked) throw new Error("Linked directory not found.");
    if (!demoDirectory[2] && method === "DELETE") {
      dir.linked = false;
      dir.dismissed = false;
      dir.unlinked_at = new Date().toISOString();
      return { ok: true };
    }
    if (demoDirectory[2] === "discover" && method === "POST") return demoDiscoverDirectory(dir, true);
    if (demoDirectory[2] === "projects" && method === "GET") return demoDiscoverDirectory(dir, false);
    if (demoDirectory[2] === "projects" && method === "POST") {
      const { folder, server_type: serverType } = opts.json || {};
      if (!serverType || !demoDiscoverDirectory(dir, false).candidates.some((entry) => entry.folder === folder)) {
        throw new Error("Choose an available folder and game.");
      }
      return addDemoLinkedServer(dir, folder, serverType);
    }
  }
  if (clean === "/invitations/pending" && method === "GET") return demoPendingInvitations;
  const pendingInvite = clean.match(/^\/invitations\/pending\/(\d+)$/);
  if (pendingInvite && method === "DELETE") {
    demoPendingInvitations = demoPendingInvitations.filter((item) => item.id !== Number(pendingInvite[1]));
    return { ok: true };
  }
  if (clean === "/users/invite" && method === "POST") {
    const expiresAt = new Date(Date.now() + 72 * 3600000).toISOString();
    demoPendingInvitations = [{
      id: ++demoInvitationID, role: opts.json.role, creator: DEMO_ME.username,
      created_at: new Date().toISOString(), expires_at: expiresAt,
    }];
    return { activation_path: "/activate/" + DEMO_INVITE_TOKEN, expires_at: expiresAt };
  }
  const demoSessionsRoute = clean.match(/^\/(account|users\/\d+)\/sessions(?:\/([^/]+))?$/);
  if (demoSessionsRoute) {
    const account = demoSessionsRoute[1];
    if (!demoAccountSessions.has(account)) {
      const dates = {
        created_at: new Date(Date.now() - 3600000).toISOString(),
        last_seen_at: new Date().toISOString(),
        expires_at: new Date(Date.now() + 24 * 3600000).toISOString(),
      };
      demoAccountSessions.set(account, [
        ...(account === "account" ? [{ ...dates, id: "this-browser", current: true, user_agent: "This browser" }] : []),
        { ...dates, id: "other-browser", current: false, user_agent: "Example browser" },
      ]);
    }
    const sessions = demoAccountSessions.get(account);
    if (method === "GET") return sessions;
    const retained = sessions.filter((session) => session.current || (demoSessionsRoute[2] && session.id !== demoSessionsRoute[2]));
    demoAccountSessions.set(account, retained);
    return { revoked: sessions.length - retained.length };
  }
  const demoGameChange = clean.match(/^\/servers\/(\d+)\/game$/);
  if (demoGameChange && method === "PATCH") {
    const server = DEMO_SERVERS.find((entry) => entry.id === Number(demoGameChange[1]));
    if (!server?.server_directory_id) throw new Error("Linked server not found.");
    server.server_type = opts.json.server_type;
    return { server_type: server.server_type };
  }
  if (DEMO_DEBUG_BOTS && /^\/bots(?:\/|$)/.test(clean)) {
    return developmentBotApi(path, opts);
  }
  if (method !== "GET") {
    if (method === "POST" && clean === "/configuration/bedrock-packs") {
      const pack = demoBedrockPacks.packs.find((entry) => entry.path === opts.json.path);
      if (!pack) throw new Error("pack not found; refresh Configuration and try again");
      if (opts.json.action === "activate" || opts.json.action === "deactivate") {
        pack.active = opts.json.action === "activate";
        pack.active_order = pack.active ? demoBedrockPacks.packs.filter((e) => e.kind === pack.kind && e.active).length : 0;
      }
      return { ok: true, restart_required: true, bedrock_packs: demoBedrockPacks };
    }
    if (method === "POST" && clean === "/configuration/bedrock-scale") {
      const preset = demoBedrockScalePresets.find((entry) => entry.id === opts.json.preset);
      if (!preset) throw new Error("unknown scale preset");
      const serverId = Number(query.get("server_id")) || demoOverviewServerId;
      Object.assign(demoBedrockConfig(serverId), preset.properties);
      return { ok: true, restart_required: true, preset: preset.id, properties: preset.properties };
    }
    if (method === "POST" && clean === "/configuration/limits") {
      return { ok: true, applied: "saved", note: "Limits saved (demo).", limits: demoLimitsView() };
    }
    if (method === "PUT" && clean === "/limits-settings") return { ...opts.json, host_ram_bytes: 17179869184, safety_ceiling_mb: 14745 };
    if (method === "PUT" && clean === "/system/startup") return { supported: true, enabled: !!opts.json.enabled, detail: "Demo only. No service changes are made." };
    if (method === "POST" && clean === "/configuration/property") {
      const serverId = Number(query.get("server_id")) || demoOverviewServerId;
      const server = DEMO_SERVERS.find((entry) => entry.id === serverId);
      if (server && serverGameType(server) === "minecraft-bedrock-vanilla") {
        const { key, value } = opts.json;
        demoBedrockConfig(serverId)[key] = value;
        return { ok: true, restart_required: true };
      }
      if (server && serverGameType(server) === "terraria-vanilla") {
        Object.assign(demoTerrariaConfig(serverId), opts.json.properties);
        return { ok: true, restart_required: true };
      }
    }
    if (method === "POST" && (clean === "/files/rename" || clean === "/files/copy-file")) {
      const { from, to } = opts.json;
      const files = demoProjectFiles(Number(query.get("server_id")) || demoOverviewServerId);
      if (!files.some((entry) => entry.path === from)) throw new Error("Source file or folder not found.");
      if (files.some((entry) => entry.path === to)) throw new Error("Destination already exists.");
      if (to.startsWith(from + "/")) throw new Error("A folder cannot be moved into itself.");
      if (clean === "/files/copy-file") {
        const entry = files.find((file) => file.path === from);
        if (entry.is_dir) throw new Error("Source must be a regular file.");
        files.push({ ...entry, path: to });
        return { ok: true };
      }
      for (const entry of files) {
        if (entry.path === from || entry.path.startsWith(from + "/")) entry.path = to + entry.path.slice(from.length);
      }
      return { ok: true };
    }
    if (clean === "/auth/login") return demoUserSnapshot();
    if (clean === "/account/reauth/password") return { action_token: "demo-account-action" };
    if (clean === "/account/password") return { ok: true };
    if (clean === "/account/totp/begin") return {
      setup_token: "demo-totp-setup", secret: DEMO_INVITE_SECRET,
      uri: `otpauth://totp/Bonghos:demo-user?secret=${DEMO_INVITE_SECRET}&issuer=Bonghos`,
      qr_svg: DEMO_INVITE_QR,
    };
    if (clean === "/account/totp/finish") {
      DEMO_RECOVERY_CODES = Array.from({ length: 8 }, (_, index) => ({
        id: index + 20, created_at: new Date().toISOString(), used_at: null,
      }));
      return { recovery_codes: Array.from({ length: 8 }, (_, index) => `demo${index + 1}-code${index + 1}`) };
    }
    if (clean === "/account/recovery-codes/regenerate") {
      DEMO_RECOVERY_CODES = Array.from({ length: 8 }, (_, index) => ({
        id: index + 40, created_at: new Date().toISOString(), used_at: null,
      }));
      return { recovery_codes: Array.from({ length: 8 }, (_, index) => `fresh${index + 1}-code${index + 1}`) };
    }
    if (clean === `/invitations/${DEMO_INVITE_TOKEN}/totp`) return {
      secret: DEMO_INVITE_SECRET,
      uri: `otpauth://totp/Bonghos:invited-admin?secret=${DEMO_INVITE_SECRET}&issuer=Bonghos`,
      qr_svg: DEMO_INVITE_QR,
    };
    if (clean === `/invitations/${DEMO_INVITE_TOKEN}/activate`) return {
      recovery_codes: ["DEMO-4Q7P-9K2M", "DEMO-8N3R-6T5W", "DEMO-2Y9H-7C4X", "DEMO-5F8J-3L6V"],
    };
    const lifecycle = clean.match(/^\/(?:servers\/(\d+)|server)\/(start|stop|restart)$/);
    if (lifecycle) {
      const id = lifecycle[1] ? Number(lifecycle[1]) : demoOverviewServerId;
      if (!DEMO_SERVERS.some((server) => server.id === id)) throw new Error("Server not found.");
      const action = lifecycle[2];
      const state = action === "stop" ? "stopped" : "running";
      if (!lifecycle[1] && action === "restart") lifecyclePendingSettled("stopping");
      demoServerState[id] = state;
      if (id === demoOverviewServerId) {
        S.status = { state, server_id: id };
        markLifecyclePendingSettled(state);
        renderStatusPill();
      }
      return { ok: true };
    }
    if (clean === "/server/command") {
      S.consoleLines.push("> " + ((opts.json && opts.json.command) || ""));
      return { ok: true };
    }
    if (method === "PUT" && clean === "/playit") {
      Object.assign(DEMO_PLAYIT, opts.json);
      if (!DEMO_PLAYIT.enabled) Object.assign(DEMO_PLAYIT, { claim_pending: false, claim_account_mode: "" });
      return demoPlayitConfig();
    }
    if (method === "POST" && clean === "/playit/claim") {
      Object.assign(DEMO_PLAYIT, { claim_account_mode: opts.json.account_mode, claim_pending: true });
      return demoPlayitConfig();
    }
    if (method === "DELETE" && clean === "/playit/claim") {
      Object.assign(DEMO_PLAYIT, { claim_pending: false, claim_account_mode: "" });
      return null;
    }
    if (method === "POST" && clean === "/playit/claim/poll") {
      const mode = DEMO_PLAYIT.claim_account_mode;
      Object.assign(DEMO_PLAYIT, {
        account_mode: mode, claim_pending: false, claim_account_mode: "", secret_configured: true,
        agent_id: `demo-${mode}-agent`, agent_name: "Bonghos", management_mode: "bonghos",
        guest_saved: mode === "account" && DEMO_PLAYIT.account_mode === "guest" && DEMO_PLAYIT.secret_configured,
      });
      return { state: "complete", config: demoPlayitConfig() };
    }
    if (method === "POST" && clean === "/playit/account/logout") {
      Object.assign(DEMO_PLAYIT, {
        account_mode: "guest", secret_configured: DEMO_PLAYIT.guest_saved,
        agent_id: DEMO_PLAYIT.guest_saved ? "demo-guest-agent" : "", agent_name: "",
        guest_saved: false, claim_pending: false, claim_account_mode: "",
      });
      demoPlayitManaged.account.clear();
      return demoPlayitConfig();
    }
    if (method === "POST" && clean === "/playit/named-tunnels") {
      const name = String(opts.json?.name || "").trim();
      if (!name || name.length > 100) throw new Error("Enter a tunnel name between 1 and 100 characters");
      const drafts = demoPlayitNamed[DEMO_PLAYIT.account_mode];
      if ([...drafts.values()].some((draft) => draft.name.toLowerCase() === name.toLowerCase())) {
        throw new Error("An unassigned tunnel already has that name");
      }
      const id = ++demoPlayitNamedID;
      const draft = { id, name, tunnel_type: opts.json.tunnel_type || "minecraft-java", reserved: true, public_address: `203.0.113.42:${32000 + id}` };
      drafts.set(draft.id, draft);
      return draft;
    }
    if (method === "DELETE" && clean.startsWith("/playit/named-tunnels/")) {
      demoPlayitNamed[DEMO_PLAYIT.account_mode].delete(Number(clean.split("/").at(-1)));
      return null;
    }
    if (method === "PUT" && clean === "/playit/tunnel/target") {
      const mode = DEMO_PLAYIT.account_mode;
      const drafts = demoPlayitNamed[mode];
      const servers = demoPlayitManaged[mode];
      const ports = demoPlayitPortTargets[mode];
      const { named_tunnel_id: namedID, tunnel_id: existingID, server_id: serverID, local_port: localPort } = opts.json;
      const current = demoPlayitConfig();
      const draft = drafts.get(namedID);
      const existing = current.connections.find((route) => route.tunnel_id === existingID);
      const discovered = current.tunnels.find((route) => route.id === existingID);
      const source = draft || existing || discovered;
      if (!source) throw new Error("This tunnel is unavailable for assignment");
      const id = existingID || `demo-${mode}-named-${namedID}`;
      const tunnelType = source.tunnel_type || "minecraft-java";
      const selected = current.servers.find((entry) => entry.id === serverID);
      if (serverID && (!selected?.local_address || (selected.server_type === "hytale") !== (tunnelType === "hytale") || (selected.server_type === "minecraft-bedrock-vanilla") !== (tunnelType === "minecraft-bedrock"))) {
        throw new Error("Choose a server matching this tunnel’s game type");
      }
      const port = serverID ? Number(selected.local_address.split(":").pop()) : localPort;
      if (current.connections.some((route) => route.tunnel_id !== id &&
          ((serverID && route.server_id === serverID) || ((["hytale", "minecraft-bedrock"].includes(route.tunnel_type)) === (["hytale", "minecraft-bedrock"].includes(tunnelType)) && route.local_port === port)))) {
        throw new Error("This local port is reserved by another Playit tunnel");
      }
      if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error("Enter a local port from 1 to 65535");
      if (draft) drafts.delete(namedID);
      if (existing?.server_id) servers.delete(existing.server_id);
      ports.delete(id);
      const paused = !!serverID && S.serverStates[serverID]?.state !== "running";
      const route = { tunnel_id: id, tunnel_type: tunnelType, name: source.name, public_address: source.public_address, local_port: port,
        server_id: serverID || 0, status: paused ? "paused" : "configured", forwarding_paused: paused };
      if (serverID) servers.set(serverID, route);
      else ports.set(id, { ...route, target_mode: "port" });
      return { tunnel_id: id };
    }
    if (method === "DELETE" && clean.startsWith("/playit/tunnel/target/")) {
      const id = decodeURIComponent(clean.split("/").at(-1));
      demoPlayitPortTargets[DEMO_PLAYIT.account_mode].delete(id);
      if (DEMO_PLAYIT.account_mode === "account") demoPlayitAccountTunnels.delete(id);
      return null;
    }
    if (method === "PUT" && clean === "/playit/tunnel/assignment") {
      const targetID = Number(query.get("server_id"));
      const { source_server_id: sourceID, tunnel_id: tunnelID } = opts.json;
      const managed = demoPlayitManaged[DEMO_PLAYIT.account_mode];
      if (managed.get(targetID)?.tunnel_id === tunnelID) return null;
      const route = managed.get(sourceID);
      if (route?.tunnel_id !== tunnelID ||
          demoPlayitConfig().connections.some((entry) => entry.server_id === targetID)) {
        throw new Error("The tunnel assignment is no longer available");
      }
      managed.delete(sourceID);
      managed.set(targetID, { ...route, server_id: targetID, local_port: 25564 + targetID });
      return null;
    }
    if (clean === "/playit/tunnel" && ["POST", "DELETE"].includes(method)) {
      const serverID = Number(query.get("server_id"));
      const server = DEMO_SERVERS.find((item) => item.id === serverID);
      if (!server) throw new Error("Select a game server");
      const mode = DEMO_PLAYIT.account_mode;
      if (method === "DELETE") {
        if (mode === "account") demoPlayitAccountTunnels.delete(demoPlayitManaged.account.get(serverID)?.tunnel_id);
        demoPlayitManaged[mode].delete(serverID);
      } else {
        const selected = query.get("tunnel_id");
        const existing = demoPlayitConfig().tunnels.find((tunnel) => tunnel.id === selected);
        if (selected && !existing) throw new Error("This Playit tunnel is no longer available for assignment");
        const namedID = Number(query.get("named_tunnel_id"));
        const named = demoPlayitNamed[mode].get(namedID);
        if (namedID && !named) throw new Error("This named tunnel is no longer available for assignment");
        demoPlayitManaged[mode].set(serverID, {
          server_id: serverID, tunnel_id: existing?.id || `demo-${mode}-tunnel-${serverID}`, name: existing?.name || named?.name,
          public_address: existing?.public_address || named?.public_address || `${server.slug}-${mode}.example.test:25565`,
          local_port: 25564 + serverID, status: "configured",
        });
        if (named) demoPlayitNamed[mode].delete(named.id);
      }
      return demoPlayitConfig();
    }
    if (clean === "/playit/external" && ["PUT", "DELETE"].includes(method)) {
      const serverID = Number(query.get("server_id"));
      if (method === "DELETE") demoPlayitExternal.delete(serverID);
      else demoPlayitExternal.set(serverID, { server_id: serverID, external: true, ...opts.json });
      return null;
    }
    if (method === "GET" && clean === "/playit/agent") return { agent_name: DEMO_PLAYIT.agent_name };
    if (method === "PUT" && clean === "/playit/agent") {
      const name = String(opts.json?.name || "").trim();
      if (!name) throw new Error("Enter a valid Playit agent name");
      DEMO_PLAYIT.agent_name = name;
      return demoPlayitConfig();
    }
    if (method === "POST" && clean === "/playit/guest-login") return { url: "https://playit.gg/" };
    if (method === "POST" && clean === "/playit/refresh") return demoPlayitConfig();
    if (method === "GET" && clean === "/metrics/host") return demoHostPerformance();
    if (method === "POST" && clean === "/metrics/internet/speed-test") {
      await new Promise((resolve) => setTimeout(resolve, 900));
      return {
        tested_at: new Date().toISOString(), provider: "Cloudflare", latency_ms: 36.8,
        download_mbps: 286.4, upload_mbps: 91.7,
        download_bytes: 37 * 1024 * 1024, upload_bytes: 16 * 1024 * 1024, duration_ms: 4820,
      };
    }
    const rolePermissionsMatch = clean.match(/^\/roles\/(admin|member|viewer)\/permissions$/);
    if (method === "PUT" && rolePermissionsMatch) {
      const role = rolePermissionsMatch[1];
      if (Number(opts.json?.revision) !== DEMO_ROLE_REVISIONS[role]) throw new Error("Role permissions changed elsewhere; reload and try again");
      DEMO_ROLE_PERMISSIONS[role] = [...new Set(opts.json?.permissions || [])];
      DEMO_ROLE_REVISIONS[role]++;
      DEMO_ROLE_CUSTOMIZED[role] = true;
      return demoRolePermissionsPayload();
    }
    if (clean === "/servers/slug-preview") {
      const name = (opts.json && opts.json.name) || "server";
      return { slug: name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "server" };
    }
    if (method === "POST" && (clean === "/bots/telegram/discover" || /^\/bots\/\d+\/telegram\/discover$/.test(clean))) {
      return { bot_username: "bonghos_demo_bot", groups: DEMO_TELEGRAM_GROUPS.map((group) => ({ ...group })) };
    }
    if (method === "POST" && clean === "/bots") {
      const created = { id: Math.max(0, ...DEMO_BOTS.map((bot) => bot.id)) + 1,
        destinations: [], routes: [], ...opts.json, token_configured: true };
      delete created.token;
      if (Array.isArray(created.destinations) && created.destinations.length) created.destination_id = created.destinations[0].id;
      DEMO_BOTS.push(created);
      return { ...created };
    }
    const botRouteMatch = clean.match(/^\/bots\/(\d+)\/routes(?:\/(\d+)(\/test)?)?$/);
    if (botRouteMatch) return demoBotRoute(method, Number(botRouteMatch[1]), Number(botRouteMatch[2] || 0), !!botRouteMatch[3], opts.json || {});
    const botMatch = clean.match(/^\/bots\/(\d+)$/);
    if (botMatch) {
      const index = DEMO_BOTS.findIndex((bot) => bot.id === Number(botMatch[1]));
      if (index < 0) throw new Error("Notification bot not found");
      if (method === "DELETE") {
        DEMO_BOTS.splice(index, 1);
        return { ok: true };
      }
      if (method === "PATCH") {
        const next = { ...opts.json };
        delete next.token;
        Object.assign(DEMO_BOTS[index], next);
        if (Array.isArray(next.destinations) && next.destinations.length) DEMO_BOTS[index].destination_id = next.destinations[0].id;
        return { ...DEMO_BOTS[index] };
      }
    }
    const demoBotTest = clean.match(/^\/bots\/(\d+)\/test$/);
    if (method === "POST" && demoBotTest) {
      const bot = DEMO_BOTS.find((entry) => entry.id === Number(demoBotTest[1]));
      if (!bot) throw new Error("Notification bot not found");
      if (!bot.enabled) throw new Error("Notification bot is disabled");
      const destinationId = query.get("destination_id");
      if (destinationId && !bot.destinations?.some((entry) => entry.id === destinationId)) {
        throw new Error("Notification destination not found");
      }
      return { ok: true };
    }
    const passkeyMatch = clean.match(/^\/passkeys\/(\d+)$/);
    if (passkeyMatch) {
      const index = DEMO_PASSKEYS.findIndex((passkey) => passkey.id === Number(passkeyMatch[1]));
      if (index < 0) throw new Error("Passkey not found");
      if (method === "PATCH") {
        const name = String(opts.json?.name || "").trim();
        if (!name) throw new Error("Passkey name is required");
        if (name.length > 80) throw new Error("Passkey name must be 80 characters or fewer");
        DEMO_PASSKEYS[index].name = name;
        return { id: DEMO_PASSKEYS[index].id, name };
      }
      if (method === "DELETE") {
        DEMO_PASSKEYS.splice(index, 1);
        return { ok: true };
      }
    }
    const updateMatch = clean.match(/^\/servers\/(\d+)$/);
    if (method === "DELETE" && updateMatch) {
      const index = DEMO_SERVERS.findIndex((server) => server.id === Number(updateMatch[1]));
      if (index < 0) throw new Error("Server not found");
      if (demoServerState[DEMO_SERVERS[index].id] === "running") throw new Error("Stop the server first");
      DEMO_SERVERS.splice(index, 1);
      return { ok: true };
    }
    if (method === "PATCH" && updateMatch) {
      const server = DEMO_SERVERS.find((entry) => entry.id === Number(updateMatch[1]));
      if (!server) throw new Error("Server not found");
      if (opts.json?.display_name !== undefined) {
        const displayName = String(opts.json.display_name).trim();
        if (!displayName) throw new Error("Display name is required");
        if ([...displayName].length > 120) throw new Error("Display name must be 120 characters or fewer");
        server.display_name = displayName;
        server.updated_at = new Date().toISOString();
      }
      return { ...server };
    }
    const moveMatch = clean.match(/^\/servers\/(\d+)\/move$/);
    if (method === "POST" && moveMatch) {
      const server = DEMO_SERVERS.find((entry) => entry.id === Number(moveMatch[1]));
      if (!server) throw new Error("Server not found");
      const directoryID = opts.json?.directory_id;
      const dir = DEMO_DIRECTORIES.find((entry) => entry.id === directoryID && entry.linked);
      if (directoryID !== 0 && !dir) throw new Error("Linked directory not found");
      const path = dir ? `${dir.path}/${server.slug}` : `${defaultServerStoragePath(serverGameType(server))}/${server.slug}`;
      if (DEMO_SERVERS.some((entry) => entry.server_directory === path)) throw new Error("The server path already exists");
      if (demoMoveOperations(server.id, true).length) throw new Error("A move is already in progress");
      const operation = {
        id: `demo-move-${Date.now()}`, instance_id: server.id, kind: "move-server",
        display_name: server.display_name, stage: "preparing_move", status_message: "Calculating transfer size",
        bytes_processed: 0, total_bytes: 0,
      };
      demoMoves.set(operation.id, operation);
      let step = 0;
      const transfer = setInterval(() => {
        step++;
        if (step <= 7) {
          operation.stage = "copying_move";
          operation.status_message = "";
          operation.total_bytes = 850_000_000;
          operation.bytes_processed = Math.round(operation.total_bytes * step / 7);
        } else if (step <= 10) {
          operation.stage = "finalizing_move";
          operation.status_message = "Saving files and updating the server location";
        } else {
          clearInterval(transfer);
          operation.stage = "completed";
          operation.status_message = "";
          server.external_directory = !!dir;
          server.server_directory_id = dir?.id;
          server.server_directory = path;
        }
      }, 350);
      return { operation_id: operation.id, operation: { ...operation } };
    }
    const duplicateMatch = clean.match(/^\/servers\/(\d+)\/duplicate$/);
    if (duplicateMatch) {
      const source = DEMO_SERVERS.find((server) => server.id === Number(duplicateMatch[1]));
      if (!source) throw new Error("Server not found.");
      const displayName = opts.json?.display_name?.trim() || source.display_name + " Copy";
      const slugBase = (displayName.toLowerCase().replace(/[^a-z0-9\s-]/g, "").replace(/[\s-]+/g, "-").slice(0, 64).replace(/^-|-$/g, "")) || "server-copy";
      const parent = source.server_directory.replace(/[^/]+\/?$/, "");
      let slug = slugBase;
      for (let suffix = 2; DEMO_SERVERS.some((server) => server.server_directory === parent + slug ||
        (serverGameType(server) === serverGameType(source) && server.slug === slug)); suffix++) {
        const tail = `-${suffix}`;
        slug = slugBase.slice(0, 64 - tail.length).replace(/-$/, "") + tail;
      }
      const createdAt = new Date().toISOString();
      const clone = { ...source, id: Math.max(...DEMO_SERVERS.map((server) => server.id)) + 1,
        display_name: displayName, slug, server_directory: parent + slug,
        autostart_enabled: false, created_at: createdAt, updated_at: createdAt };
      DEMO_SERVERS.push(clone);
      return { operation_id: "demo-duplicate", server: clone };
    }
    if (/^\/servers\/\d+\/world\/reset$/.test(clean)) {
      return { ok: true, backup_id: "demo-pre-reset-world" };
    }
    return { ok: true };
  }
  const demoBotInvite = clean.match(/^\/bots\/(\d+)\/invite$/);
  if (demoBotInvite) {
    const bot = DEMO_BOTS.find((entry) => entry.id === Number(demoBotInvite[1]));
    if (!bot) throw new Error("Notification bot not found");
    return { url: bot.provider === "telegram"
      ? "https://t.me/bonghos_demo_bot?startgroup"
      : "https://discord.com/oauth2/authorize?client_id=1536799744431755275&scope=bot%20applications.commands&permissions=274877910016&integration_type=0" };
  }
  const scopedOps = clean.match(/^\/servers\/(\d+)\/operations$/);
  if (scopedOps) return demoMoveOperations(Number(scopedOps[1]), query.get("active") === "true");
  const previewRoute = clean.match(/^\/servers\/(\d+)\/(world\.zip|download|backups\/preview|backups\/([^/]+)\/download)$/);
  if (previewRoute && (query.get("preview") === "true" || previewRoute[2] === "backups/preview")) {
    const server = DEMO_SERVERS.find(({ id }) => id === Number(previewRoute[1]));
    if (!server) throw new Error("Server not found.");
    const directWorld = previewRoute[2] === "world.zip";
    const backupID = previewRoute[3];
    const worldSample = backupID?.includes("-world-");
    const kind = query.get("type") || (directWorld || worldSample ? "world" : "full");
    return demoArchivePreview(server, kind, backupID || server.server_directory, directWorld || worldSample);
  }
  const scopedBackups = clean.match(/^\/servers\/(\d+)\/backups$/);
  if (scopedBackups) {
    const id = Number(scopedBackups[1]);
    const backups = id <= 2 ? await demoApi("/backups") : [];
    if (query.get("view") === "details") {
      const available_types = ["full_server", "configuration_only"];
      if (id !== 7) available_types.push("world_and_player_data");
      return { backups, available_types };
    }
    return backups;
  }
  const scopedEvents = clean.match(/^\/servers\/(\d+)\/events$/);
  if (scopedEvents) return demoApi("/events?limit=25", opts);
  const scopedStatus = clean.match(/^\/servers\/(\d+)\/status$/);
  if (scopedStatus) {
    const id = Number(scopedStatus[1]);
    return { server_id: id, state: demoServerState[id] || "stopped" };
  }
  const scopedPlayers = clean.match(/^\/servers\/(\d+)\/players$/);
  if (scopedPlayers) {
    const count = Number(scopedPlayers[1]) === 1 ? 3 : Number(scopedPlayers[1]) === 2 ? 1 : 0;
    return { players: Array.from({ length: count }, () => ({ online: true })) };
  }
  if (/^\/servers\/\d+\/overview$/.test(clean)) return { max_players: "10" };
  switch (clean) {
    case "/auth/csrf": return { csrf: "demo-csrf-token" };
    case "/auth/me": return demoUserSnapshot();
    case `/invitations/${DEMO_INVITE_TOKEN}`: return { role: "admin" };
    case "/bots": return structuredClone(DEMO_BOTS);
    case "/bots/options": return { servers: demoRouteServerOptions() };
    case "/playit": return demoPlayitConfig();
    case "/health": return {ok:true};
    case "/version": return SCREENSHOT_MODE ? { version: "0.3.1-rc.10" } : { version: "0.3.1-rc.10-demo" };
    case "/servers": return { servers: DEMO_SERVERS.filter((s) => !s.server_directory_id || DEMO_DIRECTORIES.some((dir) => dir.id === s.server_directory_id && dir.linked)), directories: DEMO_DIRECTORIES.filter((dir) => dir.linked || (!dir.dismissed && Date.parse(dir.unlinked_at) + 86400000 > Date.now())), active_id: 1,
      states: Object.fromEntries(DEMO_SERVERS.map(({ id }) => [id, { server_id: id, state: demoServerState[id] || "stopped",
        ...(id === 5 ? { hytale_update: demoHytaleUpdate } : {}),
        ...(id === 6 ? { terraria_world_available: demoProjectFiles(id).some(({ path }) => path === demoTerrariaConfig(id).world) } : {}) }])) };
    case "/server/status": return { server_id: demoOverviewServerId, state: demoServerState[demoOverviewServerId] || "stopped" };
    case "/server/console/history": return DEMO_CONSOLE.slice(-CONSOLE_LINE_LIMIT);
    case "/overview": return {
      state: demoServerState[demoOverviewServerId] || "stopped",
      version: (SCREENSHOT_MODE ? "0.3.1-rc.10" : "0.3.1-rc.10-demo"),
      instance: [...DEMO_SERVERS, ...DEMO_RECENT_SERVERS].find((server) => server.id === demoOverviewServerId) || DEMO_SERVERS[0],
      motd: (SCREENSHOT_MODE ? "Welcome to Bio Survival" : "A precise Bonghos local demo"),
      playit_address: DEMO_PLAYIT.enabled ? demoPlayitConfig().connections.find((row) => row.server_id === demoOverviewServerId)?.public_address : "",
      lan_ip: "192.168.1.42",
      port: serverGameType(DEMO_SERVERS.find((server) => server.id === demoOverviewServerId) || {}) === "minecraft-bedrock-vanilla"
        ? demoBedrockConfig(demoOverviewServerId)["server-port"] : "25565",
      endpoints: serverGameType(DEMO_SERVERS.find((server) => server.id === demoOverviewServerId) || {}) === "terraria-vanilla"
        ? [{ protocol: "tcp", port: Number(demoTerrariaConfig(demoOverviewServerId).port) }] : [],
      max_players: demoOverviewServerId === 6 ? demoTerrariaConfig(demoOverviewServerId).maxplayers : "20",
      last_backup: { created_at: new Date(Date.now() - 5 * 3600000).toISOString() },
      next_schedule_at: new Date(Date.now() + 3 * 3600000).toISOString(),
      sample: demoServerState[demoOverviewServerId] !== "running"
        ? { ...DEMO_METRICS[DEMO_METRICS.length - 1], java_pid: null, uptime_seconds: 0, online_players: 0 }
        : DEMO_METRICS[DEMO_METRICS.length - 1],
    };
    case "/host": return {
      bind_address: "127.0.0.1", lan_bind_address: "192.168.1.42", lan_ip: "192.168.1.42",
      port: 8080, direct_lan_address: "192.168.1.42:8080", home: (SCREENSHOT_MODE ? "/home/klaude/bonghos" : "/home/demo/bonghos"),
      session_hours: 72,
      metrics_interval_seconds: 10,
      mem_total: 32 * 1024 * 1024 * 1024, mem_available: 18 * 1024 * 1024 * 1024,
      disk_total: 512 * 1024 * 1024 * 1024, disk_free: 186 * 1024 * 1024 * 1024,
      load1: 0.82, systemd: true, service_bonghos_name: "bonghos.service", service_bonghos_state: "active",
      running_servers: Object.values(demoServerState).filter((state) => state === "running").length,
      version: (SCREENSHOT_MODE ? "0.3.1-rc.10" : "0.3.1-rc.10-demo"),
      note: "Demo data only. Local listening does not prove public accessibility.",
    };
    case "/system/update": return { current: "0.3.1-rc.10", channel: "prerelease" };
    case "/events": return { events: [
      { occurred_at: new Date(Date.now() - 9 * 60000).toISOString(), severity: "info", message: "Server reached ready state" },
      { occurred_at: new Date(Date.now() - 22 * 60000).toISOString(), severity: "warning", message: "Backup verification took longer than usual" },
      { occurred_at: new Date(Date.now() - 48 * 60000).toISOString(), severity: "info", message: "Scheduled restart completed" },
    ] };
    case "/metrics": return DEMO_METRICS;
    case "/metrics/storage": {
      const sample = DEMO_METRICS[DEMO_METRICS.length - 1];
      return {
        collected_at: new Date().toISOString(),
        disk_total: sample.disk_total,
        disk_free: sample.disk_free,
        bonghos_dir_bytes: sample.bonghos_dir_bytes,
        server_dir_bytes: sample.server_dir_bytes,
        backup_dir_bytes: sample.backup_dir_bytes,
        system_dir_bytes: sample.system_dir_bytes,
      };
    }
    case "/metrics/internet":
    case "/metrics/internet/refresh": {
      const checkedAt = new Date().toISOString();
      const connectionLatency = 18 + Math.sin(Date.now() / 5000) * 4;
      const httpsLatency = 32 + Math.sin(Date.now() / 9000) * 7;
      return {
        collected_at: checkedAt, status: "online",
        connection_latency_ms: connectionLatency, connection_successful_targets: 2, connection_total_targets: 2,
        connection_targets: [
          { name: "Cloudflare", reachable: true, latency_ms: connectionLatency - 1 },
          { name: "Google", reachable: true, latency_ms: connectionLatency + 1 },
        ],
        consecutive_failures: 0, reliability_successful: 10, reliability_total: 10,
        diagnostics_collected_at: checkedAt, dns_ok: true, dns_ms: 8.4,
        latency_ms: httpsLatency, successful_targets: 2, total_targets: 2,
        targets: [
          { name: "Cloudflare", reachable: true, latency_ms: httpsLatency - 2 },
          { name: "Google", reachable: true, latency_ms: httpsLatency + 2 },
        ],
      };
    }
    case "/players": return S.selectedServerId === 4 ? {
      players: [
        { username: "DemoPlayer", xuid: "123456789", bedrock_permission: "member", whitelisted: true, online: true, first_seen_at: new Date(Date.now() - 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 3600 },
      ],
      bedrock_allowlist: { enabled: true, count: 1, names: ["DemoPlayer"], empty_warning: false,
        entries: [{ name: "DemoPlayer", xuid: "123456789", ignores_player_limit: false }] },
      bedrock_permissions: [{ xuid: "123456789", permission: "member" }],
    } : { players: S.selectedServerId === 5 ? demoHytalePlayers.map((p, i) => ({
      ...p, online: demoServerState[5] === "running" && (p.online ?? i === 0),
    })) : S.selectedServerId === 6 ? demoTerrariaPlayers.map((p) => ({ ...p })) : [
      { username: "iKlaude", uuid: "03c69a88-5438-4b03-952a-17efcbcfe6f7", online: true, op: true, whitelisted: true, first_seen_at: new Date(Date.now() - 12 * 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 7342 },
      { username: SCREENSHOT_MODE ? "Notch" : "Alex", online: true, first_seen_at: new Date(Date.now() - 3 * 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 3922 },
      { username: SCREENSHOT_MODE ? "Jeb_" : "Long_Name_With_Underscores", online: true, first_seen_at: new Date(Date.now() - 7 * 86400000).toISOString(), last_seen_at: new Date().toISOString(), observed_playtime_seconds: 18422 },
      { username: SCREENSHOT_MODE ? "Steve" : "OfflineMiner", online: false, banned: true, first_seen_at: new Date(Date.now() - 20 * 86400000).toISOString(), last_seen_at: new Date(Date.now() - 86400000).toISOString(), observed_playtime_seconds: 7521 },
    ] };
    case "/files": {
      if (query.get("root") === "servers") {
        return registeredServerFolders(query.get("path") || "", DEMO_SERVERS);
      }
      const path = query.get("path") || "";
      const prefix = path ? path + "/" : "";
      return demoProjectFiles(Number(query.get("server_id")) || demoOverviewServerId)
        .filter((entry) => entry.path.startsWith(prefix) && entry.path !== path && !entry.path.slice(prefix.length).includes("/"))
        .map((entry) => ({ ...entry, name: entry.path.slice(prefix.length) }));
    }
    case "/files/path": {
      const rel = (query.get("path") || "").replace(/^\/+|\/+$/g, "");
      if (query.get("root") === "servers") {
        return { path: (SCREENSHOT_MODE ? "/home/klaude/bonghos/servers" : "/home/demo/bonghos/servers") + (rel ? "/" + rel : "") };
      }
      const server = DEMO_SERVERS.find((entry) => entry.id === (Number(query.get("server_id")) || demoOverviewServerId));
      const dir = String(server?.server_directory || "servers/demo").replace(/\\/g, "/").replace(/\/+$/, "");
      const base = dir.startsWith("/") ? dir : (SCREENSHOT_MODE ? "/home/klaude/bonghos/" : "/home/demo/bonghos/") + dir;
      return { path: base + (rel ? "/" + rel : "") };
    }
    case "/files/upload": throw new Error("File uploads are unavailable in demo mode.");
    case "/files/content": {
      const serverId = Number(query.get("server_id")) || demoOverviewServerId;
      const server = DEMO_SERVERS.find((entry) => entry.id === serverId);
      if (server && serverGameType(server) === "minecraft-bedrock-vanilla") {
        const path = query.get("path");
        if (path === "allowlist.json") return { content: JSON.stringify([{ name: "DemoPlayer", ignoresPlayerLimit: false }], null, 2) + "\n" };
        if (path === "permissions.json") return { content: JSON.stringify([{ permission: "member", xuid: "123456789" }], null, 2) + "\n" };
        if (path === "server.properties") {
          const lines = Object.entries(demoBedrockConfig(serverId)).map(([key, value]) => `${key}=${value}\n`);
          return { content: lines.join("") };
        }
      }
      if (server && serverGameType(server) === "hytale") {
        const path = method === "POST" ? opts.json?.path : query.get("path");
        const key = serverId + "/" + path;
        if (method === "POST" && ["Server/config.json", "hytale-network.properties", "Server/universe/worlds/default/config.json"].includes(path)) {
          demoHytaleFileContents.set(key, opts.json.content);
          return { ok: true };
        }
        if (demoHytaleFileContents.has(key)) return { content: demoHytaleFileContents.get(key) };
        if (path === "Server/config.json") return { content: JSON.stringify({
          ServerName: server.display_name, MOTD: "", Password: "", MaxPlayers: 20, MaxViewRadius: 12,
          RequireJoinPermission: false, Defaults: { World: "default", GameMode: "Adventure", HardcoreMode: "None" },
        }, null, 2) + "\n" };
        if (path === "hytale-network.properties") return { content: "port=" + (server.demo_hytale_port || "5520") + "\nbind-address=0.0.0.0\n" };
        if (path === "Server/universe/worlds/default/config.json") return { content: JSON.stringify({
          IsPvpEnabled: false, IsFallDamageEnabled: true, IsSpawningNPC: true, IsAllNPCFrozen: false,
        }, null, 2) + "\n" };
      }
      if (server && serverGameType(server) === "terraria-vanilla") {
        if (query.get("path") === "serverconfig.txt") {
          return { content: Object.entries(demoTerrariaConfig(serverId)).map(([key, value]) => `${key}=${value}\n`).join("") };
        }
        if (query.get("path") === "banlist.txt") return { content: "" };
      }
      if (["ops.json", "whitelist.json"].includes(query.get("path"))) return { content: "[]\n" };
      return { content: "motd=Welcome to Bio Survival\nserver-port=25565\nmax-players=20\n" };
    }
    case "/configuration/secrets": return { secrets: { "rcon.password": "demo-rcon-secret" } };
    case "/configuration": {
      const instance = DEMO_SERVERS.find((server) => server.id === Number(query.get("server_id"))) || DEMO_SERVERS[0];
      if (serverGameType(instance) === "terraria-vanilla") {
        const properties = { ...demoTerrariaConfig(instance.id) };
        return { instance, eula: true, has_java: false, properties, limits: { ...demoLimitsView(), idle_supported: false, idle: { enabled: false, state: "off", players: -1, supported: false } },
          terraria_world_exists: true,
          configuration_files: ["serverconfig.txt", "banlist.txt"],
          world_files: demoProjectFiles(instance.id).filter(({ path }) => path.endsWith(".wld")).map(({ path }) => path) };
      }
      if (serverGameType(instance) === "minecraft-bedrock-vanilla") {
        return { instance, eula: true, has_java: false, properties: demoBedrockConfig(instance.id), limits: demoLimitsView(),
          editor_fields: demoEditorFields(true), world_exists: true,
          locked_keys: ["level-name", "level-seed"],
          bedrock_allowlist: { enabled: true, count: 1, names: ["DemoPlayer"], empty_warning: false,
            entries: [{ name: "DemoPlayer", xuid: "123456789", ignores_player_limit: false }] },
          bedrock_permissions: [{ xuid: "123456789", permission: "member" }],
          bedrock_packs: demoBedrockPacks,
          bedrock_scale_presets: demoBedrockScalePresets,
          bedrock_scale_current: demoBedrockScalePresets.find((preset) =>
            Object.entries(preset.properties).every(([k, v]) => demoBedrockConfig(instance.id)[k] === v))?.id || "",
          bedrock_network: { transport: "", transport_state: "unknown", server_udp_ports: "", udp_state: "unknown",
            server_public_ip: "", public_ip_state: "unknown", deployment: "unknown", playit_supported: false,
            playit_note: "Playit supports Bedrock tunnels. The managed Bedrock (UDP) preset needs transport=raknet. NetherNet needs Playit's experimental NetherNet tunnel plus WaterdogPE, which Bonghos does not manage yet.",
            notes: ["Transport is not set, so the server default applies. Set nethernet or raknet to change it.",
              "UDP ports are not set. Bonghos does not pin them; set a value only for a fixed port mapping.",
              "Set server-public-ip to the advertised address behind NAT."] } };
      }
      if (serverGameType(instance) === "hytale") {
        return {
          instance, eula: true, has_java: true, limits: { ...demoLimitsView(), idle_supported: false, idle: { enabled: false, state: "off", players: -1, supported: false } },
          java: [{ path: "/usr/lib/jvm/temurin-25-jdk-amd64/bin/java", version: "25" }],
          configuration_files: ["Server/config.json", "hytale-network.properties", "Server/universe/worlds/default/config.json"],
        };
      }
      return {
        eula: true,
        instance, limits: demoLimitsView(),
        jvm: { xms: "2G", xmx: "6G", source_file: "user_jvm_args.txt", source_kind: "jvm_args_file", editable: true },
        scripts: [{ path: "run.sh", modloader: "forge", score: 98 }],
        java: [{ path: "/usr/lib/jvm/java-21-openjdk/bin/java", version: "21" }],
        properties: { motd: (SCREENSHOT_MODE ? "Welcome to Bio Survival" : "A precise Bonghos local demo"), "level-name": "world", "level-seed": "12345", "level-type": "minecraft:normal", "generator-settings": "", hardcore: "false", "generate-structures": "true", "server-port": "25565", "max-players": "20", difficulty: "normal", gamemode: "survival", "force-gamemode": "false", "white-list": "false", "enforce-whitelist": "false", pvp: "true", "view-distance": "10", "simulation-distance": "10", "spawn-protection": "16", "max-world-size": "29999984", "op-permission-level": "4", "allow-flight": "false", "allow-nether": "true", "spawn-monsters": "true", "enable-command-block": "false", "hide-online-players": "false", "online-mode": "true", "rcon.password": "••••••••" },
        editor_fields: demoEditorFields(false), world_exists: true,
        locked_keys: ["level-name", "level-seed", "level-type", "generator-settings", "hardcore", "generate-structures"],
        secret_keys: ["rcon.password"], minecraft_version: "1.20.1",
        ...(serverGameType(instance) === "minecraft-java-paper" ? { paper: { build: 60, channel: "STABLE", minecraft_version: "1.21.8",
          note: "Pinned Paper build, SHA-256 verified. Edit Paper YAML in Files; plugins are jars in plugins/." } } : {}),
        java_requirement: { state: "supported", major: 17, minecraft_version: "1.20.1",
          note: "Automatic uses Java 17 for Minecraft 1.20.1. An explicit selection below is preserved." },
        capabilities: { pvp_property: { state: "supported" }, whitelist: { state: "supported" }, transport: { state: "unsupported" } },
        gamerules: [
          { id: "keep_inventory", kind: "bool", default: "false", desired: "true", actual: "false", actual_known: true, drift: true },
          { id: "mob_griefing", kind: "bool", default: "true", actual: "true", actual_known: true },
          { id: "random_tick_speed", kind: "int", default: "3", min: 0, max: 10000, actual_known: false },
        ], version_confidence: "confirmed",
      };
    }
    case "/backups": return [
      { backup_id: SCREENSHOT_MODE ? "bio-survival-full-20261229-0331" : "demo-full-20260803-1900", backup_type: "full_server", consistency_mode: "online", trigger_type: "manual", compressed_size: 4620000000, verification_status: "verified", created_at: new Date(Date.now() - 5 * 3600000).toISOString(), protected: true, secret_bearing: true },
      { backup_id: SCREENSHOT_MODE ? "bio-survival-world-20261228-0331" : "demo-world-20260802-0400", backup_type: "world_and_player_data", consistency_mode: "offline", trigger_type: "schedule", compressed_size: 2110000000, verification_status: "verified", created_at: new Date(Date.now() - 29 * 3600000).toISOString(), protected: false },
    ];
    case "/backups/storage": return { path: (SCREENSHOT_MODE ? "/home/klaude/bonghos/backups" : "/home/demo/bonghos/backups"), external: false, included_in_bonghos_size: true };
    case "/schedules": return [
      { id: 1, name: "Nightly verified backup", enabled: true, action: "backup", schedule_type: "daily", schedule_expression: "04:00", timezone: "Asia/Phnom_Penh", next_run_at: new Date(Date.now() + 3 * 3600000).toISOString(), last_result: "success" },
      { id: 2, name: "Weekly restart", enabled: false, action: "restart_server", schedule_type: "weekly", schedule_expression: "sun 05:00", timezone: "Asia/Phnom_Penh", next_run_at: null, last_result: "skipped" },
    ];
    case "/operations": return query.get("recent_failed") === "true" ? [] : demoMoveOperations(0, query.get("active") === "true");
    case "/activity": {
      const demoEvents = [
        { at: new Date(Date.now() - 4 * 60000).toISOString(), username: SCREENSHOT_MODE ? "klaude" : "demo-user", action: "login_success", target: "", detail: "", remote_addr: "192.168.1.24" },
        { at: new Date(Date.now() - 12 * 60000).toISOString(), username: SCREENSHOT_MODE ? "klaude" : "demo-user", action: "backup_created", target: SCREENSHOT_MODE ? "bio-survival" : "bio1", detail: "full_server verified" },
        { at: new Date(Date.now() - 46 * 60000).toISOString(), username: SCREENSHOT_MODE ? "klaude" : "demo-user", action: "configuration_saved", target: "user_jvm_args.txt", detail: "-Xmx changed to 6G" },
      ];
      const demoQuery = (query.get("q") || "").toLowerCase();
      const demoFilter = query.get("filter") || "newest";
      let demoVisible = demoEvents.filter((event) => !demoQuery
        || JSON.stringify(event).toLowerCase().includes(demoQuery));
      if (demoFilter === "security") demoVisible = demoVisible.filter(isSecurityActivity);
      if (demoFilter === "server-management") demoVisible = demoVisible.filter((event) => !isSecurityActivity(event));
      if (demoFilter === "mine") demoVisible = demoVisible.filter((event) => event.username === DEMO_ME.username);
      if (demoFilter === "oldest") demoVisible.reverse();
      const demoOffset = Math.max(0, Number(query.get("offset")) || 0);
      const demoLimit = Math.max(1, Number(query.get("limit")) || 50);
      return { events: demoVisible.slice(demoOffset, demoOffset + demoLimit), total: demoVisible.length };
    }
    case "/users": return [
      { ID: DEMO_ME.id, Username: DEMO_ME.username, Role: DEMO_ME.role, Disabled: false },
      { ID: 2, Username: "admin", Role: "admin", Disabled: false },
      { ID: 3, Username: "viewer", Role: "viewer", Disabled: true },
    ];
    case "/roles/permissions": return demoRolePermissionsPayload();
    case "/passkeys": return DEMO_PASSKEYS.map((passkey) => ({ ...passkey }));
    case "/account/recovery-codes": return DEMO_RECOVERY_CODES.map((item) => ({ ...item }));
    case "/auth/turnstile": return { enabled: false };
    case "/security/turnstile": return { enabled: false, site_key: "", secret_configured: false };
    case "/admission": return { warn_percent: 85, confirm_percent: 100, bedrock_mb: 1536,
      terraria_mb: 1024, hytale_mb: 4096, modded_mb: 4096, host_bytes: 17179869184 };
    case "/limits-settings": return { safety_ceiling_percent: 90, swap_default_mb: -1, host_ram_bytes: 17179869184, safety_ceiling_mb: 14745 };
    case "/system/startup": return { supported: true, enabled: true, detail: "Demo only. No service changes are made." };
    case "/system/lifecycle": return [];
    default: return {};
  }
}

function demoRolePermissionsPayload() {
  return {
    catalog: DEMO_PERMISSION_CATALOG.map((definition) => ({
      ...definition,
      requires: [...definition.requires],
      assignable_roles: [...definition.assignable_roles],
    })),
    roles: Object.fromEntries(["owner", "admin", "member", "viewer"].map((role) => [role, {
      permissions: [...DEMO_ROLE_PERMISSIONS[role]],
      defaults: [...DEMO_ROLE_DEFAULTS[role]],
      editable: role !== "owner",
      revision: DEMO_ROLE_REVISIONS[role],
      customized: DEMO_ROLE_CUSTOMIZED[role],
    }])),
  };
}




let pendingCSRF;
const isCSRFRejection = (status, data) => status === 403 && data?.error === "CSRF verification failed";

async function requestCSRF(refresh = false) {
  const cookie = /(?:^|;\s*)bonghos_csrf=([a-f0-9]{64})(?:;|$)/i.exec(document.cookie)?.[1];
  if (!refresh && cookie) return cookie;
  pendingCSRF ||= fetch("/api/auth/csrf", { credentials: "same-origin", cache: "no-store" })
    .then(async (response) => {
      const result = await response.json().catch(() => null);
      if (!response.ok || typeof result?.csrf !== "string" || result.csrf.length !== 64) {
        throw new Error(result?.error || "Could not refresh the request token.");
      }
      return result.csrf;
    })
    .finally(() => { pendingCSRF = null; });
  return pendingCSRF;
}

async function fetchWithCSRF(url, request) {
  const method = (request.method || "GET").toUpperCase();
  if (["GET", "HEAD", "OPTIONS"].includes(method)) return fetch(url, request);
  const headers = new Headers(request.headers);
  const send = async (refresh) => {
    headers.set("X-Bonghos-CSRF", await requestCSRF(refresh));
    return fetch(url, { ...request, headers });
  };
  let response = await send(false);
  if (response.status === 403 && isCSRFRejection(response.status, await response.clone().json().catch(() => null))) {
    response = await send(true);
  }
  return response;
}

function selectedServerAPIPath(path) {
  const url = new URL(path, location.origin);
  const explicitId = url.searchParams.get("server_id");
  const id = explicitId || S.selectedServerId;
  if (!id || url.searchParams.get("root") === "servers") return path;
  const endpoint = url.pathname.replace(/^\/server\//, "/");
  if (!/^\/(?:start|stop|restart|force-stop|status|diagnostics|command|overview|events|metrics|console\/history|players(?:\/action)?|backups(?:\/(?!(?:storage|progress)$)[^/]+(?:\/(?:verify|restore|protect))?)?|schedules(?:\/[^/]+(?:\/(?:run|history))?)?|files(?:\/[^/]+)?|configuration(?:\/[^/]+)?)$/.test(endpoint)) return path;
  url.searchParams.delete("server_id");
  return `/servers/${encodeURIComponent(id)}${endpoint}${url.search}`;
}
async function api(path, opts = {}) {
  if (DEMO_MODE) return demoApi(path, opts);
  const headers = new Headers(opts.headers);
  let body = opts.body;
  if (opts.json !== undefined) {
    headers.set("Content-Type", "application/json");
    body = JSON.stringify(opts.json);
  }
  const res = await fetchWithCSRF("/api" + selectedServerAPIPath(path), { ...opts, body, headers, credentials: "same-origin" });
  if (res.status === 401 && !path.startsWith("/auth/")) {
    showLogin();
    throw new Error("Session expired. Please sign in again.");
  }
  const text = await res.text();
  let data = null;
  if (text) {
    try { data = JSON.parse(text); } catch {
      // A successful non-JSON body means the request never reached the
      // API (SPA fallback, proxy error page). Treat it as failure, not
      // as empty data. Legitimate empty responses stay null.
      if (res.ok) throw new Error("Unexpected response from the panel. Please retry.");
    }
  }
  if (!res.ok) {
    const candidates = [data?.error, data?.message, data?.error?.message, res.statusText];
    const message = candidates.find((value) => typeof value === "string" && value.trim())?.trim()
      || `Request failed (${res.status})`;
    const error = new Error(message);
    error.status = res.status;
    error.code = data?.code || "";
    error.data = data;
    throw error;
  }
  return data;
}




const S = {
  me: null,
  servers: [],
  serversLoaded: false,
  serversError: "",
  serverStates: {},
  serverCardRequests: new Map(),
  refreshServerPortConflicts: null,
  updateServerCard: null,
  serverType: "all",
  activeId: 0,
  status: { state: "stopped" },
  ws: null,
  page: "servers",
  selectedServerId: null,
  overviewReturn: false,
  lifecyclePending: null,
  onlinePlayerCount: null,
  consoleLines: [],
  consolePaused: false,
  consoleWrap: false,
  fileEditorWrap: false,
  consoleSearch: "",
  consoleFilterMode: "all",
  consoleHistoryRequest: 0,
  commandHistory: [],
  commandHistoryAt: -1,
  perf: [],
  perfStorage: null,
  perfInternet: null,
  perfInternetHistory: [],
  perfSpeedTest: null,
  turnstile: { enabled: false },
  overviewCPUTrend: "machine",
  overviewMemoryTrend: "java",
  overviewMaxPlayers: 20,
  performanceTarget: "",
  serverTargetId: null,
  managedServerId: null,
  backupServerId: null,
  scheduleServerId: null,
  serverManagementReturn: false,
  consoleReturn: false,
  overviewFromServers: false,
  pendingFileOpen: null,
  pendingFilesPath: null,
  perfIntervalSeconds: 2,
  uptimeBase: null,
};
const can = (p) => S.me && S.me.permissions && S.me.permissions.includes(p);
const canAny = (...permissions) => permissions.some(can);

function syncCurrentUserUI() {
  if (!S.me) return;
  const whoami = $("#whoami");
  whoami.classList.toggle("hidden", DEMO_MODE && !SCREENSHOT_MODE);
  if (!DEMO_MODE || SCREENSHOT_MODE) whoami.textContent = `${asText(S.me.username)} · ${asText(S.me.role)}`;
  const banner = $("#demo-banner");
  banner?.classList.toggle("hidden", !DEMO_MODE || SCREENSHOT_MODE || demoBannerDismissed());
  const control = $("#demo-role-control");
  const select = $("#demo-role-select");
  control?.classList.toggle("hidden", !DEMO_MODE || SCREENSHOT_MODE);
  if (select && DEMO_MODE) select.value = S.me.role;
}

function changeDemoUserRole(role) {
  if (!DEMO_MODE || !DEMO_ROLES.includes(role) || role === S.me?.role) return;
  closeAllModals();
  DEMO_ME.role = role;
  DEMO_ME.permissions = [...DEMO_ROLE_PERMISSIONS[role]];
  S.me = demoUserSnapshot();

  const url = new URL(location.href);
  if (role === "owner") url.searchParams.delete("demo-role");
  else url.searchParams.set("demo-role", role);
  history.replaceState(history.state, "", url);

  syncCurrentUserUI();
  buildNav();
  if (!can("server.players.view")) S.onlinePlayerCount = null;
  navigate(pageAllowed(S.page) ? S.page : defaultPage(), { replaceHash: true });
  refreshPlayerCount();
  toast(`Demo user is now ${capitalizeFirst(role)}.`, "ok");
}

$("#demo-role-select")?.addEventListener("change", (event) =>
  changeDemoUserRole(event.currentTarget.value));

// Demo banner dismisses for this tab/session only (sessionStorage),
// so a new tab or browser session shows it again.
const DEMO_BANNER_DISMISSED_KEY = "bonghos.demo-banner-dismissed";
function demoBannerDismissed() {
  try { return sessionStorage.getItem(DEMO_BANNER_DISMISSED_KEY) === "1"; }
  catch { return false; }
}
function initDemoBanner() {
  const banner = $("#demo-banner");
  if (!banner || banner.querySelector(".demo-banner-close")) return;
  const close = el("button", {
    class: "demo-banner-close", type: "button",
    "aria-label": "Dismiss demo banner", title: "Dismiss demo banner",
    onclick: () => {
      try { sessionStorage.setItem(DEMO_BANNER_DISMISSED_KEY, "1"); } catch {}
      banner.classList.add("hidden");
    },
  }, solarIcon("close-bold"));
  banner.append(close);
}
initDemoBanner();

function currentGameType() {
  return serverGameType(S.servers.find((server) => server.id === S.selectedServerId) || {});
}

function nativeServer() {
  return ["terraria-vanilla", "minecraft-bedrock-vanilla"].includes(currentGameType());
}

function setUptimeBaseline(sample) {
  const seconds = Number(sample?.uptime_seconds);
  if (!Number.isFinite(seconds) || seconds < 0 || !(sample?.process_pid || sample?.java_pid)) {
    S.uptimeBase = null;
    return;
  }
  S.uptimeBase = {
    seconds: Math.floor(seconds),
    at: Date.now(),
    pid: sample.process_pid || sample.java_pid,
  };
}

function currentUptimeSeconds() {
  if (!S.uptimeBase) return null;
  return S.uptimeBase.seconds + Math.floor((Date.now() - S.uptimeBase.at) / 1000);
}

function updateUptimeDisplay() {
  const node = $("#uptime-value");
  if (!node) return;
  const seconds = currentUptimeSeconds();
  node.textContent = seconds === null ? "-" : fmtDur(seconds);
}

setInterval(updateUptimeDisplay, 1000);




let wsRetry = 1000;

const BASE_TOPICS = ["overview", "servers", "backups", "operations"];
const OVERVIEW_INTERVAL_SECONDS = 5;
const PERFORMANCE_STORAGE_INTERVAL_SECONDS = 15;



const PAGE_TOPICS = {
  overview: "overview_performance",
  console: "console",
  performance: "host_performance",
  players: "players",
  schedules: "schedules",
  activity: "activity",
};
let currentPageTopic = null;
let hytaleDeviceFlow = null;
const PERFORMANCE_INTERVAL_KEY = "bonghos.performance.interval";
const PERFORMANCE_INTERVAL_OPTIONS = [1, 2, 3, 5, 10, 30, 60];
let demoOverviewTimer = null;
let demoPerformanceTimer = null;
let performanceStorageRequest = 0;
let performanceStorageShowPercentage = false;
let performanceInternetRequest = 0;
let performanceInternetTimer = null;
let performanceStorageTimer = null;
let performanceInternetAbort = null;
let performanceSpeedAbort = null;
let navigationJumpStartTimer = null;
let navigationJumpTimer = null;

function savedPerformanceInterval() {
  const saved = localStorage.getItem(PERFORMANCE_INTERVAL_KEY);
  if (saved === null) return 2;
  const seconds = Number(saved);
  // Older builds stored 0 for the removed "Server default" option. Treat it
  // like any invalid value and migrate the browser to the 2-second UI default.
  return PERFORMANCE_INTERVAL_OPTIONS.includes(seconds) ? seconds : 2;
}

S.perfIntervalSeconds = savedPerformanceInterval();

function performanceSubscription() {
  return { action: "subscribe", topic: "host_performance", interval_seconds: S.perfIntervalSeconds };
}

function baseTopicSubscription(topic) {
  return { action: "subscribe", topic };
}

function pageTopicSubscription(topic) {
  if (topic === "host_performance") return performanceSubscription();
  if (topic === "overview_performance") {
    return { action: "subscribe", topic, interval_seconds: OVERVIEW_INTERVAL_SECONDS };
  }
  return { action: "subscribe", topic };
}

function baseTopicAllowed(topic) {
  if (topic === "overview_performance") return can("server.performance.view");
  if (topic === "backups") return can("server.backups.view");
  if (topic === "operations") return can("server.import.manage");
  return can("server.view");
}

function wsSend(obj) {
  if (S.ws && S.ws.readyState === WebSocket.OPEN) {
    try { S.ws.send(JSON.stringify(obj)); } catch {}
    return true;
  }
  return false;
}



function syncConsoleAuthSubscription(page = S.page) {
  const waiting = hytaleDeviceFlow && hytaleDeviceFlow.serverId === S.selectedServerId
    && ["requesting", "waiting"].includes(hytaleDeviceFlow.phase);
  wsSend({ action: can("server.console.use") && (page === "console" || waiting) ? "subscribe" : "unsubscribe", topic: "console_auth" });
}

function syncPageSubscription(page) {
  if (page !== "performance") {
    stopPerformanceInternetPolling();
    stopPerformanceStoragePolling();
    cancelPerformanceSpeedTest();
  }
  const next = document.hidden ? null : (PAGE_TOPICS[page] || null);
  syncConsoleAuthSubscription(page);
  if (next === currentPageTopic) {
    if (next) wsSend(pageTopicSubscription(next));
    syncDemoPerformanceStream();
    return;
  }
  if (currentPageTopic && !BASE_TOPICS.includes(currentPageTopic)) {
    wsSend({ action: "unsubscribe", topic: currentPageTopic });
  }
  currentPageTopic = next;
  if (next) wsSend(pageTopicSubscription(next));
  syncDemoPerformanceStream();
}

// Live samples only flow while their page is open and the tab is visible.
// Server-side history sampling is independent and keeps recording either
// way, so graphs still have history when the page is reopened. Returning
// re-subscribes, which clears the server throttle for an immediate sample.
document.addEventListener("visibilitychange", () => {
  if (document.hidden) {
    stopPerformanceInternetPolling();
    stopPerformanceStoragePolling();
    syncPageSubscription(S.page);
    return;
  }
  syncPageSubscription(S.page);
  if (S.page === "performance") {
    refreshPerformanceStorage();
    startPerformanceStoragePolling();
    startPerformanceInternetPolling();
  }
});

function connectWS() {
  if (DEMO_MODE) return;
  if (S.ws) try { S.ws.close(); } catch {}
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const endpoint = S.selectedServerId ? `/api/servers/${S.selectedServerId}/ws` : "/api/ws";
  const ws = new WebSocket(`${proto}//${location.host}${endpoint}`);
  S.ws = ws;
  ws.onopen = async () => {
    wsRetry = 1000;
    try {
      const me = await api("/auth/me");
      if (S.ws !== ws) return;
      const changed = me.role !== S.me.role || JSON.stringify(me.permissions || []) !== JSON.stringify(S.me.permissions || []);
      S.me = me;
      syncCurrentUserUI();
      if (changed) {
        closeAllModals();
        if (!can("server.console.use")) clearHytaleDeviceFlow();
        buildNav();
        if (!pageAllowed(S.page)) {
          navigate(defaultPage(), { replaceHash: true });
        } else {
          renderPage();
        }
      }
    } catch {
      if (S.ws === ws) showLogin();
      return;
    }
    // Always-on topics: status and long-running operations must keep arriving
    // whatever page is open, so an import or backup started elsewhere is seen.
    BASE_TOPICS.filter(baseTopicAllowed).forEach((topic) => wsSend(baseTopicSubscription(topic)));
    // Server-side subscriptions were lost with the old connection, so forget
    // what we think is subscribed and re-send for the current page.
    currentPageTopic = null;
    syncPageSubscription(S.page);
    if (hytaleDeviceFlow) {
      const { serverId } = hytaleDeviceFlow;
      api(`/servers/${serverId}/status`).then((status) =>
        completeHytaleDeviceFlow(serverId, status.hytale_auth)).catch(() => {});
    }
    if (S.page === "servers") refreshServerCardStates();
  };
  ws.onmessage = (ev) => {
    if (S.ws !== ws) return;
    let m; try { m = JSON.parse(ev.data); } catch { return; }
    handleEvent(m);
  };
  ws.onclose = () => {
    if (!S.me || S.ws !== ws) return;
    setTimeout(() => { if (S.me && S.ws === ws) connectWS(); }, wsRetry);
    wsRetry = Math.min(wsRetry * 2, 15000);
  };
}

function handleEvent(m) {
  const { topic, type, data } = m;
  if ((topic === "console" || topic === "console_auth") && type === "line") {
    receiveHytaleDeviceCode(m.server_id, data.line);
    if (S.page === "console") {
      S.consoleLines.push(data.line);
      trimConsoleLines();
      appendConsoleLine(data.line);
    }
  } else if (topic === "servers" && type === "server_status") {
    applyServerCardStatus(data);
    if (data.hytale_update) showHytaleUpdate(data.server_id, data.hytale_update);
  } else if (topic === "servers" && type === "hytale_update") {
    showHytaleUpdate(data.server_id, data.update);
  } else if (topic === "servers" && type === "hytale_auth") {
    completeHytaleDeviceFlow(data.server_id, data.auth);
    if (S.serverStates[data.server_id]) S.serverStates[data.server_id].hytale_auth = data.auth;
    hytaleUpdateDialogs.get(data.server_id)?.({ hytale_auth: data.auth });
    if (data.server_id === S.selectedServerId) {
      S.status.hytale_auth = data.auth;
      refreshHytaleAuthNotice();
    }
  } else if (topic === "servers" && type === "directories_changed") {
    if (S.page === "servers") renderPage();
    else refreshServers();
  } else if (type === "status") {
    S.status = data || S.status;
    updateStartNotification(S.status.server_id || S.selectedServerId, S.status.state);
    markLifecyclePendingSettled(S.status.state);
    renderStatusPill();
    refreshEULANotice();
    refreshHytaleAuthNotice();
    if (S.page === "console") {
      syncConsoleControls();
      refreshDiagnostics();
    }
    if (S.page === "overview" && !S.lifecyclePending) renderPage();
    if (S.page === "players") $(".players-table tbody")?.dispatchEvent(new Event("refresh"));
  } else if (topic === "overview" && type === "event") {
    if (S.page === "overview") renderPage();
    if (S.page === "console") refreshDiagnostics();
  } else if (type === "sample" && topic === "overview_performance") {
    updateSidebarLiveStats(data);
    if (S.page !== "overview") return;
    appendPerformanceSample(data);
    setUptimeBaseline(data);
    updateUptimeDisplay();
    updateLiveStats(data);
  } else if (type === "sample" && S.page === "performance" && topic === "host_performance") {
    applyHostPerformance(data);
  } else if (topic === "overview" && type === "players") {
    refreshOverviewPlayers();
  } else if (topic === "players") {
    if (S.page === "players") $(".players-table tbody")?.dispatchEvent(new Event("refresh"));
    else if (S.page === "overview") refreshOverviewPlayers();
    else refreshPlayerCount();
  } else if (topic === "servers" && (type === "operation" || type === "installed")) {
    updateOperation(data, type);
  } else if (topic === "operations" && type === "operation" &&
      isSetupOperation(data) && ["failed", "cancelled"].includes(data.stage)) {
    // Terminal setup failures are manager-only live; other operation
    // updates already arrive on the servers topic.
    updateOperation(data, type);
  } else if (topic === "backups") {
    if (type === "created") { toast("Backup completed: " + data.backup_id, "ok"); if (S.page === "backups") renderPage(); }
    if (type === "failed") toast("Backup failed: " + data.error, "err");
  } else if (topic === "activity" && S.page === "activity") {
    renderPage();
  }
}

function trimConsoleLines(lines = S.consoleLines) {
  if (lines.length <= CONSOLE_LINE_LIMIT) return lines;
  const trimmed = lines.slice(lines.length - CONSOLE_LINE_LIMIT);
  if (lines === S.consoleLines) S.consoleLines = trimmed;
  return trimmed;
}




const mobileNavQuery = window.matchMedia("(max-width: 980px)");
const sidebarToggle = $("#sidebar-toggle");
sidebarToggle.append(solarIcon("hamburger-menu-linear"));

function setSidebarOpen(open) {
  const app = $("#app-view");
  const sidebar = $("#app-sidebar");
  const next = !!open && mobileNavQuery.matches;
  // A closed mobile sidebar is off-canvas: keep it out of the tab order and
  // the accessibility tree, not just translated off screen.
  const closedOnMobile = mobileNavQuery.matches && !next;
  if (closedOnMobile && sidebar.contains(document.activeElement)) {
    sidebarToggle.focus({ preventScroll: true });
  }
  app.classList.toggle("sidebar-open", next);
  document.body.classList.toggle("mobile-nav-open", next);
  sidebar.inert = closedOnMobile;
  if (closedOnMobile) sidebar.setAttribute("aria-hidden", "true");
  else sidebar.removeAttribute("aria-hidden");
  sidebarToggle.setAttribute("aria-expanded", String(next));
  sidebarToggle.setAttribute("aria-label", next ? "Close navigation" : "Open navigation");
}

function closeMobileSidebar() {
  if (!$("#app-view").classList.contains("sidebar-open")) return false;
  setSidebarOpen(false);
  sidebarToggle.focus();
  return true;
}

let loginTurnstileToken = "";
let loginTurnstileWidget = null;
let loginTurnstileRender = 0;
let turnstileScriptPromise = null;

function turnstileEnabled() {
  return !DEMO_MODE && !!S.turnstile?.enabled && !!S.turnstile?.site_key;
}

function turnstileLoginBlocked() {
  return !DEMO_MODE && (!!S.turnstile?.unavailable || (turnstileEnabled() && !loginTurnstileToken));
}

function setLoginTurnstileStatus(message, tone = "") {
  const status = $("#login-turnstile-status");
  if (!status) return;
  status.textContent = message;
  status.className = "hint login-turnstile-status" + (tone ? ` is-${tone}` : "");
  $("#login-turnstile-retry")?.classList.toggle("hidden", tone !== "error");
}

function syncLoginTurnstileActions() {
  const verify = $("#login-btn");
  if (verify) verify.disabled = turnstileLoginBlocked();
  updatePasskeyAvailability();
}

function loadTurnstileScript() {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  if (turnstileScriptPromise) return turnstileScriptPromise;
  turnstileScriptPromise = new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
    script.async = true;
    script.defer = true;
    const fail = () => {
      clearTimeout(timeout);
      script.remove();
      reject(new Error("Could not load Turnstile"));
    };
    const timeout = setTimeout(fail, 12000);
    script.onload = () => {
      if (!window.turnstile) return fail();
      clearTimeout(timeout);
      resolve(window.turnstile);
    };
    script.onerror = fail;
    document.head.append(script);
  }).catch((err) => {
    turnstileScriptPromise = null;
    throw err;
  });
  return turnstileScriptPromise;
}

function clearLoginTurnstileWidget() {
  loginTurnstileRender++;
  if (loginTurnstileWidget !== null && window.turnstile) {
    try { window.turnstile.remove(loginTurnstileWidget); } catch {}
  }
  loginTurnstileWidget = null;
  loginTurnstileToken = "";
  const container = $("#login-turnstile-widget");
  if (container) container.innerHTML = "";
}

async function refreshLoginTurnstile() {
  const wrap = $("#login-turnstile");
  if (!wrap) return;
  clearLoginTurnstileWidget();
  if (DEMO_MODE) return;
  const request = loginTurnstileRender;
  S.turnstile = { unavailable: true };
  wrap.classList.remove("hidden");
  setLoginTurnstileStatus("Loading login protection…");
  syncLoginTurnstileActions();
  try {
    const config = await api("/auth/turnstile", { cache: "no-store" });
    if (request !== loginTurnstileRender) return;
    if (typeof config?.enabled !== "boolean" || (config.enabled && !config.site_key)) {
      throw new Error("Invalid login protection configuration");
    }
    S.turnstile = config;
    wrap.classList.toggle("hidden", !config.enabled);
    syncLoginTurnstileActions();
    if (!config.enabled) return;
    setLoginTurnstileStatus("Checking browser…");
    const turnstile = await loadTurnstileScript();
    if (request !== loginTurnstileRender) return;
    loginTurnstileWidget = turnstile.render("#login-turnstile-widget", {
      sitekey: config.site_key,
      action: "login",
      theme: "auto",
      appearance: "interaction-only",
      callback: (token) => {
        if (request !== loginTurnstileRender) return;
        loginTurnstileToken = token;
        setLoginTurnstileStatus("Browser verified", "ready");
        syncLoginTurnstileActions();
      },
      "expired-callback": () => {
        if (request !== loginTurnstileRender) return;
        loginTurnstileToken = "";
        setLoginTurnstileStatus("Checking browser…");
        syncLoginTurnstileActions();
      },
      "error-callback": () => {
        if (request !== loginTurnstileRender) return;
        loginTurnstileToken = "";
        setLoginTurnstileStatus("Security check unavailable. Retry, or use the panel’s configured hostname.", "error");
        syncLoginTurnstileActions();
      },
    });
  } catch {
    if (request !== loginTurnstileRender) return;
    setLoginTurnstileStatus("Login protection could not load. Retry the security check.", "error");
    syncLoginTurnstileActions();
  }
}

function consumeLoginTurnstileToken() {
  if (S.turnstile?.unavailable) throw new Error("Login protection could not load. Retry the security check.");
  if (!turnstileEnabled()) return "";
  if (!loginTurnstileToken) throw new Error("Complete the security check.");
  const token = loginTurnstileToken;
  loginTurnstileToken = "";
  syncLoginTurnstileActions();
  return token;
}

function resetLoginTurnstile() {
  if (S.me || !turnstileEnabled() || loginTurnstileWidget === null) return;
  loginTurnstileToken = "";
  setLoginTurnstileStatus("Checking browser…");
  try { window.turnstile.reset(loginTurnstileWidget); }
  catch { setLoginTurnstileStatus("Security check unavailable. Retry the security check.", "error"); }
  syncLoginTurnstileActions();
}

sidebarToggle.addEventListener("click", () =>
  setSidebarOpen(!$("#app-view").classList.contains("sidebar-open")));
$("#sidebar-scrim").addEventListener("click", closeMobileSidebar);
mobileNavQuery.addEventListener("change", () =>
  setSidebarOpen($("#app-view").classList.contains("sidebar-open")));
setSidebarOpen(false);
// The hash is the router, so the skip link focuses main directly instead of
// navigating to #main.
$("#skip-link")?.addEventListener("click", (event) => {
  event.preventDefault();
  const main = $("#main");
  main.focus({ preventScroll: true });
  main.scrollIntoView({ block: "start" });
});

// Mobile sidebar drag: pull from the left edge to open, swipe the open
// sidebar (or scrim) left to close. The sidebar follows the finger
// exactly; on release it settles to whichever side is nearest, with no
// flick/magnetic pull. Vertical movement keeps scrolling
// (touch-action: pan-y in CSS); a mostly-vertical gesture aborts the
// drag before it starts.
const SIDEBAR_EDGE_WIDTH = 20;
let sidebarDrag = null;
let suppressSidebarClick = false;

function sidebarDragProgress(drag, clientX) {
  const delta = clientX - drag.startX;
  const base = drag.wasOpen ? drag.width : 0;
  return Math.min(1, Math.max(0, (base + delta) / drag.width));
}

function applySidebarDrag(progress) {
  const sidebar = $("#app-sidebar");
  const scrim = $("#sidebar-scrim");
  const width = sidebar.offsetWidth;
  sidebar.style.transform = `translateX(${(progress - 1) * width}px)`;
  scrim.style.opacity = String(0.56 * progress);
}

function endSidebarDrag(open) {
  const app = $("#app-view");
  const sidebar = $("#app-sidebar");
  const scrim = $("#sidebar-scrim");
  sidebarDrag = null;
  // No magnetic pull: settle to the nearest side; clearing the inline
  // transform below lets the CSS transition animate the rest of the
  // way, and visibility flips only after the slide finishes.
  setSidebarOpen(open);
  app.classList.remove("sidebar-dragging");
  sidebar.style.transform = "";
  scrim.style.opacity = "";
}

function onSidebarPointerDown(event) {
  if (!mobileNavQuery.matches || event.pointerType !== "touch" || sidebarDrag) return;
  const app = $("#app-view");
  if (app.classList.contains("hidden")) return;
  const wasOpen = app.classList.contains("sidebar-open");
  const onSidebarOrScrim = event.target.closest?.("#app-sidebar, #sidebar-scrim");
  if (!wasOpen && event.clientX > SIDEBAR_EDGE_WIDTH) return;
  if (wasOpen && !onSidebarOrScrim) return;
  if (document.querySelector("#modal-host .overlay")) return;
  sidebarDrag = {
    pointerId: event.pointerId,
    startX: event.clientX,
    startY: event.clientY,
    wasOpen,
    onScrim: !!event.target.closest?.("#sidebar-scrim"),
    width: $("#app-sidebar").offsetWidth || 300,
    active: false,
  };
}

function onSidebarPointerMove(event) {
  const drag = sidebarDrag;
  if (!drag || event.pointerId !== drag.pointerId) return;
  const dx = event.clientX - drag.startX;
  const dy = event.clientY - drag.startY;
  if (!drag.active) {
    if (Math.abs(dy) > 10 && Math.abs(dy) >= Math.abs(dx)) { sidebarDrag = null; return; }
    if (Math.abs(dx) < 8) return;
    // Opening needs a rightward pull, closing a leftward swipe.
    if (!drag.wasOpen && dx < 0) { sidebarDrag = null; return; }
    if (drag.wasOpen && dx > 0) { sidebarDrag = null; return; }
    drag.active = true;
    drag.startX += dx > 0 ? 8 : -8; // no jump when the drag activates
    $("#app-view").classList.add("sidebar-dragging");
    document.body.classList.add("mobile-nav-open");
  }
  applySidebarDrag(sidebarDragProgress(drag, event.clientX));
}

function onSidebarPointerEnd(event) {
  const drag = sidebarDrag;
  if (!drag || event.pointerId !== drag.pointerId) return;
  // A tap on the scrim closes immediately, without waiting for the
  // click event: after a pull-open drag the browser may not fire a
  // click for the drag itself, so the post-drag click suppression
  // below used to eat the first outside tap instead (two taps to
  // close). Small movement still counts as a tap, not a swipe.
  const tapOnScrim = drag.wasOpen && drag.onScrim &&
    Math.abs(event.clientX - drag.startX) < 24 &&
    Math.abs(event.clientY - drag.startY) < 24;
  if (!drag.active) {
    sidebarDrag = null;
    if (tapOnScrim) closeMobileSidebar();
    return;
  }
  suppressSidebarClick = true;
  setTimeout(() => { suppressSidebarClick = false; }, 350);
  if (tapOnScrim) { endSidebarDrag(false); sidebarToggle.focus(); return; }
  // Settle to the nearest side only; no flick velocity, so a short
  // drag released early falls back instead of being pulled open.
  endSidebarDrag(sidebarDragProgress(drag, event.clientX) > 0.5);
}

document.addEventListener("pointerdown", (event) => {
  // The click a finished drag generates fires before any new
  // pointerdown, so a fresh touch means suppression has done its
  // job; never let it swallow the next real tap.
  suppressSidebarClick = false;
  onSidebarPointerDown(event);
}, { passive: true });
document.addEventListener("pointermove", onSidebarPointerMove, { passive: true });
document.addEventListener("pointerup", onSidebarPointerEnd, { passive: true });
document.addEventListener("pointercancel", onSidebarPointerEnd, { passive: true });
document.addEventListener("click", (event) => {
  if (!suppressSidebarClick) return;
  suppressSidebarClick = false;
  event.preventDefault();
  event.stopPropagation();
}, true);

// Join the static login password input to its eye toggle once.
if ($("#login-pass") && !$("#login-pass").closest(".password-field")) passwordField($("#login-pass"));

function showLogin() {
  clearHytaleDeviceFlow();
  clearUnsavedChangesGuard();
  activeOperations.clear();
  document.title = "Sign in · Bonghos";
  setSidebarOpen(false);
  stopPerformanceInternetPolling();
  cancelPerformanceSpeedTest();
  S.me = null;
  S.selectedServerId = null;
  if (S.ws) try { S.ws.close(); } catch {}
  $("#app-view").classList.add("hidden");
  $("#login-view").classList.remove("hidden");
  loginStep(1);
  updatePasskeyAvailability();
  refreshLoginTurnstile();
}

function updatePasskeyAvailability() {
  const button = $("#login-passkey");
  if (!button) return;
  const available = DEMO_MODE || passkeysSupported();
  button.disabled = !available || turnstileLoginBlocked();
  button.title = available ? "Use a passkey, another device, or a security key" : "Passkeys require a supported browser over HTTPS or localhost";
}




let loginCodeMode = "totp";

function setLoginCodeMode(mode, focus = true) {
  loginCodeMode = mode === "recovery" ? "recovery" : "totp";
  const recovery = loginCodeMode === "recovery";
  $("#login-totp-mode")?.classList.toggle("hidden", recovery);
  $("#login-recovery-mode")?.classList.toggle("hidden", !recovery);
  const totpInput = $("#login-code"), recoveryInput = $("#login-recovery");
  if (totpInput) totpInput.disabled = recovery;
  if (recoveryInput) recoveryInput.disabled = !recovery;
  const switcher = $("#login-code-mode");
  if (switcher) switcher.textContent = recovery ? "Use an authenticator code" : "Use a recovery code";
  $("#login-step-2 .otp-wrap")?.classList.remove("error");
  $("#login-recovery")?.classList.remove("error");
  if (focus) setTimeout(() => (recovery ? $("#login-recovery") : $("#login-code"))?.focus(), 30);
}

function normalizeRecoveryCode(value) {
  const compact = String(value || "").toLowerCase().replace(/[^0-9a-f]/g, "").slice(0, 20);
  return compact.match(/.{1,5}/g)?.join("-") || "";
}

function currentLoginCode() {
  const input = loginCodeMode === "recovery" ? $("#login-recovery") : $("#login-code");
  return (input?.value || "").trim();
}

function loginStep(n) {
  const s1 = $("#login-step-1"), s2 = $("#login-step-2");
  if (!s1 || !s2) return;
  s1.classList.toggle("hidden", n !== 1);
  s2.classList.toggle("hidden", n !== 2);
  $("#login-error").classList.add("hidden");
  $(".otp-wrap")?.classList.remove("error");
  if (n === 2) {
    $("#login-step-2-who").textContent = "Signing in as " + $("#login-user").value.trim();
    $("#login-code").value = DEMO_MODE && DEMO_VIEW === "login" ? "123456" : "";
    $("#login-recovery").value = "";
    setLoginCodeMode("totp", false);
    syncOTPCells();
    setTimeout(() => $("#login-code").focus(), 30);
  } else {
    setTimeout(() => $("#login-user").focus(), 30);
  }
}

function syncOTPCells(input = $("#login-code"), wrap = $(".otp-wrap")) {
  if (!input || !wrap) return;
  const code = input.value.replace(/\D/g, "").slice(0, 6);
  [...wrap.children].forEach((cell, i) => { cell.textContent = code[i] || ""; });
}

function installOTPControl(input = $("#login-code"), wrap = $(".otp-wrap")) {
  if (!input || !wrap) return;
  wrap.addEventListener("click", () => input.focus());
  input.addEventListener("focus", () => wrap.classList.add("focus"));
  input.addEventListener("blur", () => wrap.classList.remove("focus"));
  input.addEventListener("input", () => {
    input.value = input.value.replace(/\D/g, "").slice(0, 6);
    syncOTPCells(input, wrap);
  });
  input.addEventListener("paste", () => setTimeout(() => syncOTPCells(input, wrap), 0));
  syncOTPCells(input, wrap);
}

async function boot() {
  if (DEMO_MODE) {
    if (DEMO_VIEW === "login") {
      showLogin();
      if (SCREENSHOT_MODE) {
        $("#login-user").value = "klaude";
      } else {
        $("#login-form > .muted").textContent = "Demo sign-in · use any non-empty credentials and authenticator code.";
        $("#login-user").value = "demo-user";
        $("#login-pass").value = "demo-password";
      }
      return;
    }
    if (SCREENSHOT_MODE && DEMO_VIEW === "account") DEMO_ME.permissions = [];
    S.me = demoUserSnapshot();
    S.status = { state: "running" };
    S.consoleLines = [...DEMO_CONSOLE];
    S.perf = [...DEMO_METRICS];
    enterApp();
    if (!SCREENSHOT_MODE) setTimeout(() => {
toast("Demo mode uses local mock data. No server changes are made.");
    }, 200);
    return;
  }
  await requestCSRF();
  try {
    S.me = await api("/auth/me");
    enterApp();
  } catch { showLogin(); }
}

$("#login-back").addEventListener("click", () => loginStep(1));
$("#login-turnstile-retry").addEventListener("click", refreshLoginTurnstile);

$("#login-code-mode").addEventListener("click", () => {
  setLoginCodeMode(loginCodeMode === "totp" ? "recovery" : "totp");
});

$("#login-recovery").addEventListener("input", (event) => {
  event.currentTarget.value = normalizeRecoveryCode(event.currentTarget.value);
  event.currentTarget.classList.remove("error");
});

$("#login-passkey").addEventListener("click", async () => {
  const button = $("#login-passkey");
  const errorBox = $("#login-error");
  errorBox.classList.add("hidden");
  button.disabled = true;
  try {
    if (DEMO_MODE) {
      if (SCREENSHOT_MODE && DEMO_VIEW === "account") DEMO_ME.permissions = [];
    S.me = demoUserSnapshot();
      enterApp();
      toast("Demo passkey sign-in completed locally.", "ok");
      return;
    }
    if (!passkeysSupported()) throw new Error("Passkeys require a supported browser over HTTPS or localhost.");
    const turnstileToken = consumeLoginTurnstileToken();
    const started = await api("/auth/passkey/begin", {
      method: "POST", json: { turnstile_token: turnstileToken },
    });
    const credential = await navigator.credentials.get({
      publicKey: passkeyRequestOptions(started.options.publicKey),
    });
    S.me = await api(`/auth/passkey/finish`, { headers: { "X-Bonghos-Flow": started.flow },
      method: "POST",
      json: passkeyCredentialJSON(credential),
    });
    await requestCSRF();
    enterApp();
  } catch (error) {
    errorBox.textContent = passkeyError(error, "Passkey sign-in failed.");
    errorBox.classList.remove("hidden");
  } finally {
    resetLoginTurnstile();
    updatePasskeyAvailability();
  }
});

$("#login-form").addEventListener("submit", async (e) => {
  e.preventDefault();

  // Step one never contacts the server. Nothing is checked here, so nothing
  // can be learned from how fast or how differently it responds.
  const onStepOne = $("#login-step-2").classList.contains("hidden");
  if (onStepOne) {
    const user = $("#login-user").value.trim();
    const pass = $("#login-pass").value;
    if (!user || !pass) {
      const eb = $("#login-error");
      eb.textContent = "Enter your username and password.";
      eb.classList.remove("hidden");
      return;
    }
    loginStep(2);
    return;
  }

  const btn = $("#login-btn"); btn.disabled = true;
  $("#login-error").classList.add("hidden");
  try {
    const turnstileToken = consumeLoginTurnstileToken();
    S.me = await api("/auth/login", { method: "POST", json: {
      username: $("#login-user").value.trim(),
      password: $("#login-pass").value,
      code: currentLoginCode(),
      turnstile_token: turnstileToken,
    }});
    await requestCSRF();
    $("#login-pass").value = ""; $("#login-code").value = ""; $("#login-recovery").value = "";
    enterApp();
  } catch (err) {
    const eb = $("#login-error"); eb.textContent = err.message; eb.classList.remove("hidden");
    if (loginCodeMode === "recovery") {
      $("#login-recovery").value = "";
      $("#login-recovery").classList.add("error");
      $("#login-recovery").focus();
    } else {
      $("#login-step-2 .otp-wrap")?.classList.add("error");
      $("#login-code").value = "";
      syncOTPCells();
      $("#login-code").focus();
    }
  } finally {
    resetLoginTurnstile();
    syncLoginTurnstileActions();
  }
});

$("#logout-btn").addEventListener("click", async () => {
  try { await api("/auth/logout", { method: "POST", json: {} }); } catch {}
  showLogin();
});

function enterApp() {
  S.serversLoaded = false;
  clearLoginTurnstileWidget();
  $("#login-view").classList.add("hidden");
  $("#app-view").classList.remove("hidden");
  syncCurrentUserUI();
  buildNav();
  connectWS();
  api("/operations?active=true").then((ops) => {
    for (const op of ops || []) trackActiveOperation(op);
  }).catch(() => {});
  refreshServers().then(navigateFromHash);
}




const PAGES = [
  { section: "", id: "servers", label: "Servers", icon: "server-square-linear", perm: "server.view" },
  { section: "Manage", id: "overview", label: "Overview", icon: "home-2-linear", perm: "server.view" },
  { section: "Manage", id: "console", label: "Console", icon: "command-linear", perm: "server.console.view" },
  { section: "Manage", id: "players", label: "Players", icon: "users-group-rounded-linear", perm: "server.players.view" },
  { section: "Manage", id: "files", label: "Files", icon: "folder-with-files-linear", perm: "server.files.manage" },
  { section: "Manage", id: "configuration", label: "Configuration", icon: "tuning-2-linear", perm: "server.configuration.manage" },
  { section: "Manage", id: "backups", allServers: true, label: "Backups", icon: "archive-linear", perm: "server.backups.view" },
  { section: "Manage", id: "schedules", allServers: true, label: "Schedules", icon: "calendar-linear", perm: "server.schedules.manage" },
  { section: "System", id: "performance", label: "Performance", icon: "chart-2-linear", perm: "server.performance.view" },
  { section: "System", id: "activity", label: "Activity", icon: "history-linear", perm: "activity.view" },
  { section: "System", id: "users", label: "Users", icon: "users-group-two-rounded-linear", anyPerm: ["users.manage", "Users"] },
  { section: "System", id: "settings", label: "Settings", icon: "settings-linear", anyPerm: ["host.view", "Settings", "bots.manage", "security.manage"] },
  { section: "Account", id: "account", label: "Account", icon: "key-linear", fallbackOnly: true, accountPage: true },
  { section: "Account", id: "security", label: "Security", icon: "shield-keyhole-linear", accountPage: true },
  { section: "Account", id: "appearance", label: "Appearance", icon: "sun-2-linear", accountPage: true },
];

function pageRequiresServer(page) {
  return page?.section === "Manage" && !page.allServers;
}

function buildNav() {
  const nav = $("#nav"); nav.innerHTML = "";
  let lastSection = "";
  for (const page of PAGES) {
    if (!pageAvailable(page)) continue;
    if (page.section !== lastSection) {
      const showHint = page.section === "Manage" && !S.selectedServerId && can("server.view");
      nav.append(el("div", { class: showHint ? "nav-section nav-section-with-hint" : "nav-section" },
        page.section, showHint ? el("a", {
          id: "manage-server-hint", class: "nav-select-server", href: "#servers", hidden: "",
          onclick: (event) => {
            event.preventDefault();
            S.serverType = "all";
            navigate("servers", { createServerIfEmpty: !S.servers.length });
          },
        }) : null));
      lastSection = page.section;
    }
    const disabled = pageRequiresServer(page) && !S.selectedServerId;
    const label = el("span", { class: "nav-item-label" }, page.label,
      page.id === "players"
        ? el("span", { class: "nav-player-count", id: "nav-player-count" }, `· ${S.onlinePlayerCount ?? "-"}`)
        : null);
    const openPage = () => {
      if (page.id === "files") {
        filePath = "";
        fileBrowseRoot = "project";
        fileEscapeAction = null;
        S.pendingFileOpen = null;
        S.pendingFilesPath = null;
      }
      navigate(page.id);
    };
    nav.append(el(disabled ? "div" : "a", {
      class: "nav-item" + (S.page === page.id ? " active" : ""),
      "data-page": page.id,
      href: disabled ? null : `#${page.id}`,
      tabindex: disabled ? "0" : null,
      title: disabled ? "Select a server first" : null,
      "aria-label": disabled ? `${page.label}. Select a server first` : null,
      "aria-current": S.page === page.id ? "page" : null,
      "aria-disabled": disabled ? "true" : null,
      onclick: disabled ? null : (e) => { e.preventDefault(); openPage(); },
      onkeydown: disabled ? null : (e) => {
        if (e.key === " ") { e.preventDefault(); openPage(); }
      },
    }, el("span", { class: "nav-icon", "aria-hidden": "true" }, solarIcon(page.icon)), label));
  }
  syncManageServerHint();
}

function syncManageServerHint() {
  const hint = $("#manage-server-hint");
  if (!hint) return;
  const hasServers = S.servers.length > 0;
  hint.hidden = !S.serversLoaded || (!hasServers && !can("server.import.manage"));
  hint.textContent = hasServers ? "Select a server" : "Create a server";
}

function setOnlinePlayerCount(players) {
  S.onlinePlayerCount = (players || []).filter((player) => player.online).length;
  const count = $("#nav-player-count");
  if (count) count.textContent = `· ${S.onlinePlayerCount}`;
}

function updateSidebarLiveStats(sample) {
  const onlinePlayers = Number(sample?.online_players);
  if (!Number.isFinite(onlinePlayers) || onlinePlayers < 0) return;
  S.onlinePlayerCount = Math.floor(onlinePlayers);
  const count = $("#nav-player-count");
  if (count) count.textContent = `· ${S.onlinePlayerCount}`;
}

async function refreshPlayerCount() {
  if (!can("server.players.view")) return;
  const selectedId = S.selectedServerId;
  if (!selectedId) return;
  try {
    const data = await api("/players");
    if (selectedId === S.selectedServerId) setOnlinePlayerCount(data.players || []);
  } catch {}
}

async function refreshOverviewPlayers() {
  if (S.page !== "overview" || !can("server.players.view")) return;
  const selectedId = S.selectedServerId;
  const card = $("#overview-player-summary");
  if (!card) return;
  try {
    const players = (await api("/players")).players || [];
    if (S.page !== "overview" || S.selectedServerId !== selectedId || !card.isConnected) return;
    setOnlinePlayerCount(players);
    const onlinePlayers = players.filter((player) => player.online);
    card.replaceWith(playerSummaryCard(onlinePlayers, onlinePlayers.length, S.overviewMaxPlayers));
  } catch {}
}

function pageAllowed(page) {
  const entry = PAGES.find((p) => p.id === page);
  return !!entry && pageAvailable(entry);
}

function defaultPage() {
  if (!hasPrimaryPage()) return "account";
  return (PAGES.find((page) => !page.fallbackOnly && !page.accountPage && basePageAvailable(page)) || PAGES.find(pageAvailable) || PAGES[0]).id;
}

function pageAvailable(page) {
  if (page.fallbackOnly) return !hasPrimaryPage();
  return basePageAvailable(page);
}

function basePageAvailable(page) {
  return (!page.perm || can(page.perm)) && (!page.anyPerm || canAny(...page.anyPerm));
}

function hasPrimaryPage() {
  return PAGES.some((page) => !page.fallbackOnly && !page.accountPage && basePageAvailable(page));
}

function hashPage() {
  let page = "";
  try { page = decodeURIComponent((location.hash || "").replace(/^#/, "")).trim(); }
  catch { page = ""; }
  if (page === "settings" && !pageAllowed(page)) return "appearance";
  return pageAllowed(page) ? page : "";
}

function syncHash(page, replace) {
  const route = {
    page,
    serverId: S.selectedServerId,
    fromOverview: S.overviewReturn,
    fromServers: S.overviewFromServers || S.serverManagementReturn,
    fromConsole: S.consoleReturn,
    performanceTarget: S.performanceTarget,
    configurationTarget: S.configurationTarget,
    backupServerId: S.backupServerId,
    scheduleServerId: S.scheduleServerId,
  };
  const previous = history.state?.bonghosRoute;
  const url = new URL(location.href);
  url.hash = page;
  const samePage = location.hash === url.hash && (previous?.serverId ?? null) === route.serverId;
  const fn = replace || samePage ? "replaceState" : "pushState";
  history[fn]({ bonghosRoute: route }, "", url);
}

function selectManagedServer(server) {
  if (S.selectedServerId !== (server?.id ?? null)) {
    closeAllModals();
    clearHytaleDeviceFlow();
    S.selectedServerId = server?.id ?? null;
    if (DEMO_MODE) demoOverviewServerId = server?.id ?? 1;
    S.status = S.serverStates[server?.id] || {};
    S.onlinePlayerCount = null;
    S.lifecyclePending = null;
    S.consoleLines = [];
    S.consoleHistoryRequest++;
    if (S.page !== "performance") S.perf = [];
    renderServerPicker();
    buildNav();
    connectWS();
  }
  if (server) refreshPlayerCount();
}

function openServerOverview(server) {
  selectManagedServer(server);
  navigate("overview", { fromServers: true });
}

function navigate(page, opts = {}) {
  let next = pageAllowed(page) ? page : defaultPage();
  if (!opts.skipUnsavedGuard && unsavedChangesLabel()) {
    // A hash restore for the page already on screen is not a departure.
    if (next === S.page && opts.replaceHash) return;
    const restoreHash = () => {
      S.pendingFileOpen = null;
      S.pendingFilesPath = null;
      if (location.hash !== `#${S.page}`) {
        const url = new URL(location.href);
        url.hash = S.page;
        history.replaceState(history.state, "", url);
      }
    };
    if (confirmDiscardUnsavedChanges(
      () => navigate(page, { ...opts, skipUnsavedGuard: true }), restoreHash)) {
      setSidebarOpen(false);
      return;
    }
  }
  const previousPage = S.page;
  const requiresServer = pageRequiresServer(PAGES.find((entry) => entry.id === next));
  const needsServer = requiresServer && (!S.selectedServerId || (opts.serverId && opts.fromServers));
  if (opts.restoreRoute || needsServer) {
    const server = can("server.view") && S.servers.find((entry) => entry.id === opts.serverId);
    if (server || opts.restoreRoute) selectManagedServer(server);
    if (requiresServer && !server) {
      next = defaultPage();
      opts = { ...opts, replaceHash: true };
    }
  }
  S.page = next;
  S.performanceTarget = next === "performance" ? (opts.performanceTarget || "") : "";
  S.configurationTarget = next === "configuration" ? (opts.configurationTarget || "") : "";
  S.serverTargetId = next === "servers" ? (opts.serverTargetId ?? null) : null;
  S.managedServerId = next === "files" || next === "configuration" ? (opts.serverId ?? S.selectedServerId) : null;
  S.backupServerId = next === "backups" ? (opts.restoreRoute ? (opts.backupServerId ?? null) : (opts.fromServers ? opts.serverId : null)) : null;
  S.scheduleServerId = next === "schedules" ? (opts.restoreRoute ? (opts.scheduleServerId ?? null) : (opts.fromServers ? opts.serverId : null)) : null;
  S.overviewReturn = !!opts.fromOverview && (next === "players" || next === "servers" || next === "configuration" || next === "performance");
  S.overviewFromServers = !!opts.fromServers && next === "overview";
  S.serverManagementReturn = !!opts.fromServers && (next === "files" || next === "configuration");
  S.consoleReturn = !!opts.fromConsole && (next === "servers" || next === "files" || next === "configuration");
  setSidebarOpen(false);
  syncHash(next, !!opts.replaceHash);
  syncPageSubscription(next);
  document.querySelectorAll(".nav-item").forEach((n) => {
    const active = n.dataset.page === next;
    n.classList.toggle("active", active);
    if (active) n.setAttribute("aria-current", "page");
    else n.removeAttribute("aria-current");
  });
  document.title = `${PAGES.find((entry) => entry.id === next)?.label || "Bonghos"} · Bonghos`;
  renderGlobalOpsTray();
  if (previousPage === "overview" && next === "overview") {
    renderPage();
    return;
  }
  const previous = $("#main");
  const main = previous.cloneNode(false);
  main.classList.remove("overview-switching");
  main.removeAttribute("aria-busy");
  const title = PAGES.find((entry) => entry.id === next)?.label || "Bonghos";
  const loadingBack = next === "overview" ? overviewBackButton() : null;
  main.append(pageHeader(title, null, [], loadingBack), el("p", { class: "muted", role: "status" }, "Loading…"));
  // Async renderers on the previous page can no longer replace this view.
  clearScreenCaption(previous);
  previous.replaceWith(main);
  if (previousPage && previousPage !== next) {
    main.setAttribute("tabindex", "-1");
    main.setAttribute("aria-label", title);
    main.focus({ preventScroll: true });
  }
  renderPage({ createServerIfEmpty: opts.createServerIfEmpty });
}

function serverScopedPath(path) {
  if (!S.managedServerId) return path;
  return `${path}${path.includes("?") ? "&" : "?"}server_id=${encodeURIComponent(S.managedServerId)}`;
}

let lastHashNavigation = { key: "", at: 0 };
function navigateFromHash() {
  if (!S.me) return;
  const key = `${location.hash}|${JSON.stringify(history.state?.bonghosRoute || null)}|${history.length}`;
  const now = performance.now();
  if (key === lastHashNavigation.key && now - lastHashNavigation.at < 50) return;
  lastHashNavigation = { key, at: now };
  closeAllModals();
  const page = hashPage();
  const route = history.state?.bonghosRoute;
  const restoreRoute = !!page && route?.page === page;
  navigate(page || defaultPage(), { ...(restoreRoute ? route : {}), restoreRoute, replaceHash: true });
}

window.addEventListener("hashchange", navigateFromHash);
window.addEventListener("popstate", navigateFromHash);

let serverSelectionEscapeAction = null;

function escapeBack() {
  if (S.me && S.page === "servers" && serverSelectionEscapeAction?.()) return true;
  if (!S.me || S.page !== "files" || !fileEscapeAction) return false;
  fileEscapeAction();
  return true;
}

document.addEventListener("keydown", (event) => {
  if (event.defaultPrevented) return;
  if (event.key === "Escape") {
    if (closeActiveModal() || closeMobileSidebar() || escapeBack()) event.preventDefault();
  } else if (event.key === "Tab" && modalStack.length) {
    const { overlay } = modalStack.at(-1);
    const controls = modalFocusables(overlay);
    const focused = document.activeElement;
    const atBoundary = event.shiftKey ? focused === controls[0] : focused === controls.at(-1);
    if (!controls.includes(focused) || atBoundary) {
      event.preventDefault();
      ((event.shiftKey ? controls.at(-1) : controls[0]) || overlay.firstElementChild).focus();
    }
  }
});

const blockedServerStarts = new Set();
const isPortConflict = (error) => error.status === 409 &&
  (/^(tcp|udp) port \d+ also belongs to running server /i.test(error.message) ||
   /^cannot bind (tcp|udp)[46]? \S+:.*address already in use/i.test(error.message));
const startNotifications = new Map();
const stopNotifications = new Map();

function lifecycleToastMessage(action, name) {
  return [el("div", {}, action), el("div", { class: "server-name toast-server-name", title: name }, serverNameTrack(name))];
}

function stopNotification(server) {
  if (!server?.id) return;
  stopNotifications.set(String(server.id), server.display_name || server.slug || "Server");
  toast(lifecycleToastMessage("Stopping", stopNotifications.get(String(server.id))));
}

function startNotification(server) {
  if (!server?.id) return;
  const name = server.display_name || server.slug || "Server";
  if (S.serverStates[server.id]?.state === "running" ||
      (server.id === S.selectedServerId && S.status.state === "running")) {
    toast(lifecycleToastMessage("Started", name), "ok");
    return;
  }
  startNotifications.set(String(server.id), name);
  toast(lifecycleToastMessage("Starting", name));
}

function startupErrorMessage(error) {
  if (error.status !== 409) return error.message;
  const managed = /^(tcp|udp) port (\d+) also belongs to running server (.+)$/is.exec(error.message);
  if (managed) {
    const [, protocol, port, server] = managed;
    return [
      protocol.toUpperCase() + " port " + port + " is in use by " + server + ".",
      " Stop that server or change this server’s port.",
    ];
  }
  const occupied = /^cannot bind (tcp|udp)[46]? (\S+):.*address already in use/i.exec(error.message);
  if (occupied) {
    const [, protocol, address] = occupied;
    return protocol.toUpperCase() + " address " + address +
      " is already in use. Free that address or change this server’s port.";
  }
  return error.message;
}

function updateStartNotification(id, state) {
  const key = String(id);
  if (stopNotifications.has(key) && state === "stopped") {
    toast(lifecycleToastMessage("Stopped", stopNotifications.get(key)), "stopped");
    stopNotifications.delete(key);
  }
  if (state === "crashed" || state === "failed") stopNotifications.delete(key);
  if (!startNotifications.has(key)) return;
  if (state === "running") {
    toast(lifecycleToastMessage("Started", startNotifications.get(key)), "ok");
    startNotifications.delete(key);
  } else if (state === "crashed" || state === "failed") {
    startNotifications.delete(key);
  }
}

function applyServerCardStatus(status) {
  if (!status?.server_id || !status.state) return;
  updateStartNotification(status.server_id, status.state);
  if (["starting", "running", "restarting"].includes(status.state)) blockedServerStarts.delete(status.server_id);
  const previous = S.serverStates[status.server_id]?.state;
  S.serverStates[status.server_id] = status;
  if (previous !== status.state) renderStatusPill();
  if (S.page === "servers" && previous !== status.state) {
    S.updateServerCard?.(status.server_id);
    S.refreshServerPortConflicts?.();
  }
}

function applyServerCardSnapshot(states, previous) {
  for (const [id, status] of Object.entries(states || {})) {
    // A WebSocket event received while the request was in flight takes precedence.
    if (S.serverStates[id] === previous[id]) applyServerCardStatus(status);
  }
}

async function refreshServerCardStates() {
  const previous = { ...S.serverStates };
  const data = await api("/servers").catch(() => null);
  applyServerCardSnapshot(data?.states, previous);
  S.refreshServerPortConflicts?.();
}

async function refreshServers() {
  try {
    const previous = { ...S.serverStates };
    const d = await api("/servers");
    S.servers = d.servers || [];
    S.serversLoaded = true;
    S.serversError = "";
    syncManageServerHint();
    S.serverDirectories = d.directories || [];
    S.builtinServerDirectory = d.builtin_directory || "";
    S.activeId = d.active_id || 0;
    if (S.selectedServerId && can("server.view") && !S.servers.some((server) => server.id === S.selectedServerId)) {
      selectManagedServer(null);
      if (pageRequiresServer(PAGES.find((page) => page.id === S.page))) navigate("servers", { replaceHash: true });
      else syncHash(S.page, true);
    }
    applyServerCardSnapshot(d.states, previous);
    const selectedId = S.selectedServerId;
    const st = selectedId ? await api("/server/status").catch(() => null) : null;
    if (st && selectedId === S.selectedServerId) {
      S.status = st;
      if (S.page === "console") syncConsoleControls();
    }
    renderServerPicker();
  } catch (e) {
    // Keep any stale list, but mark it. An error is not an empty list.
    S.serversError = e.message || "Could not load servers.";
  }
}

function lifecyclePendingSettled(state) {
  const pending = S.lifecyclePending;
  if (!pending) return false;
  if (pending.action === "restart" && state !== pending.target) pending.departed = true;
  return state === pending.target && (pending.action !== "restart" || pending.departed);
}

function finishLifecyclePending(pending = S.lifecyclePending) {
  if (!pending || S.lifecyclePending !== pending || !pending.settled) return false;
  if (pending.completionTimer) clearTimeout(pending.completionTimer);
  S.lifecyclePending = null;
  if (S.page === "overview" || S.page === "console") renderPage();
  return true;
}

function armLifecycleCompletionFallback(pending = S.lifecyclePending) {
  if (!pending || S.lifecyclePending !== pending || !pending.settled) return;
  if (pending.completionTimer) clearTimeout(pending.completionTimer);
  const startedAt = Number(pending.cycleStartedAt) || Date.now();
  const elapsed = Math.max(0, Date.now() - startedAt);
  const remaining = LIFECYCLE_LOADING_CYCLE_MS - (elapsed % LIFECYCLE_LOADING_CYCLE_MS);
  pending.completionTimer = setTimeout(
    () => finishLifecyclePending(pending),
    remaining,
  );
}

function markLifecyclePendingSettled(state = S.status.state) {
  const pending = S.lifecyclePending;
  if (!pending || !lifecyclePendingSettled(state)) return false;
  if (!pending.settled) {
    pending.settled = true;
    armLifecycleCompletionFallback(pending);
  }
  return true;
}

function serverNameTrack(name) {
  return el("div", { class: "server-name-track" },
    el("span", { class: "server-name-text" }, name),
    el("span", { class: "server-name-text server-name-clone", "aria-hidden": "true" }, name));
}

function updateServerNameTicker(ticker) {
  if (!ticker?.isConnected) return;
  const text = ticker.querySelector(".server-name-text:not(.server-name-clone)");
  if (!text) return;
  const link = ticker.closest("a") || ticker.querySelector(".server-name-link");
  const textWidth = Math.max(text.scrollWidth, text.getBoundingClientRect().width);
  const overflowing = ticker.clientWidth > 0 && textWidth > ticker.clientWidth + 1;
  ticker.classList.toggle("is-overflowing", overflowing);
  if (overflowing) {
    const seconds = Math.max(10, (textWidth + 32) / 28);
    ticker.style.setProperty("--ticker-duration", `${seconds.toFixed(2)}s`);
    if (!link) ticker.tabIndex = 0;
  } else {
    ticker.style.removeProperty("--ticker-duration");
  }
  if (link || !overflowing) ticker.removeAttribute("tabindex");
}

let serverNameTickerResizeFrame = 0;
const serverNameTickerObserver = typeof ResizeObserver === "function"
  ? new ResizeObserver((entries, observer) => {
    for (const { target } of entries) {
      if (!target.isConnected) observer.unobserve(target);
    }
    scheduleServerNameTickerUpdate();
  })
  : null;
function scheduleServerNameTickerUpdate() {
  cancelAnimationFrame(serverNameTickerResizeFrame);
  serverNameTickerResizeFrame = requestAnimationFrame(() =>
    document.querySelectorAll(".server-name").forEach(updateServerNameTicker));
}
function observeServerNameTicker(ticker) {
  serverNameTickerObserver?.observe(ticker);
  scheduleServerNameTickerUpdate();
  document.fonts?.ready.then(scheduleServerNameTickerUpdate);
}
window.addEventListener("resize", scheduleServerNameTickerUpdate);

function renderServerPicker() {
  const host = $("#server-picker"); host.innerHTML = "";
  const header = $("#sidebar-project-header");
  header?.querySelector(":scope > .server-picker-icon")?.remove();
  const active = S.servers.find((s) => s.id === S.selectedServerId);
  const art = active ? serverCardIcon(active) : el("span", { class: "server-type-art" });
  const icon = el("span", { class: "server-status-icon server-picker-icon", "aria-hidden": "true" }, art);
  const name = active?.display_name;
  const track = active ? serverNameTrack(name) : null;
  const ticker = active ? el("div", { class: "server-name", title: name, "aria-label": name },
    can("server.view") ? el("a", {
      class: "server-name-link",
      href: "#overview",
      "aria-label": `Open overview for ${name}`,
      onclick: (event) => {
        event.preventDefault();
        navigate("overview");
      },
    }, track) : track) : el("div", { class: "server-name server-name-empty", "aria-hidden": "true" });
  header?.prepend(icon);
  host.append(
    el("div", { class: "server-picker-head" }, runningServerCountPill()),
    ticker);
  if (active) observeServerNameTicker(ticker);
}

function serverStatusBadge(state, opts = {}) {
  const status = String(state || "unknown").toLowerCase();
  const icons = { running: "play-bold", stopped: "stop-bold", observed: "eye-linear", starting: "refresh-linear",
    stopping: "stop-linear", restarting: "refresh-linear", crashed: "danger-triangle-linear" };
  const attrs = { class: `server-status-badge ${status.replace(/[^a-z0-9-]+/g, "-")} ${opts.className || ""}`.trim() };
  if (opts.id) attrs.id = opts.id;
  if (opts.title) attrs.title = opts.title;
  const icon = ["starting", "stopping"].includes(status)
    ? lifecycleLoadingIcon()
    : solarIcon(icons[status] || "danger-triangle-linear", "server-status-badge-icon");
  icon.classList.add("server-status-badge-icon");
  return el("span", attrs, icon, opts.label || capitalizeFirst(status));
}

function renderStatusPillNode(opts = {}) {
  return serverStatusBadge(S.status.state || "stopped", { id: opts.id, className: opts.compact ? "compact" : "" });
}

function capitalizeFirst(value) {
  const text = String(value || "");
  return text.charAt(0).toUpperCase() + text.slice(1);
}
function runningServerCountPill() {
  const count = S.servers.filter((server) => S.serverStates[server.id]?.state === "running").length;
  return el("span", { id: "status-pill", class: "server-status-badge running" }, `${count} Running`);
}
function renderStatusPill() {
  const p = $("#status-pill");
  if (p) p.replaceWith(runningServerCountPill());
}




async function renderPage({ createServerIfEmpty = false } = {}) {
  const main = $("#main");
  document.body.classList.toggle("security-page-active", S.page === "security");
  try {
    switch (S.page) {
      case "overview": return await pageOverview(main);
      case "console": return await pageConsole(main);
      case "players": return await pagePlayers(main);
      case "files": return await pageFiles(main);
      case "configuration": return await pageConfiguration(main);
      case "backups": return await pageBackups(main);
      case "schedules": return await pageSchedules(main);
      case "performance": return await pagePerformance(main);
      case "servers": return await pageServers(main, createServerIfEmpty);
      case "activity": return await pageActivity(main);
      case "users": return await pageUsers(main);
      case "account": return pageAccount(main);
      case "security": return await pageSecurity(main);
      case "appearance": return pageAppearance(main);
      case "settings": return await pageSettings(main);
    }
  } catch (err) {
    if (!main.isConnected) return;
    main.innerHTML = "";
    main.append(el("h1", {}, "Something went wrong"),
      el("div", { class: "alert danger", role: "alert" },
        el("span", {}, err.message || "The page could not be loaded."),
        el("button", { class: "btn ghost small", type: "button", onclick: () => renderPage() }, "Retry")));
  }
}

function overviewBackButton() {
  if (S.page === "overview" && S.overviewFromServers) return el("button", {
    class: "btn ghost page-back-button", type: "button",
    "aria-label": "Back to Servers", title: "Back to Servers",
    onclick: () => navigate("servers", { serverTargetId: S.selectedServerId }),
  }, solarIcon("arrow-left-linear"));
  if (S.consoleReturn) return el("button", {
    class: "btn ghost page-back-button", type: "button",
    "aria-label": "Back to Console", title: "Back to Console",
    onclick: () => navigate("console"),
  }, solarIcon("arrow-left-linear"));
  if (!S.overviewReturn) return null;
  return el("button", {
    class: "btn ghost page-back-button", type: "button",
    "aria-label": "Back to Overview", title: "Back to Overview",
    onclick: () => navigate("overview"),
  }, solarIcon("arrow-left-linear"));
}

function managedPageBackButton() {
  if (!S.serverManagementReturn) return overviewBackButton();
  return el("button", {
    class: "btn ghost page-back-button", type: "button",
    "aria-label": "Back to Servers", title: "Back to Servers",
    onclick: () => navigate("servers", { serverTargetId: S.managedServerId }),
  }, solarIcon("arrow-left-linear"));
}

function pageHeader(title, subtitle, actions = [], leading = null, actionClassName = "") {
  const heading = el("h1", {}, title);
  const hasSearchFilter = actions.some((action) => action?.classList?.contains("page-search-filter-controls"));
  const neighboringActionCount = actions.filter((action) => action?.matches?.("button, a")).length;
  const actionsClass = [
    "actions",
    actionClassName,
    hasSearchFilter ? "has-search-filter" : "",
    hasSearchFilter && neighboringActionCount > 1 ? "has-many-actions" : "",
  ].filter(Boolean).join(" ");
  const titleNode = leading
    ? el("div", { class: "title has-leading" },
        el("div", { class: "page-title-heading-row" }, leading, heading),
        subtitle ? el("p", { class: "page-sub" }, subtitle) : null)
    : el("div", { class: "title" },
        heading,
        subtitle ? el("p", { class: "page-sub" }, subtitle) : null);
  return el("div", { class: "page-header" },
    titleNode,
    el("div", { class: "spacer" }),
    actions.length ? el("div", { class: actionsClass }, actions) : null);
}

function projectContextSubtitle(prefix, project, isActive, includeArticle = true) {
  if (!project) return "No server project selected.";
  const state = isActive ? "Selected" : "Not selected";
  return el("span", { class: "project-context" },
    prefix,
    includeArticle ? " a " : " ",
    el("strong", { class: "project-context-state" }, state),
    " project “",
    el("a", { class: "project-context-name", href: "#servers", onclick: (event) => { event.preventDefault(); navigate("servers", { serverTargetId: project.id }); } }, project.display_name),
    "”.");
}


async function pageOverview(main) {
  const request = {};
  const selectedId = S.selectedServerId;
  main.overviewRequest = request;
  const isCurrent = () => main.isConnected && main.overviewRequest === request && S.selectedServerId === selectedId;
  const switching = main.overviewServerId !== undefined && main.overviewServerId !== selectedId;
  if (switching) {
    main.classList.add("overview-switching");
    main.setAttribute("aria-busy", "true");
    for (const section of main.children) {
      if (!section.matches(".demo-overview-arrow")) section.inert = true;
    }
  }
  const overviewRequest = api("/overview");
  const showPerformance = can("server.performance.view");
  const showPlayers = can("server.players.view");
  const showBackups = can("server.backups.view");
  const showSchedules = can("server.schedules.manage");
  const hostRequest = showPerformance && can("host.view") ? api("/host").catch(() => null) : null;
  const eventsRequest = api(`/servers/${selectedId}/events?limit=25`).catch(() => null);
  const historyRequest = showPerformance ? api("/metrics?hours=1").catch(() => null) : null;
  const playersRequest = showPlayers ? api("/players").catch(() => null) : null;
  let d;
  try {
    d = await overviewRequest;
    if (switching && isCurrent()) await Promise.all([hostRequest, eventsRequest, historyRequest, playersRequest]);
  }
  catch (err) {
    if (!isCurrent()) return;
    main.classList.remove("overview-switching");
    main.removeAttribute("aria-busy");
    delete main.overviewServerId;
    throw err;
  }
  if (!isCurrent()) return;
  S.status = { state: d.state, detail: d.supervisor, eula: d.eula, hytale_auth: d.hytale_auth };
  renderStatusPill();
  const s = d.sample || {};
  if (showPerformance) setUptimeBaseline(s);
  else S.uptimeBase = null;
  const inst = d.instance;

  S.perf = [];
  if (showPerformance) appendPerformanceSample(s);

  const diskCard = (sample, host) => {
    const total = Number(sample.disk_total || host?.disk_total) || 0;
    const free = Number(sample.disk_free ?? host?.disk_free) || 0;
    return statCard("Disk free", total > 0 ? fmtBytes(free) : "-",
      total > 0 ? "of " + fmtBytes(total) : "Visit Performance to measure",
      "overview-live-disk-free", "performance-machine-storage-card");
  };
  const hostMemoryCard = (sample, host) => {
    const total = Number(sample.host_mem_total || host?.mem_total) || 0;
    const available = Number(sample.host_mem_avail ?? host?.mem_available) || 0;
    return statCard("Host memory", total > 0 ? fmtBytes(total - available) : "-",
      total > 0 ? "of " + fmtBytes(total) : "", "overview-live-host-memory", "host-memory-card");
  };
  const hostCPU = Number(s.host_cpu_percent);
  const maxPlayers = Number(d.max_players || s.max_players || 20);
  const playersCard = showPlayers ? playerSummaryCard([], Number(s.online_players || 0), maxPlayers) : null;
  const initialDisk = showPerformance ? diskCard(s) : null;
  const initialMemory = showPerformance ? hostMemoryCard(s) : null;
  S.overviewMaxPlayers = maxPlayers;
  const statusCard = serverStatusCard(d.state, inst, d.endpoints || []);
  const uptime = currentUptimeSeconds();
  const uptimeCard = showPerformance
    ? statCard("Uptime", uptime === null ? "-" : fmtDur(uptime), s.java_pid ? "Java PID " + s.java_pid : s.process_pid ? "Server PID " + s.process_pid : "not running", "uptime-value")
    : null;
  const gameType = serverGameType(inst || {});
  const liveEndpoint = ["running", "stopping", "restarting", "orphaned"].includes(d.state)
    ? d.supervisor?.endpoints?.[0]
    : null;
  const loopback = ["127.0.0.1", "::1", "localhost"].includes(liveEndpoint?.address);
  const overviewLanIP = d.lan_ip || "";
  let overviewPort = liveEndpoint?.port || d.endpoints?.[0]?.port || (gameType.startsWith("minecraft-") ? d.port : "");
  if (!overviewPort && gameType === "hytale" && can("server.files.manage")) {
    const path = `/files/content?server_id=${encodeURIComponent(inst.id)}&path=hytale-network.properties`;
    const network = await api(path).catch(() => null);
    if (!isCurrent()) return;
    const port = Number(network?.content?.match(/^\s*port\s*[=:]\s*(\d{1,5})\s*$/m)?.[1]);
    if (port >= 1 && port <= 65535) overviewPort = port;
  }
  const publicAddress = d.public_address || d.playit_address;
  const publicAddressLabel = publicAddress === d.playit_address ? "Playit address" : "Public address";
  const projectDetails = [
    ...(gameType === "hytale" ? [] : [
      el("dt", {}, "MOTD"), el("dd", {}, d.motd || "-"),
    ]),
    ...(publicAddress ? [
      el("dt", {}, publicAddressLabel), el("dd", {}, copyAddressButton(publicAddress, publicAddressLabel)),
    ] : []),
    ...(can("host.view") ? [el("dt", {}, "LAN IP"), el("dd", {},
      overviewLanIP ? el("button", {
        class: "copy-value mono", type: "button", title: "Copy LAN IP",
        "aria-label": `Copy LAN IP ${overviewLanIP}`,
        onclick: () => copyText(overviewLanIP, "LAN IP copied"),
      }, el("span", {}, overviewLanIP), solarIcon("copy-linear")) : "-",
      loopback ? el("span", { class: "muted overview-loopback-note" }, " Local only") : null)] : []),
    el("dt", {}, "Port"), el("dd", {},
      overviewPort && inst?.id && can("server.configuration.manage") ? el("button", {
        class: "copy-value mono", type: "button", title: "Edit port in Configuration",
        "aria-label": "Edit port " + overviewPort,
        onclick: () => navigate("configuration", { serverId: inst.id, fromOverview: true, configurationTarget: "port" }),
      }, el("span", {}, overviewPort), solarIcon("pen-new-square-linear")) : overviewPort || "-"),
    ...(gameType.startsWith("minecraft-java-") ? [
      el("dt", {}, "Modloader"), el("dd", {}, inst?.modloader || "unknown"),
      ...(can("server.configuration.manage") ? [el("dt", {}, "Startup script"), el("dd", { class: "mono" }, inst?.startup_script || "not selected")] : []),
    ] : []),
    el("dt", {}, "After a crash"), el("dd", {}, ["on-failure", "always"].includes(inst?.restart_policy) ? "Restart server" : "Stay stopped"),
    el("dt", {}, "After host reboot"), el("dd", {}, inst?.autostart_enabled ? "Resume if running" : "Stay stopped"),
  ];
  if (showBackups) projectDetails.push(
    el("dt", {}, "Last backup"), el("dd", {}, d.last_backup ? fmtTime(d.last_backup.created_at) : "none yet"));
  if (showSchedules) projectDetails.push(
    el("dt", {}, "Next schedule"), el("dd", {}, d.next_schedule_at ? fmtTime(d.next_schedule_at) : "none"));

  const cpuCard = showPerformance ? statCard("CPU", Number.isFinite(hostCPU) ? hostCPU.toFixed(1) + "%" : "-",
    "whole-machine average", "overview-live-cpu", "performance-host-cpu-card") : null;
  const temperatureCard = showPerformance ? statCard("CPU temperature", formatCPUTemperature(s.cpu_temp_celsius),
    "Avg of CPU sensors", "overview-live-cpu-temp", "performance-chart-cpu-temp") : null;
  const processCard = showPerformance ? statCard("Process memory", fmtBytes(s.rss_bytes),
    el("span", { id: "overview-live-process-detail" }, overviewProcessDetail(s)), "overview-live-rss") : null;
  const trends = showPerformance ? el("div", { class: "grid cols-2 flow-section" },
    overviewCPUTrendCard(), overviewMemoryTrendCard()) : null;
  const controls = lifecycleButtons(true);
  const back = overviewBackButton();
  const activityContent = el("p", { class: "muted", role: "status" }, "Loading recent activity…");
  const details = el("div", { class: "grid cols-2 flow-section" },
      // The timeline: what the server did, in its own words.
      el("div", { class: "card" },
        el("h3", {}, "Recent activity"),
        activityContent),

      el("div", { class: "card" },
        el("h3", {}, "Project"),
        inst ? el("dl", { class: "kv" }, ...projectDetails)
            : el("p", { class: "muted" }, "No active project selected.")));
  const overviewSections = [
    pageHeader("Overview", null, [controls], back),
    el("div", { class: "grid cols-4 overview-stat-grid" }, statusCard, uptimeCard, playersCard, initialDisk),
    ...(showPerformance ? [
      el("div", { class: "grid cols-4 flow-section overview-stat-grid" }, cpuCard, temperatureCard, processCard, initialMemory),
      trends,
    ] : []),
    details,
  ];
  if (DEMO_MODE) {
    const running = DEMO_SERVERS.filter((server) => demoServerState[server.id] === "running");
    const selectOverviewServer = (id) => {
      const server = S.servers.find((entry) => entry.id === id);
      if (server) openServerOverview(server);
    };
    const arrow = (direction, icon, offset) => el("button", {
      type: "button", class: `btn demo-overview-arrow ${direction}`,
      "aria-label": offset < 0 ? "Previous running server" : "Next running server",
      title: offset < 0 ? "Previous running server" : "Next running server",
      onclick: () => {
        const index = running.findIndex((server) => server.id === demoOverviewServerId);
        selectOverviewServer(running[(index + offset + running.length) % running.length].id);
      },
    }, solarIcon(icon));
    if (running.length > 1) overviewSections.push(
      arrow("previous", "alt-arrow-left-linear", -1),
      arrow("next", "alt-arrow-right-linear", 1));
  }
  overviewSections.splice(1, 0, el("div", { id: "eula-region" }, eulaNotice(d.eula)), hytaleAuthRegion(), el("div", { id: "diagnostics-region" }));
  const focusedArrow = main.contains(document.activeElement) && document.activeElement.matches(".demo-overview-arrow")
    ? document.activeElement.classList.contains("next") ? ".next" : ".previous"
    : "";
  clearScreenCaption(main);
  main.replaceChildren(...overviewSections);
  main.overviewServerId = selectedId;
  main.classList.remove("overview-switching");
  main.removeAttribute("aria-busy");
  if (focusedArrow) main.querySelector(`.demo-overview-arrow${focusedArrow}`)?.focus({ preventScroll: true });
  observeServerNameTicker(statusCard.querySelector(".server-name"));
  refreshDiagnostics();
  eventsRequest.then((data) => {
    if (!isCurrent()) return;
    const events = data?.events || [];
    if (events.length) activityContent.replaceWith(el("div", { class: "table-wrap recent-activity-table", tabindex: "0", "aria-label": "Recent activity" },
        el("table", {},
          el("thead", {}, el("tr", {}, el("th", {}, "When"), el("th", {}, "Event"))),
          el("tbody", {}, ...events.map(eventRow)))));
    else activityContent.textContent = data ? "Nothing recorded yet." : "Recent activity unavailable.";
  });
  playersRequest?.then((data) => {
    if (!isCurrent() || !data) return;
    const players = data.players || [];
    setOnlinePlayerCount(players);
    const online = players.filter((player) => player.online);
    playersCard.replaceWith(playerSummaryCard(online, online.length, maxPlayers));
  });
  hostRequest?.then((host) => {
    if (!isCurrent() || !host) return;
    const sample = { ...s, ...latestPerformanceSample() };
    initialDisk.replaceWith(diskCard(sample, host));
    initialMemory.replaceWith(hostMemoryCard(sample, host));
  });
  historyRequest?.then((history) => {
    if (!isCurrent() || !Array.isArray(history)) return;
    const cutoff = Date.now() - 60 * 60 * 1000;
    const byTimestamp = new Map();
    for (const sample of history.concat(S.perf)) {
      const timestamp = sampleTimestamp(sample);
      if (!timestamp || timestamp < cutoff) continue;
      byTimestamp.set(timestamp, { ...byTimestamp.get(timestamp), ...sample });
    }
    S.perf = [...byTimestamp.keys()].sort((a, b) => a - b).slice(-5000)
      .map((timestamp) => byTimestamp.get(timestamp));
    updateOverviewTrendCharts();
  });
}

async function copyText(value, successMessage) {
  let copied = false;
  try {
    await navigator.clipboard.writeText(value);
    copied = true;
  } catch {
    const focus = document.activeElement;
    const input = el("textarea", { style: "position:fixed;opacity:0;pointer-events:none", readonly: "" });
    input.value = value;
    document.body.append(input);
    try {
      input.select();
      copied = document.execCommand("copy");
    } catch {
      // Some browsers restrict clipboard access on non-HTTPS origins.
    } finally {
      input.remove();
      focus?.focus({ preventScroll: true });
    }
  }
  if (copied) toast(successMessage, "ok", "copy-linear");
  else toast("Couldn’t copy to the clipboard.", "err");
}


function eventRow(e) {
  const message = e.detail && e.detail.diagnostic
    ? el("details", { class: "timeline-msg" }, el("summary", {}, e.message), diagnosticDetails(e))
    : el("span", { class: "timeline-msg" }, e.message || e.event);
  return el("tr", { class: "timeline-item sev-" + (e.severity || "info") },
    el("td", { class: "timeline-time mono" }, fmtTime(e.occurred_at)),
    el("td", {}, message));
}

function diagnosticDetails(e) {
  const detail = e.detail || {}, d = detail.diagnostic || {};
  return el("div", { class: "diagnostic-detail" },
    el("p", {}, d.explanation || ""),
    el("strong", {}, "Suggested steps"),
    el("ol", {}, ...(d.suggestions || []).map((s) => el("li", {}, s))),
    detail.jvm_source ? el("p", {}, "Detected JVM configuration: ", el("code", {}, detail.jvm_source)) : null,
    detail.evidence ? el("details", {}, el("summary", {}, "Matching log line"), el("pre", {}, detail.evidence)) : null);
}

async function refreshDiagnostics() {
  const region = $("#diagnostics-region");
  if (!region) return;
  // Ignore responses for a page or request that has since been replaced.
  const request = {};
  region.diagnosticRequest = request;
  try {
    const data = await api("/server/diagnostics");
    if (!region.isConnected || region.diagnosticRequest !== request) return;
    const findings = data.findings || [];
    if (!findings.length) { region.replaceChildren(); return; }
    const copyReport = async () => {
      const report = findings.map((e) => {
        const detail = e.detail || {}, d = detail.diagnostic || {};
        return [fmtTime(e.occurred_at) + ": " + e.message, d.explanation,
          ...(d.suggestions || []).map((s, i) => (i + 1) + ". " + s),
          detail.jvm_source ? "JVM configuration: " + detail.jvm_source : "",
          detail.evidence ? "Log: " + detail.evidence : ""].filter(Boolean).join("\n");
      }).join("\n\n");
      try { await navigator.clipboard.writeText(report); toast("Diagnostic report copied", "ok"); }
      catch { toast("Copy failed in this browser", "err"); }
    };
    region.replaceChildren(el("section", { class: "card diagnostics", "aria-label": "Server log diagnostics" },
      el("div", { class: "diagnostics-heading" },
        el("h3", {}, "Problems detected in this run"),
        el("div", { class: "row-actions" },
          el("button", { class: "btn ghost small", onclick: copyReport }, "Copy report"),
          can("server.configuration.manage") ? el("button", { class: "btn ghost small", onclick: () => navigate("configuration") }, "Configuration") : null)),
      el("p", { class: "muted" }, "Based on recorded log messages. These may explain a failure; fixes are suggestions and have not been applied."),
      ...findings.map((e) => el("article", { class: "diagnostic-finding" },
        el("h4", {}, e.message),
        el("p", { class: "muted mono" }, fmtTime(e.occurred_at)),
        diagnosticDetails(e)))));
  } catch {
    if (region.isConnected && region.diagnosticRequest === request)
      region.replaceChildren(el("p", { class: "notice" }, "Log diagnostics are unavailable. Check the console and server logs for errors."));
  }
}


function trendCard(title, samples, pick, fmt, id = "", chartOptions = {}) {
  const { headerControl = null, ...sparklineOptions } = chartOptions;
  const points = (samples || []).map((sample) => ({
    timestamp: sampleTimestamp(sample),
    value: Number(pick(sample)),
  })).filter((point) => point.timestamp && Number.isFinite(point.value));
  const latest = points.length ? points[points.length - 1].value : 0;
  const attrs = { class: "card graph-card" };
  if (id) attrs.id = id;
  const chart = points.length > 1
    ? overviewSparklineNode(title, points, fmt, {
      ...sparklineOptions,
      summary: { value: fmt(latest), note: "last hour" },
    })
    : null;
  return el("div", attrs,
    el("div", { class: "overview-trend-card-head" },
      el("div", { class: "metric-label" }, title),
      headerControl),
    chart || el("div", {},
      el("div", { class: "metric-value" }, fmt(latest)),
      el("div", { class: "metric-note" }, "last hour"),
      el("p", { class: "muted" }, "Collecting samples…")));
}

function overviewMemoryCeiling(samples) {
  return Math.max(1, ...(samples || []).flatMap((sample) =>
    [Number(sample.rss_bytes), Number(sample.jvm_xmx_bytes)].filter(Number.isFinite)));
}

function overviewMachineMemoryCeiling(samples) {
  return Math.max(1, ...(samples || []).map((sample) => Number(sample.host_mem_total)).filter(Number.isFinite));
}

function overviewTrendSelect(label, value, options, onChange, cardId) {
  const select = el("select", { class: "overview-trend-select", "aria-label": label },
    ...options.map(([optionValue, optionLabel]) =>
      el("option", { value: optionValue, selected: optionValue === value ? "" : null }, optionLabel)));
  select.addEventListener("change", () => {
    onChange(select.value);
    updateOverviewTrendCharts(cardId);
    requestAnimationFrame(() => document.querySelector(`#${cardId} .overview-trend-select`)?.focus());
  });
  return select;
}

function overviewCPUTrendCard() {
  const javaProcess = S.overviewCPUTrend === "java";
  return trendCard("CPU", S.perf,
    javaProcess ? (sample) => sample.cpu_percent : (sample) => sample.host_cpu_percent,
    (value) => value.toFixed(0) + "%", "overview-trend-cpu", {
      min: 0,
      ...(javaProcess ? {} : { max: 100 }),
      axisFormat: (value) => value.toFixed(0) + "%",
      headerControl: overviewTrendSelect("CPU graph source", S.overviewCPUTrend, [
        ["machine", "Machine Usage"],
        ["java", nativeServer() ? "Server process" : "Java Process"],
      ], (value) => { S.overviewCPUTrend = value; }, "overview-trend-cpu"),
    });
}

function overviewMemoryTrendCard() {
  const machine = S.overviewMemoryTrend === "machine";
  const machineUsed = (sample) => {
    const total = Number(sample.host_mem_total);
    const available = Number(sample.host_mem_avail);
    return total > 0 && Number.isFinite(available) ? total - available : NaN;
  };
  return trendCard("Memory", S.perf,
    machine ? machineUsed : (sample) => sample.rss_bytes,
    fmtBytes, "overview-trend-memory", {
      min: 0,
      max: machine ? overviewMachineMemoryCeiling(S.perf) : overviewMemoryCeiling(S.perf),
      axisFormat: fmtBytes,
      headerControl: overviewTrendSelect("Memory graph source", S.overviewMemoryTrend, [
        ["machine", "Machine"],
        ["java", nativeServer() ? "Server memory" : "Java memory"],
      ], (value) => { S.overviewMemoryTrend = value; }, "overview-trend-memory"),
    });
}

function updateOverviewTrendCharts(forceCardId = "") {
  if (S.page !== "overview") return;
  const cpu = $("#overview-trend-cpu");
  const memory = $("#overview-trend-memory");
  const focusedCardId = document.activeElement?.closest?.(".graph-card")?.id || "";
  if (forceCardId === "overview-trend-cpu" || focusedCardId !== "overview-trend-cpu")
    cpu?.replaceWith(overviewCPUTrendCard());
  if (forceCardId === "overview-trend-memory" || focusedCardId !== "overview-trend-memory")
    memory?.replaceWith(overviewMemoryTrendCard());
}

function statCard(title, value, sub, valueId = "", performanceTarget = "") {
  if (!can("server.performance.view")) performanceTarget = "";
  const valueAttrs = { class: "metric-value" };
  if (valueId) valueAttrs.id = valueId;
  const attrs = { class: "card metric" + (performanceTarget ? " overview-performance-card" : "") };
  if (performanceTarget) {
    attrs.href = "#performance";
    attrs["aria-label"] = `${title}: ${value}. Open in Performance.`;
    attrs.onclick = (event) => {
      event.preventDefault();
      navigate("performance", { performanceTarget, fromOverview: true });
    };
  }
  const metricIcons = { "uptime-value": "clock-circle-bold", "overview-live-disk-free": "ssd-square-bold", "overview-live-cpu": "cpu-bold", "overview-live-cpu-temp": "temperature-bold", "overview-live-rss": "server-bold", "overview-live-host-memory": "server-bold" };
  return el(performanceTarget ? "a" : "div", attrs,
    metricIcons[valueId] ? solarIcon(metricIcons[valueId], "overview-metric-icon") : null,
    el("div", { class: "metric-label" + (performanceTarget ? " overview-performance-label-row" : "") },
      title, performanceTarget ? solarIcon("alt-arrow-right-linear", "player-summary-arrow") : null),
    el("div", valueAttrs, String(value)),
    el("div", { class: "metric-note" }, sub || ""));
}

function overviewPlayerFace(player, moreCount = 0) {
  const username = player?.username || "MHF_Steve";
  const fallback = playerInitialsChip(username, "overview-player-face-fallback");
  const image = playerAppearanceAvatar(player, "overview-player-face-doll")
    || (player?.terraria ? fallback : playerFaceImage(player?.username, player?.hytale, fallback, 36));
  return el("span", {
    class: "overview-player-face" + (moreCount ? " is-more" : ""),
    title: moreCount ? `${moreCount} more online` : username,
  }, image, moreCount ? el("span", { class: "overview-player-more" }, `+${moreCount}`) : null);
}

function playerFaceStack(players, capacity) {
  if (!players.length) return null;
  const nodes = [];
  if (players.length <= capacity) {
    nodes.push(...players.slice(0, capacity).map((player) => overviewPlayerFace(player)));
  } else {
    const normalCount = Math.max(0, capacity - 1);
    nodes.push(...players.slice(0, normalCount).map((player) => overviewPlayerFace(player)));
    nodes.push(overviewPlayerFace(players[normalCount], players.length - normalCount));
  }
  return el("span", { class: `player-face-stack capacity-${capacity}`, "aria-hidden": "true" }, ...nodes);
}

function playerSummaryCard(players, onlineCount, maxPlayers) {
  const value = `${onlineCount} / ${maxPlayers}`;
  return el("a", {
    id: "overview-player-summary", class: "card metric player-summary-card", href: "#players",
    "aria-label": `${onlineCount} of ${maxPlayers} players online. Open players.`,
    onclick: (event) => { event.preventDefault(); navigate("players", { fromOverview: true }); },
  },
  el("div", { class: "metric-label player-summary-label-row" },
    "Players online", solarIcon("alt-arrow-right-linear", "player-summary-arrow")),
  el("div", { class: "player-summary-main" },
    el("div", { class: "metric-value player-summary-count" }, value),
    el("span", { class: "player-face-variants" },
      playerFaceStack(players, 6), playerFaceStack(players, 5), playerFaceStack(players, 4),
      playerFaceStack(players, 3), playerFaceStack(players, 2), playerFaceStack(players, 1))),
  el("div", { class: "metric-note" }, ""));
}

function overlappingServerPort(serverId, endpoints) {
  for (const [id, status] of Object.entries(S.serverStates)) {
    if (Number(id) === serverId || status.state !== "running") continue;
    const server = S.servers.find((entry) => entry.id === Number(id));
    if (!server) continue;
    for (const active of status.detail?.endpoints || []) {
      if (!Object.hasOwn(active, "address")) continue;
      for (const endpoint of endpoints) {
        const port = Math.max(endpoint.port, active.port);
        if (endpoint.protocol !== active.protocol ||
            !(port <= Math.min(endpoint.end_port || endpoint.port, active.end_port || active.port))) continue;
        const address = endpoint.address || "";
        const bound = active.address || "";
        if (address && bound && address.includes(":") !== bound.includes(":")) continue;
        if (address === bound || ["", "0.0.0.0", "::"].includes(address) || ["", "0.0.0.0", "::"].includes(bound)) {
          return endpoint.protocol.toUpperCase() + " port " + port + " is in use by " + server.display_name + ".";
        }
      }
    }
  }
  return "";
}

function serverStatusCard(state, server, endpoints = []) {
  const conflict = state === "crashed" && server ? overlappingServerPort(server.id, endpoints) : "";
  const blocked = ["stopped", "crashed"].includes(state) && (blockedServerStarts.has(server?.id) || conflict);
  const normalized = blocked ? "blocked" : String(state || "stopped").toLowerCase();
  const label = capitalizeFirst(normalized);
  const name = server?.display_name || "No active project";
  const icons = server ? [
    el("span", { class: "server-status-icon server-status-icon-ambient", "aria-hidden": "true" }, serverCardIcon(server)),
    el("span", { class: "server-status-icon server-status-icon-main", "aria-hidden": "true" }, serverCardIcon(server)),
  ] : [];
  const targetId = server?.id ?? S.activeId;
  return el("a", {
    class: "card metric server-status-card " + normalized,
    href: "#servers",
    "aria-label": `${name}, ${label}. Open Servers.`,
    onclick: (event) => {
      event.preventDefault();
      navigate("servers", { fromOverview: true, serverTargetId: targetId });
    },
  },
    ...icons,
    el("div", { class: "server-status-name-row" },
      el("div", { class: "server-name", title: name }, serverNameTrack(name)),
      solarIcon("alt-arrow-right-linear", "player-summary-arrow")),
    el("div", { class: "metric-note server-status-state" }, serverStatusBadge(normalized, { title: conflict })));
}

function lifecycleButtons(includeServers = false, managementSource = "overview") {
  const st = S.status.state || "stopped";
  const running = st === "running" || st === "starting";
  markLifecyclePendingSettled(st);
  const pending = S.lifecyclePending;
  const wrap = el("div", { class: "row-actions" + (includeServers ? " overview-lifecycle-actions" : "") });
  const showLoading = (button) => {
    const icon = button.querySelector(":scope > .icon");
    const pendingAction = S.lifecyclePending;
    const loadingIcon = lifecycleLoadingIcon(() => finishLifecyclePending(pendingAction));
    if (pendingAction) pendingAction.cycleStartedAt = Date.now();
    if (icon) icon.replaceWith(loadingIcon);
    else button.prepend(loadingIcon);
    button.disabled = true;
    button.setAttribute("aria-busy", "true");
    if (pendingAction?.settled) armLifecycleCompletionFallback(pendingAction);
  };
  const act = async (path, label, action = "", target = "", button = null) => {
    const server = S.servers.find((item) => item.id === S.selectedServerId);
    if (action === "stop") stopNotification(server);
    if (action && target) S.lifecyclePending = { action, target, departed: action !== "restart", settled: false, completionTimer: null };
    const request = S.lifecyclePending;
    if (button) showLoading(button);
    try {
      await api(path, { method: "POST", json: act.confirmAdmission ? { confirm_admission: true } : {} });
      if (action === "start" && server) blockedServerStarts.delete(server.id);
      if (action === "start") startNotification(server);
      else if (action !== "stop") toast(label + " requested", "ok");
      else if (DEMO_MODE && server) updateStartNotification(server.id, S.status.state);
      if (action === "restart" && request && S.lifecyclePending === request) request.departed = true;
      if (target) markLifecyclePendingSettled(S.status.state);
    } catch (e) {
      if (action === "stop" && server) stopNotifications.delete(String(server.id));
      if (action && S.lifecyclePending?.action === action) {
        if (S.lifecyclePending.completionTimer) clearTimeout(S.lifecyclePending.completionTimer);
        S.lifecyclePending = null;
      }
      if (server && action === "start" && isPortConflict(e)) blockedServerStarts.add(server.id);
      if ((action === "start" || action === "restart") && !act.confirmAdmission &&
          admissionConfirmRetry(e, async () => {
            act.confirmAdmission = true;
            try { await act(path, label, action, target, button); }
            finally { act.confirmAdmission = false; }
          })) return;
      toast(action === "start" || action === "restart" ? startupErrorMessage(e) : e.message, "err");
      if (S.page === "overview" || S.page === "console") renderPage();
    }
  };
  const lifecycleButton = (action, path, label, target, className) => {
    const button = el("button", {
      class: className,
      onclick: (event) => act(path, label, action, target, event.currentTarget),
    }, label);
    if (pending?.action === action) showLoading(button);
    return button;
  };
  const forceStop = () => confirmModal(
    "Force stop",
    "Force stop ends the server process immediately. Unsaved world data may be lost. Continue?",
    "Force stop",
    async () => {
      try { await api("/server/force-stop", { method: "POST", json: { confirm: true } }); toast("Force stop sent", "ok"); }
      catch (e) { toast(e.message, "err"); }
    },
  );
  const appendOverviewManagementActions = () => {
    if (!includeServers) return;
    if (managementSource === "overview" && can("server.console.view")) {
      wrap.append(attachScreenCaption(el("button", {
        class: "btn ghost mobile-icon-only overview-console-button",
        type: "button",
        title: "Console",
        "aria-label": "Console",
        onclick: () => navigate("console"),
      }, solarIcon("command-linear")), "Console"));
    }
    if (managementSource === "console" && can("server.view")) {
      wrap.append(attachScreenCaption(el("button", {
        class: "btn ghost mobile-icon-only console-overview-button",
        type: "button",
        title: "Overview",
        "aria-label": "Overview",
        onclick: () => navigate("overview"),
      }, solarIcon("home-2-linear")), "Overview"));
    }
    if (can("server.configuration.manage")) {
      wrap.append(attachScreenCaption(el("button", {
        class: "btn ghost mobile-icon-only overview-configuration-button",
        type: "button",
        title: "Configuration",
        "aria-label": "Configuration",
        onclick: () => navigate("configuration", managementSource === "console" ? { fromConsole: true } : { fromOverview: true }),
      }, solarIcon("tuning-2-linear")), "Configuration"));
    }
    const menuItems = [
      el("button", {
        class: "action-menu-item", type: "button", role: "menuitem",
        onclick: () => navigate("servers", managementSource === "console" ? { fromConsole: true } : { fromOverview: true }),
      }, solarIcon("server-square-linear"), "Servers"),
    ];
    const server = S.servers.find((entry) => entry.id === S.selectedServerId);
    if (server) {
      menuItems.push(...[serverUpdateMenuItem(server), serverBackupMenuItem(server), serverScheduleMenuItem(server), serverDownloadMenuItem(server), serverRenameMenuItem(server)].filter(Boolean));
    }
    if (can("server.force_stop") && st !== "stopped") {
      menuItems.push(el("button", {
        class: "action-menu-item danger", type: "button", role: "menuitem", onclick: forceStop,
      }, solarIcon("danger-triangle-linear"), "Force stop"));
    }
    const menu = overflowActionsMenu("More server actions", menuItems, "overview-lifecycle-menu");
    attachScreenCaption($(".action-menu-trigger", menu), "More actions");
    wrap.append(menu);
  };
  if (pending) {
    if (pending.action === "start" && can("server.start"))
      wrap.append(lifecycleButton("start", "/server/start", "Start", "running", "btn primary"));
    if (pending.action === "stop" && can("server.stop"))
      wrap.append(lifecycleButton("stop", "/server/stop", "Stop", "stopped", "btn"));
    if (pending.action === "restart" && can("server.restart"))
      wrap.append(lifecycleButton("restart", "/server/restart", "Restart", "running", "btn"));
    appendOverviewManagementActions();
    return wrap;
  }
  if (can("server.start") && !running && st !== "restarting" && st !== "stopping")
    wrap.append(lifecycleButton("start", "/server/start", "Start", "running", "btn primary"));
  if (can("server.stop") && (running || st === "restarting"))
    wrap.append(lifecycleButton("stop", "/server/stop", "Stop", "stopped", "btn"));
  if (can("server.restart") && running)
    wrap.append(lifecycleButton("restart", "/server/restart", "Restart", "running", "btn"));
  if (!includeServers && can("server.force_stop") && st !== "stopped")
    wrap.append(el("button", { class: "btn danger", onclick: forceStop }, "Force stop"));
  appendOverviewManagementActions();
  return wrap;
}


function syncConsoleControls() {
  const input = $(".console-input input");
  if (!input) return;
  const permitted = can("server.console.use");
  const ready = S.status.state === "running";
  input.disabled = !permitted || !ready;
  input.placeholder = !permitted ? "Read-only console"
    : ready ? "Command, for example: say hello"
    : S.status.state === "stopped" ? "Start the server to send commands"
    : "Commands available when the server is running";
  for (const button of $$(".console-quick-commands button")) button.disabled = input.disabled;
}

async function pageConsole(main) {
  const quickCommands = currentGameType() === "terraria-vanilla" ? ["playing", "save"] : ["list", "save-all"];
  clearScreenCaption(main);
  main.innerHTML = "";
  // Live lines are not announced: a busy console would flood a screen
  // reader. Only pause state is announced, through the status region.
  const box = el("div", { class: "console" + (S.consolePaused ? " paused" : "") + (S.consoleWrap ? " is-wrapped" : ""), id: "console-box", role: "log", tabindex: "0", "aria-label": "Console output", "aria-live": "off" });
  const consoleStatus = el("p", { class: "sr-only", role: "status" },
    S.consolePaused ? "Console paused. New output is held." : "Console live.");
  const jumpToLatest = el("button", {
    class: "btn console-jump-latest",
    type: "button",
    hidden: true,
    "aria-label": "Jump to latest console output",
    title: "Jump to latest",
    "aria-controls": "console-box",
    onclick: () => {
      box.scrollTop = box.scrollHeight;
      updateConsoleJump(box);
    },
  }, solarIcon("alt-arrow-down-linear"));
  const viewport = el("div", { class: "console-viewport" }, box, jumpToLatest);
  box.addEventListener("scroll", () => updateConsoleJump(box), { passive: true });
  const search = el("input", { class: "page-search", type: "search", value: S.consoleSearch, placeholder: "Search buffer", "aria-label": "Search console buffer" });
  const input = el("input", { "aria-label": "Console command", spellcheck: "false", autocomplete: "off" });
  search.addEventListener("input", () => { S.consoleSearch = search.value; renderConsoleLines(box); });
  const filter = pageFilterMenu("Filter console", [
    ["all", "All lines"],
    ["errors", "Errors only"],
    ["warnings", "Warnings only"],
    ["info", "Info only"],
    ["players", "Player events only"],
    ["chat", "Chat only"],
  ], (value) => {
    S.consoleFilterMode = value;
    renderConsoleLines(box);
  }, S.consoleFilterMode);
  renderConsoleLines(box);
  if (!S.consoleLines.length) renderConsolePlaceholder(box, "Loading console history...");
  input.addEventListener("keydown", async (e) => {
    if (e.key === "ArrowUp" && S.commandHistory.length) {
      e.preventDefault();
      S.commandHistoryAt = Math.max(0, S.commandHistoryAt < 0 ? S.commandHistory.length - 1 : S.commandHistoryAt - 1);
      input.value = S.commandHistory[S.commandHistoryAt];
      return;
    }
    if (e.key === "ArrowDown" && S.commandHistory.length) {
      e.preventDefault();
      S.commandHistoryAt = Math.min(S.commandHistory.length, S.commandHistoryAt + 1);
      input.value = S.commandHistoryAt >= S.commandHistory.length ? "" : S.commandHistory[S.commandHistoryAt];
      return;
    }
    if (e.key !== "Enter" || !input.value.trim()) return;
    const cmd = input.value.trim(); input.value = "";
    if (!/^\/?(?:discovery\s+link|password)\b/i.test(cmd)) S.commandHistory.push(cmd);
    S.commandHistoryAt = -1;
    try { await api("/server/command", { method: "POST", json: { command: cmd } }); }
    catch (err) { toast(err.message, "err"); }
  });
  const sendQuick = async (cmd) => {
    try { await api("/server/command", { method: "POST", json: { command: cmd } }); toast("Command sent: " + cmd, "ok"); }
    catch (err) { toast(err.message, "err"); }
  };
  const toggleConsoleWrap = () => {
    S.consoleWrap = !S.consoleWrap;
    const actionLabel = S.consoleWrap ? "Disable text wrapping" : "Wrap text";
    box.classList.toggle("is-wrapped", S.consoleWrap);
    updateConsoleJump(box);
    mobileWrapButton.classList.toggle("is-active", S.consoleWrap);
    desktopWrapButton.classList.toggle("is-on", S.consoleWrap);
    [mobileWrapButton, desktopWrapButton].forEach((button) => {
      button.setAttribute("aria-pressed", String(S.consoleWrap));
      button.setAttribute("aria-label", actionLabel);
      button.setAttribute("title", actionLabel);
    });
    desktopWrapButton.querySelector(".bot-power-label").textContent = S.consoleWrap ? "On" : "Off";
  };
  const mobileWrapButton = el("button", {
    class: "btn ghost console-icon-control console-wrap-control console-wrap-mobile" + (S.consoleWrap ? " is-active" : ""),
    "aria-label": S.consoleWrap ? "Disable text wrapping" : "Wrap text",
    "aria-pressed": String(S.consoleWrap),
    title: S.consoleWrap ? "Disable text wrapping" : "Wrap text",
    onclick: toggleConsoleWrap,
  }, solarIcon("wrap-text"));
  const desktopWrapButton = el("button", {
    class: "bot-power console-wrap-desktop-toggle" + (S.consoleWrap ? " is-on" : ""),
    type: "button",
    "aria-label": S.consoleWrap ? "Disable text wrapping" : "Wrap text",
    "aria-pressed": String(S.consoleWrap),
    title: S.consoleWrap ? "Disable text wrapping" : "Wrap text",
    onclick: toggleConsoleWrap,
  },
  el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
  el("span", { class: "bot-power-label" }, S.consoleWrap ? "On" : "Off"));
  main.append(
    pageHeader("Console", null, [lifecycleButtons(true, "console")]),
    el("div", { id: "eula-region" }, eulaNotice(S.status.eula)),
    hytaleAuthRegion(),
    el("div", { id: "diagnostics-region" }),
    consoleStatus,
    el("div", { class: "console-shell" },
      el("div", { class: "console-toolbar" },
        el("div", { class: "page-search-filter-controls" }, search, filter),
        el("button", {
          class: "btn ghost console-icon-control",
          "aria-label": S.consolePaused ? "Resume console" : "Pause console",
          title: S.consolePaused ? "Resume console" : "Pause console",
          onclick: () => { S.consolePaused = !S.consolePaused; pageConsole(main); },
        }, S.consolePaused ? "Resume" : "Pause"),
        mobileWrapButton,
        el("button", { class: "btn ghost console-icon-control", "aria-label": "Copy console", title: "Copy console", onclick: async () => {
          try { await navigator.clipboard.writeText(S.consoleLines.join("\n")); toast("Console buffer copied", "ok", "copy-linear"); }
          catch { toast("Copy failed in this browser", "err", "copy-linear"); }
        } }, "Copy"),
        el("button", { class: "btn ghost console-clear-control", onclick: () => {
          const clearConsole = () => { S.consoleHistoryRequest++; box.innerHTML = ""; S.consoleLines = []; updateConsoleJump(box); };
          if (!S.consoleLines.length) { clearConsole(); return; }
          confirmModal("Clear console", "Clear the console lines shown here? The server log itself is not changed.", "Clear", async () => clearConsole());
        } }, "Clear"),
        el("span", { class: "console-wrap-desktop-group" },
          el("span", { class: "console-wrap-desktop-label" }, "Wrap text"),
          desktopWrapButton)),
      viewport,
      el("div", { class: "console-input" },
        input,
        can("server.console.use") ? el("div", { class: "console-quick-commands" },
          quickCommands.map((cmd) => el("button", { class: "btn ghost", onclick: () => sendQuick(cmd) }, cmd)),
        ) : null)));
  syncConsoleControls();
  box.scrollTop = box.scrollHeight;
  updateConsoleJump(box);
  loadConsoleHistory(box);
}

function consoleAtBottom(box) {
  return box.scrollHeight - box.scrollTop - box.clientHeight <= 1;
}

function updateConsoleJump(box) {
  const button = box.nextElementSibling;
  if (!button) return;
  const atBottom = consoleAtBottom(box);
  if (atBottom && document.activeElement === button) box.focus({ preventScroll: true });
  button.hidden = atBottom;
}

async function loadConsoleHistory(box) {
  const requestId = ++S.consoleHistoryRequest;
  const liveStart = S.consoleLines.length;
  try {
    const d = await api(`/server/console/history?limit=${CONSOLE_LINE_LIMIT}`);
    if (requestId !== S.consoleHistoryRequest || S.page !== "console") return;
    const history = (Array.isArray(d) ? d : d.lines || []).slice(-CONSOLE_LINE_LIMIT);
    const liveTail = S.consoleLines.slice(liveStart);
    S.consoleLines = trimConsoleLines(history.concat(liveTail));
    const target = box && box.isConnected ? box : $("#console-box");
    if (!target) return;
    renderConsoleLines(target);
    if (!S.consoleLines.length) renderConsolePlaceholder(target, "No console history yet.");
    if (!S.consolePaused) target.scrollTop = target.scrollHeight;
    updateConsoleJump(target);
  } catch (err) {
    console.warn("Console history unavailable:", err);
    const target = box && box.isConnected ? box : $("#console-box");
    if (target && !S.consoleLines.length) renderConsolePlaceholder(target, "Console history unavailable.");
  }
  refreshDiagnostics();
}

function consoleLineNode(line) {
  let cls = "";
  if (/ERROR|SEVERE|FATAL/.test(line)) cls = "errline";
  else if (/WARN/.test(line)) cls = "warnline";
  return el("div", { class: "console-line " + cls }, line);
}

function renderConsoleLines(box) {
  const q = (S.consoleSearch || "").toLowerCase();
  box.innerHTML = "";
  for (const line of S.consoleLines) {
    if (!consoleLineMatchesFilter(line, q)) continue;
    box.append(consoleLineNode(line));
  }
  if ((q || S.consoleFilterMode !== "all") && !box.childNodes.length) renderConsolePlaceholder(box, "No matching console lines.");
  updateConsoleJump(box);
}

function consoleLineMatchesFilter(line, query = (S.consoleSearch || "").toLowerCase()) {
  const text = String(line || "");
  if (query && !text.toLowerCase().includes(query)) return false;
  if (S.consoleFilterMode === "errors") return /ERROR|SEVERE|FATAL/i.test(text);
  if (S.consoleFilterMode === "warnings") return /WARN(?:ING)?/i.test(text);
  if (S.consoleFilterMode === "info") return /(?:\[|\/)INFO(?:\]|:)/i.test(text);
  if (S.consoleFilterMode === "players") {
    if (currentGameType() === "terraria-vanilla") return /^(?:: )?[^<>\[\]:\p{C}]{1,20} has (joined|left)\.$/u.test(text);
    return /joined the game|left the game|logged in with entity id|lost connection:|\[World\|[^\]]+\] Player '.+' joined world |\[Universe\|P\] Removing player '/i.test(text);
  }
  if (S.consoleFilterMode === "chat") {
    return /(?:\]:|\[CHAT\])\s*(?:\[Not Secure\]\s*)?(?:<[^>]+>|\[Server\])\s+/i.test(text)
      || /^(?:\[[^\]]*\bINFO\]\s+)?\[Server\]\s+/i.test(text);
  }
  return true;
}

function renderConsolePlaceholder(box, message) {
  box.innerHTML = "";
  box.append(el("div", { class: "console-line console-placeholder" }, message));
}

function appendConsoleLine(line) {
  const box = $("#console-box");
  if (!box) return;
  if (!consoleLineMatchesFilter(line)) return;
  if (box.querySelector(".console-placeholder")) box.innerHTML = "";
  const atBottom = consoleAtBottom(box);
  box.append(consoleLineNode(line));
  while (box.childNodes.length > CONSOLE_LINE_LIMIT) box.firstChild.remove();
  if (!S.consolePaused && atBottom) box.scrollTop = box.scrollHeight;
  updateConsoleJump(box);
}


async function pagePlayers(main) {
  const serverId = S.selectedServerId;
  const d = await api("/players");
  if (!main.isConnected || S.page !== "players" || S.selectedServerId !== serverId) return;
  const server = S.servers.find((entry) => entry.id === serverId);
  const hytale = server && serverGameType(server) === "hytale";
  const terraria = server && serverGameType(server) === "terraria-vanilla";
  const bedrock = server && serverGameType(server) === "minecraft-bedrock-vanilla";
  const manageByUsername = server && (hytale || bedrock || serverGameType(server).startsWith("minecraft-java-")) && can("server.players.manage");
  let players = [];
  const counts = el("div", { class: "toolbar" });
  const warning = el("p", { class: "muted", role: "status" });
  const search = el("input", { class: "page-search", type: "search", placeholder: "Search players", "aria-label": "Search players" });
  const tbody = el("tbody");
  let request = 0;
  const isCurrent = () => tbody.isConnected && S.page === "players" && S.selectedServerId === serverId;
  const refresh = async (reportErrors = true) => {
    if (!isCurrent()) return;
    const id = ++request;
    try {
      const data = await api("/players");
      if (isCurrent() && request === id) update(data);
    } catch (err) {
      if (isCurrent() && request === id && reportErrors) toast(err.message, "err");
    }
  };
  tbody.addEventListener("refresh", refresh);
  const refreshWhileVisible = async () => {
    if (!isCurrent()) return;
    await refresh(false);
    if (isCurrent()) setTimeout(refreshWhileVisible, 8000);
  };
  if (!DEMO_MODE) setTimeout(refreshWhileVisible, 8000);
  const afterAction = (result) => {
    if (bedrock) return refresh();
    if (!hytale && !terraria) return draw();
    // A running Hytale server persists commands asynchronously. Only show
    // badges reported by the server, including when profile lookup fails.
    if (result.saved_for_next_start || DEMO_MODE) return refresh();
    for (const delay of [500, 2500]) setTimeout(refresh, delay);
  };
  const bedrockAccess = bedrock ? el("div", { class: "card server-properties-card bedrock-access-card" }) : null;
  const bedrockAction = async (json, label) => {
    try {
      const result = await api(`/servers/${server.id}/players/action`, { method: "POST", json });
      toast(result.saved_for_next_start ? label + " saved for next start" : label + " applied", "ok");
      await refresh();
    } catch (error) {
      // Lockout guard: removing the last allowlist entry or demoting
      // the last operator needs an explicit confirmation, never a
      // silent apply.
      if (!json.confirm_lockout && /last (player|operator)/.test(error.message || "")) {
        confirmModal("Confirm lockout", error.message, "Do it anyway",
          () => bedrockAction({ ...json, confirm_lockout: true }, label));
        await refresh();
        return;
      }
      toast(error.message, "err");
      await refresh();
    }
  };
  let bedrockAddName = "";
  let bedrockPermName = "";
  let bedrockPermLevel = "member";
  const drawBedrockAccess = (data) => {
    if (!bedrockAccess) return;
    const allowlist = data.bedrock_allowlist || {};
    const entries = allowlist.entries || (allowlist.names || []).map((name) => ({ name }));
    const permissions = data.bedrock_permissions || [];
    const canManage = can("server.players.manage");
    const nameForXuid = (xuid) => entries.find((e) => e.xuid === xuid)?.name ||
      players.find((pl) => pl.xuid === xuid)?.username || xuid;
    const allowToggle = el("input", { type: "checkbox", "aria-label": "Require allowlist" });
    allowToggle.checked = !!allowlist.enabled;
    allowToggle.disabled = !canManage || !can("server.configuration.manage");
    allowToggle.addEventListener("change", async () => {
      try {
        const result = await api(`/configuration/property?server_id=${encodeURIComponent(server.id)}`,
          { method: "POST", json: { key: "allow-list", value: String(allowToggle.checked) } });
        toast(result.warning || (allowToggle.checked
          ? "Allowlist on. Restart the server to apply."
          : "Allowlist off. Restart the server to apply."), result.warning ? "err" : "ok");
      } catch (error) { toast(error.message, "err"); }
      await refresh();
    });
    const addName = el("input", { type: "text", placeholder: "Gamertag", "aria-label": "Gamertag to add to allowlist", value: bedrockAddName });
    addName.addEventListener("input", () => { bedrockAddName = addName.value; });
    const addButton = el("button", { class: "btn", type: "button", onclick: () => {
      const name = addName.value.trim();
      if (!name) { toast("Enter a gamertag first.", "err"); return; }
      bedrockAddName = "";
      bedrockAction({ username: name, action: "whitelist_add" }, `Add ${name} to allowlist`);
    } }, "Add player");
    const allowRows = entries.length ? entries.map((entry) => {
      const ignores = el("input", { type: "checkbox", "aria-label": `Ignore player limit for ${entry.name}` });
      ignores.checked = !!entry.ignores_player_limit;
      ignores.disabled = !canManage;
      ignores.addEventListener("change", () => bedrockAction(
        { username: entry.name, action: "whitelist_ignores", ignores_player_limit: ignores.checked },
        `Player-limit bypass for ${entry.name}`));
      return el("div", { class: "field-row bedrock-access-row" },
        el("span", {}, el("strong", {}, entry.name),
          entry.xuid ? el("span", { class: "hint mono" }, " XUID " + entry.xuid) : null),
        el("label", { class: "check-row" }, "Ignores player limit", ignores),
        canManage ? el("button", { class: "btn ghost", type: "button",
          onclick: () => bedrockAction({ username: entry.name, action: "whitelist_remove" },
            `Remove ${entry.name} from allowlist`) }, "Remove") : null);
    }) : [el("p", { class: "muted" }, allowlist.enabled
      ? "Allowlist is on but empty: nobody can join yet. Add the first player below."
      : "Allowlist is empty.")];
    const permName = el("input", { type: "text", placeholder: "Gamertag or XUID", "aria-label": "Gamertag or XUID for permission", value: bedrockPermName });
    permName.addEventListener("input", () => { bedrockPermName = permName.value; });
    const permLevel = el("select", { "aria-label": "Permission level to set" },
      ...["visitor", "member", "operator"].map((v) =>
        el("option", { value: v, selected: v === bedrockPermLevel ? "" : null }, capitalizeFirst(v))));
    permLevel.addEventListener("change", () => { bedrockPermLevel = permLevel.value; });
    const permButton = el("button", { class: "btn", type: "button", onclick: () => {
      const name = permName.value.trim();
      if (!name) { toast("Enter a gamertag or XUID first.", "err"); return; }
      bedrockPermName = "";
      bedrockAction({ username: name, action: "permission_set", permission: permLevel.value },
        `Permission for ${name}`);
    } }, "Set permission");
    const permRows = permissions.length ? permissions.map((perm) => {
      const level = el("select", { "aria-label": `Permission for ${nameForXuid(perm.xuid)}` },
        ...["visitor", "member", "operator"].map((v) =>
          el("option", { value: v, selected: v === perm.permission ? "" : null }, capitalizeFirst(v))));
      level.disabled = !canManage;
      level.addEventListener("change", () => bedrockAction(
        { username: perm.xuid, action: "permission_set", permission: level.value },
        `Permission for ${nameForXuid(perm.xuid)}`));
      return el("div", { class: "field-row bedrock-access-row" },
        el("span", {}, el("strong", {}, nameForXuid(perm.xuid)),
          el("span", { class: "hint mono" }, " XUID " + perm.xuid)),
        level,
        canManage ? el("button", { class: "btn ghost", type: "button",
          onclick: () => bedrockAction({ username: perm.xuid, action: "permission_remove" },
            `Remove permission for ${nameForXuid(perm.xuid)}`) }, "Remove") : null);
    }) : [el("p", { class: "muted" }, "No per-player permissions set; the default player permission level applies.")];
    bedrockAccess.replaceChildren(
      el("section", { class: "flow-section config-group" },
        el("h3", {}, "Bedrock allowlist"),
        el("p", { class: "muted" }, allowlist.enabled
          ? "Allowlist is on. Removing the last player asks first."
          : "Allowlist is off; anyone who can reach the server can join. Add players first, then turn it on."),
        el("div", { class: "field-row bedrock-access-row" },
          el("label", { class: "check-row" }, "Require allowlist (restart to apply)", allowToggle)),
        el("div", { class: "server-properties-fields" }, allowRows),
        canManage ? el("div", { class: "field-row bedrock-add-row" }, addName, addButton) : null),
      el("section", { class: "flow-section config-group" },
        el("h3", {}, "Bedrock permissions"),
        el("p", { class: "muted" }, "Set permission by gamertag or XUID. Demoting the last operator asks first."),
        el("div", { class: "server-properties-fields" }, permRows),
        canManage ? el("div", { class: "field-row bedrock-add-row" }, permName, permLevel, permButton) : null));
  };
  const update = (data) => {
    players = data.players || [];
    drawBedrockAccess(data);
    setOnlinePlayerCount(players);
    counts.replaceChildren(
      serverStatusBadge("running", { label: `${players.filter((p) => p.online).length} Online` }),
      serverStatusBadge("observed", { label: `${players.filter((p) => !hytale || p.first_seen_at).length} Observed` }));
    warning.textContent = data.access_warning || "";
    warning.hidden = !data.access_warning;
    draw();
  };
  let filterMode = "name-asc";
  const byName = (a, b) => String(a.username || "").localeCompare(String(b.username || ""), undefined, { sensitivity: "base" });
  const draw = () => {
    const q = search.value.trim().toLowerCase();
    let visible = players.filter((p) => !q || String(p.username).toLowerCase().includes(q) || (hytale && p.uuid?.toLowerCase().includes(q)));
    if (filterMode === "online-only") visible = visible.filter((p) => p.online);
    if (filterMode === "offline-only") visible = visible.filter((p) => !p.online);
    if (filterMode === "op-only") visible = visible.filter((p) => p.op);
    if (filterMode === "banned-only") visible = visible.filter((p) => p.banned);
    if (filterMode === "whitelisted-only") visible = visible.filter((p) => p.whitelisted);
    visible.sort((a, b) => {
      if (filterMode === "name-desc") return -byName(a, b);
      if (filterMode === "online-first") return Number(b.online) - Number(a.online) || byName(a, b);
      if (filterMode === "offline-first") return Number(a.online) - Number(b.online) || byName(a, b);
      if (filterMode === "last-seen-newest") return (Date.parse(b.last_seen_at) || 0) - (Date.parse(a.last_seen_at) || 0) || byName(a, b);
      if (filterMode === "last-seen-oldest") return (Date.parse(a.last_seen_at) || 0) - (Date.parse(b.last_seen_at) || 0) || byName(a, b);
      if (filterMode === "playtime-most") return Number(b.observed_playtime_seconds || 0) - Number(a.observed_playtime_seconds || 0) || byName(a, b);
      if (filterMode === "playtime-least") return Number(a.observed_playtime_seconds || 0) - Number(b.observed_playtime_seconds || 0) || byName(a, b);
      return byName(a, b);
    });
    tbody.innerHTML = "";
    tbody.append(...(visible.length ? visible.map((player) => playerRow(player, server, afterAction)) : [el("tr", {}, el("td", { colspan: "6", class: "muted" }, players.length ? "No matching players." : "No players seen yet."))]));
  };
  const filterModes = [
    ["name-asc", "Name: A-Z"],
    ["name-desc", "Name: Z-A"],
    ["online-first", "Status: Online first"],
    ["offline-first", "Status: Offline first"],
    ["last-seen-newest", "Last seen: Newest"],
    ["last-seen-oldest", "Last seen: Oldest"],
    ["playtime-most", "Playtime: Most"],
    ["playtime-least", "Playtime: Least"],
    ["online-only", "Online only"],
    ["offline-only", "Offline only"],
    ["op-only", "OP only"],
    ["whitelisted-only", "Whitelisted only"],
    ["banned-only", "BANNED only"],
  ];
  const filterControl = pageFilterMenu("Filter players", terraria ? filterModes.slice(0, -3) : filterModes, (value) => {
    filterMode = value;
    draw();
  }, filterMode);
  search.addEventListener("input", draw);
  main.innerHTML = "";
  main.append(
    pageHeader("Players", terraria ? "Online and recent Terraria characters." : "Online and recent players.", [
      el("div", { class: "page-search-filter-controls players-search-controls" }, search, filterControl,
        manageByUsername ? attachScreenCaption(el("button", {
          class: "btn small icon-button player-name-action", type: "button",
          title: "Manage player", "aria-label": "Manage player",
          onclick: () => playerUsernameAction(server, afterAction),
        }, solarIcon("add-circle-linear")), "Manage player") : null),
    ], overviewBackButton(), "mobile-header-action-row"),
    counts, warning,
    el("div", { class: "table-wrap players-table" },
      el("table", {},
        el("thead", {}, el("tr", {},
          el("th", {}, "Player"), el("th", {}, "Status"),
          el("th", { class: "mobile-hide" }, "First seen"), el("th", { class: "mobile-hide" }, "Last seen"),
          el("th", { class: "mobile-hide player-observed-playtime" }, "Playtime"), el("th", {}, el("span", { class: "sr-only" }, "Actions")))),
        tbody)),
    ...(bedrockAccess ? [el("h2", {}, "Bedrock access"), bedrockAccess] : []));
  update(d);
}

function playerUsernameAction(server, afterAction) {
  const hytale = serverGameType(server) === "hytale";
  const bedrock = serverGameType(server) === "minecraft-bedrock-vanilla";
  const actions = bedrock
    ? { whitelist_add: "Add to allowlist", whitelist_remove: "Remove from allowlist",
        permission_set: "Set permission", permission_remove: "Remove permission" }
    : { ban: "Ban", whitelist_add: "Whitelist", op: "OP" };
  const icons = { ban: "lock-keyhole-linear", whitelist_add: "shield-check-linear", whitelist_remove: "shield-cross-bold", op: "key-linear", permission_set: "key-linear", permission_remove: "shield-cross-bold" };
  const username = el("input", { type: "text", required: "",
    pattern: bedrock ? "[A-Za-z0-9 _\-.#]{1,64}" : hytale ? "[A-Za-z0-9_]{1,32}|[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}" : "[A-Za-z0-9_]{1,16}",
    autocomplete: "off", autocapitalize: "off", spellcheck: "false" });
  const reason = el("input", { type: "text", placeholder: "Optional" });
  const reasonRow = el("div", { class: "field-row hidden" }, el("label", {}, "Ban reason", reason));
  const permissionLevel = el("select", { "aria-label": "Permission level" },
    el("option", { value: "visitor" }, "Visitor"),
    el("option", { value: "member", selected: "" }, "Member"),
    el("option", { value: "operator" }, "Operator"));
  const permissionRow = el("div", { class: "field-row hidden" }, el("label", {}, "Permission level", permissionLevel));
  let selectedAction = "";
  const actionButtons = el("div", { class: "row-actions player-username-actions", role: "group", "aria-label": "Action" },
    ...Object.entries(actions).map(([value, label]) => el("button", {
      class: "btn ghost", type: "button", "aria-pressed": "false",
      onclick: (event) => {
        selectedAction = value;
        for (const button of actionButtons.children) {
          const selected = button === event.currentTarget;
          button.setAttribute("aria-pressed", String(selected));
          button.classList.toggle("ghost", !selected);
          button.classList.toggle("danger", selected && value === "ban");
          button.classList.toggle("primary", selected && value !== "ban");
        }
        reasonRow.classList.toggle("hidden", value !== "ban");
        permissionRow.classList.toggle("hidden", value !== "permission_set");
      },
    }, solarIcon(icons[value]), label)));

  modal("Manage player", [
    el("p", { class: "muted" }, `Manage player access for ${server.display_name}. ` + (bedrock
      ? "Add the first player so nobody is locked out."
      : hytale
      ? "For someone who hasn't joined yet, use their UUID when granting OP or while the server is stopped."
      : "Changes made while the server is stopped take effect on its next start.")),
    el("div", { class: "field-row" }, el("label", {}, bedrock ? "Bedrock gamertag" : hytale ? "Hytale username or UUID" : "Minecraft username", username)),
    el("div", { class: "field-row" }, el("span", {}, "Action"), actionButtons),
    reasonRow, permissionRow,
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Apply", "primary", async (close, event) => {
      username.value = username.value.trim();
      if (!username.reportValidity()) return;
      if (!selectedAction) { actionButtons.firstElementChild.focus(); toast("Choose an action", "err"); return; }
      const name = username.value;
      const command = selectedAction;
      const button = event.currentTarget;
      button.disabled = true;
      try {
        const result = await api(`/servers/${server.id}/players/action`, { method: "POST", json: {
          username: name, action: command, reason: command === "ban" ? reason.value.trim() : "",
          ...(command === "permission_set" ? { permission: permissionLevel.value } : {}),
        } });
        if (button.isConnected) close();
        if (hytale || bedrock) afterAction(result);
        toast(result.saved_for_next_start ? `${actions[command]} saved for ${name}` : `${actions[command]} sent for ${name}`, "ok");
      } catch (error) { toast(error.message, "err"); }
      finally { button.disabled = false; }
    }],
  ]);
}

function playerRow(p, server, onUpdated) {
  const hytale = p.hytale || (server && serverGameType(server) === "hytale");
  const fallback = playerInitialsChip(p.username, "player-avatar player-avatar-fallback");
  const terraria = p.terraria || (server && serverGameType(server) === "terraria-vanilla");
  const avatar = playerAppearanceAvatar(p, "player-avatar player-avatar-doll")
    || (terraria ? fallback : playerFaceImage(p.username, hytale, fallback, 32, "player-avatar"));
  const profileURL = hytale || terraria ? "" : playerNameMCProfileURL(p.uuid, p.username);
  const playerSkin = profileURL
    ? el("a", {
      class: "player-avatar-link",
      href: profileURL,
      target: "_blank",
      rel: "noopener noreferrer",
      title: `View ${p.username} on NameMC`,
      "aria-label": `View ${p.username} on NameMC`,
    }, avatar)
    : avatar;
  const username = String(p.username || "Unknown");
  const usernameTicker = el("span", {
    class: "player-name-ticker",
    title: hytale && p.uuid ? p.uuid : username,
    "aria-label": username,
    onpointerenter: () => updatePlayerNameTicker(usernameTicker),
    onfocus: () => updatePlayerNameTicker(usernameTicker),
  },
    el("span", { class: "player-name-ticker-track" },
      el("strong", { class: "player-name-ticker-text" }, username),
      el("strong", { class: "player-name-ticker-text player-name-ticker-clone", "aria-hidden": "true" }, username)));
  const row = el("tr", {
    onclick: (event) => {
      if (!window.matchMedia("(max-width: 820px)").matches || event.target.closest("a, button, input, select, textarea, [role='menuitem']")) return;
      updatePlayerNameTicker(usernameTicker);
      if (!usernameTicker.classList.contains("is-overflowing")) return;
      const activate = !usernameTicker.classList.contains("is-ticker-active");
      $$(".player-name-ticker.is-ticker-active").forEach((ticker) => ticker.classList.remove("is-ticker-active"));
      usernameTicker.classList.toggle("is-ticker-active", activate);
    },
  },
    el("td", {}, el("div", { class: "player-identity" }, playerSkin,
      el("span", { class: "player-name-block" },
        el("span", { class: "player-name-line" },
          usernameTicker,
          p.op ? el("span", { class: "player-tag" }, "OP") : null,
          p.whitelisted ? el("span", { class: "player-tag", title: "Whitelisted", "aria-label": "Whitelisted" }, "WL") : null,
          p.banned ? el("span", { class: "player-tag" }, "BANNED") : null),
        el("span", { class: "mobile-only mobile-row-detail player-status" + (p.online ? "" : " is-offline") }, p.online ? "Online" : "Offline")))),
    el("td", {}, el("span", { class: "player-status" + (p.online ? "" : " is-offline") }, p.online ? "Online" : "Offline")),
    el("td", { class: "mobile-hide" }, fmtTime(p.first_seen_at)),
    el("td", { class: "mobile-hide" }, fmtTime(p.last_seen_at)),
    el("td", { class: "mobile-hide player-observed-playtime" }, hytale && !p.first_seen_at ? "-" : fmtDur(p.observed_playtime_seconds)),
    el("td", { class: "table-actions" }, can("server.players.manage") ? playerActions(p, server, hytale, onUpdated) : ""));
  requestAnimationFrame(() => updatePlayerNameTicker(usernameTicker));
  document.fonts?.ready.then(() => updatePlayerNameTicker(usernameTicker));
  return row;
}

function updatePlayerNameTicker(ticker) {
  if (!ticker?.isConnected) return;
  const text = ticker.querySelector(".player-name-ticker-text:not(.player-name-ticker-clone)");
  if (!text) return;
  const range = document.createRange();
  range.selectNodeContents(text);
  const textWidth = Math.max(text.scrollWidth, range.getBoundingClientRect().width);
  range.detach?.();
  const overflowing = ticker.clientWidth > 0 && textWidth > ticker.clientWidth + 1;
  ticker.classList.toggle("is-overflowing", overflowing);
  if (overflowing) {
    ticker.style.setProperty("--player-ticker-duration", `${Math.max(6, (textWidth + 24) / 24).toFixed(2)}s`);
    ticker.tabIndex = 0;
  } else {
    ticker.classList.remove("is-ticker-active");
    ticker.style.removeProperty("--player-ticker-duration");
    ticker.removeAttribute("tabindex");
  }
}

let playerNameTickerResizeFrame = 0;
window.addEventListener("resize", () => {
  cancelAnimationFrame(playerNameTickerResizeFrame);
  playerNameTickerResizeFrame = requestAnimationFrame(() => {
    playerNameTickerResizeFrame = requestAnimationFrame(() => {
      $$(".player-name-ticker").forEach(updatePlayerNameTicker);
    });
  });
});

function playerNameMCProfileURL(uuid, username = "") {
  const value = String(uuid || "").trim();
  if (/^(?:[0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i.test(value)) {
    return `https://namemc.com/profile/${encodeURIComponent(value)}`;
  }
  const name = String(username || "").trim();
  if (!/^[A-Za-z0-9_]{1,16}$/.test(name)) return "";
  return `https://namemc.com/profile/${encodeURIComponent(name)}`;
}

function pageAccount(main) {
  main.innerHTML = "";
  main.append(
    pageHeader("Account", null),
    el("div", { class: "card account-no-access-card" },
      solarIcon("shield-keyhole-linear"),
      el("div", {},
        el("h3", {}, "No primary workspace assigned"),
        el("p", { class: "muted" }, `The ${capitalizeFirst(S.me.role)} role currently has no workspace pages assigned. An Owner can change the role configuration.`)),
      el("div", { class: "actions" },
        el("button", { class: "btn ghost", onclick: () => navigate("security") }, "Account security"),
        el("button", { class: "btn ghost", onclick: () => navigate("appearance") }, "Appearance"))),
  );
}

// Player profile pictures without a fetched face (Terraria characters and
// image-load failures): a deterministic initials chip, or, when the server
// reports character appearance data, an original inline-SVG doll tinted by
// the character's own colors. No game sprites or other third-party art.
const PLAYER_CHIP_COLORS = ["#7c4a2d", "#38618c", "#3f7a52", "#7a4a7e", "#8a5a00", "#a03d3d", "#2f6f6a", "#5b5ea6", "#86476b"];

function playerInitials(username) {
  const parts = String(username || "").split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  const letters = parts.length > 1
    ? parts.slice(0, 2).map((part) => [...part][0])
    : [...(parts[0] || "")].slice(0, 2);
  return letters.join("").toUpperCase() || "?";
}

function playerInitialsChip(username, className) {
  let hash = 0x811c9dc5;
  for (const char of String(username || "?").toLowerCase()) {
    hash ^= char.codePointAt(0);
    hash = Math.imul(hash, 0x01000193);
  }
  const color = PLAYER_CHIP_COLORS[(hash >>> 0) % PLAYER_CHIP_COLORS.length];
  return el("span", {
    class: className, "aria-hidden": "true", style: `background:${color};color:#fff`,
  }, playerInitials(username));
}

// Only a validated #rrggbb ever reaches the SVG markup, so appearance data
// from the server cannot inject attributes or elements.
function normalizeHexColor(value, fallback) {
  const match = String(value ?? "").trim().match(/^#?([0-9a-f]{3}|[0-9a-f]{6})(?:[0-9a-f]{2})?$/i);
  if (!match) return fallback;
  const hex = match[1].toLowerCase();
  return "#" + (hex.length === 3 ? [...hex].map((digit) => digit + digit).join("") : hex);
}

function shadeHexColor(hex, amount) {
  const target = amount < 0 ? 0 : 255;
  const mix = Math.abs(amount);
  const channel = (offset) => {
    const value = parseInt(hex.slice(offset, offset + 2), 16);
    return Math.round(value + (target - value) * mix).toString(16).padStart(2, "0");
  };
  return "#" + channel(1) + channel(3) + channel(5);
}

function appearanceHairStyle(hair) {
  if (typeof hair === "string") {
    const name = hair.toLowerCase();
    if (/bald|none|shaved/.test(name)) return "bald";
    if (/mohawk|mohican/.test(name)) return "mohawk";
    if (/pony/.test(name)) return "ponytail";
    if (/bun|topknot/.test(name)) return "bun";
    if (/curl|afro/.test(name)) return "curly";
    if (/long/.test(name)) return "long";
    if (/bob/.test(name)) return "bob";
    if (/spik/.test(name)) return "spiky";
    if (/buzz|short/.test(name)) return "buzz";
    if (!/^\d+$/.test(name.trim())) return "swept";
    hair = Number(name);
  }
  const id = Number(hair);
  if (!Number.isFinite(id)) return "swept";
  if (id < 0) return "bald";
  return ["swept", "spiky", "long", "bob", "mohawk", "bun", "ponytail"][Math.floor(id) % 7];
}

function appearanceClothingStyle(skinVariant) {
  if (typeof skinVariant === "string") {
    const name = skinVariant.toLowerCase();
    if (/dress|skirt|tunic/.test(name)) return "dress";
    if (/vest|jacket|coat/.test(name)) return "vest";
    if (/long|robe/.test(name)) return "long-sleeve";
    if (!/^\d+$/.test(name.trim())) return "tee";
    skinVariant = Number(name);
  }
  const id = Number(skinVariant);
  if (!Number.isFinite(id)) return "tee";
  return ["tee", "long-sleeve", "dress", "vest"][Math.abs(Math.floor(id)) % 4];
}

function appearanceHasEquipment(equipment) {
  if (Array.isArray(equipment)) return equipment.some((item) => appearanceHasEquipment(item));
  if (equipment && typeof equipment === "object") {
    return Object.values(equipment).some((item) => item && item !== 0
      && (typeof item !== "object" || appearanceHasEquipment(item)));
  }
  return Boolean(equipment);
}

// Returns an SVG doll for players with appearance data, or null when there
// is none (vanilla servers / unknown characters) so callers can fall back
// to the initials chip.
function playerAppearanceAvatar(player, className) {
  const appearance = player?.appearance;
  if (!appearance || typeof appearance !== "object") return null;
  const colors = appearance.colors && typeof appearance.colors === "object" ? appearance.colors : {};
  const hair = normalizeHexColor(colors.hair, "#4a2c17");
  const skin = normalizeHexColor(colors.skin, "#e8b48c");
  const eye = normalizeHexColor(colors.eye, "#2b2118");
  const shirt = normalizeHexColor(colors.shirt, "#3f7a52");
  const undershirt = normalizeHexColor(colors.undershirt, "#e8e3d3");
  const pants = normalizeHexColor(colors.pants, "#37474f");
  const shoes = normalizeHexColor(colors.shoes, "#4a3421");
  const hairDark = shadeHexColor(hair, -0.25);
  const skinDark = shadeHexColor(skin, -0.22);
  const shirtDark = shadeHexColor(shirt, -0.22);
  const hairStyle = appearanceHairStyle(appearance.hair);
  const clothing = appearanceClothingStyle(appearance.skinVariant ?? appearance.skin_variant);

  const backHair = {
    long: `<path fill="${hair}" d="M8.6 12.5c0-6 3.3-9.5 7.4-9.5s7.4 3.5 7.4 9.5v8.3c0 1-.8 1.7-1.8 1.7H10.4c-1 0-1.8-.7-1.8-1.7Z"/>`,
    bob: `<path fill="${hair}" d="M8.9 11.5c0-5.4 3.2-8.5 7.1-8.5s7.1 3.1 7.1 8.5v4.2c0 1-.8 1.8-1.8 1.8H10.7c-1 0-1.8-.8-1.8-1.8Z"/>`,
    ponytail: `<path fill="${hair}" d="M20.6 4.6c2.6 1.2 3.9 4.6 3.4 9.4-.3 3.4-1.5 6-3.1 7.6-.7-3.9-.9-8-.3-12.4.2-1.7.2-3.2 0-4.6Z"/>`,
  }[hairStyle] || "";
  const frontHair = {
    bald: `<path fill="none" stroke="#fff" stroke-linecap="round" stroke-width="1.1" opacity=".35" d="M12.4 6.2c.8-1 2-1.6 3.3-1.7"/>`,
    buzz: `<path fill="${hair}" opacity=".85" d="M10.4 8.6c-.2-3.6 2.4-5.6 5.6-5.6s5.8 2 5.6 5.6c-1.7-1.2-3.6-1.8-5.6-1.8s-3.9.6-5.6 1.8Z"/>`,
    swept: `<path fill="${hair}" d="M10.2 10c-.5-4.6 2.2-7.4 5.8-7.4 3.9 0 6.3 3 5.8 7.2l-2.2-2.9c-3 1.3-6.2 1.2-9.4 3.1Z"/><rect fill="${hair}" x="10.1" y="8.6" width="1.7" height="3.6" rx=".8"/><rect fill="${hair}" x="20.2" y="8.6" width="1.7" height="3.6" rx=".8"/>`,
    spiky: `<path fill="${hair}" d="M10.2 10.2 9.6 5.4l2.7 1.6.4-4 2.6 2.7 1.6-3.4 1.4 3.5 2.8-2.4.3 4.1 2.8-1.3-.8 4.4c-2.1-1.4-4.6-2.1-7.4-2.1s-5.2.7-5.8 1.7Z"/>`,
    long: `<path fill="${hair}" d="M10.2 9.4c-.3-4 2.3-6.6 5.8-6.6s6.1 2.6 5.8 6.6c-1.8-1.6-3.8-2.4-5.8-2.4s-4 .8-5.8 2.4Z"/><rect fill="${hair}" x="9.7" y="7.6" width="2.1" height="11.4" rx="1"/><rect fill="${hair}" x="20.2" y="7.6" width="2.1" height="11.4" rx="1"/>`,
    bob: `<path fill="${hair}" d="M10.2 9.2c-.3-4 2.3-6.6 5.8-6.6s6.1 2.6 5.8 6.6c-3.9-1.5-7.7-1.5-11.6 0Z"/><rect fill="${hair}" x="9.9" y="7.8" width="2" height="7.4" rx="1"/><rect fill="${hair}" x="20.1" y="7.8" width="2" height="7.4" rx="1"/>`,
    mohawk: `<path fill="${hair}" d="M13.9 8.2 13.4 3l1.8 1.6L16 1.2l1 3.4L18.7 3l-.5 5.2c-1.4-.7-2.9-.7-4.3 0Z"/><path fill="${hairDark}" d="M10.5 8.8c.1-2.8 2.4-4.6 5.5-4.6s5.4 1.8 5.5 4.6c-1.8-.9-3.6-1.4-5.5-1.4s-3.7.5-5.5 1.4Z"/>`,
    bun: `<circle fill="${hair}" cx="16" cy="2.7" r="2.5"/><path fill="${hair}" d="M10.2 9.6c-.4-4.2 2.3-7 5.8-7s6.2 2.8 5.8 7c-1.9-1.7-3.9-2.6-5.8-2.6s-3.9.9-5.8 2.6Z"/>`,
    ponytail: `<path fill="${hair}" d="M10.2 9.6c-.4-4.2 2.3-7 5.8-7s6.2 2.8 5.8 7c-1.9-1.7-3.9-2.6-5.8-2.6s-3.9.9-5.8 2.6Z"/><circle fill="${shirt}" cx="21.3" cy="4.4" r="1.2"/>`,
    curly: `<g fill="${hair}"><circle cx="11.6" cy="6.4" r="2.4"/><circle cx="14" cy="4.4" r="2.6"/><circle cx="16.6" cy="4.2" r="2.6"/><circle cx="19.2" cy="5.4" r="2.5"/><circle cx="20.6" cy="8" r="2.1"/><circle cx="11.2" cy="8.8" r="2"/></g>`,
  }[hairStyle];

  const sleeve = clothing === "long-sleeve" ? 5.6 : 3.1;
  const arms = `<rect fill="${skin}" x="8.5" y="15.8" width="3" height="7.4" rx="1.5"/>`
    + `<rect fill="${skin}" x="20.5" y="15.8" width="3" height="7.4" rx="1.5"/>`
    + `<rect fill="${shirt}" x="8.5" y="15.8" width="3" height="${sleeve}" rx="1.5"/>`
    + `<rect fill="${shirt}" x="20.5" y="15.8" width="3" height="${sleeve}" rx="1.5"/>`;
  const legs = clothing === "dress"
    ? `<rect fill="${skin}" x="12.9" y="23.6" width="2.5" height="5.2" rx="1.1"/><rect fill="${skin}" x="16.6" y="23.6" width="2.5" height="5.2" rx="1.1"/>`
    : `<rect fill="${pants}" x="12.4" y="22.2" width="3.3" height="6.4" rx="1.2"/><rect fill="${pants}" x="16.3" y="22.2" width="3.3" height="6.4" rx="1.2"/>`
      + `<rect fill="${shadeHexColor(pants, -0.25)}" x="15.4" y="22.2" width="1.2" height="6.4"/>`;
  const footwear = `<rect fill="${shoes}" x="11.9" y="28.3" width="4" height="2.1" rx="1"/>`
    + `<rect fill="${shoes}" x="16.1" y="28.3" width="4" height="2.1" rx="1"/>`;
  const torso = {
    tee: `<rect fill="${shirt}" x="11" y="15" width="10" height="8" rx="2"/><path fill="${undershirt}" d="M13.9 15h4.2l-2.1 2.2Z"/><rect fill="${shirtDark}" x="11" y="21.6" width="10" height="1.4"/>`,
    "long-sleeve": `<rect fill="${shirt}" x="11" y="15" width="10" height="8" rx="2"/><path fill="${undershirt}" d="M13.9 15h4.2l-2.1 2.2Z"/><rect fill="${undershirt}" x="11" y="21.4" width="10" height="1.6"/>`,
    dress: `<path fill="${shirt}" d="M11.6 15h8.8l2 9.4c.1.8-.5 1.4-1.3 1.4H10.9c-.8 0-1.4-.6-1.3-1.4Z"/><path fill="${undershirt}" d="M13.9 15h4.2l-2.1 2.2Z"/><path fill="${undershirt}" d="M10.2 23.2h11.6l.4 1.8H9.8Z"/><rect fill="${pants}" x="11.4" y="19.8" width="9.2" height="1.5"/>`,
    vest: `<rect fill="${undershirt}" x="11" y="15" width="10" height="8" rx="2"/><path fill="${shirt}" d="M11 17c0-1.1.9-2 2-2h1.2v8H11Z"/><path fill="${shirt}" d="M21 17c0-1.1-.9-2-2-2h-1.2v8H21Z"/><rect fill="${shadeHexColor(undershirt, -0.18)}" x="15.7" y="16.4" width=".7" height="6.6"/>`,
  }[clothing];
  // A plain strap hints at carried equipment without inventing an item.
  const strap = appearanceHasEquipment(appearance.equipment ?? [appearance.armor, appearance.misc_equip])
    ? `<path fill="none" stroke="${shadeHexColor(pants, -0.3)}" stroke-width="1.5" d="M12 15.6 20.2 22.6"/><rect fill="${shoes}" x="15.3" y="18.4" width="1.7" height="1.7" rx=".4"/>`
    : "";

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", className);
  svg.setAttribute("viewBox", "0 0 32 32");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.innerHTML = `<rect fill="${undershirt}" opacity=".16" width="32" height="32"/>`
    + `<circle fill="${shirt}" opacity=".15" cx="16" cy="15.5" r="13"/>`
    + `<ellipse fill="#000" opacity=".16" cx="16" cy="30.1" rx="9" ry="1.5"/>`
    + backHair + legs + footwear + arms + torso + strap
    + `<rect fill="${skinDark}" x="14.6" y="13.6" width="2.8" height="2.4" rx="1"/>`
    + `<circle fill="${skin}" cx="10.4" cy="9.6" r="1.5"/><circle fill="${skin}" cx="21.6" cy="9.6" r="1.5"/>`
    + `<rect fill="${skin}" x="10.4" y="3.4" width="11.2" height="11.4" rx="3.4"/>`
    + `<rect fill="#000" opacity=".07" x="17.8" y="3.4" width="3.8" height="11.4" rx="1.9"/>`
    + `<rect fill="${eye}" x="13.1" y="9.3" width="1.6" height="2.1" rx=".8"/>`
    + `<rect fill="${eye}" x="17.3" y="9.3" width="1.6" height="2.1" rx=".8"/>`
    + `<circle fill="#fff" cx="13.6" cy="9.9" r=".42"/><circle fill="#fff" cx="17.8" cy="9.9" r=".42"/>`
    + `<path fill="none" stroke="${hairDark}" stroke-linecap="round" stroke-width=".8" d="M12.9 8.3h2M17.1 8.3h2"/>`
    + `<path fill="none" stroke="${skinDark}" stroke-linecap="round" stroke-width=".9" d="M14.7 12.7c.8.6 1.8.6 2.6 0"/>`
    + frontHair;
  return svg;
}

function playerFaceImage(username, hytale, fallback, displaySize, className = "") {
  // Hyvatar takes usernames. A UUID-only entry has no known name yet.
  if (hytale && !/^[A-Za-z0-9_]{1,32}$/.test(username || "")) return fallback;
  const name = encodeURIComponent(String(username || "MHF_Steve"));
  const local = hytale ? `/api/players/avatar?game=hytale&username=${name}` : `/api/players/avatar?username=${name}&size=64`;
  const direct = hytale ? `https://hyvatar.io/render/${name}?size=256&rotate=45` : `https://minotar.net/helm/${name}/64.png`;
  const image = el("img", {
    class: hytale ? (className + " hytale-player-face").trim() : className,
    src: DEMO_MODE ? direct : local, alt: "", width: displaySize, height: displaySize,
    loading: "lazy", decoding: "async", referrerpolicy: "no-referrer",
    onerror: () => {
      if (!hytale && !DEMO_MODE && image.src !== direct) image.src = direct;
      else image.replaceWith(fallback);
    },
  });
  return image;
}

function playerActions(p, server, hytale, onUpdated) {
  const terraria = p.terraria || (server && serverGameType(server) === "terraria-vanilla");
  const bedrock = server && serverGameType(server) === "minecraft-bedrock-vanilla";
  if (terraria && !p.online) return null;
  const act = (label, apiAction, needsReason, onSuccess = null, buttonStyle = "danger") => () => {
    const reason = el("input", { placeholder: "Reason (optional)" });
    modal(`${label} ${p.username}`,
      needsReason ? [el("div", { class: "field-row" }, reason)] : [el("p", {}, `Confirm ${label.toLowerCase()} for ${p.username}?`)],
      [["Cancel", "ghost", (c) => c()],
       [label, buttonStyle, async (c) => {
         c();
         try {
           const path = server ? `/servers/${server.id}/players/action` : "/players/action";
           const result = await api(path, { method: "POST", json: { action: apiAction, username: hytale && p.uuid ? p.uuid : p.username, reason: reason.value || "" } });
           if (hytale || terraria || bedrock) onUpdated(result);
           else if (onSuccess) onSuccess();
           toast(result.saved_for_next_start ? `${label} saved for ${p.username}` : `${label} sent for ${p.username}`, "ok");
         } catch (e) { toast(e.message, "err"); }
       }]]);
  };
  const actions = bedrock ? [
    {
      slot: "whitelist",
      label: p.whitelisted ? "Remove from allowlist" : "Add to allowlist",
      icon: p.whitelisted ? "shield-cross-bold" : "shield-check-linear",
      run: act(p.whitelisted ? "Remove from allowlist" : "Add to allowlist",
        p.whitelisted ? "whitelist_remove" : "whitelist_add", false, null, "primary"),
    },
  ] : terraria ? [
    { slot: "kick", label: "Kick", icon: "sport-shoe-bold", danger: true, run: act("Kick", "kick", false) },
    { slot: "ban", label: "Ban", icon: "sledgehammer-bold", danger: true, run: act("Ban", "ban", false) },
  ] : [
    p.online ? { slot: "kick", label: "Kick", icon: "sport-shoe-bold", danger: true, run: act("Kick", "kick", !hytale) } : null,
    {
      slot: "ban",
      label: p.banned ? "Unban" : "Ban",
      icon: p.banned ? "adhesive-plaster-bold" : "sledgehammer-bold",
      danger: !p.banned,
      run: act(p.banned ? "Unban" : "Ban", p.banned ? "pardon" : "ban", !p.banned, () => {
        p.banned = !p.banned;
        if (onUpdated) onUpdated();
      }, p.banned ? "primary" : "danger"),
    },
    {
      slot: "whitelist",
      label: p.whitelisted ? "Unwhitelist" : "Whitelist",
      icon: p.whitelisted ? "shield-cross-bold" : "shield-check-linear",
      run: act(p.whitelisted ? "Unwhitelist" : "Whitelist", p.whitelisted ? "whitelist_remove" : "whitelist_add", false, () => {
        p.whitelisted = !p.whitelisted;
        if (onUpdated) onUpdated();
      }, "primary"),
    },
    {
      slot: "op",
      label: p.op ? "Deop" : "Op",
      icon: p.op ? "crown-broken" : "crown-bold",
      danger: p.op,
      run: act(p.op ? "Deop" : "Op", p.op ? "deop" : "op", false, () => {
        p.op = !p.op;
        if (onUpdated) onUpdated();
      }, p.op ? "danger" : "primary"),
    },
  ];
  const desktop = el("div", { class: terraria || bedrock ? "desktop-row-actions" : "desktop-row-actions player-action-grid" },
    ...actions.map((action) => action
      ? el("button", { class: `btn ghost player-action-${action.slot}`, onclick: action.run },
        action.slot === "whitelist" ? solarIcon(action.icon) : null, action.label)
      : el("span", { class: "player-action-placeholder", "aria-hidden": "true" })));
  const mobile = overflowActionsMenu(`Actions for ${p.username}`,
    actions.filter(Boolean).map((action) => el("button", {
      class: "action-menu-item" + (action.danger ? " danger" : ""),
      type: "button", role: "menuitem", onclick: action.run,
    }, solarIcon(action.icon), action.label)), "mobile-row-actions");
  return el("div", { class: "responsive-row-actions" }, desktop, mobile);
}


let filePath = "";
let fileEscapeAction = null;
let fileBrowseRoot = "project";

function currentFileProject() {
  return S.servers.find((server) => server.id === S.managedServerId)
    || S.servers.find((server) => server.id === S.activeId)
    || null;
}

function projectServersPath(project) {
  if (!project || project.directory_missing) return "";
  const fallback = project.slug ? defaultServerStoragePath(serverGameType(project)) + "/" + project.slug : "";
  const directory = String(project.server_directory || fallback).replace(/\\/g, "/").replace(/^\/+|\/+$/g, "");
  if (project.external_directory) return directory ? "Linked servers/" + directory : "";
  return directory.startsWith("servers/") ? directory.slice("servers/".length) : "";
}

function registeredServerFolders(path, servers = S.servers) {
  const prefix = path ? path + "/" : "";
  const entries = new Map();
  for (const server of servers) {
    const directory = projectServersPath(server);
    if (!directory.startsWith(prefix)) continue;
    const name = directory.slice(prefix.length).split("/")[0];
    if (name && !entries.has(name)) {
      entries.set(name, { name, is_dir: true, mod_time: server.updated_at });
    }
  }
  return Array.from(entries.values());
}

function projectFolderName(project) {
  const directory = String(project?.server_directory || "").replace(/\\/g, "/").replace(/\/+$/g, "");
  return directory.split("/").filter(Boolean).pop() || project?.slug || "project";
}

function projectAtServersPath(path) {
  const clean = String(path || "").replace(/^\/+|\/+$/g, "");
  return S.servers
    .map((project) => ({ project, directory: projectServersPath(project) }))
    .filter(({ directory }) => directory && (clean === directory || clean.startsWith(directory + "/")))
    .sort((a, b) => b.directory.length - a.directory.length)[0] || null;
}

function appendFileQuery(path, key, value) {
  return `${path}${path.includes("?") ? "&" : "?"}${encodeURIComponent(key)}=${encodeURIComponent(value)}`;
}

function fileRequestScope(path = filePath, root = fileBrowseRoot, project = currentFileProject()) {
  if (root === "servers") {
    const match = projectAtServersPath(path);
    if (match) {
      const relative = path.slice(match.directory.length).replace(/^\/+/, "");
      return { path: relative, project: match.project, serversRoot: false, writable: true };
    }
    return { path, project: null, serversRoot: true, writable: false };
  }
  return { path, project, serversRoot: false, writable: true };
}

function fileScopeEndpoint(endpoint, scope) {
  if (scope.serversRoot) return appendFileQuery(endpoint, "root", "servers");
  if (scope.project?.id) return appendFileQuery(endpoint, "server_id", scope.project.id);
  return serverScopedPath(endpoint);
}

function filePathEndpoint(endpoint, path, scope = fileRequestScope(path)) {
  const pathWithQuery = appendFileQuery(fileScopeEndpoint(endpoint, scope), "path", scope.path);
  return { scope, url: DEMO_MODE ? pathWithQuery : selectedServerAPIPath(pathWithQuery) };
}

function parentFileLocation(path) {
  const parts = String(path || "").split("/").filter(Boolean);
  if (parts.length) return { root: fileBrowseRoot, path: parts.slice(0, -1).join("/") };
  if (fileBrowseRoot !== "project") return null;
  const projectPath = projectServersPath(currentFileProject());
  if (!projectPath) return null;
  const projectParts = projectPath.split("/").filter(Boolean);
  return { root: "servers", path: projectParts.slice(0, -1).join("/") };
}

function fileContextSubtitle(scope) {
  if (scope.project) {
    const state = scope.project.id === S.activeId ? "Selected" : "Not selected";
    return el("span", { class: "project-context" },
      el("strong", { class: "project-context-state" }, state),
      " project “",
      el("a", { class: "project-context-name", href: "#servers", onclick: (event) => { event.preventDefault(); navigate("servers", { serverTargetId: scope.project.id }); } }, scope.project.display_name),
      "”.");
  }
  return "Browsing outside of project.";
}

function activeProjectFilesButton(main, scope) {
  const activeProject = S.servers.find((server) => server.id === S.selectedServerId);
  if (!activeProject || scope.project?.id === activeProject.id) return null;
  return el("button", {
    class: "btn ghost small file-active-project-button",
    type: "button",
    title: `Back to current server: ${activeProject.display_name}`,
    onclick: () => {
      S.managedServerId = activeProject.id;
      filePath = "";
      fileBrowseRoot = "project";
      fileEscapeAction = null;
      S.pendingFileOpen = null;
      pageFiles(main, "", "project");
    },
  }, solarIcon("arrow-left-linear"), "Current server");
}

const FILE_ICON_GROUPS = [
  ["archive-linear", new Set(["7z", "bz2", "gz", "jar", "rar", "tar", "tgz", "war", "xz", "zip"])],
  ["gallery-linear", new Set(["avif", "bmp", "gif", "ico", "jpeg", "jpg", "png", "svg", "webp"])],
  ["music-note-linear", new Set(["aac", "flac", "m4a", "mp3", "ogg", "opus", "wav"])],
  ["video-frame-linear", new Set(["avi", "m4v", "mkv", "mov", "mp4", "webm"])],
  ["database-linear", new Set(["dat", "db", "mca", "mcr", "nbt", "sqlite", "sqlite3"])],
  ["command-linear", new Set(["bat", "cmd", "mcfunction", "ps1", "sh", "zsh"])],
  ["settings-linear", new Set(["cfg", "conf", "config", "ini", "json", "properties", "toml", "yaml", "yml"])],
  ["code-file-linear", new Set(["c", "cc", "cpp", "cs", "css", "go", "h", "hpp", "htm", "html", "java", "js", "jsx", "kt", "kts", "less", "lua", "php", "py", "rb", "rs", "sass", "scss", "sql", "ts", "tsx", "xml"])],
  ["code-file-linear", new Set(["a", "bin", "class", "dll", "dylib", "exe", "lib", "o", "obj", "pak", "pdb", "so", "wad", "zst"])],
];

const FILE_IMAGE_PREVIEW_EXTENSIONS = new Set(["avif", "bmp", "gif", "ico", "jpeg", "jpg", "png", "svg", "webp"]);
const FILE_AUDIO_PREVIEW_EXTENSIONS = new Set(["aac", "flac", "m4a", "mp3", "oga", "ogg", "opus", "wav"]);
const FILE_VIDEO_PREVIEW_EXTENSIONS = new Set(["m4v", "mov", "mp4", "ogv", "webm"]);
// Binaries and archives are download-only: opening one shows a
// not-supported view instead of attempting text editing.
const FILE_UNSUPPORTED_EXTENSIONS = new Set(["7z", "a", "bin", "bz2", "class", "dat", "db", "dll", "dylib", "ear", "exe", "gz", "jar", "lib", "mca", "mcr", "nbt", "o", "obj", "pak", "pdb", "rar", "so", "sqlite", "sqlite3", "tar", "tgz", "wad", "war", "xz", "zip", "zst"]);

function fileExtension(path) {
  const name = String(path || "").toLowerCase().split("/").pop() || "";
  return name.includes(".") ? name.split(".").pop() : "";
}

// Browser-playable media only; mkv/avi/wmv and friends stay download-only
// because browser support for them is unreliable.
function filePreviewKind(path) {
  const extension = fileExtension(path);
  if (FILE_IMAGE_PREVIEW_EXTENSIONS.has(extension)) return "image";
  if (FILE_AUDIO_PREVIEW_EXTENSIONS.has(extension)) return "audio";
  if (FILE_VIDEO_PREVIEW_EXTENSIONS.has(extension)) return "video";
  if (FILE_UNSUPPORTED_EXTENSIONS.has(extension)) return "unsupported";
  return "";
}

function fileIconName(entry) {
  if (entry.is_dir) return "folder-linear";
  const name = String(entry.name || "").toLowerCase();
  if (name === "eula.txt") return "shield-check-linear";
  if (["banned-ips.json", "banned-players.json", "ops.json", "usercache.json", "whitelist.json"].includes(name)) {
    return "users-group-rounded-linear";
  }
  if (name === "server-icon.png") return "gallery-linear";
  const extension = name.includes(".") ? name.split(".").pop() : "";
  for (const [icon, extensions] of FILE_ICON_GROUPS) {
    if (extensions.has(extension)) return icon;
  }
  return "document-text-linear";
}

function fileIdentity(entry, modified = "", icon = fileIconName(entry)) {
  return el("span", { class: "file-identity" },
    el("span", { class: "file-type-icon", "aria-hidden": "true" }, solarIcon(icon)),
    el("span", { class: "file-identity-copy" },
      el("span", { class: "file-name" }, entry.name),
      modified ? el("small", { class: "file-modified-mobile mobile-only" }, modified) : null));
}

function bindFileDirectoryDrop(surface, hint, canUpload, queueFiles) {
  let dragDepth = 0;
  const isFileDrag = (event) => event.dataTransfer?.types.includes("Files");
  const showDropTarget = (visible) => {
    surface.classList.toggle("is-file-drop-target", visible);
    hint.hidden = !visible;
  };
  surface.addEventListener("dragenter", (event) => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    dragDepth++;
    showDropTarget(canUpload());
  });
  surface.addEventListener("dragover", (event) => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    const allowed = canUpload();
    event.dataTransfer.dropEffect = allowed ? "copy" : "none";
    showDropTarget(allowed);
  });
  surface.addEventListener("dragleave", () => {
    dragDepth = Math.max(0, dragDepth - 1);
    if (!dragDepth) showDropTarget(false);
  });
  surface.addEventListener("drop", (event) => {
    if (!isFileDrag(event)) return;
    event.preventDefault();
    dragDepth = 0;
    showDropTarget(false);
    if (!canUpload()) return;
    if (Array.from(event.dataTransfer.items).some((item) => item.webkitGetAsEntry?.()?.isDirectory)) {
      toast("Drop individual files, or zip the folder first.", "err");
      return;
    }
    queueFiles(Array.from(event.dataTransfer.files));
  });
}

async function pageFiles(main, path = filePath, root = fileBrowseRoot) {
  // A deep link from elsewhere (for example the Configuration page naming the
  // file that owns the JVM settings) opens that file straight away.
  if (S.pendingFileOpen) {
    const pending = S.pendingFileOpen;
    S.pendingFileOpen = null;
    return openFile(main, pending.path, pending.returnTo);
  }
  if (S.pendingFilesPath) {
    path = S.pendingFilesPath;
    root = "project";
    S.pendingFilesPath = null;
  }
  let project = currentFileProject();
  if (root === "servers") {
    const projectMatch = projectAtServersPath(path);
    if (projectMatch) {
      project = projectMatch.project;
      path = path.slice(projectMatch.directory.length).replace(/^\/+/, "");
      root = "project";
    }
  }
  const scope = fileRequestScope(path, root, project);
  const hytaleModsDirectory = root === "project" && project && serverGameType(project) === "hytale" &&
    (path === "mods" || path === "Server/mods") ? path : null;
  const directoryRequest = filePathEndpoint("/files", path, scope);
  if (hytaleModsDirectory) directoryRequest.url = appendFileQuery(directoryRequest.url, "view", "mods");
  main.fileOpenRequest = null;
  const previousDirectoryRequest = main.fileDirectoryRequest;
  main.fileDirectoryRequest = directoryRequest;
  let entries;
  try {
    // The folders above projects come from the server list. Only ask the
    // Files API for paths inside a registered server's own directory.
    entries = scope.serversRoot ? registeredServerFolders(path) : await api(directoryRequest.url);
  } catch (err) {
    if (!main.isConnected || main.fileDirectoryRequest !== directoryRequest) return;
    main.fileDirectoryRequest = previousDirectoryRequest;
    if (previousDirectoryRequest) {
      toast(err.message, "err");
      return;
    }
    throw err;
  }
  if (!main.isConnected || main.fileDirectoryRequest !== directoryRequest) return;
  filePath = path;
  fileBrowseRoot = root;
  if (scope.project) S.managedServerId = scope.project.id;
  const parentLocation = parentFileLocation(path);
  fileEscapeAction = parentLocation
    ? () => pageFiles(main, parentLocation.path, parentLocation.root)
    : null;
  clearScreenCaption(main);
  main.innerHTML = "";
  let selectionMode = false;
  const selectedPaths = new Map();
  let lastVisibleEntries = [];
  let selectButton;
  let selectAllInput;
  let nameHeader;
  let fileList;
  let selectionAnchorPath = "";
  let selectionDrag = null;
  let suppressSelectionClick = false;
  let selectionAutoScrollFrame = 0;
  const renderedFileRows = new Map();
  const crumbs = el("div", { class: "breadcrumb", "aria-label": "Current folder" },
    el("a", { class: "breadcrumb-item", href: "#", onclick: (event) => { event.preventDefault(); pageFiles(main, "", fileBrowseRoot); } },
      fileBrowseRoot === "servers" ? "servers" : projectFolderName(currentFileProject())));
  let acc = "";
  for (const part of path.split("/").filter(Boolean)) {
    acc += (acc ? "/" : "") + part;
    const p = acc;
    crumbs.append(el("span", { class: "breadcrumb-separator", "aria-hidden": "true" }, "/"),
      el("a", { class: "breadcrumb-item", href: "#", onclick: (event) => { event.preventDefault(); pageFiles(main, p, fileBrowseRoot); } }, part));
  }
  let breadcrumbPath = [fileBrowseRoot === "servers" ? "servers" : projectFolderName(currentFileProject()), path].filter(Boolean).join("/");
  const copyBreadcrumb = () => copyText(breadcrumbPath, "Path copied");
  const breadcrumbCopy = el("button", {
    class: "breadcrumb-copy", type: "button",
    title: breadcrumbPath, "aria-label": `Copy path ${breadcrumbPath}`,
    onclick: copyBreadcrumb,
  }, solarIcon("copy-linear"));
  crumbs.append(breadcrumbCopy);
  // Replace the relative breadcrumb with the actual filesystem path for the
  // tooltip and clipboard. The backend only serves this to files-permitted
  // roles; on failure the relative path stays as the fallback.
  api(filePathEndpoint("/files/path", path, scope).url).then((data) => {
    if (!data?.path || !breadcrumbCopy.isConnected) return;
    breadcrumbPath = data.path;
    breadcrumbCopy.title = data.path;
    breadcrumbCopy.setAttribute("aria-label", `Copy path ${data.path}`);
  }).catch(() => {});
  const locationBar = el("div", { class: "file-location-bar" },
    crumbs,
    activeProjectFilesButton(main, directoryRequest.scope));
  const surface = el("div", { class: "file-directory" });
  const dropHint = el("div", { class: "file-drop-hint", hidden: "", "aria-hidden": "true" },
    el("span", {}, solarIcon("upload-linear"), "Drop files to upload here"));
  const uploadStatus = el("p", { class: "file-upload-status muted", role: "status" });
  const upInput = el("input", { type: "file", multiple: true, style: "display:none" });
  const uploadScope = directoryRequest.scope;
  const writable = uploadScope.writable && !!uploadScope.project?.id;
  const uploadURL = appendFileQuery(fileScopeEndpoint("/files/upload", uploadScope), "path", uploadScope.path);
  const uploadButton = el("button", {
    class: "btn",
    type: "button",
    title: writable ? "Upload" : "Upload is available inside a project",
    disabled: writable ? null : "",
    onclick: () => upInput.click(),
  }, solarIcon("upload-linear"), "Upload");
  let uploading = false;
  const isCurrentDirectory = () => surface.isConnected && !main.fileOpenRequest && main.fileDirectoryRequest === directoryRequest;
  const canUpload = () => writable && !uploading && isCurrentDirectory();
  const uploadFiles = async (files) => {
    if (!canUpload()) return;
    uploading = true;
    uploadButton.disabled = true;
    const countLabel = files.length === 1 ? "1 file" : `${files.length} files`;
    uploadStatus.textContent = `Uploading ${countLabel}…`;
    const fd = new FormData();
    for (const file of files) fd.append("file", file);
    try {
      const result = await api(uploadURL, { method: "POST", body: fd });
      const saved = result?.saved?.length || 0;
      if (saved !== files.length) throw new Error(`Uploaded ${saved} of ${countLabel}. Check the directory before retrying.`);
      toast(`Uploaded ${countLabel}`, "ok");
    } catch (e) {
      const savedNames = e.data?.saved || [];
      if (savedNames.length) {
        toast(`Saved ${savedNames.length} of ${countLabel} (${savedNames.join(", ")}). ${e.message}`, "err");
      } else toast(e.message, "err");
    }
    finally {
      uploading = false;
      uploadButton.disabled = false;
      uploadStatus.textContent = "";
    }
    if (isCurrentDirectory()) {
      try { await pageFiles(main, path, root); }
      catch (e) { toast(`Could not refresh the directory: ${e.message}`, "err"); }
    }
  };
  const queueFiles = (files) => {
    if (!files.length || !canUpload()) return;
    const names = new Set(files.map((file) => file.name));
    if (names.size !== files.length) {
      toast("Choose files with unique names.", "err");
      return;
    }
    const conflicts = (entries || []).filter((entry) => names.has(entry.name));
    if (conflicts.some((entry) => entry.is_dir)) {
      toast("A folder already uses one of these file names.", "err");
      return;
    }
    if (conflicts.length) {
      const message = conflicts.length === 1
        ? `Replace “${conflicts[0].name}” in this directory?`
        : `Replace ${conflicts.length} existing files in this directory?`;
      confirmModal("Replace existing files?", message, "Replace and upload", () => uploadFiles(files));
      return;
    }
    uploadFiles(files);
  };
  upInput.addEventListener("change", () => {
    const files = Array.from(upInput.files);
    upInput.value = "";
    queueFiles(files);
  });
  bindFileDirectoryDrop(surface, dropHint, canUpload, queueFiles);
  const entryPath = (entry) => (path ? path + "/" : "") + entry.name;
  const syncRenderedSelection = (rel) => {
    const row = renderedFileRows.get(rel);
    if (!row) return;
    const selected = selectedPaths.has(rel);
    row.classList.toggle("is-selected", selected);
    const checkbox = row.querySelector(".file-selection-checkbox");
    if (checkbox) checkbox.checked = selected;
  };
  const setEntrySelected = (entry, selected) => {
    const rel = entryPath(entry);
    if (selected) selectedPaths.set(rel, entry);
    else selectedPaths.delete(rel);
    syncRenderedSelection(rel);
  };
  const visibleIndex = (rel) => lastVisibleEntries.findIndex((entry) => entryPath(entry) === rel);
  const selectVisibleRange = (fromIndex, toIndex, selected = true) => {
    const first = Math.max(0, Math.min(fromIndex, toIndex));
    const last = Math.min(lastVisibleEntries.length - 1, Math.max(fromIndex, toIndex));
    for (let index = first; index <= last; index += 1) {
      setEntrySelected(lastVisibleEntries[index], selected);
    }
    updateSelectionUI();
  };
  const selectFromAnchor = (entry) => {
    const rel = entryPath(entry);
    const currentIndex = visibleIndex(rel);
    const anchorIndex = visibleIndex(selectionAnchorPath);
    if (anchorIndex < 0 || currentIndex < 0) {
      setEntrySelected(entry, true);
      selectionAnchorPath = rel;
      updateSelectionUI();
      return;
    }
    selectVisibleRange(anchorIndex, currentIndex, true);
  };
  const applySelectionDragAtPoint = (clientX, clientY) => {
    if (!selectionDrag) return;
    const row = document.elementFromPoint(clientX, clientY)?.closest?.("tr[data-file-index]");
    if (!row || !fileList?.contains(row)) return;
    const nextIndex = Number(row.dataset.fileIndex);
    if (!Number.isInteger(nextIndex) || nextIndex === selectionDrag.lastIndex) return;
    const previousFirst = Math.min(selectionDrag.originIndex, selectionDrag.lastIndex);
    const previousLast = Math.max(selectionDrag.originIndex, selectionDrag.lastIndex);
    const nextFirst = Math.min(selectionDrag.originIndex, nextIndex);
    const nextLast = Math.max(selectionDrag.originIndex, nextIndex);
    const affectedFirst = Math.min(previousFirst, nextFirst);
    const affectedLast = Math.max(previousLast, nextLast);
    for (let index = affectedFirst; index <= affectedLast; index += 1) {
      const selected = index >= nextFirst && index <= nextLast
        ? selectionDrag.selected
        : selectionDrag.baseline[index];
      setEntrySelected(lastVisibleEntries[index], selected);
    }
    updateSelectionUI();
    selectionDrag.lastIndex = nextIndex;
  };
  const runSelectionAutoScroll = () => {
    if (!selectionDrag) return;
    const edge = 72;
    const y = selectionDrag.clientY;
    let delta = 0;
    if (y < edge) delta = -Math.ceil((edge - y) / 5);
    else if (y > window.innerHeight - edge) delta = Math.ceil((y - (window.innerHeight - edge)) / 5);
    if (delta) {
      window.scrollBy(0, delta);
      applySelectionDragAtPoint(selectionDrag.clientX, selectionDrag.clientY);
    }
    selectionAutoScrollFrame = requestAnimationFrame(runSelectionAutoScroll);
  };
  const handleSelectionPointerMove = (event) => {
    if (!selectionDrag) return;
    if ((event.buttons & 1) === 0) {
      stopSelectionDrag();
      return;
    }
    selectionDrag.clientX = event.clientX;
    selectionDrag.clientY = event.clientY;
    applySelectionDragAtPoint(event.clientX, event.clientY);
  };
  const stopSelectionDrag = () => {
    if (!selectionDrag) return;
    selectionDrag = null;
    document.body.classList.remove("file-selection-dragging");
    document.removeEventListener("pointermove", handleSelectionPointerMove);
    document.removeEventListener("pointerup", stopSelectionDrag);
    document.removeEventListener("pointercancel", stopSelectionDrag);
    window.removeEventListener("blur", stopSelectionDrag);
    if (selectionAutoScrollFrame) cancelAnimationFrame(selectionAutoScrollFrame);
    selectionAutoScrollFrame = 0;
    setTimeout(() => { suppressSelectionClick = false; }, 0);
  };
  const releaseSuppressedSelectionClick = () => {
    document.removeEventListener("pointerup", releaseSuppressedSelectionClick);
    document.removeEventListener("pointercancel", releaseSuppressedSelectionClick);
    window.removeEventListener("blur", releaseSuppressedSelectionClick);
    setTimeout(() => { suppressSelectionClick = false; }, 0);
  };
  const beginSelectionDrag = (event, entry, index) => {
    if (!selectionMode || event.pointerType !== "mouse" || event.button !== 0
      || event.target.closest?.("a, button")) return;
    event.preventDefault();
    suppressSelectionClick = true;
    if (event.shiftKey) {
      selectFromAnchor(entry);
      document.addEventListener("pointerup", releaseSuppressedSelectionClick);
      document.addEventListener("pointercancel", releaseSuppressedSelectionClick);
      window.addEventListener("blur", releaseSuppressedSelectionClick);
      return;
    }
    const rel = entryPath(entry);
    const selected = !selectedPaths.has(rel);
    const baseline = lastVisibleEntries.map((visibleEntry) => selectedPaths.has(entryPath(visibleEntry)));
    selectionAnchorPath = rel;
    setEntrySelected(entry, selected);
    updateSelectionUI();
    selectionDrag = {
      selected, baseline, originIndex: index, lastIndex: index,
      clientX: event.clientX, clientY: event.clientY,
    };
    document.body.classList.add("file-selection-dragging");
    document.addEventListener("pointermove", handleSelectionPointerMove);
    document.addEventListener("pointerup", stopSelectionDrag);
    document.addEventListener("pointercancel", stopSelectionDrag);
    window.addEventListener("blur", stopSelectionDrag);
    selectionAutoScrollFrame = requestAnimationFrame(runSelectionAutoScroll);
  };
  const fileRow = (entry, index) => {
    const rel = entryPath(entry);
    const checkbox = el("input", {
      class: "file-selection-checkbox", type: "checkbox",
      "aria-label": `Select ${entry.name}`,
      checked: selectedPaths.has(rel) ? "checked" : null,
      onclick: (event) => {
        event.stopPropagation();
        if (suppressSelectionClick) {
          event.preventDefault();
          setTimeout(() => syncRenderedSelection(rel), 0);
          return;
        }
        if (event.shiftKey && selectionAnchorPath) {
          event.preventDefault();
          selectFromAnchor(entry);
        } else {
          selectionAnchorPath = rel;
        }
      },
      onchange: (event) => {
        if (suppressSelectionClick) return;
        setEntrySelected(entry, event.currentTarget.checked);
        updateSelectionUI();
      },
    });
    const row = el("tr", {
      class: selectedPaths.has(rel) ? "is-selected" : "",
      "data-file-index": String(index),
      onpointerdown: (event) => beginSelectionDrag(event, entry, index),
    },
      el("td", { class: "mono", style: "cursor:pointer", onclick: (event) => {
        if (selectionMode) {
          if (suppressSelectionClick) return;
          if (event.shiftKey && selectionAnchorPath) selectFromAnchor(entry);
          else {
            selectionAnchorPath = rel;
            setEntrySelected(entry, !selectedPaths.has(rel));
          }
          updateSelectionUI();
        } else if (entry.is_dir) pageFiles(main, rel, fileBrowseRoot);
        else openFile(main, rel);
      } }, selectionMode
        ? el("span", { class: "file-selectable-identity" },
            checkbox,
            fileIdentity(entry, fmtTime(entry.mod_time || entry.modified)))
        : el("button", {
            class: "file-open-button", type: "button",
            "aria-label": `${entry.is_dir ? "Open folder" : "Open"} ${entry.name}`,
            onclick: (event) => {
              event.stopPropagation();
              if (entry.is_dir) pageFiles(main, rel, fileBrowseRoot);
              else openFile(main, rel);
            },
          }, fileIdentity(entry, fmtTime(entry.mod_time || entry.modified)))),
      el("td", { class: "file-size-column" }, entry.is_dir ? "-" : fmtBytes(entry.size)),
      el("td", { class: "mobile-hide" }, entry.created ? fmtTime(entry.created) : "-"),
      el("td", { class: "mobile-hide" }, fmtTime(entry.mod_time || entry.modified)),
      el("td", { class: "table-actions file-actions-cell" },
        fileActions(main, path, entry, directoryRequest.scope.writable)));
    renderedFileRows.set(rel, row);
    return row;
  };
  const parentRow = () => el("tr", { class: "file-parent-row" },
    el("td", {
      class: "mono", colspan: "5",
      style: selectionMode ? "cursor:default" : "cursor:pointer",
      title: selectionMode ? "Parent directory cannot be selected" : "Parent directory",
      onclick: () => {
        if (!selectionMode) pageFiles(main, parentLocation.path, parentLocation.root);
      },
    }, selectionMode
      ? el("span", { class: "file-selectable-identity" },
          el("input", {
            class: "file-selection-checkbox", type: "checkbox", disabled: "disabled",
            "aria-label": "Parent directory cannot be selected",
          }),
          fileIdentity({ name: "..", is_dir: true }))
      : el("button", {
          class: "file-open-button", type: "button",
          "aria-label": "Open parent directory",
          onclick: (event) => {
            event.stopPropagation();
            pageFiles(main, parentLocation.path, parentLocation.root);
          },
        }, fileIdentity({ name: "..", is_dir: true }))));
  const tbody = el("tbody");
  const selectedCount = el("strong", { class: "file-selection-count" }, "0 selected");
  const bulkCopyButton = el("button", { class: "btn ghost small", disabled: "disabled" }, solarIcon("copy-linear"), "Copy");
  const bulkMoveButton = el("button", { class: "btn ghost small", disabled: "disabled" }, solarIcon("folder-open-linear"), "Move");
  const bulkDeleteButton = el("button", { class: "btn danger small", disabled: "disabled" }, solarIcon("trash-bin-trash-linear"), "Delete");
  const selectionBar = el("div", { class: "file-selection-bar", hidden: "" },
    selectedCount,
    el("div", { class: "spacer" }),
    bulkCopyButton, bulkMoveButton, bulkDeleteButton,
    el("button", {
      class: "file-selection-close", type: "button", title: "Exit selection mode",
      "aria-label": "Exit selection mode", onclick: () => setSelectionMode(false),
    }, solarIcon("close-linear")));
  const updateSelectionUI = () => {
    const count = selectedPaths.size;
    selectedCount.textContent = `${count} selected`;
    [bulkCopyButton, bulkMoveButton, bulkDeleteButton].forEach((button) => { button.disabled = count === 0; });
    selectionBar.hidden = !selectionMode;
    fileList?.classList.toggle("has-selection-bar", selectionMode);
    fileList?.classList.toggle("is-selecting", selectionMode);
    selectButton?.classList.toggle("is-active", selectionMode);
    selectButton?.setAttribute("aria-pressed", String(selectionMode));
    if (selectButton && directoryRequest.scope.writable) {
      const label = selectionMode ? "Exit selection mode" : "Select files";
      selectButton.title = label;
      selectButton.setAttribute("aria-label", label);
    }
    if (nameHeader) nameHeader.classList.toggle("is-selecting", selectionMode);
    if (selectAllInput) {
      selectAllInput.hidden = !selectionMode;
      const visiblePaths = lastVisibleEntries.map(entryPath);
      const selectedVisible = visiblePaths.filter((rel) => selectedPaths.has(rel)).length;
      selectAllInput.checked = visiblePaths.length > 0 && selectedVisible === visiblePaths.length;
      selectAllInput.indeterminate = selectedVisible > 0 && selectedVisible < visiblePaths.length;
    }
  };
  const setSelectionMode = (enabled) => {
    stopSelectionDrag();
    selectionMode = enabled;
    if (!enabled) {
      selectedPaths.clear();
      selectionAnchorPath = "";
    }
    updateSelectionUI();
    draw(search.value.trim().toLowerCase());
  };
  let filterMode = "folders-first";
  const byName = (a, b) => String(a.name || "").localeCompare(String(b.name || ""), undefined, { sensitivity: "base", numeric: true });
  const draw = (query = "") => {
    let visible = (entries || []).filter((entry) => recordMatchesSearch(entry, query, fmtBytes(entry.size), fmtTime(entry.mod_time || entry.modified)));
    if (filterMode === "folders-only") visible = visible.filter((entry) => entry.is_dir);
    if (filterMode === "files-only") visible = visible.filter((entry) => !entry.is_dir);
    visible.sort((a, b) => {
      if (filterMode === "folders-first") return Number(b.is_dir) - Number(a.is_dir) || byName(a, b);
      if (filterMode === "name-desc") return -byName(a, b);
      if (filterMode === "modified-newest") return (Date.parse(b.mod_time || b.modified) || 0) - (Date.parse(a.mod_time || a.modified) || 0) || byName(a, b);
      if (filterMode === "modified-oldest") return (Date.parse(a.mod_time || a.modified) || 0) - (Date.parse(b.mod_time || b.modified) || 0) || byName(a, b);
      if (filterMode === "created-newest") return (Date.parse(b.created) || 0) - (Date.parse(a.created) || 0) || byName(a, b);
      if (filterMode === "created-oldest") return (Date.parse(a.created) || 0) - (Date.parse(b.created) || 0) || byName(a, b);
      if (filterMode === "size-largest") return Number(b.size || 0) - Number(a.size || 0) || byName(a, b);
      if (filterMode === "size-smallest") return Number(a.size || 0) - Number(b.size || 0) || byName(a, b);
      return byName(a, b);
    });
    lastVisibleEntries = visible;
    renderedFileRows.clear();
    const rows = visible.length
      ? visible.map((entry, index) => fileRow(entry, index))
      : [el("tr", { class: "file-empty-row" }, el("td", { colspan: "5", class: "muted file-empty-cell" }, (entries || []).length ? "No matching files." : "Empty directory"))];
    if (parentLocation) rows.unshift(parentRow());
    clearScreenCaption(tbody);
    tbody.replaceChildren(...rows);
    updateSelectionUI();
  };
  const search = pageSearchInput("files", draw);
  const filter = pageFilterMenu("Filter files", [
    ["folders-first", "Folders first"],
    ["name", "Name: A-Z"],
    ["name-desc", "Name: Z-A"],
    ["modified-newest", "Modified: Newest"],
    ["modified-oldest", "Modified: Oldest"],
    ["created-newest", "Created: Newest"],
    ["created-oldest", "Created: Oldest"],
    ["size-largest", "Size: Largest"],
    ["size-smallest", "Size: Smallest"],
    ["folders-only", "Folders only"],
    ["files-only", "Files only"],
  ], (value) => { filterMode = value; draw(search.value.trim().toLowerCase()); }, filterMode);
  selectButton = el("button", {
    class: "btn file-select-button",
    type: "button",
    title: directoryRequest.scope.writable ? "Select files" : "Selection is available inside a project",
    "aria-label": directoryRequest.scope.writable ? "Select files" : "Selection is available inside a project",
    disabled: directoryRequest.scope.writable ? null : "disabled",
    "aria-pressed": "false",
    onclick: () => setSelectionMode(!selectionMode),
  }, solarIcon("pen-new-square-linear"));
  selectAllInput = el("input", {
    class: "file-selection-checkbox", type: "checkbox", hidden: "",
    "aria-label": "Select all visible files",
    onchange: (event) => {
      for (const entry of lastVisibleEntries) {
        setEntrySelected(entry, event.currentTarget.checked);
      }
      updateSelectionUI();
    },
  });
  nameHeader = el("th", {}, el("span", { class: "file-name-heading" }, selectAllInput, "Name"));
  bulkCopyButton.addEventListener("click", () => fileDestinationPicker(main, path, selectedPaths.keys(), "copy"));
  bulkMoveButton.addEventListener("click", () => fileDestinationPicker(main, path, selectedPaths.keys(), "move"));
  bulkDeleteButton.addEventListener("click", () => bulkDeleteEntries(main, path, selectedPaths));
  const createMenu = fileCreateMenu(main, path, directoryRequest.scope.writable);
  const subtitle = fileContextSubtitle(directoryRequest.scope);
  const headerActions = [
    el("div", { class: "page-search-filter-controls" }, search, filter),
    uploadButton,
    el("div", { class: "file-select-create-group" }, selectButton, createMenu),
    upInput,
  ];
  fileList = el("div", { class: "file-list" },
    el("table", {},
      el("thead", {}, el("tr", {}, nameHeader, el("th", { class: "file-size-column" }, "Size"), el("th", { class: "mobile-hide" }, "Created"), el("th", { class: "mobile-hide" }, "Modified"), el("th", {}, el("span", { class: "sr-only" }, "Actions")))),
      tbody));
  surface.append(
    dropHint,
    pageHeader("Files", subtitle, headerActions, managedPageBackButton(), "mobile-header-action-row"),
    locationBar,
    ...(hytaleModsDirectory && can("server.files.manage")
      ? [hytaleModsPanel(scope.project, hytaleModsDirectory, () => {
          const y = window.scrollY;
          const focusedMod = document.activeElement?.dataset?.mod;
          pageFiles(main, path, root).then(() => {
            window.scrollTo(0, y);
            if (focusedMod) main.querySelector('[data-mod="' + CSS.escape(focusedMod) + '"]')?.focus({ preventScroll: true });
          }).catch(() => {});
        })]
      : []),
    uploadStatus,
    selectionBar,
    fileList);
  main.append(surface);
  draw();
}

function fileActions(main, path, entry, writable = true) {
  const rel = (path ? path + "/" : "") + entry.name;
  const download = !entry.is_dir ? "/api" + filePathEndpoint("/files/download", rel).url : "";
  const editItems = () => writable ? [
    el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => renameEntry(main, path, entry.name) }, solarIcon("pen-new-square-linear"), "Rename"),
    el("button", { class: "action-menu-item", type: "button", role: "menuitem",
      onclick: () => fileDestinationPicker(main, path, [rel], "copy", entry),
    }, solarIcon("copy-linear"), "Copy"),
    el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => fileDestinationPicker(main, path, [rel], "move", entry) }, solarIcon("folder-open-linear"), "Move"),
    el("button", { class: "action-menu-item danger", type: "button", role: "menuitem", onclick: () => deleteEntry(main, path, entry.name) }, solarIcon("trash-bin-trash-linear"), "Delete"),
  ] : [];
  const actionsMenu = (items, className = "") => {
    const menu = overflowActionsMenu(`Actions for ${entry.name}`, items, className);
    if (menu) attachScreenCaption($(".action-menu-trigger", menu), "More actions");
    return menu;
  };
  const openItem = () => el("button", {
    class: "action-menu-item", type: "button", role: "menuitem",
    onclick: () => { if (entry.is_dir) pageFiles(main, rel, fileBrowseRoot); else openFile(main, rel); },
  }, solarIcon(entry.is_dir ? "folder-open-linear" : "document-text-linear"), "Open");
  const desktop = el("div", { class: "row-actions desktop-row-actions" },
    download ? attachScreenCaption(el("a", {
      class: "btn ghost icon-button file-desktop-download",
      href: download, "aria-label": `Download ${entry.name}`,
    }, solarIcon("download-linear")), "Download") : null,
    actionsMenu([openItem(), ...editItems()]));
  const mobileItems = [openItem(), ...(download ? [el("a", {
    class: "action-menu-item", role: "menuitem",
    href: download, title: "Download", "aria-label": `Download ${entry.name}`,
  }, solarIcon("download-linear"), "Download")] : []), ...editItems()];
  return el("div", { class: "responsive-row-actions" }, desktop,
    actionsMenu(mobileItems, "mobile-row-actions"));
}

function openFile(main, rel, returnTo = null) {
  const kind = filePreviewKind(rel);
  if (kind === "unsupported") return openFileUnsupported(main, rel, returnTo);
  if (kind) {
    main.fileOpenRequest = null;
    main.fileDirectoryRequest = null;
    return openFileMediaPreview(main, rel, returnTo, kind);
  }
  return openFileEditor(main, rel, returnTo);
}

function fileViewerBack(main, returnTo) {
  fileEscapeAction = null;
  if (returnTo?.page === "configuration") {
    navigate("configuration", { serverId: returnTo.serverId, fromOverview: returnTo.fromOverview, fromServers: returnTo.fromServers, fromConsole: returnTo.fromConsole });
    return;
  }
  pageFiles(main);
}

// Viewing/editing a file keeps the Files page header: back button left of
// the FILES title, selected project label underneath, then the
// file path. Actions (Download/Save) stay on the right.
function fileViewerHeader(rel, scope, back, returnTo, actions) {
  const backLabel = returnTo ? "Back to Configuration" : "Back to files";
  const backButton = el("button", {
    class: "btn ghost page-back-button", type: "button",
    "aria-label": backLabel, title: backLabel, onclick: back,
  }, solarIcon("arrow-left-linear"));
  const subtitle = el("span", {},
    fileContextSubtitle(scope),
    " ",
    el("span", { class: "file-viewer-path" }, rel));
  return pageHeader("Files", subtitle, actions, backButton, "mobile-header-action-row");
}

function openFileMediaPreview(main, rel, returnTo = null, kind = "image") {
  const previewRequest = filePathEndpoint("/files/preview", rel);
  const downloadRequest = filePathEndpoint("/files/download", rel);
  const preview = DEMO_MODE && rel.toLowerCase().endsWith("server-icon.png")
    ? (S.servers.find((server) => server.id === (S.managedServerId || S.activeId))?.demo_icon || DEMO_SERVERS[0].demo_icon)
    : "/api" + previewRequest.url;
  const download = DEMO_MODE ? preview : "/api" + downloadRequest.url;
  const back = () => fileViewerBack(main, returnTo);
  const media = kind === "audio"
    ? el("audio", { src: preview, controls: true, preload: "metadata" })
    : kind === "video"
      ? el("video", { src: preview, controls: true, preload: "metadata", playsinline: true })
      : el("img", { src: preview, alt: `Preview of ${rel}`, decoding: "async" });
  const error = el("p", { class: "muted hidden" },
    kind === "image"
      ? "This image could not be previewed. You can still download it."
      : "This file could not be played in your browser. You can still download it.");
  media.addEventListener("error", () => {
    media.classList.add("hidden");
    error.classList.remove("hidden");
  }, { once: true });
  fileEscapeAction = back;
  main.innerHTML = "";
  main.append(
    fileViewerHeader(rel, previewRequest.scope, back, returnTo, [
      el("a", { class: "btn", href: download, download: rel.split("/").pop() || "file" }, solarIcon("download-linear"), "Download"),
    ]),
    el("div", { class: `file-image-viewer file-media-viewer-${kind}` }, media, error));
}

function openFileUnsupported(main, rel, returnTo = null) {
  main.fileOpenRequest = null;
  main.fileDirectoryRequest = null;
  const back = () => fileViewerBack(main, returnTo);
  const downloadRequest = filePathEndpoint("/files/download", rel);
  fileEscapeAction = back;
  main.innerHTML = "";
  main.append(
    fileViewerHeader(rel, downloadRequest.scope, back, returnTo, [
      el("a", { class: "btn", href: "/api" + downloadRequest.url, download: rel.split("/").pop() || "file" }, solarIcon("download-linear"), "Download"),
    ]),
    el("div", { class: "file-image-viewer" },
      el("p", { class: "muted" }, "Preview not supported for this file type. Download it to open it on your device.")));
}

let highlightLoad = null;
function loadHighlight() {
  if (window.hljs) return Promise.resolve();
  highlightLoad ||= new Promise((resolve) => {
    const script = document.createElement("script");
    script.src = document.querySelector('script[src*="/app.js"]')?.dataset.highlight || "/highlight.min.js";
    script.onload = () => resolve();
    script.onerror = () => resolve(); // editor still works as plain text
    document.head.append(script);
  });
  return highlightLoad;
}

async function openFileEditor(main, rel, returnTo = null) {
  const request = {};
  main.fileOpenRequest = request;
  const isCurrent = () => main.isConnected && main.fileOpenRequest === request;
  const fileRequest = filePathEndpoint("/files/content", rel);
  let data;
  try { data = await api(fileRequest.url); }
  catch (e) {
    if (isCurrent()) {
      main.fileOpenRequest = null;
      toast(e.message, "err");
    }
    return;
  }
  await loadHighlight();
  if (!isCurrent()) return;
  main.fileOpenRequest = null;
  main.fileDirectoryRequest = null;
  main.innerHTML = "";
  const editor = window.BonghosEditor.create(rel, data.content);
  const ta = editor.textarea;
  ta.readOnly = !fileRequest.scope.writable;
  const syncEditorWrap = () => {
    editor.element.querySelector('.editor-surface').classList.toggle('is-wrapped', S.fileEditorWrap);
    ta.classList.toggle('is-wrapped', S.fileEditorWrap);
    ta.setAttribute('wrap', S.fileEditorWrap ? 'soft' : 'off');
  };
  syncEditorWrap();
  let baseline = data.content;
  const editorGuard = setUnsavedChangesGuard(
    () => ta.isConnected && ta.value !== baseline, `"${rel}"`);
  const toggleEditorWrap = () => {
    S.fileEditorWrap = !S.fileEditorWrap;
    syncEditorWrap();
    const actionLabel = S.fileEditorWrap ? "Disable text wrapping" : "Wrap text";
    ta.classList.toggle("is-wrapped", S.fileEditorWrap);
    ta.setAttribute("wrap", S.fileEditorWrap ? "soft" : "off");
    mobileWrapButton.classList.toggle("is-active", S.fileEditorWrap);
    desktopWrapButton.classList.toggle("is-on", S.fileEditorWrap);
    [mobileWrapButton, desktopWrapButton].forEach((button) => {
      button.setAttribute("aria-pressed", String(S.fileEditorWrap));
      button.setAttribute("aria-label", actionLabel);
      button.setAttribute("title", actionLabel);
    });
    desktopWrapButton.querySelector(".bot-power-label").textContent = S.fileEditorWrap ? "On" : "Off";
  };
  const mobileWrapButton = el("button", {
    class: "btn ghost file-editor-wrap-control file-editor-wrap-mobile mobile-icon-only" + (S.fileEditorWrap ? " is-active" : ""),
    type: "button",
    "aria-label": S.fileEditorWrap ? "Disable text wrapping" : "Wrap text",
    "aria-pressed": String(S.fileEditorWrap),
    title: S.fileEditorWrap ? "Disable text wrapping" : "Wrap text",
    onclick: toggleEditorWrap,
  }, solarIcon("wrap-text"));
  const desktopWrapButton = el("button", {
    class: "bot-power file-editor-wrap-desktop-toggle" + (S.fileEditorWrap ? " is-on" : ""),
    type: "button",
    "aria-label": S.fileEditorWrap ? "Disable text wrapping" : "Wrap text",
    "aria-pressed": String(S.fileEditorWrap),
    title: S.fileEditorWrap ? "Disable text wrapping" : "Wrap text",
    onclick: toggleEditorWrap,
  },
  el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
  el("span", { class: "bot-power-label" }, S.fileEditorWrap ? "On" : "Off"));
  editor.element.querySelector(".editor-controls").append(
    el("span", { class: "file-editor-wrap-desktop-group" },
      el("span", { class: "file-editor-wrap-desktop-label" }, "Wrap text"),
      desktopWrapButton),
    mobileWrapButton);
  const finishLeaving = () => {
    clearUnsavedChangesGuard(editorGuard);
    if (returnTo?.page === "configuration") {
      fileEscapeAction = null;
      navigate("configuration", { serverId: returnTo.serverId, fromOverview: returnTo.fromOverview, fromServers: returnTo.fromServers, fromConsole: returnTo.fromConsole });
      return;
    }
    pageFiles(main);
  };
  const leaveEditor = () => {
    if (ta.value === baseline) {
      finishLeaving();
      return;
    }
    confirmModal("Discard changes", `Discard unsaved changes to "${rel}"?`, "Discard", async () => finishLeaving());
  };
  fileEscapeAction = leaveEditor;
  const writable = fileRequest.scope.writable;
  let savingFile = false;
  const saveButtons = [];
  const discardButtons = [];
  const bottomActions = el("div", { class: "configuration-action-bar file-editor-action-bar hidden" });
  const updateFileActions = () => {
    const dirty = ta.value !== baseline;
    saveButtons.forEach((button) => {
      button.disabled = savingFile || !dirty;
      setButtonLabel(button, savingFile ? "Saving..." : "Save");
    });
    discardButtons.forEach((button) => { button.disabled = savingFile || !dirty; });
    bottomActions.classList.toggle("hidden", !dirty);
  };
  const discardFileChanges = () => {
    if (savingFile || ta.value === baseline) return;
    ta.value = baseline;
    ta.dispatchEvent(new Event("input", { bubbles: true }));
    updateFileActions();
    ta.focus();
  };
  const saveFile = async () => {
    if (savingFile || ta.value === baseline) return;
    savingFile = true;
    updateFileActions();
    try {
      await api(fileScopeEndpoint("/files/content", fileRequest.scope), { method: "POST", json: { path: fileRequest.scope.path, content: ta.value } });
      baseline = ta.value;
      toast("Saved (a .bonghos-backup copy of important files is kept)", "ok");
    } catch (e) { toast(e.message, "err"); }
    finally { savingFile = false; updateFileActions(); }
  };
  const fileActionButton = (label, className, handler, collection, icon) => {
    const button = el("button", { class: "btn " + className, type: "button", title: label === "Save" ? "Save file" : "Discard changes", onclick: handler, disabled: "" },
      icon ? solarIcon(icon) : null, label);
    collection.push(button);
    return button;
  };
  const headerDiscard = writable ? fileActionButton("Discard", "ghost", discardFileChanges, discardButtons) : null;
  const headerSave = writable ? fileActionButton("Save", "primary", saveFile, saveButtons, "diskette-linear") : null;
  if (writable) {
    bottomActions.append(
      fileActionButton("Discard", "ghost", discardFileChanges, discardButtons),
      fileActionButton("Save", "primary", saveFile, saveButtons, "diskette-linear"));
    ta.addEventListener("input", updateFileActions);
  }
  main.append(
    fileViewerHeader(rel, fileRequest.scope, leaveEditor, returnTo, [
      fileRequest.scope.writable ? null : el("span", { class: "tag" }, "Read only"),
      DEMO_MODE ? el("button", { class: "btn ghost", type: "button", title: "Download saved file", onclick: () => {
        const url = URL.createObjectURL(new Blob([baseline], { type: "text/plain;charset=utf-8" }));
        const link = el("a", { href: url, download: rel.split("/").pop() || "file" });
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      } }, solarIcon("download-linear"), "Download") : el("a", {
        class: "btn ghost", href: "/api" + filePathEndpoint("/files/download", rel).url,
        download: rel.split("/").pop() || "file", title: "Download saved file",
      }, solarIcon("download-linear"), "Download"),
      headerDiscard,
      headerSave,
    ].filter(Boolean)),
    editor.element,
    ...(writable ? [bottomActions] : []));
  updateFileActions();
}

function fileCreateMenu(main, path, writable) {
  const menu = overflowActionsMenu("Create", [
    el("button", {
      class: "action-menu-item", type: "button", role: "menuitem",
      onclick: () => mkdirPrompt(main, path),
    }, solarIcon("folder-linear"), "New folder"),
    el("button", {
      class: "action-menu-item", type: "button", role: "menuitem",
      onclick: () => newFilePrompt(main, path),
    }, solarIcon("document-text-linear"), "New file"),
  ], "file-create-menu", solarIcon("add-circle-linear"));
  const trigger = menu.querySelector(".action-menu-trigger");
  trigger.classList.remove("ghost");
  trigger.disabled = !writable;
  attachScreenCaption(trigger, writable ? "Create" : "Create is available inside a project");
  return menu;
}

function newFilePrompt(main, path) {
  const inp = el("input", { placeholder: "filename.txt", autocomplete: "off" });
  modal("New file", [el("div", { class: "field-row" }, el("label", {}, "File name", inp))], [
    ["Cancel", "ghost", (c) => c()],
    ["Create", "primary", async (c) => {
      const name = inp.value.trim();
      if (!name) return toast("File name is required", "err");
      const scope = fileRequestScope(path);
      const target = (scope.path ? scope.path + "/" : "") + name;
      try {
        await api(fileScopeEndpoint("/files/create", scope), { method: "POST", json: { path: target } });
        c();
        openFile(main, (path ? path + "/" : "") + name);
      } catch (e) { toast(e.message, "err"); }
    }],
  ]);
}

function fileDestinationPicker(main, path, selectedPaths, operation, singleEntry = null) {
  const scope = fileRequestScope(path);
  if (!scope.writable || !scope.project) return;
  const sourceProject = scope.project;
  const sources = [...selectedPaths].map((rel) => fileRequestScope(rel).path);
  if (!sources.length) return;
  const sourceServersPath = projectServersPath(sourceProject);
  const projectOnly = !sourceServersPath;
  const initialPath = [sourceServersPath, scope.path].filter(Boolean).join("/");
  let destinationProject;
  let destination;
  const destinationLabel = el("span", { class: "mono" });
  const crumbs = el("div", { class: "breadcrumb file-picker-breadcrumb" });
  const folders = el("div", { class: "file-destination-list" });
  let confirmDestinationButton;
  let renderVersion = 0;
  let submitting = false;
  let browsePath = initialPath;
  const sourceBrowsePath = [sourceServersPath, sources[0]].filter(Boolean).join("/");
  const insideSource = (target) => singleEntry?.is_dir && (target === sourceBrowsePath || target.startsWith(sourceBrowsePath + "/"));
  const renderDestination = async (nextPath = "") => {
    const version = ++renderVersion;
    browsePath = String(nextPath).replace(/^\/+|\/+$/g, "");
    const projectMatch = projectOnly ? null : projectAtServersPath(browsePath);
    const browsingProject = projectOnly ? sourceProject : projectMatch?.project;
    const otherProject = singleEntry && browsingProject && browsingProject.id !== sourceProject.id;
    destinationProject = otherProject ? null : browsingProject;
    destination = projectOnly ? browsePath : (projectMatch ? browsePath.slice(projectMatch.directory.length).replace(/^\/+/, "") : "");
    if (confirmDestinationButton) {
      const sameFolder = destinationProject
        && String(destinationProject.id) === String(sourceProject.id)
        && destination === scope.path;
      confirmDestinationButton.disabled = submitting || !destinationProject || sameFolder || insideSource(browsePath);
      confirmDestinationButton.title = otherProject ? "Choose a folder in the source server" : !destinationProject
        ? "Open a managed project to choose a destination"
        : (sameFolder ? "Choose a different destination folder" : `${operation === "copy" ? "Copy" : "Move"} here`);
    }
    destinationLabel.textContent = !destinationProject
      ? (browsePath ? `Servers/${browsePath} (read only)` : "Servers (read only)")
      : (destination ? `${destinationProject.display_name}/${destination}` : destinationProject.display_name);
    crumbs.innerHTML = "";
    crumbs.append(el("a", { class: "breadcrumb-item", href: "#", onclick: (event) => { event.preventDefault(); renderDestination(""); } }, projectOnly ? projectFolderName(sourceProject) : "Servers"));
    let acc = "";
    for (const part of browsePath.split("/").filter(Boolean)) {
      acc += (acc ? "/" : "") + part;
      const target = acc;
      crumbs.append(el("span", { class: "breadcrumb-separator", "aria-hidden": "true" }, "/"),
        el("a", { class: "breadcrumb-item", href: "#", onclick: (event) => { event.preventDefault(); renderDestination(target); } }, part));
    }
    const rows = [];
    if (browsePath) {
      const parent = browsePath.split("/").slice(0, -1).join("/");
      rows.push(el("button", { class: "file-destination-row", type: "button", onclick: () => renderDestination(parent) },
        solarIcon("folder-linear"), el("span", { class: "mono" }, "..")));
    }
    folders.replaceChildren(...rows, el("p", { class: "muted" }, "Loading folders…"));
    try {
      let entries;
      if (!browsingProject) {
        entries = registeredServerFolders(browsePath, singleEntry ? [sourceProject] : S.servers);
      } else if (otherProject) {
        entries = [];
      } else {
        const endpoint = fileScopeEndpoint("/files", { project: browsingProject });
        entries = await api(appendFileQuery(endpoint, "path", destination));
      }
      if (version !== renderVersion) return;
      for (const entry of entries.filter((item) => item.is_dir)) {
        const target = (browsePath ? browsePath + "/" : "") + entry.name;
        if (insideSource(target)) continue;
        rows.push(el("button", { class: "file-destination-row", type: "button", onclick: () => renderDestination(target) },
          solarIcon("folder-linear"), el("span", { class: "mono" }, entry.name)));
      }
      folders.replaceChildren(...(rows.length ? rows : [el("p", { class: "muted" }, "No folders here.")]));
    } catch (error) {
      if (version !== renderVersion) return;
      folders.replaceChildren(...rows, el("p", { class: "error" }, error.message));
    }
  };
  const verb = operation === "copy" ? "Copy" : "Move";
  modal(singleEntry ? `${verb} ${singleEntry.name}` : `${verb} ${sources.length} selected item${sources.length === 1 ? "" : "s"}`, [
    el("p", { class: "muted file-destination-label" }, `${verb} to`),
    crumbs,
    folders,
  ], [
    ["Cancel", "ghost", (c) => c()],
    [`${verb} here`, "primary", async (c) => {
      if (!destinationProject || submitting || confirmDestinationButton.disabled) return;
      submitting = true;
      confirmDestinationButton.disabled = true;
      try {
        if (singleEntry) {
          const to = [destination, singleEntry.name].filter(Boolean).join("/");
          const endpoint = operation === "copy" ? "/files/copy-file" : "/files/rename";
          await api(fileScopeEndpoint(endpoint, scope), { method: "POST", json: { from: sources[0], to } });
        } else {
          const result = await api(fileScopeEndpoint(`/files/${operation}`, scope), {
            method: "POST", json: { paths: sources, destination, destination_server_id: destinationProject.id },
          });
          if (!result?.ok) throw new Error(`Bulk ${operation} is unavailable on this Bonghos build.`);
        }
        if (confirmDestinationButton.isConnected) c();
        toast(`${sources.length} item${sources.length === 1 ? "" : "s"} ${operation === "copy" ? "copied" : "moved"}`, "ok");
        if (main.isConnected) pageFiles(main, path, fileBrowseRoot);
      } catch (error) {
        toast(error.message, "err");
        submitting = false;
        if (confirmDestinationButton.isConnected) renderDestination(browsePath);
      }
    }],
  ]);
  confirmDestinationButton = crumbs.closest(".modal").querySelector(".actions .btn.primary");
  renderDestination(initialPath);
}

function bulkDeleteEntries(main, path, selectedPaths) {
  const selected = [...selectedPaths.keys()];
  if (!selected.length) return;
  confirmModal("Delete selected items",
    `Delete ${selected.length} selected item${selected.length === 1 ? "" : "s"}? This cannot be undone.`,
    "Delete", async () => {
      try {
        for (const rel of selected) {
          const scope = fileRequestScope(rel);
          await api(fileScopeEndpoint("/files/delete", scope), {
            method: "POST", json: { path: scope.path, confirm: true },
          });
        }
        toast(`${selected.length} item${selected.length === 1 ? "" : "s"} deleted`, "ok");
        pageFiles(main, path, fileBrowseRoot);
      } catch (error) { toast(error.message, "err"); }
    });
}

function mkdirPrompt(main, path) {
  const inp = el("input", { placeholder: "folder-name" });
  modal("New folder", [el("div", { class: "field-row" }, inp)], [
    ["Cancel", "ghost", (c) => c()],
    ["Create", "primary", async (c) => {
      c();
      const scope = fileRequestScope(path);
      const target = (scope.path ? scope.path + "/" : "") + inp.value;
      try { await api(fileScopeEndpoint("/files/mkdir", scope), { method: "POST", json: { path: target } }); pageFiles(main, path, fileBrowseRoot); }
      catch (e) { toast(e.message, "err"); }
    }]]);
}

function renameEntry(main, path, name) {
  const inp = el("input", { value: name });
  modal("Rename", [el("div", { class: "field-row" }, inp)], [
    ["Cancel", "ghost", (c) => c()],
    ["Rename", "primary", async (c) => {
      c();
      const scope = fileRequestScope(path);
      const from = (scope.path ? scope.path + "/" : "") + name;
      const to = (scope.path ? scope.path + "/" : "") + inp.value;
      try { await api(fileScopeEndpoint("/files/rename", scope), { method: "POST", json: { from, to } }); pageFiles(main, path, fileBrowseRoot); }
      catch (e) { toast(e.message, "err"); }
    }]]);
}

function deleteEntry(main, path, name) {
  const rel = (path ? path + "/" : "") + name;
  confirmModal("Delete", `Delete ${rel}? This cannot be undone.`, "Delete", async () => {
    const scope = fileRequestScope(rel);
    try { await api(fileScopeEndpoint("/files/delete", scope), { method: "POST", json: { path: scope.path, confirm: true } }); pageFiles(main, path, fileBrowseRoot); }
    catch (e) { toast(e.message, "err"); }
  });
}






function jvmSourceNote(jvm) {
  if (!configurationValue(jvm?.source_file)) {
    return el("p", { class: "muted" }, "No JVM configuration detected.");
  }
  const where = configurationValue(jvm.variable)
    ? `${jvm.variable} in ${jvm.source_file}`
    : jvm.source_file;

  const openBtn = el("button", {
    class: "btn ghost small",
    title: "Open this file in the file editor",
    onclick: () => openFileInEditor(jvm.source_file),
  }, solarIcon("document-text-linear"), jvm.source_file);

  return el("div", { class: "jvm-source" },
    el("p", { class: "muted" },
      `Controlled by ${where}`,
      configurationValue(jvm.source_kind) ? ` (${jvm.source_kind.replace(/_/g, " ")})` : "",
      jvm.editable ? "" : " (not safely editable here)"),
    configurationValue(jvm.note) ? el("p", { class: "notice" }, jvm.note) : null,
    can("server.files.manage") ? openBtn : null);
}



function openFileInEditor(path) {
  if (!can("server.files.manage")) {
    return toast("You do not have permission to edit files", "err");
  }
  fileBrowseRoot = "project";
  filePath = String(path || "").split("/").filter(Boolean).slice(0, -1).join("/");
  S.pendingFileOpen = {
    path,
    returnTo: {
      page: "configuration",
      serverId: S.managedServerId,
      fromOverview: S.overviewReturn,
      fromServers: S.serverManagementReturn,
      fromConsole: S.consoleReturn,
    },
  };
  navigate("files", { serverId: S.managedServerId });
}

const SERVER_ICON_MAX_BYTES = 10 * 1024 * 1024;
const SERVER_ICON_TYPES = new Set(["image/png", "image/jpeg", "image/webp"]);

function readFileAsDataURL(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.addEventListener("load", () => resolve(reader.result));
    reader.addEventListener("error", () => reject(new Error("Could not read that image")));
    reader.readAsDataURL(file);
  });
}

function loadCropImage(src) {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.addEventListener("load", () => resolve(image));
    image.addEventListener("error", () => reject(new Error("Could not decode that image")));
    image.src = src;
  });
}

async function openServerIconCropper(file, onCropped) {
  if (!SERVER_ICON_TYPES.has(file.type)) {
    return toast("Choose a PNG, JPEG, or WebP image", "err");
  }
  if (file.size > SERVER_ICON_MAX_BYTES) {
    return toast("Server icons must be 10 MiB or smaller", "err");
  }

  let sourceURL;
  let image;
  try {
    sourceURL = await readFileAsDataURL(file);
    image = await loadCropImage(sourceURL);
  } catch (error) {
    return toast(error.message, "err");
  }

  const stageSize = 320;
  const canvas = el("canvas", {
    class: "server-icon-crop-canvas",
    width: stageSize,
    height: stageSize,
    role: "img",
    "aria-label": "Cropped server icon preview",
  });
  const context = canvas.getContext("2d");
  const zoom = el("input", { type: "range", min: "100", max: "400", step: "1", value: "100", "aria-label": "Crop zoom" });
  const zoomValue = el("span", { class: "mono" }, "100%");
  let cropSize = Math.min(image.naturalWidth, image.naturalHeight);
  let centerX = image.naturalWidth / 2;
  let centerY = image.naturalHeight / 2;
  let drag = null;

  function cropRect() {
    const size = Math.max(1, Math.min(image.naturalWidth, image.naturalHeight, cropSize));
    centerX = Math.max(size / 2, Math.min(image.naturalWidth - size / 2, centerX));
    centerY = Math.max(size / 2, Math.min(image.naturalHeight - size / 2, centerY));
    return { x: centerX - size / 2, y: centerY - size / 2, size };
  }

  function drawCrop() {
    const crop = cropRect();
    context.clearRect(0, 0, stageSize, stageSize);
    context.imageSmoothingEnabled = true;
    context.imageSmoothingQuality = "high";
    context.drawImage(image, crop.x, crop.y, crop.size, crop.size, 0, 0, stageSize, stageSize);
    context.save();
    context.strokeStyle = "rgba(255, 255, 255, 0.38)";
    context.lineWidth = 1;
    context.beginPath();
    for (const point of [stageSize / 3, stageSize * 2 / 3]) {
      context.moveTo(point, 0); context.lineTo(point, stageSize);
      context.moveTo(0, point); context.lineTo(stageSize, point);
    }
    context.stroke();
    context.restore();
  }

  zoom.addEventListener("input", () => {
    const factor = Number(zoom.value) / 100;
    cropSize = Math.min(image.naturalWidth, image.naturalHeight) / factor;
    zoomValue.textContent = `${zoom.value}%`;
    drawCrop();
  });
  canvas.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    canvas.setPointerCapture(event.pointerId);
    drag = { pointerId: event.pointerId, x: event.clientX, y: event.clientY };
    canvas.classList.add("is-dragging");
  });
  canvas.addEventListener("pointermove", (event) => {
    if (!drag || drag.pointerId !== event.pointerId) return;
    const bounds = canvas.getBoundingClientRect();
    const visible = cropRect().size;
    centerX -= (event.clientX - drag.x) * visible / bounds.width;
    centerY -= (event.clientY - drag.y) * visible / bounds.height;
    drag.x = event.clientX;
    drag.y = event.clientY;
    drawCrop();
  });
  const endDrag = (event) => {
    if (!drag || drag.pointerId !== event.pointerId) return;
    drag = null;
    canvas.classList.remove("is-dragging");
  };
  canvas.addEventListener("pointerup", endDrag);
  canvas.addEventListener("pointercancel", endDrag);
  drawCrop();

  const stage = el("div", { class: "server-icon-crop-stage" }, canvas);
  const controls = el("div", { class: "server-icon-crop-controls" },
    el("div", { class: "server-icon-crop-label" }, el("span", {}, "Zoom"), zoomValue),
    zoom,
    el("p", { class: "hint" }, `Drag to reposition. The saved icon will be converted from ${image.naturalWidth}×${image.naturalHeight} to 64×64 PNG.`));

  modal("Crop server icon", [stage, controls], [
    ["Cancel", "ghost", (close) => close()],
    ["Use crop", "primary", (close) => {
      const crop = cropRect();
      const size = Math.max(1, Math.floor(crop.size));
      const x = Math.max(0, Math.min(image.naturalWidth - size, Math.round(crop.x)));
      const y = Math.max(0, Math.min(image.naturalHeight - size, Math.round(crop.y)));
      const output = document.createElement("canvas");
      output.width = 64;
      output.height = 64;
      const outputContext = output.getContext("2d");
      outputContext.imageSmoothingEnabled = true;
      outputContext.imageSmoothingQuality = "high";
      outputContext.drawImage(image, x, y, size, size, 0, 0, 64, 64);
      onCropped({ file, x, y, size, previewURL: output.toDataURL("image/png") });
      close();
    }],
  ]);
}

function serverIconConfigurationCard(server, onChange) {
  const hytale = serverGameType(server) === "hytale";
  const preview = el("div", { class: "configuration-server-icon-preview" });
  const download = hytale ? attachScreenCaption(el("a", {
    class: "btn icon-button hidden", download: "server-icon.png", "aria-label": "Download saved icon",
  }, solarIcon("download-linear")), "Download saved icon") : null;
  const showPending = (pending) => preview.replaceChildren(el("img", {
    class: "server-card-icon",
    src: pending.previewURL,
    alt: "Pending server icon",
    width: 64,
    height: 64,
  }));
  const input = el("input", {
    class: "server-icon-file-input",
    type: "file",
    accept: "image/png,image/jpeg,image/webp",
    tabindex: "-1",
  });
  input.addEventListener("change", () => {
    const file = input.files && input.files[0];
    input.value = "";
    if (file) openServerIconCropper(file, (pending) => {
      download?.classList.add("hidden");
      showPending(pending);
      onChange(pending);
    });
  });
  const changeButton = el("button", { class: "btn", onclick: () => input.click() },
    solarIcon("gallery-linear"), "Change icon");
  const card = el("div", { class: "card configuration-server-icon-card" },
    preview,
    el("div", { class: "configuration-server-icon-copy" },
      el("strong", {}, fieldLabel(
        hytale || serverGameType(server) === "terraria-vanilla" ? "Bonghos icon" : "Minecraft server icon", "",
        hytale || serverGameType(server) === "terraria-vanilla"
          ? "Shown only in Bonghos. Choose a PNG, JPEG, or WebP to crop to 64×64."
          : "Upload a PNG, JPEG, or WebP image. This will be converted to a 64×64 PNG.")),
      can("server.icon.manage") ? el("div", { class: "actions" }, changeButton, download, input) :
        el("p", { class: "hint" }, "You do not have permission to change this icon.")));
  card.resetPreview = () => {
    const icon = serverCardIcon(server);
    download?.classList.add("hidden");
    if (download && !icon.classList.contains("server-card-icon-fallback")) {
      icon.addEventListener("load", () => {
        if (!preview.contains(icon)) return;
        download.href = icon.src;
        download.classList.remove("hidden");
      }, { once: true });
    }
    preview.replaceChildren(icon);
  };
  card.resetPreview();
  return card;
}

function hytaleDiscoveryCard(server, configured) {
  const canManage = can("server.console.use") && !DEMO_MODE;
  const link = el("button", { class: "btn", onclick: () => changeHytaleDiscovery(server, false, render) },
    solarIcon("key-linear"), "Link server");
  const unlink = el("button", { class: "btn danger", onclick: () => changeHytaleDiscovery(server, true, render) },
    solarIcon("unlink-linear"), "Unlink server");
  const note = el("p", { class: "hint", role: "status" });
  function render(saved, pending = false) {
    const focused = [link, unlink].includes(document.activeElement) ||
      (link.disabled && document.activeElement === document.body);
    link.classList.toggle("hidden", saved === true);
    unlink.classList.toggle("hidden", saved === false);
    link.disabled = unlink.disabled = pending;
    note.textContent = pending ? "Waiting for Hytale to save the change…" :
      typeof saved !== "boolean" ? "Couldn’t read the saved Discovery status." : "";
    note.classList.toggle("hidden", !note.textContent);
    if (focused && !pending) (saved ? unlink : link).focus({ preventScroll: true });
  }
  render(configured);
  return el("div", { class: "card configuration-server-icon-copy hytale-discovery" },
    el("strong", {}, fieldLabel("Hytale Server Discovery", "",
      "Upload your in-game image in Server Profiles. Hytale reviews it before it appears in the public server browser.")),
    el("div", { class: "actions" },
      el("a", { class: "btn", href: "https://accounts.hytale.com/servers", target: "_blank", rel: "noopener noreferrer" },
        solarIcon("global-bold"), "Server Profiles"),
      canManage ? [link, unlink] : null),
    canManage ? note : DEMO_MODE ? null
      : el("p", { class: "hint" }, "Managing Discovery requires permission to use the console."));
}

function changeHytaleDiscovery(server, unlink, render) {
  const path = "/servers/" + server.id;
  const readStatus = () => api(path + "/configuration?view=discovery", { cache: "no-store" });
  const name = server.display_name || server.slug;
  const action = unlink ? "Unlink" : "Link";
  const targetConfigured = !unlink;
  const input = unlink ? null : el("input", { type: "password", autocomplete: "off", autocapitalize: "off",
    spellcheck: "false", "aria-describedby": "discovery-hint discovery-status" });
  const status = el("p", { id: "discovery-status", class: "muted", role: "status" }, "Checking server status…");
  const form = el("div", { class: "hytale-dialog-content hidden" }, unlink
    ? el("p", { class: "muted" }, "Unlinking ", el("strong", {}, name), " clears its Discovery token. The server stays online and signed in.")
    : [
      el("p", { class: "muted" }, "Link ", el("strong", {}, name), " to an approved Server Profile on the same Hytale account so players can find it in the public server browser."),
      el("div", { class: "hytale-discovery-field" }, el("label", {}, "Discovery token", passwordField(input, { label: "discovery token" })),
        el("p", { class: "muted", id: "discovery-hint" }, "Paste the token or the full /discovery link command from the listing.")),
    ]);
  const body = el("div", { class: "hytale-dialog-content" }, form, status);
  let saved;
  const submit = async (close, event) => {
    const button = event.currentTarget;
    const token = input?.value.trim().replace(/^\/?discovery[ \t]+link[ \t]+/i, "");
    const command = unlink ? "discovery unlink" : "discovery link " + token;
    if (!unlink && (!/^[!-~]+$/.test(token) || command.length > 1024)) {
      status.className = "error";
      status.textContent = "Enter a single discovery token or the link command from Hytale.";
      input.focus();
      return;
    }
    button.disabled = true;
    if (input) input.disabled = true;
    render(saved, true);
    status.className = "muted";
    status.textContent = "Sending request…";
    try {
      await api(path + "/command", { method: "POST", json: { command } });
    } catch {
      render(saved);
      status.className = "error";
      status.textContent = "Couldn’t send the request. Check that the server is running and you have console access.";
      button.disabled = false;
      if (input) input.disabled = false;
      if (body.isConnected) (input || button).focus();
      else toast(status.textContent, "err");
      return;
    }
    close();
    // Console acknowledgement only means the command reached the game.
    for (const delay of [200, 400, 800, 1600, 2400]) {
      await new Promise((resolve) => setTimeout(resolve, delay));
      const result = await readStatus().catch(() => null);
      if (!result) break;
      saved = result.discovery_configured;
      if (saved === targetConfigured) {
        render(saved);
        toast(name + (unlink ? " unlinked from" : " linked to") + " Hytale Server Discovery.", "ok");
        return;
      }
    }
    render(saved);
    toast("Couldn’t confirm the Discovery change for " + name + ". Check Console for Hytale’s response.", "warn");
  };
  const close = modal(action + " server", [body], [
    ["Cancel", "ghost", (close) => close(), "close-circle-bold"],
    [action, unlink ? "danger" : "primary", submit, unlink ? "unlink-linear" : "key-linear"],
  ], () => { if (input) input.value = ""; }, "hytale-discovery-modal");
  const actions = body.nextElementSibling;
  const cancel = actions.querySelector(".modal-bottom-action");
  const button = actions.querySelector(".primary, .danger");
  button.classList.add("hidden");
  const showUnavailable = (message, isError = false) => {
    status.className = isError ? "error" : "muted";
    status.textContent = message;
    cancel.replaceChildren(solarIcon("close-circle-linear"), "Close");
  };
  input?.addEventListener("input", () => {
    if (status.className === "error") status.textContent = "";
  });
  input?.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.isComposing) button.click();
  });
  readStatus().then(({ state, discovery_configured }) => {
    if (!body.isConnected) return;
    saved = discovery_configured;
    if (saved === targetConfigured) {
      close();
      render(saved);
      toast(name + (saved ? " already has a Discovery token." : " is already unlinked."));
      return;
    }
    if (state === "running") {
      status.textContent = "";
      form.classList.remove("hidden");
      button.classList.remove("hidden");
      if (input && [cancel, body.parentElement].includes(document.activeElement)) input.focus();
    } else {
      showUnavailable("Start " + name + ", then reopen this dialog to " + action.toLowerCase() + " it.");
    }
  }).catch(() => {
    if (body.isConnected) showUnavailable("Couldn’t check server status. Close this dialog and try again.", true);
  });
}

const hytaleGameSettings = [
  { key: "ServerName", label: "Server name", kind: "text" },
  { key: "MOTD", label: "Message of the day", kind: "text" },
  { key: "Password", label: "Server password", kind: "password" },
  { key: "MaxPlayers", label: "Maximum players", kind: "number", fallback: 100 },
  { key: "MaxViewRadius", label: "Maximum view radius", kind: "number", fallback: 12 },
  { key: "World", group: "Defaults", label: "Default world", kind: "text", fallback: "default" },
  { key: "GameMode", group: "Defaults", label: "Default game mode", options: ["Adventure", "Creative"] },
  { key: "HardcoreMode", group: "Defaults", label: "Hardcore mode", options: ["None", "PerPlayer", "Global"] },
  { key: "RequireJoinPermission", label: "Require join permission", kind: "checkbox" },
];

// Per-world fields from universe/worlds/<world>/config.json, limited to
// common gameplay toggles with keys verified in a generated world config.
const hytaleWorldSettings = [
  { key: "IsPvpEnabled", label: "PvP", kind: "checkbox", fallback: false },
  { key: "IsFallDamageEnabled", label: "Fall damage", kind: "checkbox", fallback: true },
  { key: "IsSpawningNPC", label: "NPC spawning", kind: "checkbox", fallback: true },
  { key: "IsAllNPCFrozen", label: "Freeze all NPCs", kind: "checkbox", fallback: false },
];

const hytaleNetworkSettings = [
  { key: "port", label: "Port (UDP)", kind: "number", fallback: 5520, max: 65535 },
  { key: "bind-address", label: "Bind address", kind: "text" },
];

function hytaleSettingsDocument(content, network) {
  if (network) {
    return Object.fromEntries(content.split(/\r?\n/).flatMap((line) => {
      const property = /^\s*([^#=]+?)\s*=\s*(.*?)\s*$/.exec(line);
      return property ? [property.slice(1)] : [];
    }));
  }
  const config = JSON.parse(content);
  if (!config || typeof config !== "object" || Array.isArray(config) ||
      (config.Defaults != null && (typeof config.Defaults !== "object" || Array.isArray(config.Defaults)))) {
    throw new Error("Hytale configuration must contain a JSON object.");
  }
  return config;
}

// Older configuration data can contain the string "null" as a missing value.
function configurationValue(value) {
  return value == null || (typeof value === "string" && value.trim() === "null") ? undefined : value;
}

function configurationPaths(paths) {
  return (Array.isArray(paths) ? paths : []).filter((path) =>
    typeof path === "string" && path.trim() && configurationValue(path) !== undefined);
}

function hytaleSettingValue(document, field) {
  const data = field.group ? document[field.group] : document;
  return configurationValue(data?.[field.key]) ?? field.fallback ?? field.options?.[0] ?? (field.kind === "checkbox" ? false : "");
}

function setHytaleNetworkProperties(content, changes) {
  const newline = content.includes("\r\n") ? "\r\n" : "\n";
  const lines = content.split(/\r?\n/);
  for (const [key, value] of Object.entries(changes)) {
    const position = lines.findLastIndex((line) => line.includes("=") && line.split("=")[0].trim() === key);
    if (position >= 0) lines[position] = lines[position].slice(0, lines[position].indexOf("=") + 1) + value;
    else {
      if (lines.at(-1) === "") lines.pop();
      lines.push(key + "=" + value, "");
    }
  }
  return lines.join(newline);
}

function validHytaleBindAddress(value) {
  if (!value) return true;
  if (/^(?:\d{1,3}\.){3}\d{1,3}$/.test(value)) {
    return value.split(".").every((part) => Number(part) <= 255 && String(Number(part)) === part);
  }
  if (!/^[\da-f:.]+$/i.test(value) || !value.includes(":")) return false;
  try { return new URL("http://[" + value + "]").hostname.startsWith("["); }
  catch { return false; }
}

function openHytaleMods(server, directory) {
  if (!can("server.files.manage")) {
    return toast("You do not have permission to manage files", "err");
  }
  S.pendingFileOpen = null;
  S.pendingFilesPath = directory;
  navigate("files", { serverId: server.id });
}

function hytaleModsPanel(server, directory, onChanged) {
  const endpoint = (suffix = "") => fileScopeEndpoint("/files" + suffix, { project: server });
  const list = el("div", { class: "hytale-mod-list" });
  const status = el("p", { class: "muted", role: "status" }, "Loading mods…");
  const input = el("input", { type: "file", accept: ".jar,.zip", multiple: true, hidden: "" });
  const upload = el("button", { class: "btn primary small", disabled: "", onclick: () => input.click() },
    solarIcon("upload-linear"), "Upload mods");
  let entries = [];
  let busy = false;
  const panel = el("section", { class: "card hytale-mods-panel", "aria-label": "Hytale mods" },
    el("div", { class: "hytale-mod-row hytale-mods-heading" },
      el("h2", {}, "Mods"), el("span", { class: "muted mono" }, directory), upload, input),
    el("p", { class: "muted" },
      "Early plugins in ", el("code", {}, "earlyplugins/"), " load before the server and are accepted automatically. Only install ones you trust."),
    list, status);
  async function refresh(action) {
    if (busy) return;
    busy = true;
    upload.disabled = true;
    list.inert = true;
    const focused = document.activeElement?.dataset.mod;
    try {
      if (action) await action();
      entries = await api(appendFileQuery(appendFileQuery(endpoint(), "path", directory), "view", "mods")) || [];
      clearScreenCaption(list);
      list.replaceChildren();
      for (const entry of entries) {
        if (entry.is_dir || !/\.(jar|zip)(\.disabled)?$/i.test(entry.name)) continue;
        const name = entry.name.replace(/\.disabled$/i, "");
        const enabled = entry.name === name;
        const toggle = el("button", {
          class: "bot-power" + (enabled ? " is-on" : ""), role: "switch", "aria-checked": String(enabled),
          "aria-label": "Enable " + name, "data-mod": name,
          onclick: () => refresh(() => api(endpoint("/rename"), { method: "POST", json: {
            from: entry.path || directory + "/" + entry.name, to: directory + "/" + name + (enabled ? ".disabled" : ""),
          } })),
        }, el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
        el("span", { class: "bot-power-label" }, enabled ? "On" : "Off"));
        const remove = attachScreenCaption(el("button", {
          class: "btn small danger icon-button", "aria-label": "Remove " + name,
          onclick: () => confirmModal("Remove mod", "Delete " + name + " from " + server.display_name + "?", "Delete",
            () => refresh(() => api(endpoint("/delete"), { method: "POST", json: { path: entry.path || directory + "/" + entry.name, confirm: true } }))),
        }, solarIcon("trash-bin-trash-linear")), "Remove mod");
        list.append(el("div", { class: "hytale-mod-row" }, el("strong", { title: name }, name), toggle, remove));
      }
      if (action) onChanged?.();
      const hint = serverIsOnline(server) ? "Restart Hytale to apply changes." : "Changes apply on the next start.";
      status.textContent = list.childElementCount ? hint : "No mods yet. Upload a trusted .jar or .zip file.";
    } catch (error) { status.textContent = error.message; }
    finally {
      busy = false;
      list.inert = false;
      upload.disabled = false;
      if (focused) list.querySelector('[data-mod="' + CSS.escape(focused) + '"]')?.focus();
    }
  }
  input.onchange = () => {
    const files = [...input.files];
    input.value = "";
    if (!files.length) return;
    if (files.some((file) => !/\.(jar|zip)$/i.test(file.name))) return toast("Choose .jar or .zip mods.", "err");
    const replace = files.some((file) => entries.some((entry) => entry.name === file.name));
    if (files.some((file) => entries.some((entry) => entry.name === file.name + ".disabled"))) {
      return toast("Enable the disabled mod before replacing it.", "err");
    }
    const send = () => refresh(async () => {
      const body = new FormData();
      for (const file of files) body.append("file", file);
      status.textContent = "Uploading mods…";
      await api(appendFileQuery(endpoint("/upload"), "path", directory), { method: "POST", body });
    });
    if (replace) confirmModal("Replace mods", "Replace existing mods with matching filenames?", "Replace", send);
    else void send();
  };
  void refresh();
  return panel;
}

const TERRARIA_SIZES = [["1", "Small"], ["2", "Medium"], ["3", "Large"]];
const TERRARIA_DIFFICULTY = [["0", "Classic"], ["1", "Expert"], ["2", "Master"], ["3", "Journey"]];
const TERRARIA_EVIL = [["0", "Random"], ["1", "Corruption"], ["2", "Crimson"]];

function terrariaConfiguration(settings) {
  const labels = {
    world: "World file (.wld)", motd: "Message of the day", password: "Server password", maxplayers: "Maximum players",
    port: "Port (TCP)", ip: "Bind address", autocreate: "Create missing world", difficulty: "Difficulty",
    worldname: "World name", seed: "Seed", worldevil: "World evil", worldrollbackstokeep: "World rollbacks", secure: "Cheat protection",
    npcstream: "NPC updates", slowliquids: "Slow liquids", priority: "Process priority", language: "Server language",
  };
  const values = {
    world: "Worlds/world.wld", motd: "", password: "", maxplayers: "8", port: "7777", ip: "",
    autocreate: settings ? "" : "1", difficulty: "0", worldname: "Terraria", seed: "", worldevil: "0",
    worldrollbackstokeep: "2", secure: "0", npcstream: "60", slowliquids: "0", priority: "1", language: "en-US",
  };
  const toggle = [["0", "Off"], ["1", "On"]];
  const options = {
    difficulty: TERRARIA_DIFFICULTY, worldevil: TERRARIA_EVIL, autocreate: [["", "Use existing file only"], ...TERRARIA_SIZES],
    secure: toggle, slowliquids: toggle,
    language: [["en-US", "English"], ["de-DE", "German"], ["it-IT", "Italian"], ["fr-FR", "French"],
      ["es-ES", "Spanish"], ["ru-RU", "Russian"], ["zh-Hans", "Chinese (Simplified)"], ["pt-BR", "Portuguese (Brazil)"],
      ["pl-PL", "Polish"], ["ja-JP", "Japanese"], ["ko-KR", "Korean"], ["zh-Hant", "Chinese (Traditional)"]],
  };
  const numbers = {
    maxplayers: { min: "1", max: "255" }, port: { min: "1", max: "65535" },
    worldrollbackstokeep: { min: "0", max: "99" }, npcstream: { min: "0", max: "60" }, priority: { min: "0", max: "5" },
  };
  const groups = [
    ["Game settings", ["world", "maxplayers", "motd", "password"]],
    ["Network", ["port", "ip"]],
    ["New worlds only", ["worldname", "autocreate", "difficulty", "worldevil", "seed"]],
    ["Advanced settings", ["worldrollbackstokeep", "secure", "npcstream", "slowliquids", "priority", "language"], true],
  ];
  const special = {
    celebration: "Celebration", theconstant: "The Constant", notthebees: "Not the Bees", notraps: "No Traps",
    fortheworthy: "For the Worthy", remix: "Remix", drunk: "Drunk World", zenith: "Zenith", skyblock: "Skyblock",
  };
  const powers = {
    time_setfrozen: "Freeze time", time_setdawn: "Dawn", time_setnoon: "Noon", time_setdusk: "Dusk",
    time_setmidnight: "Midnight", time_setspeed: "Time speed", godmode: "Godmode", wind_setstrength: "Wind strength",
    rain_setstrength: "Rain intensity", rain_setfrozen: "Freeze rain", wind_setfrozen: "Freeze wind",
    increaseplacementrange: "Placement range", setdifficulty: "Difficulty", biomespread_setfrozen: "Freeze biome spread",
    setspawnrate: "Enemy spawn rate",
  };
  for (const [title, prefix, names] of [["Special seeds", "seed_", special], ["Journey permissions", "journeypermission_", powers]]) {
    const keys = [];
    for (const [suffix, label] of Object.entries(names)) {
      const key = prefix + suffix;
      keys.push(key);
      labels[key] = label;
      values[key] = names === special ? "0" : "2";
      options[key] = names === special ? toggle : [["0", "Locked"], ["1", "Host only"], ["2", "Everyone"]];
    }
    groups.push([title, keys, true]);
  }
  for (const key of Object.keys(values)) values[key] = configurationValue(settings?.[key]) ?? values[key];
  return { groups, labels, numbers, options, values };
}

async function pageConfiguration(main) {
  const d = await api(serverScopedPath("/configuration?view=summary"));
  if (!main.isConnected) return;
  const inst = d.instance;
  const bedrock = serverGameType(inst) === "minecraft-bedrock-vanilla";
  const hytale = serverGameType(inst) === "hytale";
  const terraria = serverGameType(inst) === "terraria-vanilla";
  const suppliedFiles = configurationPaths(d.configuration_files);
  const hytaleFiles = [...suppliedFiles];
  const hasHytaleConfig = hytaleFiles.some((path) => path.split("/").pop() === "config.json" && !path.includes("universe/worlds/"));
  const hasHytaleNetwork = hytaleFiles.includes("hytale-network.properties");
  if (hytale && can("server.files.manage") && (!hasHytaleConfig || !hasHytaleNetwork)) {
    const listFiles = async (path) => {
      const entries = await api("/files?server_id=" + encodeURIComponent(inst.id) + "&path=" + encodeURIComponent(path)).catch(() => []);
      return Array.isArray(entries) ? entries : [];
    };
    const rootFiles = await listFiles("");
    const hasFile = (files, name) => files.some((entry) => !entry.is_dir && entry.name === name);
    if (!hasHytaleConfig) {
      if (hasFile(rootFiles, "config.json")) {
        hytaleFiles.unshift("config.json");
      } else if (rootFiles.some((entry) => entry.is_dir && entry.name === "Server") &&
                 hasFile(await listFiles("Server"), "config.json")) {
        hytaleFiles.unshift("Server/config.json");
      }
    }
    if (!hasHytaleNetwork && hasFile(rootFiles, "hytale-network.properties")) hytaleFiles.push("hytale-network.properties");
    if (!main.isConnected) return;
  }
  const hytaleDocuments = [];
  if (hytale && can("server.files.manage")) {
    for (const path of hytaleFiles) {
      const network = path === "hytale-network.properties";
      if (!network && path.split("/").pop() !== "config.json") continue;
      const url = "/files/content?server_id=" + encodeURIComponent(inst.id) + "&path=" + encodeURIComponent(path);
      let data;
      try {
        const result = await api(url);
        if (typeof result?.content !== "string") throw new Error("Could not load file.");
        data = hytaleSettingsDocument(result.content, network);
      } catch {
        hytaleDocuments.push({ path, error: "Could not read " + path + ". The file editor is available below." });
        continue;
      }
      const world = /(?:^|\/)universe\/worlds\/([^/]+)\/config\.json$/.exec(path)?.[1];
      const fieldSet = network ? hytaleNetworkSettings : world ? hytaleWorldSettings : hytaleGameSettings;
      hytaleDocuments.push({ path, url, network, world, data, fields: fieldSet.map((field) => {
        const value = hytaleSettingValue(data, field);
        let input;
        if (field.options) {
          const options = field.options.includes(value) ? field.options : [String(value), ...field.options];
          input = el("select", { "aria-label": field.label }, options.map((option) => el("option", { value: option }, option === "PerPlayer" ? "Per player" : option)));
          input.value = value;
        } else {
          input = el("input", {
            type: field.kind,
            "aria-label": field.label,
            autocomplete: field.kind === "password" ? "new-password" : null,
            value: field.kind === "checkbox" ? null : value,
            min: field.kind === "number" ? 1 : null, max: field.max,
            step: field.kind === "number" ? 1 : null, required: field.kind === "number" ? "" : null,
          });
          if (field.kind === "checkbox") input.checked = value === true;
        }
        return { ...field, id: path + ":" + field.key, input };
      }) });
    }
    if (!main.isConnected) return;
  }
  const hytaleControls = hytaleDocuments.flatMap((document) => document.fields || []);
  const showJava = d.has_java ?? !(bedrock || terraria);
  const configPath = (suffix = "") => `/configuration${suffix}?server_id=${encodeURIComponent(inst.id)}`;
  main.innerHTML = "";

  const jvmEditable = hytale || !!(d.jvm && d.jvm.editable);
  const memoryInputAttrs = {
    disabled: jvmEditable ? null : "disabled",
    title: jvmEditable ? "" : "Open the detected JVM source to change this value",
  };
  const xms = el("input", { ...memoryInputAttrs, value: configurationValue(d.jvm?.xms) || configurationValue(inst.jvm_xms) || "", placeholder: "e.g. 2G" });
  const xmx = el("input", { ...memoryInputAttrs, value: configurationValue(d.jvm?.xmx) || configurationValue(inst.jvm_xmx) || "", placeholder: "e.g. 6G" });
  const startupScript = configurationValue(inst.startup_script) || "";
  const javaSelection = configurationValue(inst.java_selection) || "auto";
  const scriptSel = el("select", { disabled: "" },
    el("option", { value: startupScript, disabled: startupScript ? null : "" }, startupScript || "No script selected"));
  const javaSel = el("select", { disabled: "" },
    el("option", { value: javaSelection }, javaSelection === "auto" ? "Automatic" : javaSelection));
  const discoveryStatus = el("p", { class: "hint", role: "status" }, hytale ? "Finding Java 25 or newer installations…" : "Finding startup scripts and Java installations…");
  scriptSel.value = startupScript;

  const terra = terraria ? terrariaConfiguration(d.properties) : null;
  const props = terra?.values || d.properties || {};
  // Curated editor catalog comes from the backend (single source for
  // validation + UI). Demo/older payloads fall back to the key lists.
  const editorFields = Array.isArray(d.editor_fields) ? d.editor_fields : null;
  const fieldByKey = Object.fromEntries((editorFields || []).map((f) => [f.key, f]));
  const fallbackProps = bedrock ? [
    "server-name", "level-name", "level-seed", "gamemode", "force-gamemode", "difficulty",
    "allow-cheats", "max-players", "allow-list", "online-mode", "default-player-permission-level",
    "server-port", "server-portv6", "enable-lan-visibility", "transport", "server-udp-ports", "server-public-ip",
    "view-distance", "tick-distance", "player-idle-timeout", "max-threads", "texturepack-required",
  ] : ["motd", "server-port", "max-players", "difficulty", "gamemode", "white-list", "pvp", "view-distance", "simulation-distance", "online-mode"];
  const commonProps = hytale ? [] : terraria ? Object.keys(terra.values)
    : editorFields ? editorFields.map((f) => f.key) : fallbackProps;
  const numericPropertyRules = {
    ...terra?.numbers,
    "server-port": { min: "1", max: "65535" },
    "server-portv6": { min: "1", max: "65535" },
    "max-players": { min: bedrock ? "1" : "0" },
    "view-distance": { min: bedrock ? "5" : "3", max: bedrock ? "96" : "32" },
    "tick-distance": { min: "4", max: "12" },
    "player-idle-timeout": { min: "0" },
    "max-threads": { min: "0" },
    "simulation-distance": { min: "3", max: "32" },
  };
  for (const f of editorFields || []) {
    if (f.kind === "int" || f.kind === "float") {
      numericPropertyRules[f.key] = {
        ...(f.min !== undefined && f.min !== null ? { min: String(f.min) } : {}),
        ...(f.max !== undefined && f.max !== null ? { max: String(f.max) } : {}),
        ...(f.kind === "float" ? { step: "any" } : {}),
      };
    }
  }
  const propertyOptions = {
    difficulty: [["peaceful", "Peaceful"], ["easy", "Easy"], ["normal", "Normal"], ["hard", "Hard"]],
    gamemode: [["survival", "Survival"], ["creative", "Creative"], ["adventure", "Adventure"], ...(!bedrock ? [["spectator", "Spectator"]] : [])],
    "default-player-permission-level": [["visitor", "Visitor"], ["member", "Member"], ["operator", "Operator"]],
    "white-list": [["true", "True"], ["false", "False"]],
    transport: [["", "Unknown (not set, preserved)"], ["nethernet", "nethernet"], ["raknet", "raknet"]],
    pvp: [["true", "True"], ["false", "False"]],
    "online-mode": [["true", "True"], ["false", "False"]],
    ...terra?.options,
  };
  for (const key of ["allow-list", "allow-cheats", "force-gamemode", "enable-lan-visibility", "texturepack-required"]) {
    propertyOptions[key] = propertyOptions["online-mode"];
  }
  for (const f of editorFields || []) {
    if ((f.kind === "bool" || f.kind === "enum") && f.options?.length) {
      propertyOptions[f.key] = f.options.map((o) => [o.value, o.label || o.value]);
    }
  }
  const propInputs = {};
  const ownerProperties = new Set(editorFields
    ? editorFields.filter((f) => f.owner_only).map((f) => f.key)
    : ["online-mode", "level-name", "default-player-permission-level", "enable-lan-visibility", "transport", "server-udp-ports", "server-public-ip"]);
  const bedrockEndpointKeys = ["transport", "server-udp-ports", "server-public-ip"];
  const lockedKeys = new Set(d.locked_keys || (editorFields || []).filter((f) => f.locked_after_world).map((f) => f.key));
  const worldExists = !!d.world_exists;
  const propRows = commonProps.filter((k) => (k in props || (bedrock && bedrockEndpointKeys.includes(k))) &&
    (!ownerProperties.has(k) || S.me?.role === "owner" || bedrockEndpointKeys.includes(k))).map((k) => {
    const current = asText(configurationValue(props[k]));
    let v;
    if (propertyOptions[k]) {
      const options = [...propertyOptions[k]];
      if (!options.some(([value]) => value === current)) options.unshift([current, current]);
      v = el("select", {}, ...options.map(([value, label]) =>
        el("option", { value, selected: value === current ? "" : null }, label)));
    } else if (numericPropertyRules[k]) {
      const rules = { ...numericPropertyRules[k] };
      const step = rules.step || "1";
      delete rules.step;
      v = el("input", {
        type: "number", value: current, required: "", step, inputmode: "numeric",
        ...rules,
      });
    } else {
      v = el("input", { value: current, ...(k === "password" ? { type: "password", autocomplete: "new-password" } : {}) });
    }
    let lockReason = "";
    if (bedrock && bedrockEndpointKeys.includes(k)) {
      if (k === "server-udp-ports") v.placeholder = "Unknown (not set)";
      if (k === "server-public-ip") v.placeholder = "Unknown (advertised address behind NAT)";
      if (S.me?.role !== "owner") { v.disabled = true; v.title = "Owner only"; lockReason = "Locked: Owner only."; }
    }
    // Creation settings lock once the world exists (Terraria pattern).
    if (!terraria && worldExists && lockedKeys.has(k)) {
      v.disabled = true;
      v.title = "Locked: Only editable on a fresh world.";
      lockReason = v.title;
    }
    // Capability-gated fields: unsupported hidden, unknown preserved.
    const capability = fieldByKey[k]?.capability;
    if (capability && capability.state !== "supported" && k !== "transport") {
      if (capability.state === "unsupported") {
        propInputs[k] = null;
        return null;
      }
      v.disabled = true;
      v.title = capability.note || "Version unknown; existing value preserved.";
      lockReason = "Locked: " + v.title;
    }
    propInputs[k] = v;
    if (terraria && d.terraria_world_exists && ["autocreate", "difficulty", "worldname", "seed", "worldevil"].includes(k)) {
      v.disabled = true;
      v.title = "Locked: Only editable on a fresh world.";
      lockReason = v.title;
    }
    if (terraria && k === "ip") v.placeholder = "0.0.0.0";
    if (terraria && k === "world") {
      v.required = true;
      v.setAttribute("list", "terraria-world-files");
      return el("div", { class: "field-row" }, el("label", {}, terra.labels[k], v),
        el("datalist", { id: "terraria-world-files" }, configurationPaths(d.world_files).map((path) => el("option", { value: path }))));
    }
    return el("div", { class: "field-row" },
      el("label", {}, fieldLabel(terra?.labels[k] || fieldByKey[k]?.label || k, lockReason),
        k === "password" ? passwordField(v, { label: "server password" }) : v));
  }).filter(Boolean);
  for (const k of Object.keys(propInputs)) if (!propInputs[k]) delete propInputs[k];

  // Capability-gated fields: dead keys are hidden with the gamerule
  // note, unknown versions preserve the existing value (disabled).
  const capabilities = d.capabilities || {};
  const capabilityNotes = [];
  const pvpCap = capabilities.pvp_property;
  if (propInputs.pvp && pvpCap && pvpCap.state !== "supported") {
    if (pvpCap.state === "unsupported") {
      propInputs.pvp.closest(".field-row")?.remove();
      delete propInputs.pvp;
    } else {
      propInputs.pvp.disabled = true;
      propInputs.pvp.title = pvpCap.note || "";
      const pvpLabel = propInputs.pvp.closest("label");
      if (pvpLabel && !pvpLabel.querySelector(".locked-field-icon")) {
        const text = [...pvpLabel.childNodes].find((node) => node.nodeType === Node.TEXT_NODE && node.nodeValue.trim());
        if (text) text.replaceWith(lockedFieldLabel(text.nodeValue.trim(), "Locked: " + (pvpCap.note || "Version unknown; existing value preserved.")));
      }
    }
    if (pvpCap.note) capabilityNotes.push(pvpCap.note);
  }
  if (d.version_drift) capabilityNotes.push(d.version_drift);
  if (d.version_confidence && d.version_confidence !== "confirmed") {
    capabilityNotes.push(d.version_confidence === "inferred"
      ? `Minecraft version ${d.minecraft_version || ""} is inferred from ${d.version_source || "server files"}, not confirmed. Version-gated settings preserve existing values until the version is confirmed.`
      : "Minecraft version is unknown: version-gated settings preserve existing values instead of guessing.");
  }
  for (const f of editorFields || []) {
    if (f.capability && f.capability.state !== "supported" && f.capability.note && f.key !== "pvp" && f.key !== "transport") {
      capabilityNotes.push(f.capability.note);
    }
  }
  const whitelistCap = capabilities.whitelist;
  if (whitelistCap?.state === "unknown" && (propInputs["white-list"] || propInputs["allow-list"]) && whitelistCap.note) {
    capabilityNotes.push(whitelistCap.note);
  }
  if (bedrock && d.bedrock_allowlist?.empty_warning && d.bedrock_allowlist.warning) {
    capabilityNotes.push(d.bedrock_allowlist.warning);
  }
  if (d.paper?.note) capabilityNotes.push(d.paper.note);
  if (bedrock) {
    // Endpoint fields are always shown above with an unknown state;
    // the policy notes explain deployment/version handling and that
    // Playit support by transport (RakNet UDP preset, NetherNet via
    // WaterdogPE).
    for (const note of d.bedrock_network?.notes || []) capabilityNotes.push(note);
    if (d.bedrock_network?.playit_note) capabilityNotes.push(d.bedrock_network.playit_note);
    capabilityNotes.push("Changing level-name points at a different world folder. Back up first.");
  }
  // Secret values arrive masked. The owner can reveal them (audited);
  // other roles only see that a secret is configured.
  const secretRows = (d.secret_keys || []).filter((key) => !(key in propInputs)).map((key) => {
    const value = el("input", { type: "password", value: props[key] || "", readonly: "", autocomplete: "off" });
    let revealed = false;
    const field = S.me?.role === "owner"
      ? passwordField(value, { label: key, onReveal: async () => {
          if (revealed) return true;
          const result = await api(configPath("/secrets"));
          value.value = result.secrets?.[key] ?? "";
          revealed = true;
          return true;
        } })
      : value;
    return el("div", { class: "field-row" },
      el("label", {}, fieldLabel(key, S.me?.role === "owner" ? "" : "Locked: Owner only."), field));
  });

  const auto = el("input", { type: "checkbox" }); auto.checked = !!inst.autostart_enabled;
  const recover = el("input", { type: "checkbox" }); recover.checked = !!inst.recover_after_unclean_shutdown;
  const delay = el("input", { type: "number", min: "0", value: inst.boot_delay_seconds || 0 });
  const policy = el("select", {},
    el("option", { value: "never" }, "Stay stopped"),
    el("option", { value: "on-failure" }, "Restart server"));
  policy.value = ["on-failure", "always"].includes(inst.restart_policy) ? "on-failure" : "never";

  // Same grouped-table layout as Server settings: label left,
  // action/input right, two columns on PC.
  const automationCard = el("div", { class: "card server-properties-card configuration-automation-card" },
    el("section", { class: "flow-section config-group" },
      el("div", { class: "server-properties-fields" },
        el("div", { class: "field-row automation-crash" }, el("label", {}, "After a crash", policy)),
        el("div", { class: "field-row automation-resume-host" }, el("label", { class: "check-row" }, "Resume after host reboots", auto)),
        el("div", { class: "field-row automation-boot-delay" }, el("label", {}, "Boot delay (seconds)", delay)),
        el("div", { class: "field-row automation-resume-power" }, el("label", { class: "check-row" }, "Resume after power loss", recover)))));


  // Resource limits + idle auto-stop (Phase 4). Lax by design: priority
  // bursts into idle capacity, target squeezes/alerts, only hard caps.
  const lim = d.limits || {};
  const limSettings = lim.settings || {};
  const cpuMode = el("select", {},
    el("option", { value: "unrestricted" }, "Unrestricted"),
    el("option", { value: "priority" }, "Priority (relative weight)"),
    el("option", { value: "hard" }, "Hard cap (cores)"));
  cpuMode.value = limSettings.cpu_mode || "unrestricted";
  const cpuPriority = el("select", {}, ...[1,2,3,4,5,6,7,8,9].map((n) =>
    el("option", { value: String(n) }, n === 1 ? "1 (lowest)" : n === 5 ? "5 (normal)" : n === 9 ? "9 (highest)" : String(n))));
  cpuPriority.value = String(limSettings.cpu_priority || 5);
  const cpuHardCores = el("input", { type: "number", min: "0.1", max: String(lim.host_cores || 1024), step: "0.25", value: String(limSettings.cpu_hard_cores || 2), inputmode: "decimal" });
  const ramMode = el("select", {},
    el("option", { value: "unrestricted" }, "Unrestricted"),
    el("option", { value: "target" }, "Target (squeeze / alert)"),
    el("option", { value: "hard" }, "Hard cap (kill / fail)"));
  ramMode.value = limSettings.ram_mode || "unrestricted";
  const ramMB = el("input", { type: "number", min: "256", max: "1048576", step: "256", value: String(limSettings.ram_mb || 4096), inputmode: "numeric" });
  const swapMode = el("select", {},
    el("option", { value: "inherit" }, "Host default"),
    el("option", { value: "none" }, "No swap"),
    el("option", { value: "cap" }, "Cap (MiB)"));
  swapMode.value = limSettings.swap_mode || "inherit";
  const swapMB = el("input", { type: "number", min: "0", max: "1048576", step: "256", value: String(limSettings.swap_mb || 0), inputmode: "numeric" });
  const idleEnabled = el("input", { type: "checkbox" });
  idleEnabled.checked = !!limSettings.idle_enabled;
  idleEnabled.disabled = !lim.idle_supported;
  const idleMinutes = el("input", { type: "number", min: "1", max: "10080", step: "1", value: String(limSettings.idle_minutes || 30), inputmode: "numeric" });
  const limRow = (label, control, hint) => el("div", { class: "field-row" },
    el("label", {}, fieldLabel(label, "", hint), control));
  const cpuPriorityRow = limRow("CPU priority (1–9)", cpuPriority, "Relative weight under contention; bursts when capacity is idle.");
  const cpuHardRow = limRow("Hard CPU cap (cores)", cpuHardCores, lim.host_cores ? `This host has ${lim.host_cores} cores.` : "");
  const ramMBRow = limRow("RAM limit (MiB)", ramMB,
    `Safety ceiling: ${lim.safety_ceiling_mb ? lim.safety_ceiling_mb + " MiB (" + lim.safety_ceiling_percent + "% of host RAM)" : "unknown"}. Above it needs confirmation.` +
    (lim.xmx_mb ? ` Must exceed -Xmx ${lim.xmx_mb} MiB + ${lim.heap_overhead_mb} MiB non-heap overhead.` : ""));
  const swapMBRow = limRow("Swap cap (MiB)", swapMB, "");
  const idleMinutesRow = limRow("Stop after empty for (minutes)", idleMinutes,
    lim.idle_supported
      ? "Opt-in. Unknown player count never stops the server, and a join cancels the countdown. No wake-on-join."
      : "Idle auto-stop is unsupported here and is ignored.");
  const limStatus = lim.status;
  const limStatusText = limStatus
    ? `Effective: ${limStatus.state}${limStatus.platform ? " (" + limStatus.platform + ")" : ""}` +
      (limStatus.memory_current_bytes ? ` · memory ${(limStatus.memory_current_bytes / 1048576).toFixed(0)} MiB` : "") +
      (limStatus.memory_peak_bytes ? ` · peak ${(limStatus.memory_peak_bytes / 1048576).toFixed(0)} MiB` : "") +
      (limStatus.cpu_throttled_count ? ` · CPU throttled ${limStatus.cpu_throttled_count}× (${(limStatus.cpu_throttled_usec / 1000).toFixed(0)} ms)` : "") +
      (limStatus.cpu_pressure_some_avg10 ? ` · CPU PSI ${limStatus.cpu_pressure_some_avg10}` : "") +
      (limStatus.memory_pressure_some_avg10 ? ` · memory PSI ${limStatus.memory_pressure_some_avg10}` : "") +
      (limStatus.memory_high_events ? ` · MemoryHigh events ${limStatus.memory_high_events}` : "") +
      (limStatus.memory_oom_kills ? ` · limit OOM kills ${limStatus.memory_oom_kills}` : "") +
      (limStatus.target_exceeded ? " · RAM target exceeded" : "") +
      (limStatus.note ? `: ${limStatus.note}` : "")
    : (lim.running ? "Effective state will appear once the supervisor samples the running server." : "Limits apply on next start; changing them while running applies live where the platform allows.");
  const idleState = lim.idle || {};
  const idleStateText = idleState.enabled
    ? `Idle auto-stop: ${idleState.state}${idleState.players >= 0 ? ` (${idleState.players} players)` : ""}${idleState.stops_at ? `, stops at ${new Date(idleState.stops_at).toLocaleTimeString()}` : ""}.`
    : "Idle auto-stop is off (default).";
  const limitsCard = el("div", { class: "card server-properties-card configuration-limits-card" },
    el("section", { class: "flow-section config-group" },
      el("p", { class: "muted" }, lim.platform_note || ""),
      el("div", { class: "server-properties-fields" },
        limRow("CPU", cpuMode, ""),
        cpuPriorityRow,
        cpuHardRow,
        limRow("RAM", ramMode, ""),
        ramMBRow,
        limRow("Swap", swapMode, lim.swap_default_mb >= 0 ? `Host default: ${lim.swap_default_mb} MiB (Settings → Resource limits).` : "Host default: unlimited / host-managed (Settings → Resource limits)."),
        swapMBRow,
        el("div", { class: "field-row" }, el("label", { class: "check-row" }, "Idle auto-stop (opt-in)", idleEnabled)),
        idleMinutesRow),
      el("p", { class: "hint" }, limStatusText),
      el("p", { class: "hint" }, idleStateText)));
  const syncLimitsVisibility = () => {
    cpuPriorityRow.style.display = cpuMode.value === "priority" ? "" : "none";
    cpuHardRow.style.display = cpuMode.value === "hard" ? "" : "none";
    ramMBRow.style.display = ramMode.value !== "unrestricted" ? "" : "none";
    swapMBRow.style.display = swapMode.value === "cap" ? "" : "none";
    idleMinutesRow.style.display = idleEnabled.checked ? "" : "none";
    idleMinutes.disabled = !idleEnabled.checked || !lim.idle_supported;
    // Hidden rows still count for nth-child, so the odd-count empty
    // cell is driven by the visible row count instead.
    const fields = cpuPriorityRow.parentElement;
    if (fields) {
      fields.classList.add("dynamic-field-grid");
      const visible = [...fields.querySelectorAll(":scope > .field-row")]
        .filter((row) => row.style.display !== "none").length;
      fields.classList.toggle("has-odd-visible", visible % 2 === 1);
    }
  };
  const limitsState = () => ({
    cpu_mode: cpuMode.value, cpu_priority: Number(cpuPriority.value), cpu_hard_cores: Number(cpuHardCores.value),
    ram_mode: ramMode.value, ram_mb: Number(ramMB.value),
    swap_mode: swapMode.value, swap_mb: Number(swapMB.value),
    idle_enabled: idleEnabled.checked, idle_minutes: Number(idleMinutes.value),
  });

  let pendingIcon = null;
  let iconChangeVersion = 0;
  const iconCard = serverIconConfigurationCard(inst, (pending) => {
    pendingIcon = pending;
    iconChangeVersion++;
    updateActions();
  });

  const currentState = () => ({
    xms: xms.value,
    xmx: xmx.value,
    hytaleSettings: Object.fromEntries(hytaleControls.map(({ id, kind, input }) =>
      [id, kind === "checkbox" ? input.checked : input.value])),
    startupScript: scriptSel.value,
    javaSelection: javaSel.value,
    properties: Object.fromEntries(Object.entries(propInputs).map(([key, input]) => [key, input.value])),
    autostartEnabled: auto.checked,
    recoverAfterUncleanShutdown: recover.checked,
    bootDelaySeconds: delay.value,
    restartPolicy: policy.value,
    limits: limitsState(),
    iconChangeVersion,
  });
  let baseline = currentState();
  let saving = false;
  const pendingRestart = createPendingRestartWarning();

  const saveButtons = [];
  const discardButtons = [];
  const bottomActions = el("div", { class: "configuration-action-bar hidden" });

  function isDirty() {
    return JSON.stringify(currentState()) !== JSON.stringify(baseline);
  }
  setUnsavedChangesGuard(() => bottomActions.isConnected && isDirty(), "Configuration");

  function updateActions() {
    recover.disabled = delay.disabled = !auto.checked;
    const dirty = isDirty();
    saveButtons.forEach((button) => {
      button.disabled = saving || !dirty;
      setButtonLabel(button, saving ? "Saving..." : "Save changes");
    });
    discardButtons.forEach((button) => { button.disabled = saving || !dirty; });
    bottomActions.classList.toggle("hidden", !dirty);
  }

  function discardChanges() {
    xms.value = baseline.xms;
    xmx.value = baseline.xmx;
    scriptSel.value = baseline.startupScript;
    javaSel.value = baseline.javaSelection;
    Object.entries(propInputs).forEach(([key, input]) => { input.value = baseline.properties[key]; if (key.startsWith("seed_")) input.dispatchEvent(new Event("change", { bubbles: true })); });
    for (const { id, kind, input } of hytaleControls) {
      if (kind === "checkbox") input.checked = baseline.hytaleSettings[id];
      else input.value = baseline.hytaleSettings[id];
    }
    auto.checked = baseline.autostartEnabled;
    recover.checked = baseline.recoverAfterUncleanShutdown;
    delay.value = baseline.bootDelaySeconds;
    policy.value = baseline.restartPolicy;
    cpuMode.value = baseline.limits.cpu_mode;
    cpuPriority.value = String(baseline.limits.cpu_priority);
    cpuHardCores.value = String(baseline.limits.cpu_hard_cores);
    ramMode.value = baseline.limits.ram_mode;
    ramMB.value = String(baseline.limits.ram_mb);
    swapMode.value = baseline.limits.swap_mode;
    swapMB.value = String(baseline.limits.swap_mb);
    idleEnabled.checked = baseline.limits.idle_enabled;
    idleMinutes.value = String(baseline.limits.idle_minutes);
    syncLimitsVisibility();
    pendingIcon = null;
    iconChangeVersion = baseline.iconChangeVersion;
    iconCard.resetPreview();
    updateActions();
    if (pendingRestart.consume()) {
      toast("Changes saved earlier need a server restart to apply.", "ok");
    }
  }

  async function saveChanges() {
    if (saving || !isDirty()) return;
    const nextProps = currentState().properties;
    const disablingWhitelist = ["white-list", "allow-list"].some((key) =>
      baseline.properties[key] === "true" && nextProps[key] === "false");
    if (disablingWhitelist && !saveChanges.whitelistConfirmed) {
      confirmModal("Disable whitelist?",
        "Anyone who can reach this server will be able to join. Continue?",
        "Disable whitelist", async () => {
          saveChanges.whitelistConfirmed = true;
          try { await saveChanges(); } finally { saveChanges.whitelistConfirmed = false; }
        });
      return;
    }
    const bindInput = hytaleControls.find(({ key }) => key === "bind-address")?.input;
    bindInput?.setCustomValidity(validHytaleBindAddress(bindInput?.value.trim()) ? "" : "Enter an IPv4 or IPv6 address.");
    const invalidProperty = [...Object.values(propInputs), ...hytaleControls.map(({ input }) => input)].find((input) => !input.checkValidity());
    if (invalidProperty) {
      const group = invalidProperty.closest("details");
      if (group) group.open = true;
      invalidProperty.reportValidity();
      invalidProperty.focus();
      return;
    }
    const next = currentState();
    const savedSteps = [];
    saving = true;
    updateActions();
    try {
      const hytaleEdits = hytaleDocuments.filter(({ fields }) => fields?.some(
        ({ id }) => next.hytaleSettings[id] !== baseline.hytaleSettings[id]));
      if (hytaleEdits.some(({ network }) => !network) && !DEMO_MODE) {
        const status = await api("/servers/" + inst.id + "/status");
        if (!["stopped", "crashed"].includes(status?.state)) {
          throw new Error("Stop this Hytale server before saving changes to config.json.");
        }
      }
      const hytaleWrites = await Promise.all(hytaleEdits.map(async (document) => {
        const current = await api(document.url);
        if (typeof current?.content !== "string") throw new Error("Could not reload " + document.path + ".");
        const data = hytaleSettingsDocument(current.content, document.network);
        const changes = {};
        for (const field of document.fields) {
          const { key, id, kind, group } = field;
          const value = next.hytaleSettings[id];
          if (value === baseline.hytaleSettings[id]) continue;
          if (hytaleSettingValue(data, field) !== hytaleSettingValue(document.data, field)) {
            throw new Error(document.path + " changed since it was opened. Reload Configuration before saving.");
          }
          changes[key] = kind === "number" ? Number(value) : key === "bind-address" ? value.trim() : value;
          if (!document.network) {
            const target = group ? (data[group] ??= {}) : data;
            target[key] = changes[key];
          }
        }
        if (!document.network) {
          const numbers = current.content.matchAll(/"(?:[^"\\]|\\.)*"|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g);
          if (Array.from(numbers).some(([, literal]) => {
            const value = Number(literal);
            return literal && (!Number.isFinite(value) || (Number.isInteger(value) && !Number.isSafeInteger(value)));
          })) {
            throw new Error("Use the file editor for " + document.path + " to preserve numbers outside the form’s supported range.");
          }
        }
        const content = document.network ? setHytaleNetworkProperties(current.content, changes)
          : JSON.stringify(data, null, 2) + "\n";
        return { document, changes, content, data: hytaleSettingsDocument(content, document.network) };
      }));
      for (const { document, changes, content, data } of hytaleWrites) {
        const result = await api(document.url.split("&path=")[0], { method: "POST", json: { path: document.path, content } });
        if (!result?.ok) throw new Error("Could not save " + document.path + ".");
        document.data = data;
        for (const field of document.fields) {
          if (field.key in changes) baseline.hytaleSettings[field.id] = next.hytaleSettings[field.id];
        }
        pendingRestart.mark();
        savedSteps.push("game settings");
      }
      // Heap and RAM cap cross-validate against each other's stored
      // value, so order the writes so every intermediate pair is
      // valid: raising the cap goes first (the new heap then fits),
      // lowering it goes last (the lowered heap fits the new cap).
      // Posting JVM first unconditionally made a valid combined
      // raise fail and skip the cap.
      const saveJvm = async () => {
        if (next.xms === baseline.xms && next.xmx === baseline.xmx) return;
        await api(configPath("/jvm"), { method: "POST", json: { xms: next.xms, xmx: next.xmx } });
        baseline.xms = next.xms;
        baseline.xmx = next.xmx;
        savedSteps.push("Java memory");
        pendingRestart.mark();
      };
      const saveLimits = async () => {
        if (JSON.stringify(next.limits) === JSON.stringify(baseline.limits)) return;
        const postLimits = (extra) => api(configPath("/limits"), { method: "POST", json: { ...next.limits, ...extra } });
        const applyLimitsResult = (result) => {
          if (result?.note) toast(result.note, "ok");
          if (result?.applied === "restart-required") pendingRestart.mark();
        };
        // Both confirmations can apply to one save (above the
        // ceiling and below current usage): accumulate flags and
        // retry until the server accepts or the user cancels.
        const confirmFlags = {};
        for (let attempt = 0; attempt < 4; attempt++) {
          try {
            applyLimitsResult(await postLimits(confirmFlags));
            break;
          } catch (error) {
            if (error.code !== "limits_ceiling_confirm_required" && error.code !== "limits_lowering_confirm_required") throw error;
            const flag = error.code === "limits_ceiling_confirm_required" ? "confirm_above_ceiling" : "confirm_lowering";
            if (confirmFlags[flag]) throw error;
            const confirmed = await confirmPromise("Resource limits", error.message, "Apply anyway");
            if (!confirmed) throw new Error("Resource limits not saved. Confirmation cancelled.");
            confirmFlags[flag] = true;
            if (attempt === 3) throw error;
          }
        }
        baseline.limits = { ...next.limits };
        savedSteps.push("resource limits");
      };
      const effectiveCapMB = (limits) => limits.ram_mode === "unrestricted" ? Infinity : Number(limits.ram_mb) || 4096;
      if (effectiveCapMB(next.limits) > effectiveCapMB(baseline.limits)) {
        await saveLimits();
        await saveJvm();
      } else {
        await saveJvm();
        await saveLimits();
      }
      if (next.startupScript !== baseline.startupScript) {
        await api(configPath("/startup-script"), { method: "POST", json: { script: next.startupScript } });
        baseline.startupScript = next.startupScript;
        savedSteps.push("startup script");
      }

      const instanceChanges = {};
      if (next.javaSelection !== baseline.javaSelection) instanceChanges.java_selection = next.javaSelection;
      if (next.autostartEnabled !== baseline.autostartEnabled) instanceChanges.autostart_enabled = next.autostartEnabled;
      if (next.recoverAfterUncleanShutdown !== baseline.recoverAfterUncleanShutdown) instanceChanges.recover_after_unclean_shutdown = next.recoverAfterUncleanShutdown;
      if (next.bootDelaySeconds !== baseline.bootDelaySeconds) instanceChanges.boot_delay_seconds = Number(next.bootDelaySeconds);
      if (next.restartPolicy !== baseline.restartPolicy) {
        instanceChanges.restart_policy = next.restartPolicy;
      }
      if (Object.keys(instanceChanges).length) {
        await api(`/servers/${inst.id}`, { method: "PATCH", json: instanceChanges });
        // Mark only after the PATCH lands: marking before it would
        // warn about a restart for a change that never saved when
        // the PATCH fails and the user then discards.
        if ("restart_policy" in instanceChanges) pendingRestart.mark();
        baseline.javaSelection = next.javaSelection;
        baseline.autostartEnabled = next.autostartEnabled;
        baseline.recoverAfterUncleanShutdown = next.recoverAfterUncleanShutdown;
        baseline.bootDelaySeconds = next.bootDelaySeconds;
        baseline.restartPolicy = next.restartPolicy;
        savedSteps.push("server settings");
      }

      const changedProperties = Object.entries(next.properties).filter(([key, value]) => value !== baseline.properties[key]);
      if (terraria && changedProperties.length) {
        await api(configPath("/property"), { method: "POST", json: { properties: Object.fromEntries(changedProperties) } });
        for (const [key, value] of changedProperties) baseline.properties[key] = value;
        savedSteps.push("properties");
        pendingRestart.mark();
      } else for (const [key, value] of changedProperties) {
        await api(configPath("/property"), { method: "POST", json: { key, value } });
        baseline.properties[key] = value;
        if (!savedSteps.includes("properties")) savedSteps.push("properties");
        pendingRestart.mark();
      }

      if (pendingIcon && next.iconChangeVersion !== baseline.iconChangeVersion) {
        if (DEMO_MODE) {
          const demoServer = DEMO_SERVERS.find((item) => item.id === inst.id);
          if (demoServer) {
            demoServer.demo_icon = pendingIcon.previewURL;
            demoServer.icon_revision = (demoServer.icon_revision || 0) + 1;
            inst.demo_icon = demoServer.demo_icon;
            inst.icon_revision = demoServer.icon_revision;
          }
        } else {
          const form = new FormData();
          form.append("icon", pendingIcon.file, pendingIcon.file.name);
          form.append("crop", `${pendingIcon.x},${pendingIcon.y},${pendingIcon.size}`);
          const result = await api(`/servers/${inst.id}/icon`, { method: "POST", body: form });
          inst.icon_revision = result.icon_revision;
          const cached = S.servers.find((item) => item.id === inst.id);
          if (cached) cached.icon_revision = result.icon_revision;
        }
        pendingIcon = null;
        iconCard.resetPreview();
        savedSteps.push("icon");
      }

      baseline = next;
      toast("Configuration saved" + (pendingRestart.consume() ? " - restart required to apply some changes" : ""), "ok");
    } catch (e) {
      // Baseline already advanced for saved steps, so retrying Save
      // only sends what is left. Say exactly what landed.
      toast(savedSteps.length
        ? `Saved ${[...new Set(savedSteps)].join(", ")}${pendingRestart.pending ? " (restart required to apply)" : ""}. Failed: ${e.message} Press Save again to finish.`
        : e.message, "err");
    } finally {
      saving = false;
      updateActions();
    }
  }

  function actionButton(label, className, handler, collection) {
    const button = el("button", { class: "btn " + className, onclick: handler, disabled: "" }, label);
    collection.push(button);
    return button;
  }

  const headerDiscard = actionButton("Discard", "ghost", discardChanges, discardButtons);
  const headerSave = actionButton("Save changes", "primary", saveChanges, saveButtons);
  const bottomDiscard = actionButton("Discard", "ghost", discardChanges, discardButtons);
  const bottomSave = actionButton("Save changes", "primary", saveChanges, saveButtons);
  bottomActions.append(bottomDiscard, bottomSave);

  const controls = [xms, xmx, scriptSel, javaSel, auto, recover, delay, policy, cpuMode, cpuPriority, cpuHardCores, ramMode, ramMB, swapMode, swapMB, idleEnabled, idleMinutes, ...Object.values(propInputs),
    ...hytaleControls.map(({ input }) => input)];
  controls.forEach((control) => {
    control.addEventListener("input", () => { control.setCustomValidity(""); syncLimitsVisibility(); updateActions(); });
    control.addEventListener("change", () => { syncLimitsVisibility(); updateActions(); });
  });
  syncLimitsVisibility();

  const openConfigurationFile = (path) => {
    if (!isDirty()) return openFileInEditor(path);
    confirmModal(
      `Open ${path}`,
      `Open ${path} and discard the unsaved changes on this page?`,
      "Open file",
      async () => { clearUnsavedChangesGuard(); openFileInEditor(path); },
      false,
    );
  };

  const configurationFiles = hytale ? hytaleFiles
    : terraria ? (suppliedFiles.length ? suppliedFiles : ["serverconfig.txt"])
    : ["server.properties", ...(bedrock ? ["allowlist.json", "permissions.json"] : showJava ? ["whitelist.json", "ops.json"] : [])];
  const portFile = hytale ? "hytale-network.properties" : terraria ? "serverconfig.txt" : "server.properties";
  let portShortcut;
  const hytaleModsPath = d.mods_path || (d.configuration_path?.startsWith("Server/") ? "Server/mods" : "mods");
  const openMods = () => {
    if (!isDirty()) return openHytaleMods(inst, hytaleModsPath);
    confirmModal(
      "Manage mods",
      "Open the mods folder in Files and discard the unsaved changes on this page?",
      "Open mods",
      async () => { clearUnsavedChangesGuard(); openHytaleMods(inst, hytaleModsPath); },
      false,
    );
  };
  const serverPropertiesCard = el("div", { class: "card server-properties-card" },
    can("server.files.manage") && (configurationFiles.length || hytale)
      ? el("div", { class: "server-properties-card-actions" },
        configurationFiles.filter((path) => S.me?.role === "owner" ||
          !/(^|\/)(server\.properties|serverconfig\.txt|secrets\.json)$/i.test(path)).map((path) => {
          const worldName = /(?:^|\/)universe\/worlds\/([^/]+)\/config\.json$/.exec(path)?.[1];
          const button = el("button", { class: "btn ghost small", title: "Open " + path,
            onclick: () => openConfigurationFile(path) }, solarIcon("document-text-linear"),
            worldName ? "World: " + worldName : path.split("/").pop());
          if (path === portFile) portShortcut = button;
          return button;
        }),
        hytale ? el("button", { class: "btn ghost small", title: "Manage mods in Files",
          onclick: openMods }, solarIcon("folder-linear"), "Manage mods") : null)
      : null,
    hytale ? [
      ...hytaleDocuments.map(({ path, network, world, fields, error }) => {
        const viewRadius = fields?.find(({ key }) => key === "MaxViewRadius");
        const viewWarning = viewRadius ? el("p", { class: "notice hidden", role: "status" },
          "View radius above 12 chunks is the main driver of Hytale memory use; the manual recommends 12 or less.") : null;
        const syncViewWarning = () => viewWarning?.classList.toggle("hidden", !(Number(viewRadius.input.value) > 12));
        viewRadius?.input.addEventListener("input", syncViewWarning);
        syncViewWarning();
        return el("section", { class: "flow-section hytale-configuration-file config-group" },
          headingWithHelp("h3", network ? "Network" : world ? "World: " + world : "Game settings",
            network ? "Custom domain? An _hytale._udp SRV record lets players join by hostname without the port (DNS-only, not proxied)."
              : world ? "Per-world gameplay settings. Stop the server before saving." : ""),
          el("p", { class: "muted mono" }, path),
          viewWarning,
          error ? el("p", { class: "notice" }, error) :
            el("div", { class: "server-properties-fields" }, fields.map(({ label, kind, input }) =>
              el("div", { class: "field-row" }, kind === "checkbox"
                ? el("label", { class: "check-row" }, label, input)
                : el("label", {}, label, kind === "password" ? passwordField(input, { label: label.toLowerCase() }) : input)))));
      }),
      can("server.files.manage") && !hytaleDocuments.some(({ network, world }) => network === false && !world)
        ? el("p", { class: "muted" }, "Hytale creates its game settings on first start.") : null,
    ] : terraria ? terra.groups.map(([title, keys, advanced]) => {
      // Journey permissions only exist in Journey mode (difficulty 3).
      const journeyOnly = title === "Journey permissions";
      const section = el(advanced ? "details" : "section", {
        class: "flow-section hytale-configuration-file terraria-section config-group" +
          (journeyOnly && propInputs.difficulty.value !== "3" ? " hidden" : ""),
      },
        title === "Game settings"
          ? headingWithHelp("h3", title, "Xbox and PlayStation can join (subscription required). Switch cannot.")
          : el(advanced ? "summary" : "h3", {}, title),
        title === "Advanced settings"
          ? el("p", { class: "muted" },
            "TShock has no Terraria 1.4.6 build yet (6.2.1 targets 1.4.5.8): a world saved by this server will not load on TShock, so back it up before switching. ",
            "Non-English server language may stop join/leave detection recognising players.")
          : null,
        title === "Special seeds"
          ? el("div", { class: "server-properties-fields" }, keys.map((key) => {
              const input = propInputs[key];
              input.classList.add("hidden");
              const box = el("input", { type: "checkbox" });
              box.checked = input.value === "1";
              if (d.terraria_world_exists) {
                box.disabled = true;
                input.disabled = true;
                box.title = "Locked: Only editable on a fresh world.";
              }
              box.addEventListener("change", () => {
                input.value = box.checked ? "1" : "0";
                input.dispatchEvent(new Event("change", { bubbles: true }));
              });
              input.addEventListener("change", () => { box.checked = input.value === "1"; });
              return el("div", { class: "field-row" },
                el("label", { class: "check-row" },
                  fieldLabel(terra.labels[key], d.terraria_world_exists
                    ? "Locked: Only editable on a fresh world." : ""), box), input);
            }))
          : el("div", { class: "server-properties-fields" }, keys.map((key) => propInputs[key].closest(".field-row"))));
      if (journeyOnly) {
        propInputs.difficulty.addEventListener("change", () => {
          section.classList.toggle("hidden", propInputs.difficulty.value !== "3");
        });
      }
      return section;
    })
      : el("section", { class: "flow-section config-group" },
        el("h3", {}, "Server Properties"),
        capabilityNotes.map((note) => el("p", { class: "notice", role: "status" }, note)),
        propRows.length || secretRows.length
          ? el("div", { class: "server-properties-fields" }, ...propRows, ...secretRows)
          : el("p", { class: "muted config-empty-note" }, "No server.properties found yet (it is created on first start).")));

  const gamerulesCard = Array.isArray(d.gamerules) && d.gamerules.length ? (() => {
    const rows = d.gamerules.map((rule) => {
      const desired = rule.kind === "bool"
        ? el("select", { "aria-label": `${rule.id} desired value` },
          el("option", { value: "" }, "Not set"),
          el("option", { value: "true" }, "True"),
          el("option", { value: "false" }, "False"))
        : el("input", { type: "number", min: String(rule.min ?? 0), max: String(rule.max ?? ""), placeholder: "Not set", "aria-label": `${rule.id} desired value` });
      desired.value = rule.desired || "";
      desired.addEventListener("change", async () => {
        try {
          await api(configPath("/gamerules"), { method: "POST", json: { rule: rule.id, value: desired.value } });
          toast(desired.value ? `Desired ${rule.id} saved. Apply to change the world.` : `Desired ${rule.id} cleared.`);
        } catch (error) { toast(error.message, "err"); desired.value = rule.desired || ""; }
      });
      const actual = !rule.actual_known ? "Unknown"
        : rule.actual === "true" ? "True" : rule.actual === "false" ? "False" : rule.actual;
      return el("div", { class: "field-row" },
        el("label", {}, rule.id, desired),
        el("span", { class: "hint" }, `World: ${actual}${rule.drift ? " (differs)" : ""}`));
    });
    const apply = el("button", { class: "btn", type: "button", onclick: async () => {
      apply.disabled = true;
      try {
        const result = await api(configPath("/gamerules/apply"), { method: "POST", json: {} });
        toast(result.applied?.length ? `Applied ${result.applied.length} gamerule${result.applied.length === 1 ? "" : "s"} to the server.` : "No desired gamerules to apply.");
      } catch (error) { toast(error.message, "err"); }
      finally { apply.disabled = false; }
    } }, "Apply gamerules");
    return el("div", { class: "card server-properties-card" },
      el("section", { class: "flow-section config-group" },
        headingWithHelp("h3", "Game rules", "Desired values apply only when sent to the running server."),
        el("div", { class: "server-properties-fields" }, rows),
        apply));
  })() : null;

  const bedrockPacksCard = bedrock && d.bedrock_packs ? (() => {
    let packsState = d.bedrock_packs;
    const card = el("div", { class: "card server-properties-card bedrock-packs-card" });
    const packAction = async (pack, action, label) => {
      try {
        const result = await api(configPath("/bedrock-packs"), { method: "POST", json: { path: pack.path, action } });
        if (result.bedrock_packs) packsState = result.bedrock_packs;
        toast(label + " Restart the server to apply.", "ok");
      } catch (error) { toast(error.message, "err"); }
      draw();
    };
    const draw = () => {
      const packs = packsState.packs || [];
      const section = (kind, title) => {
        const rows = packs.filter((pack) => pack.kind === kind).map((pack) => {
          const toggle = el("input", { type: "checkbox", "aria-label": `Activate ${pack.name}` });
          toggle.checked = !!pack.active;
          toggle.disabled = !!pack.error;
          toggle.addEventListener("change", () => packAction(pack,
            toggle.checked ? "activate" : "deactivate",
            `${pack.name} ${toggle.checked ? "activated" : "deactivated"}.`));
          const move = (direction, label, icon) => el("button", {
            class: "btn ghost icon-button", type: "button", "aria-label": label, title: label,
            disabled: pack.active ? null : "",
            onclick: () => packAction(pack, direction, `${pack.name} moved.`),
          }, solarIcon(icon));
          const notes = [
            pack.version ? "v" + pack.version : "",
            pack.source === "development" ? "development" : pack.source === "world" ? "world only" : "",
            pack.active ? "active #" + (pack.active_order || "") : "inactive",
          ].filter(Boolean).join(" · ");
          return el("div", { class: "field-row bedrock-access-row bedrock-pack-row" },
            el("span", {}, fieldLabel(el("strong", {}, pack.name), "", pack.description || ""),
              el("span", { class: "hint" }, " " + notes),
              pack.error ? el("span", { class: "hint error" }, " " + pack.error) : null,
              pack.warning ? el("span", { class: "hint error" }, " " + pack.warning) : null,
              pack.missing_dependencies?.length
                ? el("span", { class: "hint error" }, " Missing dependencies: " + pack.missing_dependencies.join(", ")) : null),
            el("span", { class: "bedrock-pack-controls" },
              move("move_up", `Move ${pack.name} earlier in stack`, "alt-arrow-up-bold"),
              move("move_down", `Move ${pack.name} later in stack`, "alt-arrow-down-bold"),
              el("label", { class: "check-row" }, "Active", toggle)));
        });
        return el("section", { class: "flow-section config-group" },
          headingWithHelp("h3", title, kind === "resource"
            ? "Activation takes effect on restart. Resource packs download to joining clients."
            : "Activation takes effect on restart."),
          rows.length ? el("div", { class: "server-properties-fields" }, rows)
            : el("p", { class: "muted" }, `No custom ${kind} packs. Add a pack folder in Files, then activate it here.`));
      };
      card.replaceChildren(
        section("behavior", "Behavior packs"),
        section("resource", "Resource packs"),
        ...(packsState.warnings?.length ? [el("section", { class: "flow-section config-group" },
          packsState.warnings.map((warning) => el("p", { class: "notice", role: "status" }, warning)))] : []));
    };
    draw();
    return card;
  })() : null;

  const bedrockScaleCard = bedrock && Array.isArray(d.bedrock_scale_presets) ? (() => {
    let current = d.bedrock_scale_current || "";
    const card = el("div", { class: "card server-properties-card bedrock-scale-card" });
    const draw = () => {
      const rows = d.bedrock_scale_presets.map((preset) => {
        const summary = Object.entries(preset.properties)
          .map(([key, value]) => `${key}=${value}`).join(", ");
        const apply = el("button", { class: "btn", type: "button",
          disabled: current === preset.id ? "" : "",
          onclick: () => confirmModal(`Apply ${preset.label} preset`,
            `${preset.description} This sets ${summary} in server.properties. Nothing else changes; restart to apply. Lowering max-players does not kick anyone, and players who ignore the player limit still bypass it.`,
            "Apply preset", async () => {
              try {
                await api(configPath("/bedrock-scale"), { method: "POST", json: { preset: preset.id } });
                current = preset.id;
                for (const [key, value] of Object.entries(preset.properties)) {
                  if (propInputs[key]) propInputs[key].value = value;
                  props[key] = value;
                }
                toast(`${preset.label} preset applied. Restart the server to apply.`, "ok");
              } catch (error) { toast(error.message, "err"); }
              draw();
            }, false) },
          current === preset.id ? "Current" : "Apply");
        return el("div", { class: "field-row bedrock-access-row" },
          el("span", {}, fieldLabel(el("strong", {}, preset.label), "",
            `${preset.description} Sets ${summary}.`)),
          apply);
      });
      card.replaceChildren(el("section", { class: "flow-section config-group" },
        headingWithHelp("h3", "Scale preset",
          "View distance drives performance most. Presets set view/tick distance, max players and compression."),
        el("div", { class: "server-properties-fields" }, rows)));
    };
    draw();
    return card;
  })() : null;

  const notice = eulaNotice(d.eula, inst.id);
  main.append(
    pageHeader("Configuration", projectContextSubtitle("Editing", inst, inst.id === S.activeId, false), [headerDiscard, headerSave], managedPageBackButton(), "mobile-header-action-row"),
    ...(notice ? [notice] : []),
    ...(showJava ? [el("h2", {}, "Startup"),
    el("div", { class: "grid cols-2 configuration-java-grid" },
      el("div", { class: "configuration-java-section" },
        el("div", { class: "card" },
          hytale ? null : jvmSourceNote(d.jvm),
          el("div", { class: "configuration-memory-fields" },
            el("div", { class: "field-row" }, el("label", {},
              fieldLabel("Minimum (-Xms)", jvmEditable ? "" : "Locked: Open the detected JVM source to change this value."), xms)),
            el("div", { class: "field-row" }, el("label", {},
              fieldLabel("Maximum (-Xmx)", jvmEditable ? "" : "Locked: Open the detected JVM source to change this value."), xmx))))),
      el("div", { class: "configuration-java-section" },
        el("div", { class: "card" },
          hytale ? null : el("div", { class: "field-row" }, el("label", {}, "Startup script", scriptSel)),
          el("div", { class: "field-row" }, el("label", {}, "Java installation", javaSel)),
          discoveryStatus)))] : []),
    el("h2", {}, "Server profile"),
    hytale ? el("div", { class: "grid cols-2 hytale-images" }, iconCard, hytaleDiscoveryCard(inst, d.discovery_configured)) : iconCard,
    el("h2", {}, "Server settings"),
    serverPropertiesCard,
    ...(gamerulesCard ? [el("h2", {}, "Game rules"), gamerulesCard] : []),
    ...(bedrockScaleCard ? [el("h2", {}, "Scale"), bedrockScaleCard] : []),
    ...(bedrockPacksCard ? [el("h2", {}, "Packs"), bedrockPacksCard] : []),
    el("h2", {}, "Resource limits"),
    limitsCard,
    el("h2", {}, "Automation"),
    automationCard,
    bottomActions);

  updateActions();
  if (S.configurationTarget === "port") {
    S.configurationTarget = "";
    const control = hytaleControls.find(({ key }) => key === "port")?.input || propInputs["server-port"] || propInputs.port || portShortcut;
    control?.focus({ preventScroll: true });
    (control?.closest(".field-row") || control || serverPropertiesCard).scrollIntoView({ block: "center" });
  }
  if (!showJava) return;
  const { scripts, java } = d;
  const availableScripts = (scripts || []).filter((script) => configurationValue(script?.path));
  const scriptOptions = availableScripts.map((script) => {
    const loader = configurationValue(script.modloader) || "unknown";
    const score = Number.isFinite(script.score) ? `, score ${script.score}` : "";
    return el("option", { value: script.path }, `${script.path} (${loader}${score})`);
  });
  if (!scriptOptions.some((option) => option.value === startupScript)) scriptOptions.unshift(scriptSel.options[0]);
  const javaRequirement = d.java_requirement;
  const autoLabel = hytale ? "Automatic (Java 25 or newer)"
    : javaRequirement?.state === "supported" ? `Automatic (Java ${javaRequirement.major} for Minecraft ${javaRequirement.minecraft_version})`
    : javaRequirement?.state === "unknown" ? "Automatic (version unknown, select Java manually)"
    : "Automatic";
  const javaOptions = [el("option", { value: "auto" }, autoLabel),
    ...(java || []).filter((install) => configurationValue(install?.path) && (!hytale || Number(install.version) >= 25))
      .map((install) => {
        const version = configurationValue(install.version);
        return el("option", { value: install.path }, version ? `${version}: ${install.path}` : install.path);
      })];
  if (!javaOptions.some((option) => option.value === javaSelection)) javaOptions.push(javaSel.options[0]);
  scriptSel.replaceChildren(...scriptOptions);
  javaSel.replaceChildren(...javaOptions);
  scriptSel.value = startupScript;
  javaSel.value = javaSelection;
  scriptSel.disabled = !availableScripts.length;
  javaSel.disabled = false;
  if (hytale && javaOptions.length === 1) discoveryStatus.textContent = "Install Java 25 or newer on the host before starting the server.";
  else if (javaRequirement?.note) discoveryStatus.textContent = javaRequirement.note;
  else discoveryStatus.remove();
}


function gameTypesForServers(results) {
  const types = [{ id: "all", name: "All", mark: "All", theme: "other" }, ...SERVER_TYPES];
  if (DEMO_MODE && !SCREENSHOT_MODE) types.push({ id: "demo-placeholder", name: "Example game", mark: "E", theme: "other" });
  for (const { server } of results) {
    const id = serverGameType(server);
    if (!types.some((type) => type.id === id)) types.push({ id, name: id.replaceAll("-", " "), mark: id[0].toUpperCase(), theme: "other" });
  }
  return types;
}

function serverGameFilter(types, results, gameType, label, controls, onChange) {
  const typeStrip = el("div", { class: "server-type-strip", role: "group", "aria-label": label },
    ...types.map((type) => {
      const count = type.id === "all" ? results.length : results.filter(({ server }) => serverGameType(server) === type.id).length;
      return attachScreenCaption(el("button", {
        type: "button", class: `server-type-card${type.logo ? " has-art" : ""}`, "data-server-type": type.id,
        "aria-label": `${type.name}, ${count} ${count === 1 ? "server" : "servers"}`,
        "aria-controls": controls, "aria-pressed": String(type.id === gameType),
        onclick: () => {
          for (const card of typeStrip.children) card.setAttribute("aria-pressed", String(card.dataset.serverType === type.id));
          onChange(type.id);
        },
      }, el("span", { class: `server-type-art ${type.theme}`, "aria-hidden": "true" }, type.mark),
      el("span", { class: "server-type-badges", "aria-hidden": "true" },
        type.badge ? el("span", { class: "server-type-badge" }, type.badge) : null,
        el("span", { class: "server-type-badge server-type-count" }, count)),
      type.logo ? el("img", { class: "server-type-logo", src: type.logo, alt: "", draggable: "false",
          onload: (e) => e.currentTarget.closest(".server-type-card")?.classList.add("logo-loaded"),
          onerror: (e) => e.currentTarget.closest(".server-type-card")?.classList.add("logo-failed") }) : null,
      type.id === "all" ? null : el("strong", { class: "server-type-name" }, type.name)), type.name);
    }));
  return typeStrip;
}

function serverRecordGameSections(types, results, gameType, { pathFor, renderCard, empty }) {
  const sections = [];
  for (const type of types) {
    if (type.id === "all" || (gameType !== "all" && gameType !== type.id)) continue;
    const servers = results.filter(({ server }) => serverGameType(server) === type.id);
    if (!servers.length && gameType === "all") continue;
    const path = pathFor(type, servers);
    sections.push(el("section", { class: "server-directory-group" },
      el("div", { class: "server-directory-heading" }, el("div", {},
        el("h2", {}, type.name), path ? el("span", { class: "muted mono" }, path) : null)),
      servers.length ? el("div", { class: "server-record-stack" }, ...servers.map(renderCard)) : el("p", { class: "muted" }, empty)));
  }
  return sections;
}

function tableScrollSync(container, selector) {
  let scrollLeft = 0;
  const syncedScrollPositions = new WeakMap();
  return () => {
    const tables = [...container.querySelectorAll(selector)];
    for (const table of tables) {
      table.addEventListener("scroll", () => {
        const expected = syncedScrollPositions.get(table);
        syncedScrollPositions.delete(table);
        if (expected !== undefined && Math.abs(table.scrollLeft - expected) < 1) return;
        scrollLeft = table.scrollLeft;
        for (const other of tables) {
          if (other === table) continue;
          const target = Math.min(scrollLeft, other.scrollWidth - other.clientWidth);
          if (Math.abs(other.scrollLeft - target) < 1) continue;
          syncedScrollPositions.set(other, target);
          other.scrollLeft = target;
        }
      }, { passive: true });
      const target = Math.min(scrollLeft, table.scrollWidth - table.clientWidth);
      if (target > 0) {
        syncedScrollPositions.set(table, target);
        table.scrollLeft = target;
      }
    }
  };
}

function archivePreviewGroups(root, entries) {
  const groups = new Map();
  for (const entry of entries || []) {
    const parts = entry.path.split("/");
    const name = parts.pop();
    const parent = parts.join("/");
    if (!groups.has(parent)) groups.set(parent, []);
    groups.get(parent).push({ ...entry, name });
  }
  return [...groups.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([parent, rows]) => {
    const location = [root, parent].filter(Boolean).join("/");
    const parts = location.split("/").filter(Boolean);
    const crumbs = el("div", { class: "breadcrumb", "aria-label": "Archive path" },
      location.startsWith("/") ? "/" : null,
      parts.flatMap((name, index) => [index ? " / " : null, el("span", {}, name)]));
    rows.sort((a, b) => Number(!!b.is_dir) - Number(!!a.is_dir) || a.name.localeCompare(b.name));
    return el("section", {}, crumbs, el("ul", {},
      rows.map((entry) => el("li", { class: "archive-preview-row mono" },
        fileIdentity(entry, "", entry.is_dir == null ? "archive-linear" : undefined)))));
  });
}

function confirmArchive({ title, previewPath, label, icon, message, run }) {
  const trigger = $(".action-menu:not([hidden])")?.actionTrigger;
  closeActionMenus();
  trigger?.focus({ preventScroll: true });
  const request = new AbortController();
  const preview = el("div", { class: "archive-preview", role: "region", "aria-label": "Files in this archive" });
  const status = el("p", { class: "muted", role: "status" }, "Loading files…");
  modal(title, [
    message ? el("p", { class: "muted" }, message) : null,
    status, preview,
  ], [
    ["Cancel", "ghost", (dismiss) => dismiss(), "close-circle-linear"],
    [label, "primary", (dismiss) => {
      dismiss();
      run();
    }, icon],
  ], () => request.abort(), "archive-preview-modal");
  const button = preview.nextElementSibling.querySelector(".primary");
  button.disabled = true;
  api(previewPath, { signal: request.signal, cache: "no-store" }).then(({ root, entries }) => {
    if (!preview.isConnected) return;
    const groups = archivePreviewGroups(root, entries);
    if (groups.length) {
      preview.replaceChildren(...groups);
      preview.tabIndex = 0;
    }
    status.textContent = groups.length ? "" : "No files are listed for this archive.";
    button.disabled = false;
  }).catch((error) => {
    if (!preview.isConnected) return;
    status.textContent = error.message;
    status.className = "error";
  });
}

function confirmArchiveDownload(title, path, href, filename = "") {
  confirmArchive({
    title, previewPath: `${path}?preview=true`, label: "Download", icon: "download-linear", run: () => {
      if (!href) {
        toast("This archive is unavailable in demo mode.", "ok");
        return;
      }
      const link = el("a", { href, download: filename, hidden: "" });
      document.body.append(link);
      link.click();
      link.remove();
    },
  });
}

async function pageBackups(main) {
  await refreshServers();
  const [results, storage] = await Promise.all([
    Promise.all(S.servers.map(async (server) => {
      try { return { server, ...await api(`/servers/${server.id}/backups?view=details`) }; }
      catch (error) { return { server, error }; }
    })),
    api("/backups/storage").catch(() => null),
  ]);
  if (!main.isConnected || S.page !== "backups") return;
  const types = gameTypesForServers(results);
  const scopedServer = results.find(({ server }) => server.id === S.backupServerId)?.server;
  if (!scopedServer) S.backupServerId = null;
  let gameType = scopedServer ? serverGameType(scopedServer) : "all";
  clearScreenCaption(main);
  main.innerHTML = "";
  const integrityIcon = (status) => {
    if (status !== "verified" && status !== "failed") return null;
    const failed = status === "failed";
    const label = failed ? "Integrity check failed" : "Integrity checked";
    return el("span", {
      class: `backup-integrity-icon${failed ? " is-error" : ""}`,
      title: label,
      "aria-label": label,
    }, solarIcon(failed ? "danger-triangle-linear" : "check-circle-linear"));
  };
  const createBackup = async (server, type, label) => {
    try { await api(`/servers/${server.id}/backups`, { method: "POST", json: { type } }); toast(`${label} started for ${server.display_name}`, "ok"); }
    catch (e) { toast(e.message, "err"); }
  };
  const backupMenu = (server, availableTypes) => {
    const game = serverGameType(server);
    const java = game.startsWith("minecraft-java-");
    const configDescription = game === "hytale" ? "Settings, access lists, and mods."
      : game === "minecraft-bedrock-vanilla" ? "Settings, access lists, and packs." : "Settings and configuration files.";
    const options = [
      ["world_and_player_data", "world", "World backup", game === "terraria-vanilla" ? "World files and their rollbacks." : "Worlds and player saves.", "mountains-bold"],
      ["full_server", "full", "Server backup", "Complete server files.", "server-square-linear"],
      ["configuration_only", "configuration", "Config backup", configDescription, "tuning-2-linear"],
    ].filter(([kind]) => availableTypes?.includes(kind));
    if (!options.length) return null;
    const items = options.map(([, type, label, description, icon]) => el("button", {
      class: "action-menu-item backup-create-option", type: "button", role: "menuitem",
      onclick: () => {
        closeActionMenus();
        trigger.focus({ preventScroll: true });
        if (!java && game !== "hytale" && game !== "minecraft-bedrock-vanilla" && serverIsOnline(server)) {
          toast("Stop the server before creating a backup.", "err");
          return;
        }
        confirmArchive({
          title: label, previewPath: `/servers/${server.id}/backups/preview?type=${type}`,
          label: "Create", icon: "archive-linear",
          message: java && serverIsOnline(server) ? "Online backups briefly pause world saving."
            : game === "minecraft-bedrock-vanilla" && serverIsOnline(server) && type !== "configuration"
              ? "Hot backup: players stay connected, and saving always resumes, even on failure."
            : game === "hytale" && serverIsOnline(server) && type !== "configuration" ? "Hytale will save all worlds and take a snapshot while players stay connected." : "",
          run: () => createBackup(server, type, label),
        });
      },
    }, solarIcon(icon), el("span", {}, label, el("small", { class: "muted" }, description))));
    const menu = overflowActionsMenu(`Create backup for ${server.display_name}`, items, "backup-create-menu", [
      "Backup", solarIcon("alt-arrow-down-linear"),
    ]);
    const trigger = menu.querySelector(".action-menu-trigger");
    trigger.classList.remove("ghost", "icon-button", "small");
    trigger.classList.add("primary");
    return menu;
  };
  const backupRow = (b, server) => el("tr", {},
    el("td", { class: "mono" },
      el("span", { class: "backup-id-line" },
        el("span", {}, b.backup_id),
        integrityIcon(b.verification_status)),
      el("span", { class: "mobile-only mobile-row-detail" }, `${backupTypeLabel(b.backup_type)} · ${fmtBytes(b.compressed_size)}`)),
    el("td", {}, backupTypeLabel(b.backup_type),
      b.secret_bearing ? el("span", { class: "tag inline-offset", title: "Contains secret files; download is owner-only" }, "Contains secrets") : ""),
    el("td", { class: "mobile-hide" }, b.consistency_mode + " / " + b.trigger_type),
    el("td", {}, fmtBytes(b.compressed_size)),
    el("td", { class: "mobile-hide" }, fmtTime(b.created_at)),
    el("td", { class: "table-actions" }, backupActions(b, server)));
  const groupsHost = el("div", { id: "backup-server-groups" });
  const syncTableScroll = tableScrollSync(groupsHost, ".backups-table");
  let filterMode = "newest";
  const byNewest = (a, b) => (Date.parse(b.created_at) || 0) - (Date.parse(a.created_at) || 0);
  const backupRoot = (storage?.path || "backups").replace(/\/+$/, "");
  const draw = (query = "") => {
    const serverGroup = ({ server, backups, error, available_types }) => {
      let visible = (backups || []).filter((backup) => recordMatchesSearch(backup, query, server.display_name, fmtBytes(backup.compressed_size), fmtTime(backup.created_at)));
      if (filterMode === "full") visible = visible.filter((backup) => backup.backup_type === "full_server");
      if (filterMode === "world") visible = visible.filter((backup) => String(backup.backup_type).includes("world"));
      if (filterMode === "configuration") visible = visible.filter((backup) => String(backup.backup_type).includes("configuration"));
      if (filterMode === "protected") visible = visible.filter((backup) => backup.protected);
      if (filterMode === "unprotected") visible = visible.filter((backup) => !backup.protected);
      visible.sort((a, b) => {
        if (filterMode === "oldest") return -byNewest(a, b);
        if (filterMode === "size-largest") return Number(b.compressed_size || 0) - Number(a.compressed_size || 0) || byNewest(a, b);
        if (filterMode === "size-smallest") return Number(a.compressed_size || 0) - Number(b.compressed_size || 0) || byNewest(a, b);
        return byNewest(a, b);
      });
      const backupCount = backups?.length || 0;
      return el("section", { class: "server-record-card", "aria-label": `${server.display_name} backups` },
        el("div", { class: "server-record-heading" },
          el("div", { class: "server-record-identity" }, serverCardIcon(server),
            el("div", { class: "server-record-label" },
              el("h2", { title: server.display_name }, server.display_name),
              el("p", { class: "muted" }, error ? "Backup count unavailable" : `${backupCount} ${backupCount === 1 ? "backup" : "backups"}`))),
          can("server.backups.create") ? backupMenu(server, available_types) : null),
        error ? el("p", { class: "muted server-record-message" }, `Could not load backups: ${error.message}`) :
        !backupCount ? el("p", { class: "muted server-record-message" }, "No backups yet.") :
        el("div", { class: "table-wrap backups-table" }, el("table", {},
          el("thead", {}, el("tr", {}, el("th", { "aria-label": "ID" }, el("span", { class: "backup-id-heading" }, "ID")), el("th", {}, "Type"), el("th", { class: "mobile-hide" }, "State"), el("th", {}, "Size"), el("th", { class: "mobile-hide" }, "Created"), el("th", {}, el("span", { class: "sr-only" }, "Actions")))),
          el("tbody", {}, ...(visible.length ? visible.map((backup) => backupRow(backup, server)) :
            [el("tr", {}, el("td", { colspan: "6", class: "muted backup-empty-cell" }, el("span", {}, "No matching backups.")))])))));
    };
    const gameGroups = scopedServer
      ? results.filter(({ server }) => server.id === scopedServer.id).map(serverGroup)
      : serverRecordGameSections(types, results, gameType, {
        pathFor: (type) => {
          const folder = type.id === "terraria-vanilla" || type.id === "minecraft-java-modded"
            ? defaultServerStoragePath(type.id).slice("servers/".length) : type.id;
          return `${backupRoot}/${folder}`;
        },
        renderCard: serverGroup,
        empty: "No backups yet.",
      });
    clearScreenCaption(groupsHost);
    groupsHost.replaceChildren(...(gameGroups.length ? gameGroups : [el("p", { class: "muted" }, "No backups yet.")]));
    syncTableScroll();
  };
  const search = pageSearchInput("backups", draw);
  const filter = pageFilterMenu("Filter backups", [
    ["newest", "Created: Newest"],
    ["oldest", "Created: Oldest"],
    ["size-largest", "Size: Largest"],
    ["size-smallest", "Size: Smallest"],
    ["full", "Full server only"],
    ["world", "World only"],
    ["configuration", "Configuration only"],
    ["protected", "Protected only"],
    ["unprotected", "Unprotected only"],
  ], (value) => { filterMode = value; draw(search.value.trim().toLowerCase()); }, filterMode);
  const typeStrip = serverGameFilter(types, results, gameType, "Filter backups by game", "backup-server-groups", (type) => {
    gameType = type;
    S.backupServerId = null;
    syncHash("backups", true);
    draw(search.value.trim().toLowerCase());
  });
  const backupTips = el("div", { id: "backup-action-tips", class: "backup-action-help", "aria-label": "Backup actions explained" },
      el("div", { class: "backup-action-help-item" },
        el("strong", {}, "Restore"),
        el("p", { class: "muted" }, "Replaces the backup’s server data. The server must be stopped; Bonghos first makes an emergency backup.")),
      el("div", { class: "backup-action-help-item" },
        el("strong", {}, "Check"),
        el("p", { class: "muted" }, "Check integrity of this backup to ensure it is readable and unchanged.")),
      el("div", { class: "backup-action-help-item" },
        el("strong", {}, "Protect"),
        el("p", { class: "muted" }, "Blocks manual and automatic deletion. Restoring still works. Backups are only automatically deleted when a server retention limit (count, age, or storage) is set \u2014 none is set by default.")));
  const tipsButton = attachScreenCaption(el("button", {
    class: "btn ghost icon-button backup-tips-button", type: "button",
    "aria-label": "Backup tips", "aria-haspopup": "dialog",
    onclick: () => modal("Backup tips", [backupTips], [["Close", "ghost", (close) => close()]], null, "backup-tips-modal"),
  }, solarIcon("question-circle-filled")), "Backup tips");
  const progressHost = el("div", { id: "backup-progress", "aria-label": "Backups in progress" });
  main.append(
    pageHeader("Backups", scopedServer && serverGameType(scopedServer) === "terraria-vanilla"
      ? "Stop the server before creating a backup."
      : scopedServer && serverGameType(scopedServer) === "minecraft-bedrock-vanilla"
        ? "Create and manage server backups. Bedrock world backups can run hot while players stay connected."
        : "Create and manage server backups.", [
      el("div", { class: "page-search-filter-controls" }, search, filter, tipsButton),
    ], scopedServer ? el("button", {
      class: "btn ghost page-back-button", type: "button", "aria-label": "Back to Servers", title: "Back to Servers",
      onclick: () => navigate("servers", { serverTargetId: scopedServer.id }),
    }, solarIcon("arrow-left-linear")) : null, "mobile-header-action-row"),
    ...(scopedServer ? [] : [typeStrip]),
    progressHost,
    groupsHost);
  draw();
  if (!DEMO_MODE) pollBackupProgress(progressHost);
}


// Divider toggle matching the Bots modal Show more/less pattern:
// ---- Label ⌄ ---- full width, muted, chevron flips when open.
function dividerToggle(showLabel, hideLabel, controls, onToggle) {
  const label = el("span", {}, showLabel);
  const button = el("button", {
    class: "bot-more-toggle", type: "button",
    "aria-controls": controls, "aria-expanded": "false",
    onclick: () => {
      const showing = onToggle();
      button.setAttribute("aria-expanded", String(showing));
      label.textContent = showing ? hideLabel : showLabel;
      button.replaceChildren(label,
        solarIcon(showing ? "alt-arrow-up-linear" : "alt-arrow-down-linear", "bot-more-icon"));
    },
  }, label, solarIcon("alt-arrow-down-linear", "bot-more-icon"));
  return button;
}


function backupActionIcon(name) {
  return solarIcon(name === "file-magnifying-glass" ? "magnifer-linear" : name);
}

function backupTypeLabel(type) {
  switch (type) {
    case "world_and_player_data": return "World backup";
    case "full_server": return "Server backup";
    case "configuration_only": return "Config backup";
    default: return "Backup";
  }
}

function backupActions(backup, server) {
  const backupPath = `/servers/${server.id}/backups/${encodeURIComponent(backup.backup_id)}`;
  const actions = [];
  if (can("server.files.manage") && (!backup.secret_bearing || backup.secret_bearing_unknown || S.me?.role === "owner")) {
    const sample = DEMO_MODE && backup.backup_type === "world_and_player_data";
    const label = `Download ${backupTypeLabel(backup.backup_type).toLowerCase()}`;
    actions.push({
      slot: "download", label, icon: "download-linear",
      run: () => confirmArchiveDownload(label, `${backupPath}/download`,
        DEMO_MODE ? (sample ? "/demo-world.zip" : null) : `/api${backupPath}/download`,
        sample ? `${server.slug}-world-sample.zip` : ""),
    });
  }
  if (can("server.backups.restore")) actions.push({
    slot: "restore", label: "Restore", icon: "archive-down-minimlistic-linear", run: () => restoreBackup(backup, server),
  });
  if (can("server.backups.create")) actions.push(
    { slot: "check", label: "Check", title: "Check integrity of this backup to ensure it is readable and unchanged", icon: "file-magnifying-glass", run: async () => {
      try {
        await api(`${backupPath}/verify`, { method: "POST", json: {} });
        toast("Backup integrity check passed", "ok");
        renderPage();
      } catch (error) { toast(`Backup integrity check failed: ${error.message}`, "err"); }
    } },
    { slot: "protect", label: backup.protected ? "Unprotect" : "Protect", icon: backup.protected ? "shield-cross-bold" : "shield-check-linear", run: async () => {
      try { await api(`${backupPath}/protect`, { method: "POST", json: { protected: !backup.protected } }); renderPage(); }
      catch (error) { toast(error.message, "err"); }
    } },
    { slot: "delete", label: "Delete", icon: "trash-bin-trash-linear", danger: true, run: () =>
      confirmModal("Delete backup", `Delete backup ${backup.backup_id}?` + (backup.protected ? " It is PROTECTED." : ""), "Delete", async () => {
        try { await api(backupPath, { method: "DELETE" }); renderPage(); }
        catch (error) { toast(error.message, "err"); }
      }) });

  if (!actions.length) return el("span", { class: "muted" }, "View only");

  const actionOrder = ["check", "protect", "restore", "download", "delete"];
  actions.sort((a, b) => actionOrder.indexOf(a.slot) - actionOrder.indexOf(b.slot));

  const desktop = el("div", { class: "desktop-row-actions backup-action-grid" },
    ...actions.map((action) => {
      const iconOnly = action.slot === "delete" || action.slot === "download";
      const button = el("button", {
        class: `btn ${action.danger ? "danger" : "ghost"} backup-action-${action.slot}`,
        title: action.title || action.label,
        "aria-label": iconOnly ? `${action.label} ${backup.backup_id}` : null,
        type: "button", onclick: action.run,
      }, backupActionIcon(action.icon), iconOnly ? "" : action.label);
      return iconOnly ? attachScreenCaption(button, action.label) : button;
    }));
  const mobile = overflowActionsMenu(`Actions for backup ${backup.backup_id}`,
    actions.map((action) => el("button", {
      class: "action-menu-item" + (action.danger ? " danger" : ""),
      role: "menuitem", title: action.title,
      type: "button", onclick: action.run,
    }, backupActionIcon(action.icon), action.label)), "mobile-row-actions");
  return el("div", { class: "responsive-row-actions" }, desktop, mobile);
}

async function pollBackupProgress(host) {
  if (!host.isConnected || S.page !== "backups") return;
  try {
    const active = await api("/backups/progress");
    if (!host.isConnected || S.page !== "backups") return;
    const visible = active.filter((op) => !S.backupServerId || op.instance_id === S.backupServerId);
    const ids = new Set(visible.map((op) => op.id));
    let finished = false;
    for (const card of [...host.children]) {
      if (ids.has(card.dataset.op)) continue;
      card.remove();
      finished = true;
    }
    if (finished) {
      await renderPage();
      return;
    }
    for (const op of visible) {
      const existing = host.querySelector(`[data-op="${CSS.escape(op.id)}"]`);
      if (existing) operationCardUpdates.get(existing)?.(op);
      else host.append(opCard(op));
    }
  } catch {
    // Keep the last visible progress during a transient disconnect.
  }
  if (host.isConnected && S.page === "backups") setTimeout(() => pollBackupProgress(host), 1000);
}

function restoreBackup(b, server) {
  // Default to the narrowest scope the archive actually supports, so a
  // world-only backup never quietly triggers a full-server restore.
  const defaultScope =
    b.backup_type === "world_and_player_data" ? "world_only" :
    b.backup_type === "configuration_only" ? "configuration_only" : "full_server";

  const scopes = [
    ["full_server", "Full server: everything in the archive"],
    ["world_only", serverGameType(server) === "terraria-vanilla" ? "World only: world files and rollbacks" : "World only: worlds and player saves"],
    ["configuration_only", "Configuration only: server settings and related files"],
  ];
  const scopeSel = el("select", { class: "input" },
    ...scopes.filter(([scope]) => defaultScope === "full_server" || scope === defaultScope)
      .map(([value, label]) => el("option", { value, selected: value === defaultScope ? "" : null }, label)));
  const modeSel = el("select", { class: "input" },
    el("option", { value: "replacement", selected: "" },
      "Replacement: swap the whole scope; files not in the backup are removed"),
    el("option", { value: "merge" },
      "Merge: overlay the backup; files not in the backup remain"));

  modal("Restore backup", [
    el("p", {}, `Restore ${b.backup_id} for ${server.display_name} (${backupTypeLabel(b.backup_type)}) created ${fmtTime(b.created_at)}.`),
    el("label", { class: "field" }, el("span", {}, "Restore scope"), scopeSel),
    el("label", { class: "field" }, el("span", {}, "Restore mode"), modeSel),
    el("p", { class: "muted modal-control-note" },
      "Server must be stopped. A protected backup is taken first. Replacement is the safe default; merge keeps extra files.",
      serverGameType(server).startsWith("minecraft-java-")
        ? " A world-only restore updates level-name if needed so the server loads the restored world." : ""),
  ], [
    ["Cancel", "ghost", (c) => c()],
    ["Restore", "danger", async (c) => {
      c();
      toast("Creating emergency pre-restore backup…", "ok");
      try {
        const r = await api(`/servers/${server.id}/backups/${encodeURIComponent(b.backup_id)}/restore`,
          { method: "POST", json: { scope: scopeSel.value, mode: modeSel.value, confirm: true } });
        let msg = "Restore complete (" + (r.scope || scopeSel.value).replace(/_/g, " ") +
          ", " + (r.mode || modeSel.value) + ")";
        if (r.level_name_updated) {
          msg += `: level-name now points at “${r.world_name}” (was “${r.previous_level}”)`;
        }
        toast(msg, "ok");
        renderPage();
      } catch (e) { toast(e.message, "err"); }
    }]]);
}


function scheduleGamePath(type, servers) {
  const folders = servers.map(({ server }) => {
    const path = (server.server_directory || "").replace(/\/+$/, "");
    const separator = path.lastIndexOf("/");
    return separator < 0 ? "" : (path.slice(0, separator) || "/");
  });
  const managedFolder = defaultServerStoragePath(type.id);
  if (folders.includes(managedFolder)) return managedFolder;
  return folders.every((folder) => folder === folders[0]) ? folders[0] : "";
}

async function pageSchedules(main) {
  await refreshServers();
  if (!main.isConnected || S.page !== "schedules") return;
  const scope = S.servers.find((server) => server.id === S.scheduleServerId);
  const servers = scope ? [scope] : S.servers;
  const results = await Promise.all(servers.map(async (server) => {
    try { return { server, list: await api(`/servers/${server.id}/schedules`) || [] }; }
    catch (error) { return { server, list: [], error }; }
  }));
  if (!main.isConnected || S.page !== "schedules") return;
  const types = gameTypesForServers(results);
  const groups = el("div", { id: "schedule-server-groups" });
  const syncTableScroll = tableScrollSync(groups, ".schedules-table");
  let gameType = "all";
  clearScreenCaption(main);
  main.innerHTML = "";
  const scheduleRow = (s, server) => el("tr", {},
    el("td", {}, s.name, s.enabled ? "" : el("span", { class: "tag inline-offset" }, "Disabled")),
    el("td", {}, s.action.replace(/_/g, " ")),
    el("td", { class: "mono" }, s.schedule_type + ": " + s.schedule_expression + " (" + (s.timezone || "UTC") + ")"),
    el("td", {}, fmtTime(s.next_run_at)),
    el("td", { class: "schedule-last-result" }, s.last_result || "-"),
    el("td", { class: "table-actions schedule-actions-cell" },
      can("server.schedules.manage") ? scheduleActions(s, server) : ""));
  let filterMode = "next-run";
  const byName = (a, b) => String(a.name || "").localeCompare(String(b.name || ""), undefined, { sensitivity: "base" });
  const serverGroup = ({ server, list, error }, query) => {
    let visible = (list || []).filter((schedule) => recordMatchesSearch(schedule, query, server.display_name, fmtTime(schedule.next_run_at)));
    if (filterMode === "enabled") visible = visible.filter((schedule) => schedule.enabled);
    if (filterMode === "disabled") visible = visible.filter((schedule) => !schedule.enabled);
    if (filterMode === "result-success") visible = visible.filter((schedule) => String(schedule.last_result || "").toLowerCase() === "success");
    if (filterMode === "result-failed") visible = visible.filter((schedule) => String(schedule.last_result || "").toLowerCase() === "failed");
    if (filterMode === "result-skipped") visible = visible.filter((schedule) => String(schedule.last_result || "").toLowerCase() === "skipped");
    visible.sort((a, b) => {
      if (filterMode === "next-run" || filterMode === "next-run-latest") {
        const aTime = Date.parse(a.next_run_at);
        const bTime = Date.parse(b.next_run_at);
        if (Number.isFinite(aTime) !== Number.isFinite(bTime)) return Number.isFinite(aTime) ? -1 : 1;
        const difference = aTime - bTime;
        return (filterMode === "next-run-latest" ? -difference : difference) || byName(a, b);
      }
      if (filterMode === "name-desc") return -byName(a, b);
      if (filterMode === "action-asc") return String(a.action || "").localeCompare(String(b.action || ""), undefined, { sensitivity: "base" }) || byName(a, b);
      if (filterMode === "action-desc") return String(b.action || "").localeCompare(String(a.action || ""), undefined, { sensitivity: "base" }) || byName(a, b);
      return byName(a, b);
    });
    const count = list.length;
    return el("section", { class: "server-record-card", "aria-label": `${server.display_name} schedules` },
      el("div", { class: "server-record-heading" },
        el("div", { class: "server-record-identity" }, serverCardIcon(server),
          el("div", { class: "server-record-label" },
            el("h2", { title: server.display_name }, server.display_name),
            el("p", { class: "muted" }, error ? "Schedule count unavailable" : `${count} ${count === 1 ? "schedule" : "schedules"}`))),
        can("server.schedules.manage") ? el("button", {
          class: "btn primary", type: "button", onclick: () => scheduleForm(server),
        }, solarIcon("add-circle-linear"), "Schedule") : null),
      error || !visible.length
        ? el("p", { class: "muted server-record-message" }, error ? `Could not load schedules: ${error.message}` : count ? "No matching schedules." : "No schedules yet.")
        : el("div", { class: "table-wrap schedules-table" }, el("table", {},
          el("thead", {}, el("tr", {}, el("th", {}, "Name"), el("th", {}, "Action"), el("th", {}, "When"), el("th", {}, "Next run"), el("th", { class: "schedule-last-result" }, "Last result"), el("th", {}, el("span", { class: "sr-only" }, "Actions")))),
          el("tbody", {}, ...visible.map((schedule) => scheduleRow(schedule, server))))));
  };
  const draw = (query = "") => {
    const renderCard = (result) => serverGroup(result, query);
    const empty = "No servers for this view.";
    const cards = scope ? results.map(renderCard) : serverRecordGameSections(types, results, gameType, {
      pathFor: scheduleGamePath, renderCard, empty,
    });
    clearScreenCaption(groups);
    groups.replaceChildren(...(cards.length ? cards : [el("p", { class: "muted" }, empty)]));
    syncTableScroll();
  };
  const search = pageSearchInput("schedules", draw);
  const filter = pageFilterMenu("Filter schedules", [
    ["next-run", "Next run: Soonest"],
    ["next-run-latest", "Next run: Latest"],
    ["name", "Name: A-Z"],
    ["name-desc", "Name: Z-A"],
    ["action-asc", "Action: A-Z"],
    ["action-desc", "Action: Z-A"],
    ["enabled", "Enabled only"],
    ["disabled", "Disabled only"],
    ["result-success", "Result: Success only"],
    ["result-failed", "Result: Failed only"],
    ["result-skipped", "Result: Skipped only"],
  ], (value) => { filterMode = value; draw(search.value.trim().toLowerCase()); }, filterMode);
  const typeStrip = scope ? [] : [serverGameFilter(types, results, gameType, "Filter schedules by game", groups.id, (type) => {
    gameType = type;
    draw(search.value.trim().toLowerCase());
  })];
  const back = scope ? el("button", {
    class: "btn ghost page-back-button", type: "button", "aria-label": "Back to Servers", title: "Back to Servers",
    onclick: () => navigate("servers", { serverTargetId: scope.id }),
  }, solarIcon("arrow-left-linear")) : null;
  main.append(pageHeader("Schedules", "Automate server tasks.", [
    el("div", { class: "page-search-filter-controls" }, search, filter),
  ], back, "mobile-header-action-row"), ...typeStrip, groups);
  draw();
}

const scheduleRunsInFlight = new Set();
function scheduleActions(schedule, server) {
  const schedulePath = `/servers/${server.id}/schedules/${schedule.id}`;
  const actions = [
    { label: "Run now", icon: "play-linear", run: () => {
      const key = `${server.id}:${schedule.id}`;
      if (scheduleRunsInFlight.has(key)) { toast(`"${schedule.name}" is already running`, "err"); return; }
      confirmModal("Run schedule now",
        `Run "${schedule.name}" (${String(schedule.action || "").replace(/_/g, " ")}) on ${server.display_name} now?`,
        "Run now", async () => {
          if (scheduleRunsInFlight.has(key)) return;
          scheduleRunsInFlight.add(key);
          try { await api(`${schedulePath}/run`, { method: "POST", json: {} }); toast("Running now", "ok"); }
          catch (error) { toast(error.message, "err"); }
          finally { scheduleRunsInFlight.delete(key); }
        }, false);
    } },
    { label: "Duplicate", icon: "copy-linear", run: () => scheduleForm(server, schedule, true) },
    { label: "Edit", icon: "pen-new-square-linear", run: () => scheduleForm(server, schedule) },
    { label: "Delete", icon: "trash-bin-trash-linear", danger: true, run: () =>
      confirmModal("Delete schedule", `Delete schedule "${schedule.name}"?`, "Delete", async () => {
        try { await api(schedulePath, { method: "DELETE" }); renderPage(); }
        catch (error) { toast(error.message, "err"); }
      }) },
  ];
  const desktop = el("div", { class: "desktop-row-actions schedule-row-actions schedule-action-grid" },
    ...actions.map((action) => {
      const iconOnly = action.danger || action.label === "Edit";
      const button = el("button", {
        class: "btn " + (action.danger ? "danger" : "ghost"),
        "aria-label": iconOnly ? `${action.label} schedule ${schedule.name}` : null, onclick: action.run,
      }, iconOnly ? solarIcon(action.icon) : action.label);
      return iconOnly ? attachScreenCaption(button, action.label) : button;
    }));
  const mobile = overflowActionsMenu(`Actions for ${schedule.name}`,
    actions.map((action) => el("button", {
      class: "action-menu-item" + (action.danger ? " danger" : ""),
      type: "button", role: "menuitem", onclick: action.run,
    }, solarIcon(action.icon), action.label)), "mobile-row-actions");
  return el("div", { class: "responsive-row-actions" }, desktop, mobile);
}

function timezoneOffsetMinutes(timeZone, date) {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone, year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", hourCycle: "h23",
  }).formatToParts(date).reduce((out, part) => {
    if (part.type !== "literal") out[part.type] = part.value;
    return out;
  }, {});
  return Math.round((Date.UTC(+parts.year, +parts.month - 1, +parts.day, +parts.hour, +parts.minute) - date.getTime()) / 60000);
}

function timezoneSelect(selected) {
  const local = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  const zones = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : [local, "UTC"];
  const unique = [...new Set(["UTC", selected, local, ...zones].filter(Boolean))];
  const now = new Date();
  now.setSeconds(0, 0);
  const records = unique.map((zone) => {
    let offset = 0;
    try { offset = timezoneOffsetMinutes(zone, now); } catch { return null; }
    const sign = offset >= 0 ? "+" : "-";
    const absolute = Math.abs(offset);
    const gmt = `GMT${sign}${String(Math.floor(absolute / 60)).padStart(2, "0")}:${String(absolute % 60).padStart(2, "0")}`;
    const segments = zone.split("/");
    const city = segments[segments.length - 1].replace(/_/g, " ");
    return { zone, offset, label: `${gmt} - ${city}${segments.length > 1 ? ` (${zone})` : ""}` };
  }).filter(Boolean).sort((a, b) => a.offset - b.offset || a.label.localeCompare(b.label));
  return el("select", { "aria-label": "Timezone" },
    ...records.map((record) => el("option", { value: record.zone, selected: record.zone === selected ? "" : null }, record.label)));
}

function scheduleForm(server, s = null, duplicate = false) {
  const editing = !!s && !duplicate;
  const typeAliases = { interval: "fixed_interval", cron: "advanced_cron" };
  const offlineAliases = { skip: "skip_when_offline", start_first: "start_then_execute", run_anyway: "skip_when_offline" };
  const missedAliases = { skip: "skip_missed_run", run_once_on_boot: "run_once_after_startup" };
  const initialType = typeAliases[s?.schedule_type] || s?.schedule_type || "daily";
  const initialAction = s?.action === "backup" ? "create_backup" : (s?.action || "restart_server");
  const initialOffline = offlineAliases[s?.offline_policy] || s?.offline_policy || "skip_when_offline";
  const initialMissed = missedAliases[s?.missed_run_policy] || s?.missed_run_policy || "skip_missed_run";
  let initialPayload = s?.action_payload || {};
  if (typeof initialPayload === "string") {
    try { initialPayload = JSON.parse(initialPayload); } catch { initialPayload = {}; }
  }

  const duplicateName = `${String(s?.name || "Schedule").slice(0, 115).trimEnd()} copy`;
  const name = el("input", { value: duplicate ? duplicateName : (s?.name || ""), required: "", maxlength: "120" });
  const description = el("input", { value: s?.description || "", maxlength: "240", placeholder: "Optional" });
  const type = el("select", {},
    ...[["once", "Once"], ["hourly", "Hourly"], ["daily", "Daily"], ["weekly", "Weekly"],
      ["monthly", "Monthly"], ["fixed_interval", "Fixed interval"], ["advanced_cron", "Advanced cron"]]
      .map(([value, label]) => el("option", { value, selected: initialType === value ? "" : null }, label)));
  const expressionHost = el("div", { class: "schedule-expression" });
  const expressionCache = { [initialType]: s?.schedule_expression || "" };
  let renderedType = initialType;
  let readExpression = () => "";

  const renderExpression = (scheduleType) => {
    expressionHost.innerHTML = "";
    const saved = expressionCache[scheduleType] || "";
    if (scheduleType === "once") {
      const input = el("input", { type: "datetime-local", step: "1", value: saved.replace(" ", "T") });
      expressionHost.append(el("label", {}, "Date and time", input));
      readExpression = () => input.value.replace("T", " ");
    } else if (scheduleType === "hourly") {
      const [savedMinute = "0", savedSecond = "0"] = saved.split(":");
      const minute = el("input", { type: "number", min: "0", max: "59", step: "1", value: savedMinute || "0" });
      const second = el("input", { type: "number", min: "0", max: "59", step: "1", value: savedSecond || "0" });
      expressionHost.append(el("div", { class: "grid cols-2" },
        el("label", {}, "Minute of each hour", minute), el("label", {}, "Second", second)));
      readExpression = () => `${minute.value}:${String(Number(second.value) || 0).padStart(2, "0")}`;
    } else if (scheduleType === "daily") {
      const input = el("input", { type: "time", step: "1", value: saved || "04:00" });
      expressionHost.append(el("label", {}, "Time", input));
      readExpression = () => input.value;
    } else if (scheduleType === "weekly") {
      const [savedDay = "MON", savedTime = "04:00"] = saved.toUpperCase().split(/\s+/);
      const day = el("select", {}, ...[["MON", "Monday"], ["TUE", "Tuesday"], ["WED", "Wednesday"], ["THU", "Thursday"], ["FRI", "Friday"], ["SAT", "Saturday"], ["SUN", "Sunday"]]
        .map(([value, label]) => el("option", { value, selected: savedDay === value ? "" : null }, label)));
      const time = el("input", { type: "time", step: "1", value: savedTime || "04:00" });
      expressionHost.append(el("div", { class: "grid cols-2" }, el("label", {}, "Day", day), el("label", {}, "Time", time)));
      readExpression = () => `${day.value} ${time.value}`;
    } else if (scheduleType === "monthly") {
      const [savedDay = "1", savedTime = "04:00"] = saved.split(/\s+/);
      const day = el("input", { type: "number", min: "1", max: "31", step: "1", value: savedDay || "1" });
      const time = el("input", { type: "time", step: "1", value: savedTime || "04:00" });
      expressionHost.append(el("div", { class: "grid cols-2" }, el("label", {}, "Day of month", day), el("label", {}, "Time", time)));
      readExpression = () => `${day.value} ${time.value}`;
    } else if (scheduleType === "fixed_interval") {
      const seconds = Math.max(60, Number(saved) || 3600);
      const choices = [[86400, "days"], [3600, "hours"], [60, "minutes"]];
      const [factor, selectedUnit] = choices.find(([value]) => seconds % value === 0) || [60, "minutes"];
      const amount = el("input", { type: "number", min: "1", step: "1", value: String(Math.max(1, seconds / factor)) });
      const unit = el("select", {}, ...choices.map(([value, label]) => el("option", { value: String(value), selected: label === selectedUnit ? "" : null }, label)));
      expressionHost.append(el("div", { class: "grid cols-2" }, el("label", {}, "Every", amount), el("label", {}, "Unit", unit)));
      readExpression = () => String(Math.round(Number(amount.value) * Number(unit.value)));
    } else {
      const input = el("input", { value: saved || "0 4 * * *", placeholder: "0 4 * * *", spellcheck: "false" });
      expressionHost.append(el("label", {}, "Five-field cron expression", input));
      readExpression = () => input.value.trim();
    }
    renderedType = scheduleType;
  };
  renderExpression(initialType);
  type.addEventListener("change", () => {
    expressionCache[renderedType] = readExpression();
    renderExpression(type.value);
  });

  const selectedZone = s?.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  const timezone = timezoneSelect(selectedZone);
  const action = el("select", {},
    ...[["restart_server", "Restart server"], ["stop_server", "Stop server"], ["start_server", "Start server"],
      ["send_console_command", "Run console command"], ["broadcast_message", "Broadcast message"],
      ["save_all", serverGameType(server) === "hytale" ? "Save all worlds" : "Save world"], ["create_backup", "Create backup"]]
      .filter(([value]) => value !== "save_all" || serverGameType(server) !== "minecraft-bedrock-vanilla")
      .map(([value, label]) => el("option", { value, selected: initialAction === value ? "" : null }, label)));
  const actionDetailHost = el("div", { class: "schedule-action-detail" });
  const command = el("input", { value: initialPayload.command || "", placeholder: "say Server restart in 5 minutes", spellcheck: "false" });
  const message = el("input", { value: initialPayload.message || "", placeholder: "Server maintenance starts soon" });
  const backupAliases = { world: "world_and_player_data", configuration: "configuration_only", full: "full_server" };
  const initialBackupType = backupAliases[initialPayload.backup_type || initialPayload.type] || initialPayload.backup_type || "full_server";
  const backupType = el("select", {},
    ...[["full_server", "Server backup"], ["world_and_player_data", "World backup"], ["configuration_only", "Config backup"]]
      .map(([value, label]) => el("option", { value, selected: initialBackupType === value ? "" : null }, label)));
  const offline = el("select", {},
    ...[["skip_when_offline", "Skip when server is offline"], ["start_then_execute", "Start server, then run"], ["wait_until_online", "Wait up to 10 minutes"]]
      .map(([value, label]) => el("option", { value, selected: initialOffline === value ? "" : null }, label)));
  const offlineRow = el("div", { class: "field-row" }, el("label", {}, "If server is offline", offline));
  const renderActionDetail = () => {
    actionDetailHost.innerHTML = "";
    if (action.value === "send_console_command") actionDetailHost.append(el("div", { class: "field-row" }, el("label", {}, "Command", command)));
    if (action.value === "broadcast_message") actionDetailHost.append(el("div", { class: "field-row" }, el("label", {}, "Message", message)));
    if (action.value === "create_backup") {
      actionDetailHost.append(el("div", { class: "field-row" }, el("label", {}, "Backup scope", backupType),
        serverGameType(server) === "terraria-vanilla" ? el("p", { class: "muted" }, "The server must be stopped when the backup runs.") : null));
    }
    offlineRow.classList.toggle("hidden", !["send_console_command", "broadcast_message", "save_all"].includes(action.value));
  };
  action.addEventListener("change", renderActionDetail);

  const missed = el("select", {},
    ...[["skip_missed_run", "Skip the missed run"], ["run_once_after_startup", "Run once after Bonghos starts"]]
      .map(([value, label]) => el("option", { value, selected: initialMissed === value ? "" : null }, label)));
  const conflict = el("select", {},
    ...[["skip", "Skip this run"], ["retry_later", "Retry after 2 minutes"]]
      .map(([value, label]) => el("option", { value, selected: (s?.conflict_policy || "skip") === value ? "" : null }, label)));
  const enabled = el("input", { type: "checkbox" });
  enabled.checked = s ? !!s.enabled : true;
  renderActionDetail();

  modal(editing ? "Edit schedule" : (duplicate ? "Duplicate schedule" : "New schedule"), [
    el("p", { class: "muted" }, server.display_name),
    el("h3", {}, "Schedule"),
    el("div", { class: "field-row" }, el("label", {}, "Name", name)),
    el("div", { class: "field-row" }, el("label", {}, "Description", description)),
    el("div", { class: "field-row" }, el("label", {}, "Repeats", type)),
    el("div", { class: "field-row" }, expressionHost),
    el("div", { class: "field-row" }, el("label", {}, "Timezone", timezone)),
    el("h3", {}, "Server action"),
    el("div", { class: "field-row" }, el("label", {}, "Action", action)),
    actionDetailHost,
    el("h3", {}, "Run behavior"),
    offlineRow,
    el("div", { class: "field-row" }, el("label", {}, "If a run was missed", missed)),
    el("div", { class: "field-row" }, el("label", {}, "If another operation is running", conflict)),
    el("div", { class: "field-row" }, el("label", { class: "check-row" }, enabled, " Enabled")),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Save", "primary", async (close) => {
      const expression = readExpression().trim();
      if (!name.value.trim()) { toast("Schedule name is required", "err"); name.focus(); return; }
      if (!expression) { toast("Schedule time is required", "err"); return; }
      if (action.value === "send_console_command" && !command.value.trim()) { toast("Console command is required", "err"); command.focus(); return; }
      if (action.value === "broadcast_message" && !message.value.trim()) { toast("Broadcast message is required", "err"); message.focus(); return; }
      let actionPayload = null;
      if (action.value === "send_console_command") actionPayload = { command: command.value.trim() };
      if (action.value === "broadcast_message") actionPayload = { message: message.value.trim() };
      if (action.value === "create_backup") actionPayload = { backup_type: backupType.value };
      const body = {
        name: name.value.trim(), description: description.value.trim(), enabled: enabled.checked,
        schedule_type: type.value, schedule_expression: expression, timezone: timezone.value,
        action: action.value, action_payload: actionPayload,
        offline_policy: offline.value, missed_run_policy: missed.value, conflict_policy: conflict.value,
      };
      try {
        const schedulesPath = `/servers/${server.id}/schedules`;
        if (editing) await api(`${schedulesPath}/${s.id}`, { method: "PATCH", json: body });
        else await api(schedulesPath, { method: "POST", json: body });
        close(); renderPage();
      } catch (error) { toast(error.message, "err"); }
    }]]);
}


async function pagePerformance(main) {
  const snapshot = await api("/metrics/host?history=1");
  if (!main.isConnected || S.page !== "performance") return;
  S.perf = [];
  S.perfStorage = null;
  S.perfInternet = null;
  S.perfInternetHistory = [];
  (snapshot.history || []).forEach(appendPerformanceSample);
  const intervalSelect = el("select", {
    id: "performance-interval",
    onchange: (event) => setPerformanceInterval(Number(event.target.value)),
  },
  ...PERFORMANCE_INTERVAL_OPTIONS.map((seconds) =>
    el("option", { value: String(seconds) },
      `Every ${formatInterval(seconds)}${seconds === 2 ? " (Default)" : ""}`)));
  intervalSelect.value = String(S.perfIntervalSeconds);

  main.innerHTML = "";
  main.append(
    pageHeader("Performance", "Host and server resource usage, last hour.", [
      el("div", { class: "performance-interval-control" },
        el("label", { for: "performance-interval" }, "Update interval"),
        el("span", { class: "performance-interval-row" },
          intervalSelect,
          el("button", {
            class: "btn ghost icon-button performance-interval-refresh",
            id: "performance-interval-refresh",
            type: "button",
            title: "Refresh",
            "aria-label": "Refresh",
            onclick: refreshPerformanceMetrics,
          }, solarIcon("storage-refresh")))),
    ], overviewBackButton()),


    el("section", { class: "performance-domain", id: "performance-servers-section", hidden: true, "aria-labelledby": "performance-servers-title" },
      el("div", { class: "performance-section-heading" },
        performanceSectionTitle("performance-servers-title", "Running servers", "Memory bars show each process’s share of host RAM. 100% CPU is one core.", "server-square-linear")),
      el("div", { id: "performance-server-list", class: "performance-server-list" })),

    el("section", { class: "performance-domain performance-cpu-domain", "aria-labelledby": "performance-cpu-title" },
      el("div", { class: "performance-section-heading" },
        performanceSectionTitle("performance-cpu-title", "CPU",
          "Machine load, temperatures, and usage by logical CPU.", "cpu-bold")),
      el("div", { class: "performance-domain-readouts" },
        performanceReadout("Machine usage", "performance-host-cpu", "Average across all logical CPUs"),
        performanceReadout("Average temperature", "performance-cpu-temp", "Best available CPU sensors"),
        performanceReadout("Load average", "performance-load", "1 minute")),
      el("div", { class: "grid cols-2 performance-domain-charts" },
        performanceChartPanel("Machine CPU usage", "Average utilization across all logical CPUs", "performance-chart-host-cpu"),
        performanceChartPanel("CPU temperature", "Avg of CPU sensors", "performance-chart-cpu-temp")),
      el("div", { class: "performance-core-heading" },
        el("h3", {}, "Logical CPUs"),
        el("span", { class: "metric-note" }, "Temperature is shown only when the host exposes a matching per-core sensor.")),
      el("div", { class: "performance-core-grid", id: "performance-core-grid" })),

    el("section", { class: "performance-domain flow-section", "aria-labelledby": "performance-memory-title" },
      el("div", { class: "performance-section-heading" },
        performanceSectionTitle("performance-memory-title", "Memory", "Physical memory used by the host.", "server-2-linear")),
      el("div", { class: "card performance-memory-card" },
        performanceMeter("Machine memory", "host-memory"),
        performanceChartPanel("Memory history", "Physical memory used by the host over the last hour", "performance-chart-host-memory"))),

    el("section", { class: "performance-domain flow-section", "aria-labelledby": "performance-storage-title" },
      el("div", { class: "performance-section-heading has-action" },
        performanceSectionTitle("performance-storage-title", "Storage",
          "Machine filesystem capacity and storage managed by Bonghos.", "database-linear"),
        el("button", {
          class: "btn ghost icon-button performance-storage-refresh",
          id: "performance-storage-refresh",
          type: "button",
          title: "Refresh",
          "aria-label": "Refresh",
          onclick: refreshPerformanceStorage,
        }, solarIcon("storage-refresh"))),
      el("div", { class: "performance-storage-visual", id: "performance-storage-visual" })),

    el("section", { class: "performance-domain flow-section", "aria-labelledby": "performance-internet-title" },
      el("div", { class: "performance-section-heading has-action" },
        performanceSectionTitle("performance-internet-title", "Internet",
          "Connectivity checks run about every 15 seconds while this page is open. Speed tests are manual.", "global-linear"),
        el("button", {
          class: "btn ghost icon-button performance-storage-refresh",
          id: "performance-internet-refresh",
          type: "button",
          title: "Refresh connectivity",
          "aria-label": "Refresh connectivity",
          onclick: () => refreshInternetConnectivity(true),
        }, solarIcon("storage-refresh"))),
      el("div", { class: "performance-domain-readouts performance-internet-readouts" },
        performanceReadout("Connectivity", "performance-internet-status", "Checking from the Bonghos host"),
        performanceReadout("Connection", "performance-internet-latency", "Average TCP connection time"),
        performanceReadout("DNS", "performance-internet-dns", "System resolver lookup time"),
        performanceReadout("HTTPS", "performance-internet-https", "Average diagnostic round trip"),
        performanceReadout("Reliability", "performance-internet-reliability", "Successful checks from the latest 10")),
      el("div", { class: "performance-internet-targets metric-note", id: "performance-internet-targets" }, "Checking Internet connectivity…"),
      el("div", { class: "grid cols-2 performance-domain-charts performance-internet-details" },
        performanceChartPanel("Connection latency", "Shared checks at the selected update interval", "performance-chart-internet-latency"),
        internetSpeedTestPanel())));

  syncPageSubscription("performance");
  applyHostPerformance(snapshot);
  renderStorageVisual();
  renderInternetVisual();
  activatePendingPerformanceTarget();
  refreshPerformanceStorage();
  startPerformanceStoragePolling();
  startPerformanceInternetPolling();
}

function formatInterval(seconds) {
  return seconds === 1 ? "1 second" : `${seconds} seconds`;
}

function setPerformanceInterval(seconds) {
  S.perfIntervalSeconds = PERFORMANCE_INTERVAL_OPTIONS.includes(seconds) ? seconds : 2;
  localStorage.setItem(PERFORMANCE_INTERVAL_KEY, String(S.perfIntervalSeconds));
  wsSend(performanceSubscription());
  syncDemoPerformanceStream();
  if (S.page === "performance") startPerformanceInternetPolling();
}

async function refreshPerformanceMetrics() {
  if (S.page !== "performance") return;
  const button = $("#performance-interval-refresh");
  if (button?.disabled) return;
  if (button) {
    button.disabled = true;
    button.classList.add("is-loading");
    button.setAttribute("aria-label", "Refreshing performance");
  }
  try {
    const snapshot = await api("/metrics/host");
    if (S.page === "performance" && button?.isConnected) applyHostPerformance(snapshot);
  } catch (error) {
    toast("Performance refresh failed: " + error.message, "err");
  } finally {
    const currentButton = $("#performance-interval-refresh");
    if (currentButton) {
      currentButton.disabled = false;
      currentButton.classList.remove("is-loading");
      currentButton.setAttribute("aria-label", "Refresh");
      currentButton.setAttribute("title", "Refresh");
    }
  }
}

function sampleTimestamp(sample) {
  const timestamp = Date.parse(sample?.collected_at || sample?.at || "");
  return Number.isFinite(timestamp) ? timestamp : 0;
}

function appendPerformanceSample(sample) {
  if (!sample || !sampleTimestamp(sample)) return;
  const timestamp = sampleTimestamp(sample);
  const existing = S.perf.findIndex((entry) => sampleTimestamp(entry) === timestamp);
  if (existing >= 0) S.perf[existing] = { ...S.perf[existing], ...sample };
  else S.perf.push(sample);
  const cutoff = Date.now() - 60 * 60 * 1000;
  S.perf = S.perf
    .filter((entry) => sampleTimestamp(entry) >= cutoff)
    .sort((a, b) => sampleTimestamp(a) - sampleTimestamp(b))
    .slice(-5000);
}

function latestPerformanceSample() {
  return S.perf.length ? S.perf[S.perf.length - 1] : null;
}

function performanceReadout(label, id, note) {
  return el("div", { class: "performance-readout", id: `${id}-card` },
    el("div", { class: "metric-label" }, label),
    el("div", { class: "performance-readout-value mono", id }, "-"),
    el("div", { class: "metric-note", id: `${id}-note` }, note));
}

function performanceSectionTitle(id, label, description, icon) {
  return el("div", { class: "performance-section-title" },
    el("h2", { id }, solarIcon(icon, "performance-section-icon"), el("span", {}, label)),
    el("p", { class: "muted" }, description));
}

function performanceMeter(label, id) {
  return el("div", { class: "performance-meter", id: `${id}-card` },
    el("div", { class: "performance-meter-head" },
      el("span", { class: "metric-label" }, label),
      el("strong", { class: "mono", id: `${id}-percent` }, "-")),
    el("div", { class: "performance-meter-track", role: "meter", "aria-valuemin": "0", "aria-valuemax": "100", id: `${id}-meter` },
      el("span", { class: "performance-meter-fill", id: `${id}-fill` })),
    el("div", { class: "performance-meter-detail", id: `${id}-detail` }, "Waiting for a sample"));
}

function performanceChartPanel(title, description, id) {
  return el("div", { class: "card performance-chart-panel" },
    el("div", { class: "performance-chart-heading" },
      el("div", {}, el("h3", {}, title), el("p", { class: "metric-note" }, description))),
    el("div", { class: "performance-chart-host", id }));
}

function setNodeText(id, value) {
  const node = $("#" + id);
  if (node) node.textContent = asText(value);
}

function activatePendingPerformanceTarget() {
  if (S.page !== "performance" || !S.performanceTarget) return false;
  const target = document.getElementById(S.performanceTarget);
  if (!target) return false;
  S.performanceTarget = "";
  activateNavigationTarget(target, "performance");
  return true;
}

function activateNavigationTarget(target, page) {
  if (navigationJumpStartTimer) clearTimeout(navigationJumpStartTimer);
  if (navigationJumpTimer) clearTimeout(navigationJumpTimer);
  document.querySelectorAll(".navigation-jump-highlight").forEach((node) =>
    node.classList.remove("navigation-jump-highlight"));
  const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  requestAnimationFrame(() => {
    target.scrollIntoView({ behavior: reduceMotion ? "auto" : "smooth", block: "center", inline: "nearest" });
    navigationJumpStartTimer = setTimeout(() => {
      if (!target.isConnected || S.page !== page) return;
      target.classList.add("navigation-jump-highlight");
      navigationJumpTimer = setTimeout(() => {
        target.classList.remove("navigation-jump-highlight");
        navigationJumpTimer = null;
      }, 2000);
      navigationJumpStartTimer = null;
    }, reduceMotion ? 0 : 350);
  });
}

function updatePerformanceMeter(id, used, total, detail) {
  const valid = Number.isFinite(used) && Number.isFinite(total) && total > 0;
  const percent = valid ? Math.max(0, Math.min(100, used / total * 100)) : 0;
  const meter = $("#" + id + "-meter");
  const fill = $("#" + id + "-fill");
  if (meter) meter.setAttribute("aria-valuenow", valid ? percent.toFixed(1) : "0");
  if (fill) {
    fill.style.width = `${percent}%`;
    fill.dataset.pressure = percent >= 90 ? "danger" : percent >= 80 ? "warning" : "normal";
  }
  setNodeText(id + "-percent", valid ? percent.toFixed(1) + "%" : "-");
  setNodeText(id + "-detail", valid ? detail : "Not available");
}

function formatCPUTemperature(value, fallback = "-") {
  const temperature = value == null ? NaN : Number(value);
  return Number.isFinite(temperature) ? temperature.toFixed(1) + " °C" : fallback;
}

function overviewProcessDetail(sample) {
  const min = sample.jvm_xms_bytes > 0 ? fmtBytes(sample.jvm_xms_bytes) : "";
  const max = sample.jvm_xmx_bytes > 0 ? fmtBytes(sample.jvm_xmx_bytes) : "";
  if (min && max) {
    // "2.0 GiB" + "6.0 GiB" -> "heap 2.0–6.0 GiB"
    const unit = max.split(" ").pop();
    const shortMin = min.endsWith(" " + unit) ? min.slice(0, -unit.length - 1) : min;
    return `Resident · heap ${shortMin}–${max}`;
  }
  if (max) return `Resident · heap ≤ ${max}`;
  if (min) return `Resident · heap ≥ ${min}`;
  return "Resident";
}

function updateLiveStats(sample) {
  if (S.page === "overview" && sample) {
    const hostCPU = Number(sample.host_cpu_percent);
    const rss = Number(sample.rss_bytes);
    const hostTotal = Number(sample.host_mem_total);
    const hostAvail = Number(sample.host_mem_avail);
    const diskTotal = Number(sample.disk_total);
    const diskFree = Number(sample.disk_free);
    setNodeText("overview-live-cpu", Number.isFinite(hostCPU) ? hostCPU.toFixed(1) + "%" : "-");
    setNodeText("overview-live-rss", Number.isFinite(rss) ? fmtBytes(rss) : "-");
    setNodeText("overview-live-process-detail", overviewProcessDetail(sample));
    setNodeText("overview-live-host-memory", hostTotal > 0 && Number.isFinite(hostAvail) ? fmtBytes(hostTotal - hostAvail) : "-");
    setNodeText("overview-live-disk-free", diskTotal > 0 && Number.isFinite(diskFree) ? fmtBytes(diskFree) : "-");
    setNodeText("overview-live-cpu-temp", formatCPUTemperature(sample.cpu_temp_celsius));
    updateOverviewTrendCharts();
  }
}

function updatePerformanceView(sample = latestPerformanceSample()) {
  if (S.page !== "performance" || !sample) {
    return;
  }
  const hostCPU = sample.host_cpu_percent;
  const hostTotal = Number(sample.host_mem_total);
  const hostAvail = Number(sample.host_mem_avail);
  const hostUsed = hostTotal - hostAvail;

  setNodeText("performance-host-cpu", Number.isFinite(hostCPU) ? hostCPU.toFixed(1) + "%" : "-");
  setNodeText("performance-cpu-temp", formatCPUTemperature(sample.cpu_temp_celsius, "Unavailable"));
  setNodeText("performance-load", Number.isFinite(sample.load1) ? sample.load1.toFixed(2) : "-");
  updatePerformanceMeter("host-memory", hostUsed, hostTotal,
    hostTotal > 0 ? `${fmtBytes(hostUsed)} / ${fmtBytes(hostTotal)} · ${fmtBytes(hostAvail)} available` : "Unavailable");

  renderCPUCoreGrid(sample);
  renderPerformanceCharts();
}

function applyHostPerformance(snapshot) {
  const list = $("#performance-server-list");
  if (!list || !snapshot?.host) return;
  const timestamp = sampleTimestamp(snapshot.host);
  if (timestamp < Number(list.dataset.sampleAt || 0)) return;
  list.dataset.sampleAt = timestamp;
  appendPerformanceSample(snapshot.host);
  updatePerformanceView(snapshot.host);
  const servers = snapshot.servers || [];
  const section = $("#performance-servers-section");
  if (section) section.hidden = servers.length === 0;
  const identity = JSON.stringify(servers.map((server) => [server.id, server.display_name, server.icon_revision, server.server_type]));
  if (list.dataset.identity !== identity) {
    list.dataset.identity = identity;
    list.replaceChildren(...(servers.length ? servers.map((server) => {
      const cpuId = `performance-server-cpu-${server.id}`;
      const name = el("button", {
        class: "performance-server-name", type: "button", "aria-label": server.display_name,
        "aria-describedby": cpuId, title: server.display_name,
        onclick: () => openServerOverview(S.servers.find((entry) => entry.id === server.id) || server),
      }, serverCardIcon(server), el("span", { class: "performance-server-copy" },
        el("strong", {}, server.display_name),
        el("span", { id: cpuId, class: "performance-server-cpu mono" })));
      return el("div", { class: "card performance-server-row" }, name,
        el("div", { class: "operation-progress-row performance-server-memory" },
          el("div", { class: "progress", role: "meter", "aria-label": `${server.display_name} memory`, "aria-valuemin": 0, "aria-valuemax": 100 }, el("div")),
          el("span", { class: "performance-server-memory-label mono" })));
    }) : []));
  }
  servers.forEach((server, index) => {
    const row = list.children[index];
    const memory = row.querySelector(".progress");
    const hostTotal = snapshot.host.host_mem_total;
    const measured = Number.isFinite(server.rss_bytes) && hostTotal > 0;
    const percent = measured ? 100 * server.rss_bytes / hostTotal : 0;
    const fill = Math.min(100, percent);
    const label = measured ? `${fmtBytes(server.rss_bytes)} · ${percent.toFixed(1)}% of host RAM`
      : `${capitalizeFirst(server.state || "Running")} · Memory unavailable`;
    memory.firstElementChild.style.width = fill + "%";
    memory.setAttribute("aria-valuenow", fill.toFixed(1));
    memory.setAttribute("aria-valuetext", label);
    row.querySelector(".performance-server-memory-label").textContent = label;
    row.querySelector(".performance-server-cpu").textContent = Number.isFinite(server.cpu_percent)
      ? `CPU ${server.cpu_percent.toFixed(1)}%` : "CPU -";
  });
}

function renderPerformanceCharts() {
  const samples = S.perf;
  const charts = [
    ["#performance-chart-host-cpu", samples, {
      label: "Whole-machine CPU usage over the last hour", min: 0, fixedMax: 100, axisFormat: (v) => v.toFixed(0) + "%",
      series: [{ label: "Machine", tone: "accent", area: true, value: (s) => Number(s.host_cpu_percent), format: (v) => v.toFixed(1) + "%" }],
    }],
    ["#performance-chart-cpu-temp", samples.filter((s) => s.cpu_temp_celsius != null), {
      label: "Average CPU sensor temperature over the last hour", axisFormat: (v) => v.toFixed(0) + " °C",
      series: [{ label: "Average", tone: "warning", area: true, value: (s) => Number(s.cpu_temp_celsius), format: (v) => v.toFixed(1) + " °C" }],
    }],
    ["#performance-chart-host-memory", samples, {
      label: "Machine physical memory usage over the last hour", min: 0, axisFormat: fmtBytes,
      series: [{ label: "Machine used", tone: "accent", area: true, value: (s) => Number(s.host_mem_total) - Number(s.host_mem_avail), format: fmtBytes }],
    }],
  ];
  charts.forEach(([selector, chartData, options]) => {
    const host = $(selector);
    if (host) host.replaceChildren(timeSeriesChart(chartData, options));
  });
}

function renderCPUCoreGrid(sample) {
  const host = $("#performance-core-grid");
  if (!host) return;
  const cores = Array.isArray(sample?.cpu_cores) ? sample.cpu_cores : [];
  if (!cores.length) {
    host.replaceChildren(el("div", { class: "performance-chart-empty" }, "Per-core CPU data is not available yet."));
    return;
  }
  host.replaceChildren(...cores.map((core) => {
    const usage = Math.max(0, Math.min(100, Number(core.usage_percent) || 0));
    const temperature = core.temp_celsius == null ? null : Number(core.temp_celsius);
    const pressure = usage >= 90 ? "danger" : usage >= 75 ? "warning" : "normal";
    return el("div", { class: "performance-core" },
      el("div", { class: "performance-core-head" },
        el("strong", { class: "mono" }, `C${core.index}`),
        el("span", { class: "mono" }, usage.toFixed(1) + "%")),
      el("div", { class: "performance-core-track", role: "meter", "aria-label": `CPU C${core.index} usage`, "aria-valuemin": "0", "aria-valuemax": "100", "aria-valuenow": usage.toFixed(1) },
        el("span", { class: "performance-core-fill", style: `width:${usage}%`, "data-pressure": pressure })),
      el("div", { class: "performance-core-temp mono" }, Number.isFinite(temperature) ? temperature.toFixed(1) + " °C" : "temp -"));
  }));
}

function startPerformanceStoragePolling() {
  stopPerformanceStoragePolling();
  if (S.page !== "performance" || document.hidden) return;
  performanceStorageTimer = setInterval(
    refreshPerformanceStorage,
    PERFORMANCE_STORAGE_INTERVAL_SECONDS * 1000,
  );
}

function stopPerformanceStoragePolling() {
  if (performanceStorageTimer) clearInterval(performanceStorageTimer);
  performanceStorageTimer = null;
}

async function refreshPerformanceStorage() {
  if (S.page !== "performance") return;
  const request = ++performanceStorageRequest;
  const button = $("#performance-storage-refresh");
  if (button) {
    button.disabled = true;
    button.classList.add("is-loading");
    button.setAttribute("aria-label", "Refreshing storage stats");
    button.setAttribute("title", "Refresh");
  }
  if (!S.perfStorage) renderStorageVisual();
  try {
    const snapshot = await api("/metrics/storage");
    if (request !== performanceStorageRequest || S.page !== "performance") return;
    S.perfStorage = snapshot;
    renderStorageVisual();
  } catch (error) {
    if (request !== performanceStorageRequest || S.page !== "performance") return;
    if (!S.perfStorage) {
      const host = $("#performance-storage-visual");
      host?.replaceChildren(el("div", { class: "card performance-chart-empty" }, "Storage stats could not be loaded."));
    }
    toast("Storage refresh failed: " + error.message, "err");
  } finally {
    if (request !== performanceStorageRequest || S.page !== "performance") return;
    const currentButton = $("#performance-storage-refresh");
    if (currentButton) {
      currentButton.disabled = false;
      currentButton.classList.remove("is-loading");
      currentButton.setAttribute("aria-label", "Refresh");
      currentButton.setAttribute("title", "Refresh");
    }
  }
}

function renderStorageVisual(sample = S.perfStorage) {
  const host = $("#performance-storage-visual");
  if (!host) return;
  if (!sample) {
    host.replaceChildren(el("div", { class: "card performance-chart-empty performance-storage-loading" }, "Reading filesystem storage…"));
    return;
  }
  const diskTotal = Math.max(0, Number(sample.disk_total) || 0);
  const diskFree = Math.max(0, Math.min(diskTotal, Number(sample.disk_free) || 0));
  const bonghosTotal = Math.max(0, Number(sample.bonghos_dir_bytes) || 0);
  const diskUsed = Math.max(0, diskTotal - diskFree);
  const bonghosOnDisk = Math.min(diskUsed, bonghosTotal);
  const otherUsed = Math.max(0, diskUsed - bonghosOnDisk);
  let remaining = bonghosTotal;
  const servers = Math.min(remaining, Math.max(0, Number(sample.server_dir_bytes) || 0));
  remaining -= servers;
  const backups = Math.min(remaining, Math.max(0, Number(sample.backup_dir_bytes) || 0));
  remaining -= backups;
  const system = Math.min(remaining, Math.max(0, Number(sample.system_dir_bytes) || 0));
  remaining -= system;
  const timestamp = sample.collected_at || sample.at;
  host.replaceChildren(el("div", { class: "grid cols-2 performance-storage-distributions" },
    storageDonutChart({
      id: "performance-machine-storage-card",
      title: "Machine filesystem",
      description: "Filesystem containing Bonghos",
      total: diskTotal,
      centerTotal: diskUsed,
      centerLabel: "used",
      centerToggle: true,
      timestamp,
      emptyMessage: "Filesystem capacity is not available.",
      segments: [
        { label: "Other used", value: otherUsed, tone: "warning" },
        { label: "Bonghos", value: bonghosOnDisk, tone: "accent" },
        { label: "Available", value: diskFree, tone: "empty" },
      ],
    }),
    storageDonutChart({
      title: "Bonghos",
      description: "Files under the Bonghos home; linked folders are excluded",
      total: bonghosTotal,
      centerTotal: bonghosTotal,
      centerLabel: "used",
      timestamp,
      emptyMessage: "Bonghos storage size is not available.",
      segments: [
        { label: "Servers", value: servers, tone: "accent" },
        { label: "Backups", value: backups, tone: "info" },
        { label: "System", value: system, tone: "success" },
        { label: "Other", value: remaining, tone: "warning" },
      ],
    })));
  activatePendingPerformanceTarget();
}

function internetSpeedTestPanel() {
  const allowed = can("server.performance.test");
  return el("div", { class: "card performance-chart-panel performance-speed-test-panel" },
    el("div", { class: "performance-chart-heading performance-speed-test-heading" },
      el("div", {},
        el("h3", {}, "Manual speed test"),
        el("p", { class: "metric-note" }, "Estimated WAN throughput between this host and Cloudflare.")),
      el("button", {
        class: "btn primary performance-speed-test-button",
        id: "performance-speed-test-button",
        type: "button",
        disabled: allowed ? null : "",
        title: allowed ? "Run speed test" : "Your role cannot run Internet speed tests",
        onclick: confirmInternetSpeedTest,
      }, solarIcon("play-linear"), "Test")),
    el("div", { class: "performance-speed-results" },
      performanceReadout("Download", "performance-speed-download", "Not tested"),
      performanceReadout("Upload", "performance-speed-upload", "Not tested")),
    el("div", { class: "performance-speed-test-detail metric-note", id: "performance-speed-test-detail" },
      allowed
        ? "Manual only · transfers about 14 MB · results are approximate"
        : "Requires the Test internet speed permission."));
}

function confirmInternetSpeedTest() {
  confirmModal(
    "Test Internet speed",
    "This test transfers about 14 MB through Cloudflare and may temporarily slow running servers.",
    "Run test",
    runInternetSpeedTest,
    false,
  );
}

async function runInternetSpeedTest() {
  if (S.page !== "performance" || !can("server.performance.test")) return;
  stopPerformanceInternetPolling();
  cancelPerformanceSpeedTest();
  const controller = new AbortController();
  performanceSpeedAbort = controller;
  const button = $("#performance-speed-test-button");
  const detail = $("#performance-speed-test-detail");
  if (button) {
    button.disabled = true;
    button.classList.add("is-loading");
    button.replaceChildren(solarIcon("storage-refresh"), "Testing…");
  }
  if (detail) detail.textContent = "Testing download and upload throughput from the Bonghos host…";
  setNodeText("performance-speed-download", "Testing…");
  setNodeText("performance-speed-upload", "Waiting…");
  try {
    S.perfSpeedTest = await api("/metrics/internet/speed-test", {
      method: "POST", json: { confirm: true }, signal: controller.signal,
    });
    if (S.page !== "performance") return;
    renderInternetSpeedResult();
    toast("Internet speed test completed", "ok");
  } catch (error) {
    if (S.page !== "performance") return;
    setNodeText("performance-speed-download", "Failed");
    setNodeText("performance-speed-upload", "Failed");
    if (detail) detail.textContent = error.message;
    toast("Internet speed test failed: " + error.message, "err");
  } finally {
    if (performanceSpeedAbort === controller) performanceSpeedAbort = null;
    if (S.page !== "performance") return;
    const currentButton = $("#performance-speed-test-button");
    if (currentButton) {
      currentButton.disabled = !can("server.performance.test");
      currentButton.classList.remove("is-loading");
      currentButton.replaceChildren(solarIcon("play-linear"), "Test again");
    }
    startPerformanceInternetPolling();
  }
}

function cancelPerformanceSpeedTest() {
  if (!performanceSpeedAbort) return;
  performanceSpeedAbort.abort();
  performanceSpeedAbort = null;
}

function renderInternetSpeedResult(result = S.perfSpeedTest) {
  if (!result) return;
  setNodeText("performance-speed-download", formatMbps(result.download_mbps));
  setNodeText("performance-speed-upload", formatMbps(result.upload_mbps));
  setNodeText("performance-speed-download-note", `${fmtBytes(result.download_bytes)} transferred`);
  setNodeText("performance-speed-upload-note", `${fmtBytes(result.upload_bytes)} transferred`);
  const detail = $("#performance-speed-test-detail");
  if (detail) {
    detail.textContent = `${result.provider || "Remote edge"} · ${Number(result.latency_ms || 0).toFixed(1)} ms latency · ${formatDurationMilliseconds(result.duration_ms)} · ${fmtTime(result.tested_at)}`;
  }
}

function formatMbps(value) {
  const speed = Number(value);
  if (!Number.isFinite(speed) || speed < 0) return "-";
  const digits = speed >= 100 ? 0 : speed >= 10 ? 1 : 2;
  return `${speed.toFixed(digits)} Mbps`;
}

function formatDurationMilliseconds(value) {
  const milliseconds = Math.max(0, Number(value) || 0);
  return milliseconds >= 1000 ? `${(milliseconds / 1000).toFixed(1)} s` : `${Math.round(milliseconds)} ms`;
}

function startPerformanceInternetPolling() {
  stopPerformanceInternetPolling();
  if (S.page !== "performance" || document.hidden) return;
  refreshInternetConnectivity();
  performanceInternetTimer = setInterval(
    refreshInternetConnectivity,
    S.perfIntervalSeconds * 1000,
  );
}

function stopPerformanceInternetPolling() {
  if (performanceInternetTimer) clearInterval(performanceInternetTimer);
  performanceInternetTimer = null;
  if (performanceInternetAbort) performanceInternetAbort.abort();
  performanceInternetAbort = null;
  performanceInternetRequest++;
}

async function refreshInternetConnectivity(manual = false) {
  if (S.page !== "performance") return;
  if (!manual && performanceInternetAbort) return;
  if (manual) stopPerformanceInternetPolling();
  const controller = manual ? null : new AbortController();
  if (controller) performanceInternetAbort = controller;
  const request = ++performanceInternetRequest;
  const button = $("#performance-internet-refresh");
  if (manual && button) {
    button.disabled = true;
    button.classList.add("is-loading");
  }
  try {
    const endpoint = manual
      ? "/metrics/internet/refresh"
      : `/metrics/internet?interval_seconds=${S.perfIntervalSeconds}`;
    const snapshot = await api(endpoint, manual ? { method: "POST" } : { signal: controller.signal });
    if (request !== performanceInternetRequest || S.page !== "performance") return;
    S.perfInternet = snapshot;
    const previous = S.perfInternetHistory[S.perfInternetHistory.length - 1];
    if (!previous || previous.collected_at !== snapshot.collected_at) {
      S.perfInternetHistory.push(snapshot);
      S.perfInternetHistory = S.perfInternetHistory.slice(-120);
    }
    renderInternetVisual();
  } catch (error) {
    if (request !== performanceInternetRequest || S.page !== "performance") return;
    if (manual) toast("Connectivity refresh failed: " + error.message, "err");
    const targets = $("#performance-internet-targets");
    if (targets && !S.perfInternet) targets.textContent = "Connectivity could not be checked.";
  } finally {
    if (controller && performanceInternetAbort === controller) performanceInternetAbort = null;
    if (request !== performanceInternetRequest || S.page !== "performance") return;
    const currentButton = $("#performance-internet-refresh");
    if (currentButton) {
      currentButton.disabled = false;
      currentButton.classList.remove("is-loading");
    }
    if (manual) startPerformanceInternetPolling();
  }
}

function renderInternetVisual(snapshot = S.perfInternet) {
  const chart = $("#performance-chart-internet-latency");
  if (!snapshot) {
    if (chart) chart.replaceChildren(el("div", { class: "performance-chart-empty" }, "Waiting for a connectivity check."));
    renderInternetSpeedResult();
    return;
  }
  const status = String(snapshot.status || "checking").toLowerCase();
  const connectionSuccessful = Number(snapshot.connection_successful_targets || 0);
  const connectionTotal = Number(snapshot.connection_total_targets || 0);
  const failureCount = Number(snapshot.consecutive_failures || 0);
  setNodeText("performance-internet-status", capitalizeFirst(status));
  setNodeText("performance-internet-status-note", status === "checking"
    ? "Waiting for the first TCP check"
    : connectionSuccessful === 0 && failureCount > 0 && status !== "offline"
      ? `Retrying · ${failureCount}/3 failed checks`
      : `${connectionSuccessful}/${connectionTotal} TCP targets reachable`);
  setNodeText("performance-internet-latency", connectionSuccessful ? `${Number(snapshot.connection_latency_ms || 0).toFixed(1)} ms` : "-");
  setNodeText("performance-internet-latency-note", "TCP connection time from the Bonghos host");

  const diagnosticsReady = Boolean(snapshot.diagnostics_collected_at);
  setNodeText("performance-internet-dns", diagnosticsReady
    ? snapshot.dns_ok ? `${Number(snapshot.dns_ms || 0).toFixed(1)} ms` : "Failed"
    : "Checking");
  setNodeText("performance-internet-dns-note", !diagnosticsReady
    ? "Waiting for DNS and HTTPS diagnostics"
    : snapshot.dns_ok ? "System resolver is responding" : "Check the host DNS configuration");
  const httpsSuccessful = Number(snapshot.successful_targets || 0);
  const httpsTotal = Number(snapshot.total_targets || 0);
  setNodeText("performance-internet-https", diagnosticsReady
    ? httpsSuccessful ? `${Number(snapshot.latency_ms || 0).toFixed(1)} ms` : "Failed"
    : "Checking");
  setNodeText("performance-internet-https-note", diagnosticsReady
    ? `${httpsSuccessful}/${httpsTotal} diagnostic targets reachable`
    : "Checking connectivity");

  const reliabilitySuccessful = Number(snapshot.reliability_successful || 0);
  const reliabilityTotal = Number(snapshot.reliability_total || 0);
  setNodeText("performance-internet-reliability", reliabilityTotal ? `${reliabilitySuccessful}/${reliabilityTotal}` : "-");
  setNodeText("performance-internet-reliability-note", reliabilityTotal
    ? `${Math.round(reliabilitySuccessful / reliabilityTotal * 100)}% reachable`
    : "Waiting for checks");

  const statusValue = $("#performance-internet-status");
  if (statusValue) statusValue.dataset.status = status;
  const targetDetail = $("#performance-internet-targets");
  if (targetDetail) {
    const connectionTargets = (snapshot.connection_targets || []).map((target) => target.reachable
      ? `${target.name} ${Number(target.latency_ms || 0).toFixed(1)} ms`
      : `${target.name} ${internetErrorLabel(target.error)}`);
    const httpsTargets = (snapshot.targets || []).map((target) => target.reachable
      ? `${target.name} ${Number(target.latency_ms || 0).toFixed(1)} ms`
      : `${target.name} ${internetErrorLabel(target.error)}`);
    const connectionText = connectionTargets.length ? `TCP: ${connectionTargets.join(" · ")}` : "TCP: checking";
    const diagnosticsText = diagnosticsReady
      ? `HTTPS: ${httpsTargets.join(" · ")} · Diagnostics ${fmtTime(snapshot.diagnostics_collected_at)}`
      : "HTTPS: checking";
    targetDetail.textContent = `${connectionText} · ${diagnosticsText}`;
  }
  if (chart) {
    const latencyHistory = S.perfInternetHistory.filter((entry) =>
      entry.connection_successful_targets > 0 && Number.isFinite(Number(entry.connection_latency_ms)));
    chart.replaceChildren(timeSeriesChart(latencyHistory, {
      label: "Connection latency history",
      min: 0,
      floorMax: 50,
      axisFormat: (value) => `${Math.round(value)} ms`,
      series: [{
        label: "Latency", tone: status === "offline" ? "warning" : "accent", area: true,
        value: (entry) => Number(entry.connection_latency_ms), format: (value) => `${value.toFixed(1)} ms`,
      }],
    }));
  }
  renderInternetSpeedResult();
}

function internetErrorLabel(code) {
  switch (code) {
    case "timeout": return "timed out";
    case "dns_failed": return "DNS failed";
    case "connection_failed": return "unreachable";
    default: return String(code || "failed").replace(/^http_/, "HTTP ");
  }
}

function storageDonutChart({ id = "", title, description, total, centerTotal = total, centerLabel = "total", centerToggle = false, segments, timestamp, emptyMessage }) {
  const attrs = { class: "card performance-storage-panel" };
  if (id) attrs.id = id;
  const heading = el("div", { class: "performance-chart-heading" },
    el("div", {}, el("h3", {}, title), el("p", { class: "metric-note" }, description)));
  if (total <= 0) return el("div", attrs, heading,
    el("div", { class: "performance-chart-empty" }, emptyMessage));

  const svg = svgElement("svg", { class: "performance-donut", viewBox: "0 0 240 240", role: "img", "aria-label": `${title} distribution` });
  const centerValue = el("strong", { class: "mono" });
  const centerCaption = el("span", {}, centerLabel);
  let centerControl = null;
  const detail = el("div", { class: "performance-donut-detail mono" }, `${fmtBytes(total)} total · ${fmtTime(timestamp)}`);
  let offset = 0;
  const entries = [];
  let activeEntry = null;
  const showSummary = () => {
    activeEntry = null;
    entries.forEach((entry) => {
      if (entry.circle) svg.append(entry.circle);
      entry.circle?.classList.remove("is-active");
      entry.row.classList.remove("is-active");
    });
    const showPercentage = centerToggle && performanceStorageShowPercentage;
    centerValue.textContent = showPercentage ? `${(centerTotal / total * 100).toFixed(1)}%` : fmtBytes(centerTotal);
    centerCaption.textContent = centerLabel;
    if (centerControl) {
      const action = showPercentage ? "Show used space" : "Show percentage used";
      centerControl.setAttribute("aria-label", action);
      centerControl.setAttribute("title", action);
      centerControl.setAttribute("aria-pressed", String(showPercentage));
    }
    detail.textContent = `${fmtBytes(total)} total · ${fmtTime(timestamp)}`;
  };
  const showEntry = (entry) => {
    if (activeEntry === entry) return;
    activeEntry = entry;
    // SVG uses paint order for stacking. Re-append the active slice so its
    // scale and shadow render above every neighboring segment.
    if (entry.circle) svg.append(entry.circle);
    entries.forEach((candidate) => {
      const active = candidate === entry;
      candidate.circle?.classList.toggle("is-active", active);
      candidate.row.classList.toggle("is-active", active);
    });
    centerValue.textContent = fmtBytes(entry.segment.value);
    centerCaption.textContent = entry.segment.label;
    detail.textContent = `${entry.segment.label}: ${fmtBytes(entry.segment.value)} (${(entry.segment.value / total * 100).toFixed(1)}%) · ${fmtTime(timestamp)}`;
  };
  segments.forEach((segment) => {
    const percent = segment.value / total * 100;
    let circle = null;
    if (percent > 0) {
      circle = svgElement("circle", {
        cx: "120", cy: "120", r: "78", pathLength: "100", fill: "none", "stroke-width": "42",
        "stroke-dasharray": `${percent} ${100 - percent}`, "stroke-dashoffset": String(-offset),
        class: `performance-donut-segment tone-${segment.tone}`, tabindex: "0",
        "aria-label": `${segment.label}: ${fmtBytes(segment.value)}, ${percent.toFixed(1)} percent`,
      });
      svg.append(circle);
    }
    offset += percent;
    const row = el("div", { class: "performance-donut-legend-row", tabindex: "0" },
      el("span", {}, el("span", { class: `performance-chart-swatch tone-${segment.tone}` }), segment.label),
      el("strong", { class: "mono" }, fmtBytes(segment.value)),
      el("span", { class: "mono" }, percent.toFixed(1) + "%"));
    const entry = { segment, circle, row };
    entries.push(entry);
    row.addEventListener("pointerenter", () => showEntry(entry));
    row.addEventListener("pointerleave", showSummary);
    [row, circle].filter(Boolean).forEach((target) => {
      target.addEventListener("focus", () => showEntry(entry));
      target.addEventListener("blur", showSummary);
    });
  });
  // The active SVG slice is re-appended for correct paint order. Delegating
  // pointer tracking to the stable SVG prevents that DOM move from swallowing
  // the slice's pointerleave event and leaving it visually selected.
  const entryHasVisibleFocus = (entry) => [entry?.circle, entry?.row]
    .filter(Boolean).some((target) => target === document.activeElement && target.matches(":focus-visible"));
  svg.addEventListener("pointermove", (event) => {
    const entry = entries.find((candidate) => candidate.circle === event.target);
    if (entry) showEntry(entry);
    else if (activeEntry && !entryHasVisibleFocus(activeEntry)) showSummary();
  });
  svg.addEventListener("pointerleave", () => {
    const focused = entries.find(entryHasVisibleFocus);
    if (focused) showEntry(focused);
    else showSummary();
  });
  if (centerToggle) {
    centerControl = el("button", {
      class: "performance-donut-center-toggle",
      type: "button",
      onclick: () => {
        performanceStorageShowPercentage = !performanceStorageShowPercentage;
        showSummary();
      },
    }, centerValue, centerCaption);
  }
  showSummary();
  return el("div", attrs, heading,
    el("div", { class: "performance-donut-layout" },
      el("div", { class: "performance-donut-plot" }, svg,
        el("div", { class: "performance-donut-center" }, centerControl || centerValue, centerControl ? null : centerCaption)),
      el("div", { class: "performance-donut-legend" }, ...entries.map((entry) => entry.row), detail)));
}

function chartSamples(samples, limit = 240) {
  if (samples.length <= limit) return samples;
  const result = [];
  for (let index = 0; index < limit; index++) {
    result.push(samples[Math.round(index / (limit - 1) * (samples.length - 1))]);
  }
  return result;
}

function svgElement(tag, attrs = {}) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
  Object.entries(attrs).forEach(([key, value]) => node.setAttribute(key, value));
  return node;
}

function timeSeriesChart(inputSamples, options) {
  const samples = chartSamples((inputSamples || []).filter((sample) => sampleTimestamp(sample)));
  if (!samples.length) return el("div", { class: "performance-chart-empty" }, "No samples in this time window.");

  const width = 720, height = 220, pad = 8;
  const series = options.series.map((entry) => ({
    ...entry,
    values: samples.map((sample) => {
      const value = entry.value(sample);
      return Number.isFinite(value) ? value : 0;
    }),
  }));
  const allValues = series.flatMap((entry) => entry.values);
  const min = options.min ?? Math.min(...allValues);
  let max = options.fixedMax ?? Math.max(...allValues, options.floorMax ?? -Infinity);
  if (!Number.isFinite(max)) max = min + 1;
  if (max <= min) max = min + 1;
  const firstAt = sampleTimestamp(samples[0]);
  const lastAt = sampleTimestamp(samples[samples.length - 1]);
  const timeSpan = Math.max(1, lastAt - firstAt);
  const xAt = (sample) => pad + (sampleTimestamp(sample) - firstAt) / timeSpan * (width - pad * 2);
  const yAt = (value) => height - pad - (value - min) / (max - min) * (height - pad * 2);

  const frame = el("div", { class: "performance-chart-frame", tabindex: "0", "aria-label": options.label });
  const svg = svgElement("svg", { viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: "none", role: "img", "aria-hidden": "true" });
  for (let tick = 0; tick <= 4; tick++) {
    const y = pad + tick / 4 * (height - pad * 2);
    svg.append(svgElement("line", { x1: pad, y1: y, x2: width - pad, y2: y, class: "performance-chart-gridline" }));
  }
  for (let tick = 0; tick <= 4; tick++) {
    const x = pad + tick / 4 * (width - pad * 2);
    svg.append(svgElement("line", { x1: x, y1: pad, x2: x, y2: height - pad, class: "performance-chart-gridline" }));
  }

  series.forEach((entry) => {
    const points = entry.values.map((value, index) => ({ x: xAt(samples[index]), y: yAt(value) }));
    let pathData = "";
    points.forEach((point, index) => {
      if (!index) pathData = `M ${point.x} ${point.y}`;
      else if (options.step) pathData += ` H ${point.x} V ${point.y}`;
      else pathData += ` L ${point.x} ${point.y}`;
    });
    if (entry.area) {
      const area = `${pathData} L ${points[points.length - 1].x} ${height - pad} L ${points[0].x} ${height - pad} Z`;
      svg.append(svgElement("path", { d: area, class: `performance-chart-area tone-${entry.tone}` }));
    }
    svg.append(svgElement("path", { d: pathData, class: `performance-chart-line tone-${entry.tone}` }));
  });

  const crosshair = svgElement("line", { y1: pad, y2: height - pad, class: "performance-chart-crosshair" });
  crosshair.setAttribute("visibility", "hidden");
  svg.append(crosshair);
  const markers = series.map((entry) => {
    const marker = svgElement("circle", { r: 5, class: `performance-chart-marker tone-${entry.tone}` });
    marker.setAttribute("visibility", "hidden");
    svg.append(marker);
    return marker;
  });
  const overlay = svgElement("rect", { x: 0, y: 0, width, height, class: "performance-chart-overlay" });
  svg.append(overlay);

  const tooltip = el("div", { class: "performance-chart-tooltip", hidden: "" });
  const legend = el("div", { class: "performance-chart-legend" }, ...series.map((entry) =>
    el("span", {}, el("span", { class: `performance-chart-swatch tone-${entry.tone}` }),
      `${entry.label} `, el("strong", { class: "mono" }, entry.format(entry.values[entry.values.length - 1])))));
  const range = el("div", { class: "performance-chart-range mono" },
    el("span", {}, new Date(firstAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })),
    el("span", {}, `${options.axisFormat(min)} – ${options.axisFormat(max)}`),
    el("span", {}, new Date(lastAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })),
  );

  let activeIndex = samples.length - 1;
  const showSample = (index) => {
    activeIndex = Math.max(0, Math.min(samples.length - 1, index));
    const sample = samples[activeIndex];
    const x = xAt(sample);
    crosshair.setAttribute("visibility", "visible");
    crosshair.setAttribute("x1", x);
    crosshair.setAttribute("x2", x);
    markers.forEach((marker, seriesIndex) => {
      marker.setAttribute("visibility", "visible");
      marker.setAttribute("cx", x);
      marker.setAttribute("cy", yAt(series[seriesIndex].values[activeIndex]));
    });
    tooltip.hidden = false;
    tooltip.classList.toggle("align-right", x / width > 0.7);
    tooltip.style.left = `${x / width * 100}%`;
    tooltip.replaceChildren(
      el("time", { class: "mono", datetime: sample.collected_at || sample.at }, fmtTime(sample.collected_at || sample.at)),
      ...series.map((entry) => el("div", {},
        el("span", {}, el("span", { class: `performance-chart-swatch tone-${entry.tone}` }), entry.label),
        el("strong", { class: "mono" }, entry.format(entry.values[activeIndex])))));
    frame.setAttribute("aria-label", `${options.label}. ${fmtTime(sample.collected_at || sample.at)}. ${series.map((entry) => `${entry.label} ${entry.format(entry.values[activeIndex])}`).join(", ")}`);
  };
  const hideSample = () => {
    if (frame === document.activeElement) return;
    crosshair.setAttribute("visibility", "hidden");
    markers.forEach((marker) => marker.setAttribute("visibility", "hidden"));
    tooltip.hidden = true;
  };
  overlay.addEventListener("pointermove", (event) => {
    const rect = svg.getBoundingClientRect();
    const pointerX = (event.clientX - rect.left) / Math.max(1, rect.width) * width;
    let nearest = 0;
    let distance = Infinity;
    samples.forEach((sample, index) => {
      const nextDistance = Math.abs(xAt(sample) - pointerX);
      if (nextDistance < distance) { nearest = index; distance = nextDistance; }
    });
    showSample(nearest);
  });
  overlay.addEventListener("pointerleave", hideSample);
  overlay.addEventListener("pointerdown", (event) => { event.preventDefault(); frame.focus(); });
  frame.addEventListener("focus", () => showSample(activeIndex));
  frame.addEventListener("blur", hideSample);
  frame.addEventListener("keydown", (event) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    showSample(activeIndex + (event.key === "ArrowRight" ? 1 : -1));
  });

  frame.append(legend, svg, range, tooltip);
  return frame;
}


function demoMetricSample(seconds) {
  const previous = latestPerformanceSample() || DEMO_METRICS[DEMO_METRICS.length - 1];
  const tick = Date.now() / 1000;
  return {
    ...previous,
    collected_at: new Date().toISOString(),
    cpu_percent: Math.max(0, 32 + Math.sin(tick / 7) * 18 + Math.sin(tick / 2) * 5),
    host_cpu_percent: Math.max(0, Math.min(100, 46 + Math.sin(tick / 6) * 24)),
    cpu_temp_celsius: 57 + Math.sin(tick / 10) * 6,
    cpu_cores: Array.from({ length: 8 }, (_, core) => ({
      index: core,
      usage_percent: Math.max(1, Math.min(100, 38 + Math.sin((tick + core * 2) / 5) * 30 + core * 2)),
      temp_celsius: 52 + Math.sin((tick + core) / 10) * 6 + core * 0.5,
    })),
    rss_bytes: Math.max(0, Number(previous.rss_bytes) + Math.sin(tick / 11) * 6 * 1024 * 1024),
    host_mem_avail: 18 * 1024 * 1024 * 1024 - Math.sin(tick / 9) * 1.4 * 1024 * 1024 * 1024,
    load1: Math.max(0, 0.72 + Math.sin(tick / 8) * 0.38),
    online_players: Math.max(0, Math.round(3 + Math.sin(tick / 20))),
    uptime_seconds: Number(previous.uptime_seconds || 0) + seconds,
  };
}

function demoHostPerformance() {
  const host = demoMetricSample(S.perfIntervalSeconds);
  const servers = DEMO_SERVERS.filter(serverIsOnline).map((server, index) => ({
    ...server, state: demoServerState[server.id],
    cpu_percent: host.cpu_percent / (index + 1),
    rss_bytes: Math.round(host.rss_bytes / (index + 1)),
  }));
  return { host, servers, history: DEMO_METRICS };
}

function syncDemoPerformanceStream() {
  if (demoOverviewTimer) clearInterval(demoOverviewTimer);
  if (demoPerformanceTimer) clearInterval(demoPerformanceTimer);
  demoOverviewTimer = null;
  demoPerformanceTimer = null;
  if (!DEMO_MODE || document.hidden) return;
  if (S.page !== "overview" && S.page !== "performance") return;
  if (S.page === "overview") demoOverviewTimer = setInterval(() => {
    const sample = demoMetricSample(OVERVIEW_INTERVAL_SECONDS);
    updateSidebarLiveStats(sample);
    if (S.page !== "overview") return;
    appendPerformanceSample(sample);
    setUptimeBaseline(sample);
    updateLiveStats(sample);
  }, OVERVIEW_INTERVAL_SECONDS * 1000);
  if (S.page !== "performance") return;
  demoPerformanceTimer = setInterval(() => {
    applyHostPerformance(demoHostPerformance());
  }, S.perfIntervalSeconds * 1000);
}




function overviewSparklineNode(title, points, fmt, options = {}) {
  const W = 320, H = 56, pad = 2;
  const values = points.map((point) => point.value);
  const observedMax = Math.max(...values, 1);
  const min = Number.isFinite(options.min) ? options.min : Math.min(...values, 0);
  const max = Math.max(observedMax, Number.isFinite(options.max) ? options.max : observedMax);
  const span = (max - min) || 1;
  const firstAt = points[0].timestamp;
  const lastAt = points[points.length - 1].timestamp;
  const timeSpan = Math.max(1, points[points.length - 1].timestamp - firstAt);
  const xAt = (point, index) => points.length > 1
    ? pad + ((point.timestamp - firstAt) / timeSpan) * (W - pad * 2)
    : pad + (index / Math.max(1, points.length - 1)) * (W - pad * 2);
  const yAt = (point) => H - pad - ((point.value - min) / span) * (H - pad * 2);
  const linePoints = points.map((point, index) => `${xAt(point, index).toFixed(1)},${yAt(point).toFixed(1)}`).join(" ");
  const svg = svgElement("svg", {
    class: "sparkline", viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: "none",
    role: "img", "aria-label": `${title} over the last hour`,
  });
  const line = svgElement("polyline", { points: linePoints, class: "overview-sparkline-line" });
  const crosshair = svgElement("line", { y1: pad, y2: H - pad, class: "overview-sparkline-crosshair" });
  const marker = el("span", { class: "overview-sparkline-marker", "aria-hidden": "true" });
  const overlay = svgElement("rect", { x: 0, y: 0, width: W, height: H, class: "overview-sparkline-overlay" });
  const tooltip = el("div", { class: "overview-sparkline-tooltip mono", role: "status", "aria-live": "polite", hidden: "" });
  const axisFormat = options.axisFormat || fmt;
  const range = el("div", { class: "overview-sparkline-range mono", "aria-hidden": "true" },
    el("span", {}, new Date(firstAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })),
    el("span", {}, `${axisFormat(min)} – ${axisFormat(max)}`),
    el("span", {}, new Date(lastAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })));
  const summary = options.summary
    ? el("div", { class: "overview-sparkline-summary", "aria-hidden": "true" },
      el("div", { class: "metric-value" }, options.summary.value),
      el("div", { class: "metric-note" }, options.summary.note))
    : null;
  const plot = el("div", { class: "overview-sparkline-plot" }, svg, marker, tooltip, ...(summary ? [summary] : []));
  const wrapper = el("div", {
    class: "overview-sparkline", tabindex: "0",
    "aria-label": `${title} current ${fmt(points[points.length - 1].value)}. History from ${fmtTime(firstAt)} to ${fmtTime(lastAt)}, range ${axisFormat(min)} to ${axisFormat(max)}. Focus and use left or right arrow keys to inspect samples.`,
  }, plot, range);
  svg.append(line, crosshair, overlay);
  let activeIndex = points.length - 1;

  const showPoint = (index) => {
    activeIndex = Math.max(0, Math.min(points.length - 1, index));
    const point = points[activeIndex];
    const x = xAt(point, activeIndex);
    const y = yAt(point);
    crosshair.setAttribute("x1", x);
    crosshair.setAttribute("x2", x);
    marker.style.left = `${x / W * 100}%`;
    marker.style.top = `${y / H * 100}%`;
    wrapper.classList.add("is-active");
    tooltip.hidden = false;
    tooltip.textContent = `${fmtTime(point.timestamp)} · ${title} ${fmt(point.value)}`;
    tooltip.style.left = `${x / W * 100}%`;
    tooltip.style.top = `${y / H * 100}%`;
    tooltip.dataset.align = x < W * 0.22 ? "left" : x > W * 0.78 ? "right" : "center";
  };
  const hidePoint = () => {
    wrapper.classList.remove("is-active");
    tooltip.hidden = true;
  };
  const pointFromPointer = (event) => {
    const rect = svg.getBoundingClientRect();
    const pointerX = (event.clientX - rect.left) / Math.max(1, rect.width) * W;
    let nearest = 0;
    let distance = Infinity;
    points.forEach((point, index) => {
      const nextDistance = Math.abs(xAt(point, index) - pointerX);
      if (nextDistance < distance) { nearest = index; distance = nextDistance; }
    });
    return nearest;
  };

  overlay.addEventListener("pointermove", (event) => showPoint(pointFromPointer(event)));
  overlay.addEventListener("pointerleave", hidePoint);
  overlay.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    wrapper.focus();
    showPoint(pointFromPointer(event));
  });
  wrapper.addEventListener("focus", () => showPoint(activeIndex));
  wrapper.addEventListener("blur", hidePoint);
  wrapper.addEventListener("keydown", (event) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    showPoint(activeIndex + (event.key === "ArrowRight" ? 1 : -1));
  });
  return wrapper;
}


function serverCardIcon(server, { fallbackOnly = false } = {}) {
  const gameArt = {
    "minecraft-java-modded": "/minecraft-java-modded-placeholder.webp",
    "minecraft-java-vanilla": "/minecraft-java-placeholder.webp",
    "minecraft-java-paper": "/minecraft-java-placeholder.webp",
    "minecraft-bedrock-vanilla": "/minecraft-bedrock-placeholder.webp",
    hytale: "/hytale-placeholder.webp",
    "terraria-vanilla": "/terraria-placeholder.webp",
  };
  const type = serverGameType(server);
  if (type === "demo-placeholder" && DEMO_MODE && (!server.demo_icon || server.demo_icon === "server-placeholder.png")) {
    return el("span", { class: "server-card-icon server-icon-example server-type-card", "data-server-type": "demo-placeholder", "aria-hidden": "true" },
      el("span", { class: "server-type-art other" }, el("span", { class: "server-icon-example-letter" }, "E")));
  }
  const fallback = el("img", {
    class: "server-card-icon server-card-icon-fallback",
    src: gameArt[type] || "/server-placeholder.png",
    "data-server-type": type,
    alt: "",
    width: 64,
    height: 64,
    loading: "lazy",
    decoding: "async",
  });
  if (fallbackOnly || (DEMO_MODE && (!server.demo_icon || server.demo_icon === "server-placeholder.png"))) return fallback;
  const revision = encodeURIComponent(server.icon_revision || 0);
  const icon = el("img", {
    class: "server-card-icon",
    src: DEMO_MODE ? server.demo_icon : `/api/servers/${server.id}/icon?v=${revision}`,
    alt: "",
    width: 64,
    height: 64,
    loading: "lazy",
    decoding: "async",
  });
  icon.addEventListener("error", () => icon.replaceWith(fallback), { once: true });
  return icon;
}

const PROVIDER_ICONS = {
  forge: {
    viewBox: "0 0 24 24",
    body: '<path fill="none" stroke="currentColor" stroke-width="1.5" d="m18.66 8.286l.368-.368c.342-.343.514-.514.617-.692a1.56 1.56 0 0 0 0-1.562c-.103-.178-.275-.35-.617-.692s-.514-.514-.692-.616a1.56 1.56 0 0 0-1.562 0c-.178.102-.35.274-.692.616l-.368.368m-4.419 10.31l-5.523 5.524c-.343.343-.514.514-.692.617a1.56 1.56 0 0 1-1.562 0c-.179-.103-.35-.274-.692-.617c-.343-.342-.514-.514-.617-.692a1.56 1.56 0 0 1 0-1.562c.103-.178.274-.35.617-.692l5.523-5.523m-.736-.737l4.419 4.42c1.735 1.735 2.603 2.603 3.682 2.603s1.946-.868 3.682-2.604S22 13.783 22 12.705c0-1.079-.868-1.947-2.604-3.682l-4.419-4.42C13.242 2.869 12.374 2 11.295 2s-1.946.868-3.682 2.604s-2.604 2.604-2.604 3.682c0 1.079.868 1.947 2.604 3.682Z"/>',
  },
  fabric: {
    viewBox: "0 0 16 16",
    body: '<g fill-rule="evenodd" stroke-linejoin="round"><path fill="#38342a" d="M8 1v1H7v2H6v1H5v1H4v1H3v1H2v1H1v2h1v1h1v1h1v1h1v1h2v-1h1v-2h1v-1h1v-1h1V9h2V8h1V6h-1V5h-1V4h-1V3h-1V2H9V1z"/><path fill="#dbd0b4" d="M8 2v1h1v1h1v1h1v1h1V5h-1V4h-1V3H9V2zM7 4v2H5v1H4v1H3v2h1v1h1v1h2v-2H6V9h2v1h1V8H8V7h2V6H9V5H8V4z"/><path fill="#38342a" d="M8 4v1h1v1h1v1h1V6h-1V5H9V4z"/><path fill="#bcb29c" d="M9 4v1h1V4zm1 1v1h1V5zm1 1v1h1V6zm0 1h-1v1H9v2h1V9h1zm-2 3H7v2h1v-1h1zm-2 2H6v1h1z"/><path fill="#807a6d" d="M12 7v1h1V7z"/><path fill="#aea694" d="M2 9v1h1v1h1v1h1v1h1v-1H5v-1H4v-1H3V9z"/><path fill="#9a927e" d="M2 10v1h1v-1zm1 1v1h1v-1zm1 1v1h1v-1zm1 1v1h1v-1z"/><path fill="#c6bca5" d="M8 3v1h1V3zM6 5v1h1V5zm1 1v1h1V6zm1 1v1h2V7zM5 8v1h1V8zm1 1v1h2V9z"/></g>',
  },
};

const PROVIDER_FAVICONS = {
  curseforge: "/curseforge-favicon.png",
  fabric: "/fabric-favicon.png",
  forge: "/forge-favicon.png",
  modrinth: "/modrinth-favicon.png",
  neoforge: "/neoforge-favicon.png",
  quilt: "/quilt-favicon.png",
};

function normalizedProviderKey(value) {
  const compact = String(value || "unknown").trim().toLowerCase().replace(/[^a-z0-9]+/g, "");
  return {
    curse: "curseforge",
    curseforge: "curseforge",
    forgecdn: "curseforge",
    fabricloader: "fabric",
    fabricmc: "fabric",
    forge: "forge",
    minecraftforge: "forge",
    modrinth: "modrinth",
    neoforge: "neoforge",
    neoforged: "neoforge",
    quilt: "quilt",
    quiltmc: "quilt",
  }[compact] || compact;
}

function providerIconFallback(key) {
  const iconData = PROVIDER_ICONS[key === "neoforge" ? "forge" : key];
  if (!iconData) return solarIcon("server-square-linear", "provider-icon");
  const icon = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  icon.setAttribute("class", "provider-icon");
  icon.setAttribute("viewBox", iconData.viewBox);
  icon.setAttribute("aria-hidden", "true");
  icon.innerHTML = iconData.body;
  return icon;
}

function serverProviderLabel(server) {
  const sourceHint = `${server.source_provider || ""} ${server.source_url_host || ""} ${server.source_type || ""}`.toLowerCase();
  let inferredProvider = "";
  if (sourceHint.includes("curseforge")) {
    inferredProvider = "curseforge";
  } else if (sourceHint.includes("modrinth")) {
    inferredProvider = "modrinth";
  } else if (sourceHint.includes("neoforge")) {
    inferredProvider = "neoforge";
  } else if (sourceHint.includes("minecraftforge") || sourceHint.includes("files.minecraftforge")) {
    inferredProvider = "forge";
  } else if (sourceHint.includes("fabricmc")) {
    inferredProvider = "fabric";
  } else if (sourceHint.includes("quiltmc")) {
    inferredProvider = "quilt";
  }
  const fallback = ["hytale", "terraria-vanilla"].includes(serverGameType(server)) ? "vanilla" : "unknown";
  const raw = String(server.modloader || (server.minecraft_version ? "vanilla" : "") || server.provider || inferredProvider || fallback).trim();
  const key = normalizedProviderKey(raw);
  const favicon = PROVIDER_FAVICONS[key];
  const icon = favicon
    ? el("img", { class: "provider-icon", src: favicon, alt: "", width: "18", height: "18", loading: "lazy", decoding: "async" })
    : providerIconFallback(key);
  if (favicon) {
    icon.addEventListener("error", () => icon.replaceWith(providerIconFallback(key)), { once: true });
  }
  const names = { forge: "Forge", neoforge: "NeoForge", fabric: "Fabric", quilt: "Quilt", vanilla: "Vanilla", modrinth: "Modrinth", curseforge: "CurseForge" };
  const version = String(server.modloader_version || "").trim();
  return el("span", { class: "server-provider" }, icon, names[key] || raw, version ? " " + version : "");
}

function serverVersionSummary(server, playerCount = null) {
  const items = [serverProviderLabel(server)];
  const gameVersion = String(server.game_version || server.minecraft_version || "").trim();
  if (gameVersion) items.push(el("span", { class: "server-game-version" }, gameVersionIcon(), gameVersion));
  if (playerCount) items.push(playerCount);
  if (server.folder_size_bytes != null) items.push(el("span", { class: "server-game-version", title: "Server folder size" },
    solarIcon("folder-linear"), fmtBytes(server.folder_size_bytes)));
  if (server.created_at) items.push(el("span", { class: "server-game-version" },
    solarIcon("history-linear"), "Created " + fmtTimeToMinute(server.created_at)));
  const children = [];
  items.forEach((item, index) => {
    if (index) children.push(el("span", { "aria-hidden": "true" }, "·"));
    children.push(item);
  });
  return el("div", { class: "server-provider-row muted" }, children);
}

function serverIsOnline(server) {
  return ["running", "starting", "stopping", "restarting", "orphaned"].includes(S.serverStates[server.id]?.state);
}

function worldDownloadMenuItem(server) {
  const offlineOnly = ["hytale", "terraria-vanilla"].includes(serverGameType(server));
  const path = `/servers/${server.id}/world.zip`;
  return el("button", { class: "action-menu-item", role: "menuitem", type: "button", onclick: () => {
    if (offlineOnly && serverIsOnline(server)) {
      toast("Stop the server before downloading its world.", "err");
      return;
    }
    const href = DEMO_MODE ? (!offlineOnly ? "/demo-world.zip" : null) : `/api${path}`;
    confirmArchiveDownload("Download world", path, href, `${server.slug}-world.zip`);
  } }, solarIcon("download-linear"), "Download world");
}

function closeActionMenus(except = null) {
  document.querySelectorAll(".action-menu:not([hidden])").forEach((menu) => {
    if (menu === except) return;
    closeActionMenu(menu);
  });
}

function closeActionMenu(menu) {
  menu.hidden = true;
  menu.actionTrigger?.setAttribute("aria-expanded", "false");
  menu.removeAttribute("style");
  menu.actionOwner?.append(menu);
}

function positionActionMenu(menu, trigger) {
  const triggerRect = trigger.getBoundingClientRect();
  const gap = 4;
  const edge = 8;
  menu.style.maxHeight = "";
  menu.style.overflowY = "auto";
  const width = menu.offsetWidth;
  const height = menu.offsetHeight;
  const left = Math.max(edge, Math.min(window.innerWidth - width - edge, triggerRect.right - width));
  const below = Math.max(0, window.innerHeight - edge - triggerRect.bottom - gap);
  const above = Math.max(0, triggerRect.top - gap - edge);
  const openAbove = height > below && above > below;
  const available = openAbove ? above : below;
  menu.style.maxHeight = `${available}px`;
  const actualHeight = menu.offsetHeight;
  const top = openAbove ? triggerRect.top - gap - actualHeight : triggerRect.bottom + gap;
  Object.assign(menu.style, { position: "fixed", left: left + "px", right: "auto", top: top + "px" });
}

function overflowActionsMenu(label, items, className = "", triggerChildren = null) {
  if (!items.length) return null;
  const menu = el("div", { class: "action-menu", role: "menu", hidden: "" }, ...items);
  const triggerContent = triggerChildren === null
    ? [solarIcon("menu-dots-bold")]
    : (Array.isArray(triggerChildren) ? triggerChildren : [triggerChildren]);
  const labelled = triggerContent.some((child) => typeof child === "string" && child.trim());
  const trigger = el("button", {
    // Icon-only triggers are NOT .small: .btn.small.icon-button is 32px
    // tall while every neighbour they sit beside is 38px, and the card
    // row's flex-basis stretched the width to 38px, a 38x32 rectangle.
    class: labelled ? "btn ghost small action-menu-trigger labelled-menu-trigger" : "btn ghost icon-button action-menu-trigger",
    type: "button",
    title: label,
    "aria-label": label,
    "aria-haspopup": "menu",
    "aria-expanded": "false",
    onclick: (event) => {
      event.stopPropagation();
      const open = menu.hidden;
      if (!open) {
        closeActionMenu(menu);
        return;
      }
      closeActionMenus();
      document.body.append(menu);
      menu.hidden = false;
      trigger.setAttribute("aria-expanded", "true");
      positionActionMenu(menu, trigger);
      menu.querySelector('[role="menuitem"]')?.focus({ preventScroll: true });
    },
  }, ...triggerContent);

  menu.addEventListener("click", () => closeActionMenus());
  menu.addEventListener("keydown", (event) => {
    const options = [...menu.querySelectorAll('[role="menuitem"]')];
    const index = options.indexOf(document.activeElement);
    if (event.key === "Escape") {
      event.preventDefault();
      closeActionMenus();
      trigger.focus();
      return;
    }
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const next = event.key === "Home" ? 0
      : event.key === "End" ? options.length - 1
        : (index + (event.key === "ArrowDown" ? 1 : -1) + options.length) % options.length;
    options[next]?.focus();
  });
  trigger.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || menu.hidden) return;
    event.preventDefault();
    closeActionMenus();
  });

  const owner = el("div", { class: "overflow-actions" + (className ? " " + className : "") }, trigger, menu);
  menu.actionOwner = owner;
  menu.actionTrigger = trigger;
  return owner;
}

function serverRenameMenuItem(server) {
  if (!can("server.configuration.manage")) return null;
  return el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => renameProject(server) },
    solarIcon("pen-new-square-linear"), "Rename");
}

function serverUpdateMenuItem(server) {
  const hytale = serverGameType(server) === "hytale";
  const java = serverGameType(server).startsWith("minecraft-java-");
  if (server.directory_missing || !(hytale && can("server.console.use") || (java || serverGameType(server) === "terraria-vanilla") && can("server.import.manage"))) return null;
  return el("button", { class: "action-menu-item", type: "button", role: "menuitem",
    onclick: () => hytale ? openHytaleUpdate(server) : updateProject(server) },
    solarIcon("upload-linear"), "Update");
}

function serverBackupMenuItem(server) {
  if (!can("server.backups.view")) return null;
  return el("button", { class: "action-menu-item", type: "button", role: "menuitem",
    onclick: () => navigate("backups", { serverId: server.id, fromServers: true }) },
    solarIcon("archive-linear"), "Backup");
}

function serverScheduleMenuItem(server) {
  if (!can("server.schedules.manage")) return null;
  return el("button", { class: "action-menu-item", type: "button", role: "menuitem",
    onclick: () => navigate("schedules", { serverId: server.id, fromServers: true }) },
    solarIcon("calendar-linear"), "Schedule");
}

function serverDownloadMenuItem(server) {
  if (server.directory_missing || !can("server.files.manage")) return null;
  const path = `/servers/${server.id}/download`;
  return el("button", { class: "action-menu-item", role: "menuitem", type: "button", onclick: () => {
    if (serverIsOnline(server)) {
      toast("Stop the server before downloading it.", "err");
      return;
    }
    confirmArchiveDownload("Download server", path, DEMO_MODE ? null : `/api${path}`, `${server.slug}-server.zip`);
  } }, solarIcon("download-linear"), "Download server");
}

function serverActionsMenu(server) {
  const items = [];
  if (server.directory_missing && can("server.import.manage")) items.push(
    el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => chooseRelinkDirectory(server) },
      solarIcon("folder-open-linear"), "Relink folder"));
  const rename = serverRenameMenuItem(server);
  if (rename) items.push(rename);
  if (!server.directory_missing && can("server.import.manage")) items.push(
    el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => moveProject(server) },
      solarIcon("folder-open-linear"), "Move"),
    el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => duplicateProject(server) },
      solarIcon("copy-linear"), "Duplicate"));
  const javaWorld = serverGameType(server).startsWith("minecraft-java-");
  const update = serverUpdateMenuItem(server);
  if (update) items.push(update);
  const backup = serverBackupMenuItem(server);
  if (backup) items.push(backup);
  const hytaleWorld = serverGameType(server) === "hytale" && (DEMO_MODE || S.serverStates[server.id]?.hytale_world_available);
  const terrariaWorld = serverGameType(server) === "terraria-vanilla" && S.serverStates[server.id]?.terraria_world_available;
  if ((javaWorld || hytaleWorld || terrariaWorld) && !server.directory_missing && can("server.files.manage")) {
    items.push(worldDownloadMenuItem(server));
  }
  const download = serverDownloadMenuItem(server);
  if (download) items.push(download);
  if (server.server_directory_id && !server.directory_missing && can("server.import.manage")) items.push(
    el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: () => changeLinkedGame(server) },
      gameVersionIcon(), "Correct game type"));
  if (javaWorld && !server.directory_missing && can("server.import.manage")) items.push(
    el("button", { class: "action-menu-item danger", type: "button", role: "menuitem", onclick: () => resetWorld(server) },
      solarIcon("refresh-linear"), "Reset world"));
  if (can("server.import.manage")) items.push(
    el("button", { class: "action-menu-item danger", type: "button", role: "menuitem", onclick: () => deleteProject(server) },
      solarIcon("trash-bin-trash-linear"), "Delete"));
  const menu = overflowActionsMenu(`Actions for ${server.display_name}`, items, "server-actions");
  if (menu) attachScreenCaption($(".action-menu-trigger", menu), "More actions");
  return menu;
}

// Prepare holds a per-server lock and returns the operation ID only when the
// review is ready. Route its live events to the open dialog in the meantime.
const updatePreparations = new Map();
function showUpdatePreparation(server, host, request) {
  const { signal } = request;
  const card = opCard({ kind: "update-server", id: "", instance_id: server.id,
    display_name: server.display_name, stage: "preparing_update" }, { abortPreparation: () => request.abort() });
  host.replaceChildren(card);
  card.querySelector(".operation-state").focus();
  let timer;
  let revision = 0;
  const receive = (op) => {
    revision++;
    operationCardUpdates.get(card)?.(op);
    clearTimeout(timer);
    timer = setTimeout(poll, 900);
  };
  const poll = async () => {
    const before = revision;
    const snapshots = await api(`/servers/${server.id}/operations?active=true`, { signal }).catch(() => []);
    if (!card.isConnected || signal.aborted || before !== revision) return;
    const active = snapshots?.find((op) => op.kind === "update-server" && op.cancellable && op.stage !== "update_review");
    if (active) receive(active);
    else timer = setTimeout(poll, 900);
  };
  updatePreparations.set(server.id, receive);
  timer = setTimeout(poll, 200);
  signal.addEventListener("abort", () => {
    clearTimeout(timer);
    if (updatePreparations.get(server.id) === receive) updatePreparations.delete(server.id);
    clearScreenCaption(card);
    card.remove();
  }, { once: true });
}

const hytaleUpdateDialogs = new Map();
const canCancelHytaleUpdate = (progress) => ["downloading", "staged"].includes(progress.stage);

function confirmHytaleUpdate(serverName, version, onConfirm) {
  const release = version ? `Hytale ${version}` : "the Hytale update";
  confirmModal("Apply Hytale update", `Apply ${release} and restart ${serverName}?`,
    "Apply update", onConfirm, true, "check-linear");
}

function openHytaleUpdate(server) {
  const path = `/servers/${server.id}/hytale-update`;
  const message = el("p", { class: "muted", role: "status" }, "Checking for updates…");
  let details;
  let busy = false;
  const maintenance = el("div", { class: "field-row", hidden: "" });
  const close = modal("Update Hytale", [
    el("p", { class: "muted server-directory-path" }, server.display_name), message, maintenance,
  ], [
    ["Cancel", "ghost", (dismiss) => dismiss(), "close-circle-linear"],
    ["Download update", "primary", () => {
      if (button.disabled || busy) return;
      if (details.stage === "staged") {
        confirmHytaleUpdate(server.display_name, details.version, () => send("apply"));
      } else {
        void send("download");
      }
    }, "download-linear"],
  ], () => hytaleUpdateDialogs.delete(server.id), "server-update-modal");
  const button = message.closest(".modal").querySelector(".actions .primary");
  const render = (status) => {
    if (!message.isConnected || !details) return;
    details = Object.hasOwn(status, "stage") || !Object.hasOwn(status, "hytale_auth")
      ? { ...details, stage: "", version: "", error: "", ...status }
      : { ...details, hytale_auth: status.hytale_auth };
    const staged = details.stage === "staged";
    const available = details.stage === "available" && !!details.version;
    const needsAuth = !staged && details.hytale_auth === "required";
    const active = ["downloading", "applying_update", "starting_after_update"].includes(details.stage);
    const repair = !details.supported;
    const rollback = !repair && details.rollback_version;
    maintenance.hidden = !can("server.import.manage") || !(repair || rollback) || active || staged;
    if (!maintenance.hidden) {
      const label = repair ? "Repair layout" : "Roll back to " + rollback;
      const action = el("button", { type: "button", class: "btn", disabled: details.running ? "" : null,
        onclick: () => confirmModal(label, repair
          ? "Move game files into Server/ and restore missing launcher scripts? Your worlds and settings will be kept."
          : "Replace the game files with Hytale " + rollback + "? Current saves and mods will be kept. Back up your world first in case it requires a newer version.",
        label, async () => {
          try {
            await api(path + (repair ? "/repair-layout" : "/rollback"), { method: "POST", json: { confirm: true, version: rollback || "" } });
            close();
            navigate("servers");
          } catch (error) { toast(error.message, "err"); }
        }),
      }, label);
      maintenance.replaceChildren(action);
      if (details.running) maintenance.append(el("span", { class: "hint" }, repair ? "Stop Hytale to repair the layout." : "Stop Hytale to roll back."));
    }
    message.textContent = repair ? "The Hytale updater needs a Server folder and launcher scripts."
      : !details.running ? "Start the server to use Hytale’s updater."
      : staged && !details.can_apply ? "Stop and start the server once to load the new supervisor. The update will stay ready to apply."
      : needsAuth ? "Sign in to Hytale in Console before downloading updates."
      : details.error || (staged ? `Hytale ${details.version || ""} is ready to apply.`
        : active ? "Track this update on Servers."
          : details.stage === "up_to_date" || details.stage === "completed" ? "Hytale is up to date."
            : available ? `Hytale ${details.version} is available.` : "No update is available.");
    button.disabled = busy || !details.running || !details.supported || active || needsAuth
      || (staged ? !details.can_apply || !can("server.restart") : !available);
    button.replaceChildren(solarIcon(staged ? "check-linear" : "download-linear"), staged ? "Apply update" : "Download update");
  };
  const send = async (action) => {
    busy = true;
    button.disabled = true;
    try {
      const progress = await api(`${path}/${action}`, { method: "POST", json: {} });
      close();
      if (S.page !== "servers") navigate("servers");
      showHytaleUpdate(server.id, progress, true);
    } catch (error) {
      busy = false;
      render(details);
      message.textContent = error.message;
    } finally {
      busy = false;
    }
  };
  button.disabled = true;
  hytaleUpdateDialogs.set(server.id, render);
  api(`${path}/check`, { method: "POST", json: {} }).then((status) => {
    if (!message.isConnected) return;
    details = status;
    render(status);
    showHytaleUpdate(server.id, status);
  }).catch((error) => { message.textContent = error.message; });
}

function showHytaleUpdate(id, progress, reveal = false) {
  if (!id || !progress) return;
  const serverState = S.serverStates[id];
  if (serverState) serverState.hytale_update = progress;
  hytaleUpdateDialogs.get(id)?.(progress);
  const host = $("#ops-host");
  if (!host) return;
  const key = `hytale-update-${id}`;
  let card = host.querySelector(`[data-op="${CSS.escape(key)}"]`);
  const previousStage = card?.dataset.stage;
  if (!canCancelHytaleUpdate(progress) && !["applying_update", "starting_after_update"].includes(progress.stage) && !operationDone(progress.stage)) {
    card?.remove();
    return;
  }
  if (!card && operationDone(progress.stage) && !reveal) return;
  const op = { ...progress, id: key, instance_id: id, kind: "hytale-update" };
  if (card) {
    operationCardUpdates.get(card)?.(op);
  } else {
    card = opCard(op);
    host.prepend(card);
  }
  card.dataset.stage = progress.stage;
  if (reveal) card.scrollIntoView({ block: "nearest" });
  if (operationDone(progress.stage) && previousStage !== progress.stage) {
    if (progress.stage === "completed") {
      void api(`/servers/${id}`).then((updated) => {
        const server = S.servers.find((entry) => entry.id === Number(id));
        if (server && updated?.game_version) {
          server.game_version = updated.game_version;
          if (S.page === "servers") S.updateServerCard?.(server.id);
        }
      }).catch(() => {});
    }
    setTimeout(() => {
      if (operationDone(S.serverStates[id]?.hytale_update?.stage)) card.remove();
    }, 8000);
  }
}

function updateProject(server) {
  const terraria = serverGameType(server) === "terraria-vanilla";
  const bedrock = serverGameType(server) === "minecraft-bedrock-vanilla";
  const paper = serverGameType(server) === "minecraft-java-paper";
  const gameName = terraria ? "Terraria" : bedrock ? "Bedrock" : paper ? "Paper" : "Minecraft";
  const path = `/servers/${server.id}/update`;
  const modded = serverGameType(server) === "minecraft-java-modded";
  const content = el("div", { class: "server-update-content" });
  const serverName = el("p", { class: "muted server-directory-path" }, server.display_name);
  const progress = el("div");
  const message = el("p", { class: "muted", role: "status" }, "Loading update options…");
  const versions = el("select", { required: "" });
  const { method, url, localPath, dirPath, rows, selectedFile } = serverSourceFields({
    vanilla: !modded, onFile: () => sourceChanged(),
  });
  if (terraria) method.replaceChildren(el("option", { value: "official" }, "Download from Terraria"));
  if (paper) method.replaceChildren(el("option", { value: "official" }, "Download from PaperMC (pinned stable build)"));
  const releaseRow = el("div", { class: "field-row" }, el("label", {}, "Target release", versions));
  const sourceHint = el("span", { class: "hint" });
  const startAfter = el("input", { type: "checkbox" });
  startAfter.checked = can("server.start") && S.serverStates[server.id]?.state === "running";
  const keepConfig = el("input", { type: "checkbox" });
  let options;
  let review;
  let pending = true;
  let request = null;
  let primary;
  const sourceReady = () => {
    if (!options) return false;
    switch (method.value) {
      case "official": return !!versions.value;
      case "url": return !!url.value.trim();
      case "upload": return !!selectedFile();
      case "local": return !!localPath.value.trim();
      case "dir": return !!dirPath.value.trim();
      default: return false;
    }
  };
  const sync = () => {
    primary.disabled = pending || (!review && !sourceReady());
    content.inert = pending;
    for (const element of [serverName, content, primary]) element.classList.toggle("hidden", !!request);
    const running = S.serverStates[server.id]?.state === "running";
    primary.replaceChildren(solarIcon(review ? "check-linear" : "refresh-linear"), review ? (running ? "Stop and update" : "Apply update") : "Next");
  };
  const sourceChanged = () => {
    releaseRow.classList.toggle("hidden", method.value !== "official");
    const folder = method.value === "dir";
    if (modded) {
      sourceHint.textContent = folder ? "Bonghos copies the server pack and keeps the original folder intact."
        : "Use the dedicated server archive for the new release of this pack.";
    } else {
      sourceHint.textContent = folder ? "Bonghos copies server.jar from this folder and verifies it with Mojang."
        : bedrock ? "Use an official Bedrock ZIP or folder. Worlds and settings stay."
        : paper ? "Only server.jar is replaced. Plugins, config and worlds stay."
        : method.value === "official" ? "" : "Use an official Vanilla JAR or an archive containing server.jar. Bonghos verifies the release with Mojang.";
    }
    sourceHint.hidden = !sourceHint.textContent;
    message.textContent = !modded && method.value === "official" && !options.versions.length
      ? options.catalog_error || "No newer stable release is available." : "";
    sync();
  };
  const preparePayload = () => {
    if (method.value === "upload") {
      const body = new FormData();
      body.append("archive", selectedFile());
      return { body };
    }
    const json = { method: method.value };
    if (method.value === "official") json.version = versions.value;
    else if (method.value === "url") json.url = url.value.trim();
    else json.path = (method.value === "dir" ? dirPath : localPath).value.trim();
    return { json };
  };
  const beginJob = (result, kind) => {
    if (!result?.operation_id) throw new Error("Bonghos did not confirm the update operation.");
    close();
    if (S.page !== "servers") navigate("servers");
    watchServerOperation({ id: result.operation_id, instance_id: server.id, display_name: server.display_name,
      kind, stage: "preparing_update" }, true);
  };
  const rollbackButton = () => {
    if (!options?.rollback || !can("server.backups.restore")) return null;
    const saved = options.rollback;
    return el("button", {
      type: "button", class: "btn ghost", onclick: () => {
        const detail = `Restore the pre-update files and world from ${fmtTime(saved.created_at)}? Game progress since that backup will be replaced. Bonghos first backs up the current server.`;
        confirmModal("Roll back update", detail, "Roll back", async () => {
          const result = await api(path + "/rollback", { method: "POST", json: { confirm: true, start_after: startAfter.checked } });
          beginJob(result, "rollback-server-update");
        });
      },
    }, solarIcon("undo-left-linear"), "Roll back previous update");
  };
  const diffSection = (label, mods) => mods?.length ? el("details", { class: "field-row" },
    el("summary", {}, `${label} (${mods.length})`),
    el("ul", { class: "server-update-mods" }, ...mods.map((mod) => el("li", { class: "mono" }, mod)))) : null;
  const render = () => {
    if (!content.isConnected) return;
    const rollback = rollbackButton();
    const installed = [options?.installed_version, terraria ? server.game_version : server.minecraft_version]
      .map((value) => String(value ?? "").trim())
      .find((value) => value && !/^(unknown|null|undefined|-|—)$/i.test(value));
    if (review) {
      const target = review.target;
      const stopLabel = can("server.start") ? el("label", { class: "check-row" }, startAfter, " Start after update") : null;
      content.replaceChildren(el("div", { class: "field-row" },
        el("p", {}, modded ? review.archive : `${gameName} ${installed || "-"} → ${terraria ? target.game_version : target.minecraft_version}`),
        ...(review.java_major ? [el("p", { class: "muted" }, `Java ${review.java_major} will be used.`)] : []),
        ...(modded ? [
          el("p", { class: "muted" }, [target.minecraft_version, [target.modloader, target.modloader_version].filter(Boolean).join(" ")].filter(Boolean).join(" · ") || "Version details are unavailable for this pack."),
          el("p", { class: "muted" }, "Mods and pack files are replaced. World, settings, access lists and JVM arguments carry forward."),
          el("label", { class: "check-row" }, keepConfig, " Keep the existing config folder"),
        ] : [el("p", { class: "muted" }, terraria ? "The server files will be updated. Worlds, settings and bans stay in place." : paper ? "Only server.jar is replaced. Everything else stays." : "Bonghos replaces the server JAR and keeps your world and settings.")]),
        el("p", { class: "muted" }, "Bonghos stops the server if it is running and creates a protected backup before applying the update."),
        ...(stopLabel ? [stopLabel] : [])),
      ...[diffSection("Mods added", review.added_mods), diffSection("Mods removed", review.removed_mods)].filter(Boolean),
      el("button", { class: "btn ghost", type: "button", onclick: async (event) => {
        if (pending) return;
        pending = true;
        const button = event.currentTarget;
        button.disabled = true;
        sync();
        try {
          const result = await api(`${path}/${encodeURIComponent(review.operation_id)}`, { method: "DELETE" });
          if (!result?.ok) throw new Error("Could not discard the prepared update.");
          review = null;
          message.textContent = options.catalog_error || "";
          render();
        } catch (error) { message.textContent = error.message; }
        finally {
          button.disabled = false;
          pending = false;
          sync();
        }
      } }, "Discard prepared update"));
    } else if (options) {
      content.replaceChildren(
        el("p", { class: "muted" }, installed ? `Installed ${gameName} version · ${installed}`
          : `Couldn’t detect the installed ${gameName} version from the server files.`),
        el("div", { class: "field-row" }, el("label", {}, "Method", method), sourceHint),
        releaseRow, ...Object.values(rows),
        ...(rollback ? [rollback] : []));
      sourceChanged();
    }
    sync();
  };
  const close = modal("Update server", [
    serverName, content, progress, message,
  ], [
    ["Cancel", "ghost", (dismiss) => dismiss(), "close-circle-linear"],
    ["Next", "primary", async () => {
      if (pending || (!review && !sourceReady())) return;
      pending = true;
      if (!review) request = new AbortController();
      sync();
      message.textContent = review ? "Queuing update…" : "";
      try {
        if (review) {
          const result = await api(`${path}/${encodeURIComponent(review.operation_id)}/apply`, {
            method: "POST", json: { confirm: true, start_after: startAfter.checked, keep_config: keepConfig.checked },
          });
          beginJob(result, "update-server");
          return;
        }
        showUpdatePreparation(server, progress, request);
        const prepared = await api(path + "/prepare", { method: "POST", signal: request.signal, ...preparePayload() });
        if (!prepared?.operation_id || !prepared.target) throw new Error("Bonghos could not prepare the update.");
        review = prepared;
        message.textContent = "";
        render();
      } catch (error) {
        if (content.isConnected) message.textContent = request?.signal.aborted ? "Update cancelled." : error.message;
      } finally {
        request?.abort();
        request = null;
        pending = false;
        sync();
        if (content.isConnected) primary.focus();
      }
    }, "refresh-linear"],
  ], () => request?.abort(), "server-update-modal");
  primary = content.closest(".modal").querySelector(".actions .primary");
  method.addEventListener("change", sourceChanged);
  versions.addEventListener("change", sourceChanged);
  for (const input of [url, localPath, dirPath]) input.addEventListener("input", sourceChanged);
  sync();
  void (async () => {
    try {
      const result = await api(path);
      if (!content.isConnected) return;
      if (!Array.isArray(result?.versions)) throw new Error("Bonghos could not load update options.");
      options = result;
      review = result.review;
      for (const release of result.versions) versions.append(el("option", { value: release }, release));
      versions.disabled = !result.versions.length;
      message.textContent = "";
      render();
    } catch (error) {
      if (content.isConnected) message.textContent = error.message;
    } finally {
      pending = false;
      sync();
    }
  })();
}

function defaultServerStoragePath(serverType) {
  if (serverType === "minecraft-java-vanilla") return "servers/minecraft-java/vanilla";
  if (serverType === "minecraft-java-paper") return "servers/minecraft-java/paper";
  if (serverType === "terraria-vanilla") return "servers/terraria/vanilla";
  return serverType === "minecraft-java-modded" || !serverType
    ? "servers/minecraft-java/modded" : `servers/${serverType}`;
}

function moveProject(server) {
  const managedPath = `${defaultServerStoragePath(serverGameType(server))}/${server.slug}`;
  const directories = S.serverDirectories.filter((dir) => dir.linked && dir.id !== server.server_directory_id);
  const targets = [
    ...(server.external_directory || server.server_directory !== managedPath
      ? [{ id: 0, name: "Bonghos storage", path: managedPath }] : []),
    ...directories.map((dir) => ({ id: dir.id, name: dir.path, path: dir.path.replace(/[\\/]+$/, "") + pathHint("/", "\\") + server.slug })),
  ];
  const choices = el("select", { id: "move-server-directory", required: "" },
    el("option", { value: "" }, "Choose destination"),
    targets.map((target) => el("option", { value: target.id }, target.name)));
  const preview = el("p", { class: "muted mono server-directory-path", role: "status", hidden: "" });
  const running = ["running", "starting", "stopping", "restarting", "orphaned"].includes(S.serverStates[server.id]?.state);
  const description = running ? "Stop the server before moving it."
    : `Move “${server.display_name}” to another storage location.`;
  let submitting = false;
  const destination = targets.length
    ? el("div", { class: "field-row" }, el("label", { for: choices.id }, "Destination"), choices, preview)
    : el("p", { class: "muted" }, "Link another directory on the Servers page to choose a destination.");
  modal("Move server", [el("p", { class: "muted" }, description), destination], [
    ["Cancel", "ghost", (close) => close()],
    ["Move", "primary", async (close, event) => {
      if (submitting || !choices.value) return;
      const submit = event.currentTarget;
      submitting = true;
      submit.disabled = true;
      try {
        const result = await api(`/servers/${server.id}/move`, {
          method: "POST", json: { directory_id: Number(choices.value) },
        });
        close();
        watchServerOperation(result.operation || {
          id: result.operation_id, instance_id: server.id, kind: "move-server",
          display_name: server.display_name, stage: "preparing_move",
        }, true);
      } catch (error) {
        toast(error.message, "err");
        submit.disabled = false;
      } finally {
        submitting = false;
      }
    }],
  ]);
  const submit = destination.closest(".modal").querySelector(".actions .btn.primary");
  const update = () => {
    const selected = targets.find((target) => String(target.id) === choices.value);
    preview.textContent = selected?.path || "";
    preview.hidden = !selected;
    submit.disabled = submitting || running || !selected;
  };
  choices.addEventListener("change", update);
  update();
}

function moveSelectedServers(servers) {
  if (!servers.length) return;
  const choices = el("select", { id: "bulk-server-destination", required: "" },
    el("option", { value: "" }, "Choose destination"),
    el("option", { value: "0" }, "Bonghos storage"),
    (S.serverDirectories || []).filter((dir) => dir.linked).map((dir) => el("option", { value: dir.id }, dir.path)));
  const field = el("div", { class: "field-row" }, el("label", { for: choices.id }, "Destination"), choices);
  modal("Move servers", [
    el("p", { class: "muted" }, `Move ${servers.length} selected ${servers.length === 1 ? "server" : "servers"}. Servers already in the destination are skipped.`),
    field,
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Move", "primary", async (close, event) => {
      if (!choices.value) return;
      const button = event.currentTarget;
      button.disabled = true;
      const destinationID = Number(choices.value);
      const errors = [];
      let moved = 0;
      for (const server of servers) {
        if ((destinationID && server.server_directory_id === destinationID) ||
            (!destinationID && !server.external_directory &&
             server.server_directory === `${defaultServerStoragePath(serverGameType(server))}/${server.slug}`)) continue;
        try {
          const response = await api(`/servers/${server.id}/move`, { method: "POST", json: { directory_id: destinationID } });
          watchServerOperation(response.operation || { id: response.operation_id, instance_id: server.id, kind: "move-server",
            display_name: server.display_name, stage: "preparing_move" });
          let operation;
          do {
            await new Promise((resolve) => setTimeout(resolve, 900));
            const list = await api(`/servers/${server.id}/operations`);
            operation = list.find((item) => item.id === response.operation_id);
            if (!operation) throw new Error("Could not find the move operation");
          } while (!operationDone(operation.stage));
          if (operation.stage !== "completed") throw new Error(operation.error || "Move failed");
          moved++;
        } catch (error) { errors.push(`${server.display_name}: ${error.message}`); }
      }
      close();
      if (errors.length) modal("Some servers could not be moved", errors.map((error) => el("p", {}, error)), [["Close", "ghost", (done) => done()]]);
      else toast(moved ? `Moved ${moved} ${moved === 1 ? "server" : "servers"}` : "Servers are already in that destination", "ok");
      await rerenderServerDirectories();
    }],
  ]);
  const button = field.closest(".modal").querySelector(".actions .btn.primary");
  button.disabled = true;
  choices.addEventListener("change", () => { button.disabled = !choices.value; });
}

function deleteSelectedServers(servers, afterDelete) {
  if (!servers.length) return;
  const linked = servers.filter((server) => server.external_directory).length;
  const deleteFiles = el("input", { type: "checkbox" });
  modal("Delete servers", [
    el("p", {}, `Delete ${servers.length} selected ${servers.length === 1 ? "server" : "servers"}? Backups are kept unless removed separately.`),
    linked ? el("p", { class: "muted" }, "Linked folders stay on disk and can be linked again manually.") : null,
    linked !== servers.length
      ? el("label", { class: "check-row" }, deleteFiles, linked ? " Also delete files for managed servers" : " Also delete the server files on disk")
      : null,
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Delete", "danger", async (close, event) => {
      event.currentTarget.disabled = true;
      const errors = [];
      let deleted = 0;
      for (const server of servers) {
        try {
          await api(`/servers/${server.id}?delete_files=${deleteFiles.checked && !server.external_directory}`, { method: "DELETE" });
          deleted++;
        } catch (error) { errors.push(`${server.display_name}: ${error.message}`); }
      }
      close();
      afterDelete();
      await rerenderServerDirectories();
      if (errors.length) modal("Some servers could not be deleted", errors.map((error) => el("p", {}, error)), [["Close", "ghost", (done) => done()]]);
      else toast(`Deleted ${deleted} ${deleted === 1 ? "server" : "servers"}`, "ok");
    }],
  ]);
}

function serverManagementButton(server, page, label, icon) {
  const button = el("button", {
    class: "btn ghost icon-button server-card-quick-action",
    type: "button",
    "aria-label": `${label} for ${server.display_name}`,
    onclick: () => {
      if (page === "files") {
        filePath = "";
        fileBrowseRoot = "project";
        fileEscapeAction = null;
        S.pendingFileOpen = null;
        S.pendingFilesPath = null;
      }
      navigate(page, { serverId: server.id, fromServers: true });
    },
  }, solarIcon(icon));
  return attachScreenCaption(button, label);
}

document.addEventListener("click", () => closeActionMenus());
document.addEventListener("scroll", (event) => {
  document.querySelectorAll(".action-menu:not([hidden])").forEach((menu) => {
    if (event.target === menu || menu.contains(event.target)) return;
    if (!menu.actionTrigger?.isConnected) closeActionMenu(menu);
    else positionActionMenu(menu, menu.actionTrigger);
  });
}, true);
window.addEventListener("resize", () => {
  document.querySelectorAll(".action-menu:not([hidden])").forEach((menu) => {
    if (menu.actionTrigger?.isConnected) positionActionMenu(menu, menu.actionTrigger);
    else closeActionMenu(menu);
  });
});

function serverDirectoryMenu(dir) {
  const options = dir.linked ? [
    ["Rescan", "refresh-linear", () => rescanServerDirectory(dir)],
    ["Unlink", "unlink-linear", () => unlinkServerDirectory(dir)],
  ] : [
    ["Relink", "folder-open-linear", () => linkServerDirectory(dir)],
    ["Dismiss", "close-linear", () => dismissServerDirectoryNotice(dir)],
  ];
  return overflowActionsMenu(`Actions for ${dir.path}`, options.map(([label, icon, click]) =>
    el("button", { class: `action-menu-item${["Unlink", "Dismiss"].includes(label) ? " danger" : ""}`, type: "button", role: "menuitem", onclick: click },
      solarIcon(icon), label)));
}

async function rerenderServerDirectories() {
  await refreshServers();
  if (S.page === "servers") await renderPage();
}

function directoryDiscoveryMessage(message, result) {
  const remaining = result.candidates?.length || 0;
  if (!remaining) return message;
  return `${message} ${remaining} server ${remaining === 1 ? "folder needs" : "folders need"} manual linking. Use Create Server → Existing folder on host.`;
}

async function rescanServerDirectory(dir) {
  try {
    const result = await api(`/server-directories/${dir.id}/discover`, { method: "POST" });
    rerenderServerDirectories();
    const added = result.added || 0;
    const message = added ? `Linked ${added} server ${added === 1 ? "folder" : "folders"}.` : "No new servers found.";
    toast(directoryDiscoveryMessage(message, result), "ok");
  } catch (error) { toast(error.message, "err"); }
}

async function dismissServerDirectoryNotice(dir) {
  try {
    await api(`/server-directories/${dir.id}/dismiss`, { method: "POST" });
    rerenderServerDirectories();
    toast("Notice dismissed", "ok");
  } catch (error) { toast(error.message, "err"); }
}

function linkServerDirectory(existing = null, preferredProject = null) {
  const path = el("input", { value: existing?.path || "", placeholder: pathHint("/mnt/HDD1/servers", "D:\\Servers"), autocomplete: "off", readonly: existing ? "" : null });
  let saving = false;
  modal(existing ? "Relink" : "Link directory", [
    el("p", { class: "muted" }, existing
      ? "Make this directory’s projects available again."
      : "Link a folder on host machine that contains all your server folders or folders you have previously unlinked"),
    el("div", { class: "field-row" }, el("label", {}, "Directory path", path)),
  ], [
    ["Cancel", "ghost", (close) => close()],
    [existing ? "Relink" : "Link directory", "primary", async (close) => {
      if (saving) return;
      const value = path.value.trim();
      if (!value) return toast("Enter a directory path.", "err");
      saving = true;
      try {
        const dir = await api("/server-directories", { method: "POST", json: { path: value, review_only: !!preferredProject } });
        if (!path.isConnected) { rerenderServerDirectories(); return; }
        close();
        rerenderServerDirectories();
        const message = existing ? "Directory relinked." : "Directory linked.";
        if (preferredProject) {
          toast(message, "ok");
          browseDirectoryProjects(dir, preferredProject);
        } else {
          toast(directoryDiscoveryMessage(message, dir), "ok");
        }
      } catch (error) { toast(error.message, "err"); }
      finally { saving = false; }
    }],
  ]);
}

function unlinkServerDirectory(dir) {
  confirmModal("Unlink directory?",
    `Bonghos will detach the projects in ${dir.path}. Their files, settings, and backup history are kept. Relink the directory to use those projects again.`,
    "Unlink", async () => {
      try {
        await api(`/server-directories/${dir.id}`, { method: "DELETE" });
        toast("Directory unlinked", "ok");
        rerenderServerDirectories();
      } catch (error) { toast(error.message, "err"); }
    }, true, "unlink-linear");
}

function chooseRelinkDirectory(project) {
  const dirs = (S.serverDirectories || []).filter((dir) => dir.linked);
  if (!dirs.length) return linkServerDirectory(null, project);
  const picker = el("select", {},
    ...dirs.map((dir) => el("option", { value: dir.id }, dir.path)),
    el("option", { value: "new" }, "Link another directory…"));
  modal(`Relink ${project.display_name}`, [
    el("p", { class: "muted" }, "Choose the parent directory where you moved this server."),
    el("div", { class: "field-row" }, el("label", {}, "Directory", picker)),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Continue", "primary", (close) => {
      const selected = dirs.find((dir) => String(dir.id) === picker.value);
      close();
      if (selected) browseDirectoryProjects(selected, project);
      else linkServerDirectory(null, project);
    }],
  ]);
}

function browseDirectoryProjects(dir, preferredProject) {
  const route = `/server-directories/${dir.id}/projects`;
  const status = el("p", { class: "hint", role: "status" }, "Finding server folders…");
  const folder = el("select", { disabled: "" });
  const project = el("select", { disabled: "" });
  const game = linkedGameSelect();
  const gameRow = el("div", { class: "field-row hidden" }, el("label", {}, "Game", game));
  const fields = el("div", { class: "hidden" },
    el("div", { class: "field-row" }, el("label", {}, "Server folder", folder)),
    el("div", { class: "field-row" }, el("label", {}, "Link as", project)), gameRow);
  const oldPath = el("p", { class: "hint mono server-directory-path" });
  const content = el("div", {},
    el("p", { class: "mono server-directory-path" }, dir.path),
    DEMO_MODE ? el("p", { class: "hint" }, "Demo folders are examples; no host files are accessed.") : null,
    status, fields, oldPath);
  let candidates = [], missing = [];
  let busy = true;
  let linkButton;
  function updateLinkButton() {
    if (linkButton) linkButton.disabled = busy || !folder.value || !project.value || (project.value === "new" && !game.value);
  }
  function updateProjectOptions() {
    oldPath.textContent = "";
    const candidate = candidates.find((entry) => entry.folder === folder.value);
    if (!candidate) {
      project.replaceChildren();
      project.disabled = true;
      gameRow.classList.add("hidden");
      updateLinkButton();
      return;
    }
    const suggested = candidate.suggested_project_ids || [];
    const options = [el("option", { value: "", disabled: "" }, "Choose how to link this folder"),
      el("option", { value: "new" }, "Link as a new server"),
      ...missing.map((item) => el("option", { value: item.id },
        `Relink ${item.display_name}${suggested.includes(item.id) ? " (matching name)" : ""}`))];
    project.replaceChildren(...options);
    project.disabled = false;
    const preferred = missing.find((item) => item.id === preferredProject.id);
    if (preferred) project.value = String(preferred.id);
    else if (suggested.length === 1) project.value = String(suggested[0]);
    else project.value = suggested.length ? "" : "new";
    game.value = candidate.server_type || "";
    updateOldPath();
    updateLinkButton();
  }
  function updateOldPath() {
    gameRow.classList.toggle("hidden", project.value !== "new");
    const original = missing.find((item) => String(item.id) === project.value);
    oldPath.textContent = original ? `Previous folder: ${original.path}` : "";
  }
  async function load() {
    busy = true;
    updateLinkButton();
    fields.classList.add("hidden");
    folder.disabled = true;
    project.disabled = true;
    status.textContent = "Finding server folders…";
    try {
      const data = await api(route);
      if (!content.isConnected) return;
      candidates = (data.candidates || []).sort((a, b) => a.folder.localeCompare(b.folder));
      missing = data.missing_projects || [];
      if (!candidates.length) {
        status.textContent = "No unregistered server folders found here.";
        return;
      }
      folder.replaceChildren(el("option", { value: "", disabled: "" }, "Choose a folder"),
        ...candidates.map((item) => el("option", { value: item.folder }, item.folder)));
      folder.value = "";
      folder.disabled = false;
      updateProjectOptions();
      status.textContent = "Choose the folder that contains the existing server.";
      fields.classList.remove("hidden");
    } catch (error) { if (content.isConnected) status.textContent = error.message; }
    finally { busy = false; updateLinkButton(); }
  }
  folder.addEventListener("change", updateProjectOptions);
  game.addEventListener("change", updateLinkButton);
  project.addEventListener("change", () => { updateOldPath(); updateLinkButton(); });
  modal("Find server folders", [content], [
    ["Done", "ghost", (close) => close()],
    ["Link server", "primary", async () => {
      if (busy || !candidates.length) return;
      if (!folder.value || !project.value) return toast("Choose a folder and how to link it.", "err");
      busy = true;
      updateLinkButton();
      const asNew = project.value === "new";
      try {
        const server = await api(route, { method: "POST", json: {
          folder: folder.value, project_id: asNew ? 0 : Number(project.value), confirm_new: asNew,
          server_type: asNew ? game.value : undefined,
        } });
        toast(asNew ? `Linked ${server.display_name}` : `Relinked ${server.display_name}`, "ok");
        rerenderServerDirectories();
        if (content.isConnected) await load();
      } catch (error) { toast(error.message, "err"); }
      finally { busy = false; updateLinkButton(); }
    }],
  ]);
  linkButton = content.closest(".modal").querySelector(".actions .btn.primary");
  updateLinkButton();
  load();
}

function linkedGameSelect() {
  return el("select", { "aria-label": "Game" },
    el("option", { value: "", disabled: "" }, "Choose a game"),
    ...SERVER_TYPES.map((type) => el("option", { value: type.id }, type.name)));
}

function changeLinkedGame(server) {
  const game = linkedGameSelect();
  game.value = server.server_type;
  let saving = false;
  modal("Correct game type", [
    el("p", { class: "muted" }, "Use this if Bonghos identified this linked server incorrectly. This does not convert the server."),
    el("div", { class: "field-row" }, el("label", {}, "Game", game)),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Save changes", "primary", async (close) => {
      if (saving || !game.value) return;
      saving = true;
      try {
        await api(`/servers/${server.id}/game`, { method: "PATCH", json: { server_type: game.value } });
        if (S.serverTargetId === server.id) S.serverTargetId = 0;
        S.serverType = serverGameType({ server_type: game.value });
        close();
        rerenderServerDirectories();
        toast("Game updated", "ok");
      } catch (error) { toast(error.message, "err"); }
      finally { saving = false; }
    }],
  ]);
}

function renameProject(server) {
  const name = el("input", { value: server.display_name, maxlength: "120", autocomplete: "off" });
  modal("Rename server", [
    el("p", { class: "muted" }, "Only the display name changes. The project slug and files stay unchanged."),
    el("div", { class: "field-row" }, el("label", {}, "Server name", name)),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Rename", "primary", async (close) => {
      try {
        const displayName = name.value.trim();
        if (!displayName) throw new Error("Enter a server name.");
        if (displayName === server.display_name) { close(); return; }
        const updated = await api(`/servers/${server.id}`, { method: "PATCH", json: { display_name: displayName } });
        close();
        toast(`Renamed server to ${updated.display_name}`, "ok");
        if (S.page !== "servers") await refreshServers();
        await renderPage();
      } catch (error) { toast(error.message, "err"); }
    }],
  ]);
  requestAnimationFrame(() => name.select());
}

function duplicateProject(server) {
  const name = el("input", { value: server.display_name + " Copy", maxlength: "120" });
  modal("Duplicate server", [
    el("p", { class: "muted" }, "The copy will be created beside this server. Autostart stays off."),
    el("div", { class: "field-row" }, el("label", {}, "New server name", name)),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Duplicate", "primary", async (close) => {
      try {
        const displayName = name.value.trim();
        if (!displayName) throw new Error("Enter a name for the duplicate.");
        await api(`/servers/${server.id}/duplicate`, { method: "POST", json: { display_name: displayName } });
        close();
        toast("Server duplication started", "ok");
        renderPage();
      } catch (error) { toast(error.message, "err"); }
    }],
  ]);
}

function resetWorld(server) {
  confirmModal("Reset world",
    `Reset the world for "${server.display_name}"? Bonghos creates a verified, protected safety backup of the full world scope first (including Paper Nether/End dimension folders), then removes it so Minecraft generates a new world on the next start. The server must be stopped.`,
    "Reset world", async () => {
      try {
        const result = await api(`/servers/${server.id}/world/reset`, { method: "POST", json: { confirm: true } });
        toast("World reset. Safety backup: " + (result.backup_id || "created"), "ok");
      } catch (error) { toast(error.message, "err"); }
    });
}

const SERVER_TYPES = [
  { id: "minecraft-java-modded", name: "Minecraft Java Modded", logo: "/minecraft-java-edition-logo.png", theme: "modded", badge: "Modded" },
  { id: "minecraft-java-vanilla", name: "Minecraft Java Vanilla", logo: "/minecraft-java-edition-logo.png", theme: "vanilla" },
  { id: "minecraft-java-paper", name: "Paper Minecraft Java", logo: "/minecraft-java-edition-logo.png", theme: "vanilla", badge: "Paper" },
  { id: "minecraft-bedrock-vanilla", name: "Minecraft Bedrock", logo: "/minecraft-bedrock-edition-logo.png", theme: "bedrock" },
  { id: "hytale", name: "Hytale", logo: "/hytale-logo.png", theme: "hytale" },
  { id: "terraria-vanilla", name: "Terraria", logo: "/terraria-logo.png", theme: "terraria" },
];

function serverGameType(server) {
  if (server.server_type === "minecraft-bedrock") return "minecraft-bedrock-vanilla";
  if (server.server_type === "terraria") return "terraria-vanilla";
  return server.server_type || "minecraft-java-modded";
}

async function pageServers(main, createServerIfEmpty = false) {
  const [, ops, failedOps] = await Promise.all([
    refreshServers(),
    api("/operations?active=true").catch(() => []),
    api("/operations?recent_failed=true").catch(() => []),
  ]);
  if (!main.isConnected || S.page !== "servers") return;
  const counts = new Map();
  for (const server of S.servers) {
    const type = serverGameType(server);
    counts.set(type, (counts.get(type) || 0) + 1);
  }
  const types = [{ id: "all", name: "All", mark: "All", theme: "other" }, ...SERVER_TYPES];
  if (DEMO_MODE && !SCREENSHOT_MODE) types.push({ id: "demo-placeholder", name: "Example game", mark: "E", theme: "other" });
  for (const id of counts.keys()) {
    if (!types.some((type) => type.id === id)) {
      types.push({ id, name: id.replaceAll("-", " "), mark: id[0].toUpperCase(), theme: "other" });
    }
  }
  if (!types.some((type) => type.id === S.serverType)) S.serverType = types[0].id;
  clearScreenCaption(main);
  main.innerHTML = "";
  const stateFor = (server) => S.serverStates[server.id]?.state || "unknown";
  const playerCounts = new Map();
  const playerCountNode = (server) => {
    const count = playerCounts.get(server.id);
    if (!can("server.players.view") || stateFor(server) !== "running") return null;
    return el("span", { class: "server-game-version", title: "Players online", "aria-label": count
      ? `${count.online} of ${count.max ?? "unknown"} players online` : "Player count unavailable" },
      solarIcon("users-group-rounded-linear"), count ? `${count.online}/${count.max ?? "-"}` : "-/-");
  };
  let portConflicts = new Map();
  const statusPill = (server, layout) => {
    const actualState = stateFor(server);
    const conflict = actualState === "crashed" ? portConflicts.get(server.id) : "";
    const blocked = ["stopped", "crashed"].includes(actualState) && (blockedServerStarts.has(server.id) || conflict);
    const state = S.serverCardRequests.get(server.id) || (blocked ? "blocked" : actualState);
    return serverStatusBadge(state, { title: state === "blocked" ? conflict : "", className: `server-card-status-${layout}` });
  };
  const quickAction = (server) => {
    const state = stateFor(server);
    const pending = S.serverCardRequests.get(server.id);
    const action = ["running", "restarting", "stopping"].includes(pending || state) ? "stop" : "start";
    if ((server.directory_missing && action === "start") || !can(`server.${action}`)) return null;
    const title = action === "start" ? "Start server" : "Stop server";
    const button = el("button", {
      class: "btn ghost icon-button server-card-quick-action",
      type: "button", "aria-label": `${capitalizeFirst(action)} ${server.display_name}`,
      onclick: async () => {
        if (S.serverCardRequests.has(server.id) || stateFor(server) !== state) return;
        const transition = action === "start" ? "starting" : "stopping";
        S.serverCardRequests.set(server.id, transition);
        S.updateServerCard?.(server.id);
        if (action === "stop") stopNotification(server);
        try {
          await api(`/servers/${server.id}/${action}`, { method: "POST", json: {} });
          if (action === "start") { blockedServerStarts.delete(server.id); startNotification(server); }
        } catch (error) {
          if (action === "start" && admissionConfirmRetry(error, async () => {
            try {
              await api(`/servers/${server.id}/start`, { method: "POST", json: { confirm_admission: true } });
              blockedServerStarts.delete(server.id);
              startNotification(server);
            } catch (retryError) { toast(startupErrorMessage(retryError), "err"); }
          })) return;
          if (action === "start" && isPortConflict(error)) blockedServerStarts.add(server.id);
          if (action === "stop") stopNotifications.delete(String(server.id));
          toast(action === "start" ? startupErrorMessage(error) : error.message, "err");
        } finally {
          const previous = S.serverStates[server.id];
          const status = await api(`/servers/${server.id}/status`).catch(() => null);
          if (S.serverStates[server.id] === previous) applyServerCardStatus(status);
          S.serverCardRequests.delete(server.id);
          S.updateServerCard?.(server.id);
        }
      },
    }, pending || ["starting", "stopping"].includes(state)
      ? lifecycleLoadingIcon()
      : solarIcon(action === "start" ? "power-linear" : "stop-linear", `server-card-action-${action}`));
    button.disabled = !!pending || !["running", "restarting", "stopped", "crashed"].includes(state);
    return attachScreenCaption(button, title);
  };
  let selectingServers = false;
  let selectionBar;
  const selectedServers = new Set();
  let visibleServers = [];
  const updateSelection = () => {
    if (!selectionBar) return;
    selectionBar.hidden = !selectingServers;
    selectionBar.querySelector("strong").textContent = `Selected ${selectedServers.size}`;
    selectionBar.querySelectorAll(".server-bulk-action").forEach((button) => { button.disabled = !selectedServers.size; });
  };
  const setSelectingServers = (enabled) => {
    selectingServers = enabled;
    if (!enabled) selectedServers.clear();
    serverSelectionEscapeAction = enabled ? () => {
      if (!selectionBar?.isConnected || !selectingServers) return false;
      setSelectingServers(false);
      return true;
    } : null;
    updateSelection();
    draw(search.value.trim().toLowerCase());
  };
  const syncSelectedServer = (server, checked) => {
    if (checked) selectedServers.add(server.id);
    else selectedServers.delete(server.id);
    cardsHost.querySelectorAll(`[data-selection-id="${server.id}"]`).forEach((input) => { input.checked = checked; });
    updateSelection();
  };
  const selectionInput = (server) => selectingServers ? el("input", {
    class: "server-selection-input", type: "checkbox", checked: selectedServers.has(server.id) ? "" : null,
    "data-selection-id": server.id, "aria-label": `Select ${server.display_name}`,
    onchange: (event) => syncSelectedServer(server, event.currentTarget.checked),
  }) : null;
  const serverCard = (server) => el("div", {
    class: "card server-card" + (server.id === S.selectedServerId ? " is-selected" : ""), id: `server-card-${server.id}`,
    onclick: (event) => {
      if (event.defaultPrevented || event.target.closest("a, button, input, [role='menu']")) return;
      if (selectingServers) {
        syncSelectedServer(server, !selectedServers.has(server.id));
      } else openServerOverview(server);
    },
  },
    serverCardIcon(server),
    el("span", { class: "server-card-mobile-status-group" }, statusPill(server, "mobile"), selectionInput(server)),
    el("div", { class: "server-card-body" },
      el("div", { class: "toolbar compact" },
        el("strong", {}, el("a", {
          class: "server-card-name", href: "#overview",
          onclick: (event) => {
            event.preventDefault();
            if (selectingServers) {
              syncSelectedServer(server, !selectedServers.has(server.id));
            } else openServerOverview(server);
          },
        }, server.display_name)),
        server.directory_missing ? el("span", { class: "tag warn" }, "Folder unavailable") : "",
        el("div", { class: "spacer" }),
        el("span", { class: "server-card-desktop-status-group" }, statusPill(server, "desktop"), selectionInput(server))),
      el("div", { class: "muted mono" }, server.slug),
      el("div", { class: "server-card-summary" }, serverVersionSummary(server, playerCountNode(server))),
      el("div", { class: "row-actions action-row-spaced server-card-actions" },
        el("div", { class: "spacer" }),
        el("span", { class: "server-card-runtime-action" }, quickAction(server)),
        can("server.backups.view")
          ? serverManagementButton(server, "backups", "Backups", "archive-linear") : "",
        can("server.schedules.manage")
          ? serverManagementButton(server, "schedules", "Schedules", "calendar-linear") : "",
        !server.directory_missing && can("server.files.manage")
          ? serverManagementButton(server, "files", "Files", "folder-with-files-linear") : "",
        !server.directory_missing && can("server.configuration.manage")
          ? serverManagementButton(server, "configuration", "Configuration", "tuning-2-linear") : "",
        serverActionsMenu(server))));
  const cardsHost = el("div", { class: "server-directory-groups", id: "server-directory-groups" });
  const directories = S.serverDirectories || [];
  let filterMode = "running-first";
  const byName = (a, b) => String(a.display_name || "").localeCompare(String(b.display_name || ""), undefined, { sensitivity: "base", numeric: true });
  const draw = (query = "") => {
    const selected = types.find((type) => type.id === S.serverType) || types[0];
    let visible = S.servers.filter((server) => (selected.id === "all" || serverGameType(server) === selected.id) && recordMatchesSearch(server, query));
    if (filterMode === "running-only") visible = visible.filter((server) => stateFor(server) === "running");
    if (filterMode === "stopped-only") visible = visible.filter((server) => stateFor(server) === "stopped");
    if (filterMode === "external-only") visible = visible.filter((server) => server.external_directory);
    if (filterMode === "managed-only") visible = visible.filter((server) => !server.external_directory);
    visible.sort((a, b) => {
      if (filterMode === "name-desc") return -byName(a, b);
      if (filterMode === "running-first") return Number(stateFor(b) === "running") - Number(stateFor(a) === "running") || byName(a, b);
      if (filterMode === "created-newest") return (Date.parse(b.created_at) || 0) - (Date.parse(a.created_at) || 0) || byName(a, b);
      if (filterMode === "created-oldest") return (Date.parse(a.created_at) || 0) - (Date.parse(b.created_at) || 0) || byName(a, b);
      if (filterMode === "game-version") return String(a.game_version || a.minecraft_version || "").localeCompare(String(b.game_version || b.minecraft_version || ""), undefined, { sensitivity: "base", numeric: true }) || byName(a, b);
      if (filterMode === "game-version-desc") return String(b.game_version || b.minecraft_version || "").localeCompare(String(a.game_version || a.minecraft_version || ""), undefined, { sensitivity: "base", numeric: true }) || byName(a, b);
      if (filterMode === "modloader") return String(a.modloader || "").localeCompare(String(b.modloader || ""), undefined, { sensitivity: "base" }) || String(a.modloader_version || "").localeCompare(String(b.modloader_version || ""), undefined, { numeric: true }) || byName(a, b);
      if (filterMode === "modloader-desc") return String(b.modloader || "").localeCompare(String(a.modloader || ""), undefined, { sensitivity: "base" }) || String(b.modloader_version || "").localeCompare(String(a.modloader_version || ""), undefined, { numeric: true }) || byName(a, b);
      return byName(a, b);
    });
    visibleServers = visible;
    const groups = [];
    const builtIn = visible.filter((server) => !server.external_directory);
    const standalone = visible.filter((server) => server.external_directory && !server.server_directory_id);
    const section = (title, subtitle, servers, empty, actions = null, members = servers) => {
      const identity = [el("h2", {}, title), subtitle ? el("span", { class: "muted mono" }, subtitle) : null];
      const selectGroup = () => {
        const select = members.some((server) => !selectedServers.has(server.id));
        for (const server of members) {
          if (select) selectedServers.add(server.id);
          else selectedServers.delete(server.id);
        }
        draw(search.value.trim().toLowerCase());
      };
      return el("section", { class: "server-directory-group" },
        el("div", { class: "server-directory-heading" },
          selectingServers && members.length
            ? el("button", { class: "server-directory-select", type: "button",
              "aria-label": `Toggle selection for ${title}${subtitle ? " " + subtitle : ""}`,
              "aria-pressed": String(members.every((server) => selectedServers.has(server.id))), onclick: selectGroup }, identity)
            : el("div", {}, identity),
          actions),
        servers.length ? el("div", { class: "grid cols-2" }, ...servers.map(serverCard)) : el("p", { class: "muted" }, empty));
    };
    const filtered = !!query || filterMode.endsWith("-only");
    const showStorage = selected.id === "minecraft-java-modded" || selected.id === "all";
    const addBuiltInGroups = (type, showEmpty = false) => {
      const defaultPath = defaultServerStoragePath(type.id);
      const folder = (server) => type.id === "terraria-vanilla"
        ? server.server_directory?.replace(/\/[^/]+$/, "") || defaultPath
        : defaultPath;
      const members = S.servers.filter((server) => !server.external_directory && serverGameType(server) === type.id);
      const byFolder = new Map();
      for (const server of builtIn) {
        if (serverGameType(server) !== type.id) continue;
        const path = folder(server);
        if (!byFolder.has(path)) byFolder.set(path, []);
        byFolder.get(path).push(server);
      }
      for (const [path, servers] of byFolder) {
        groups.push(section(type.name, path, servers, "", null,
          members.filter((server) => folder(server) === path)));
      }
      if (showEmpty && !byFolder.size) {
        groups.push(section(type.name, defaultPath, [], `No ${type.name} servers yet.`));
      }
    };
    if (selected.id === "all") {
      for (const type of types) {
        if (type.id !== "all") addBuiltInGroups(type);
      }
      if (!groups.length && !filtered && !visible.length) groups.push(section("Servers", "", [], "No servers yet."));
    } else {
      addBuiltInGroups(selected, !filtered);
    }
    for (const dir of directories) {
      const servers = visible.filter((server) => server.server_directory_id === dir.id);
      if (!servers.length && (!showStorage || (filtered && !(query && String(dir.path || "").toLowerCase().includes(query))))) continue;
      groups.push(section(dir.linked ? "Linked" : "Unlinked", dir.path, servers,
        dir.linked ? (filtered ? "No matching servers." : "No servers linked here yet.") : "Relink this directory to restore its projects. This notice remains visible for 24 hours after unlinking.",
        can("server.import.manage") ? serverDirectoryMenu(dir) : null,
        S.servers.filter((server) => server.server_directory_id === dir.id)));
    }
    if (standalone.length) groups.push(section("Individually linked servers", "", standalone, "", null,
      S.servers.filter((server) => server.external_directory && !server.server_directory_id)));
    const empty = S.serversError && !S.servers.length ? "Servers unavailable."
      : selected.id === "all" ? (S.servers.length ? "No matching servers." : "No servers yet.")
      : counts.get(selected.id) ? "No matching servers." : `No ${selected.name} servers yet.`;
    clearScreenCaption(cardsHost);
    cardsHost.replaceChildren(...(groups.length ? groups : [el("p", { class: "muted" }, empty)]));
    updateSelection();
  };
  const search = pageSearchInput("servers", draw);
  const filter = pageFilterMenu("Filter servers", [
    ["name-asc", "Name: A-Z"],
    ["name-desc", "Name: Z-A"],
    ["running-first", "Running servers first"],
    ["created-newest", "Created: Newest"],
    ["created-oldest", "Created: Oldest"],
    ["game-version", "Game version: Ascending"],
    ["game-version-desc", "Game version: Descending"],
    ["modloader", "Modloader: A-Z"],
    ["modloader-desc", "Modloader: Z-A"],
    ["running-only", "Running servers only"],
    ["stopped-only", "Stopped servers only"],
    ["external-only", "External links only"],
    ["managed-only", "Bonghos storage only"],
  ], (value) => { filterMode = value; draw(search.value.trim().toLowerCase()); }, filterMode);
  S.updateServerCard = (id) => {
    if (S.page !== "servers" || !cardsHost.isConnected) return;
    if (S.serverStates[id]?.state !== "running") playerCounts.delete(id);
    if (["running-only", "stopped-only", "running-first"].includes(filterMode)) {
      draw(search.value.trim().toLowerCase());
      return;
    }
    const card = document.getElementById(`server-card-${id}`);
    const server = S.servers.find((entry) => entry.id === id);
    if (!card || !server) return;
    for (const layout of ["mobile", "desktop"]) {
      card.querySelector(`.server-card-status-${layout}`).replaceWith(statusPill(server, layout));
    }
    const button = quickAction(server);
    const runtimeAction = card.querySelector(".server-card-runtime-action");
    clearScreenCaption(runtimeAction);
    runtimeAction.replaceChildren(...(button ? [button] : []));
    card.querySelector(".server-card-summary").replaceChildren(serverVersionSummary(server, playerCountNode(server)));
  };
  const selectedList = () => S.servers.filter((server) => selectedServers.has(server.id));
  const bulkMove = () => moveSelectedServers(selectedList());
  const bulkDelete = () => deleteSelectedServers(selectedList(), () => setSelectingServers(false));
  selectionBar = el("div", { class: "file-selection-bar server-selection-bar", hidden: "" },
    el("strong", { class: "file-selection-count" }, "Selected 0"),
    can("server.import.manage") ? el("button", { class: "btn ghost small server-bulk-action", type: "button", disabled: "", onclick: bulkMove },
      solarIcon("folder-open-linear"), "Move") : null,
    can("server.import.manage") ? el("button", { class: "btn danger small server-bulk-action", type: "button", disabled: "", onclick: bulkDelete },
      solarIcon("trash-bin-trash-linear"), "Delete") : null,
    el("button", { class: "file-selection-close", type: "button", "aria-label": "Exit selection mode",
      onclick: () => setSelectingServers(false) }, solarIcon("close-linear")));
  const menu = overflowActionsMenu("Server page actions", [
    el("button", { class: "action-menu-item", type: "button", role: "menuitem",
      onclick: () => setSelectingServers(!selectingServers) }, solarIcon("check-circle-linear"), "Select"),
    ...(can("server.import.manage") ? [el("button", { class: "action-menu-item", type: "button", role: "menuitem",
      onclick: () => linkServerDirectory() }, solarIcon("folder-open-linear"), "Link directory")] : []),
  ], "server-page-menu");
  attachScreenCaption($(".action-menu-trigger", menu), "More actions");
  const actions = [el("div", { class: "row-actions server-page-actions" },
    can("server.import.manage") ? el("button", { class: "btn primary", onclick: () => createServerWizard(S.serverType) }, "Create Server") : null,
    menu)];
  const typeStrip = el("div", { class: "server-type-strip", role: "group", "aria-label": "Server types" },
    ...types.map((type) => {
      const count = type.id === "all" ? S.servers.length : counts.get(type.id) || 0;
      const label = `${type.name}, ${count} ${count === 1 ? "server" : "servers"}`;
      return attachScreenCaption(el("button", {
        type: "button", class: `server-type-card${type.logo ? " has-art" : ""}`, "data-server-type": type.id,
        "aria-label": label,
        "aria-controls": "server-directory-groups", "aria-pressed": "false",
        onclick: () => {
          if (S.serverType === type.id) return;
          S.serverType = type.id;
          syncServerTypes();
          draw(search.value.trim().toLowerCase());
        },
      },
      el("span", { class: `server-type-art ${type.theme}`, "aria-hidden": "true" }, type.mark),
      el("span", { class: "server-type-badges", "aria-hidden": "true" },
        type.badge ? el("span", { class: "server-type-badge" }, type.badge) : null,
        el("span", { class: "server-type-badge server-type-count" }, count)),
      type.logo ? el("img", { class: "server-type-logo", src: type.logo, alt: "", draggable: "false",
          onload: (e) => e.currentTarget.closest(".server-type-card")?.classList.add("logo-loaded"),
          onerror: (e) => e.currentTarget.closest(".server-type-card")?.classList.add("logo-failed") }) : null,
      type.id === "all" ? null : el("strong", { class: "server-type-name" }, type.name)), type.name);
    }));
  function syncServerTypes() {
    for (const card of typeStrip.children) {
      card.setAttribute("aria-pressed", String(card.dataset.serverType === S.serverType));
    }
  }
  const activeVisibleOps = (ops || []).filter((op) => op.stage !== "update_review" && !browserUploadOwnsProgress(op));
  const visibleOps = [...activeVisibleOps,
    ...(failedOps || []).filter((op) => !failedSetupDismissed(op) &&
      !activeVisibleOps.some((active) => active.id === op.id))];
  for (const id of [...activeOperations.keys()]) {
    if (!String(id).startsWith("browser-upload-") && !(ops || []).some((op) => op.id === id)) {
      activeOperations.delete(id);
    }
  }
  for (const op of visibleOps) trackActiveOperation(op);
  for (const op of ops || []) {
    if (op.stage === "update_review") activeOperations.delete(op.id);
  }
  main.append(
    pageHeader("Servers", null, [
      el("div", { class: "page-search-filter-controls" }, search, filter),
      ...actions,
    ], overviewBackButton(), "mobile-header-action-row"),
    el("div", { id: "ops-host" },
      ...browserUploadCards.values(), ...visibleOps.map((op) => opCard(op))),
    ...(S.serversError ? [el("div", { class: "alert danger servers-error", role: "alert" },
      el("span", {}, S.servers.length
        ? `Could not refresh servers. Showing the last loaded list. ${S.serversError}`
        : `Could not load servers. ${S.serversError}`),
      el("button", { class: "btn ghost small", type: "button",
        onclick: () => renderPage() }, "Retry"))] : []),
    typeStrip,
    selectionBar,
    cardsHost);
  for (const op of ops || []) {
    if (op.kind === "move-server" || isUpdateOperation(op)) watchServerOperation(op);
  }
  for (const server of S.servers) {
    if (serverGameType(server) === "hytale") showHytaleUpdate(server.id, S.serverStates[server.id]?.hytale_update);
  }
  const nextExpiry = directories.filter((dir) => !dir.linked && dir.unlinked_at)
    .map((dir) => Date.parse(dir.unlinked_at) + 24 * 60 * 60 * 1000)
    .filter((expiry) => Number.isFinite(expiry))
    .sort((a, b) => a - b)[0];
  if (nextExpiry !== undefined) {
    setTimeout(() => {
      if (main.isConnected && S.page === "servers") renderPage();
    }, Math.min(Math.max(60000, nextExpiry - Date.now() + 100), 2147483647));
  }
  syncServerTypes();
  const selectedCard = typeStrip.querySelector('[aria-pressed="true"]');
  const overhang = selectedCard.getBoundingClientRect().right - typeStrip.getBoundingClientRect().right;
  if (overhang > 0) typeStrip.scrollLeft += overhang + 4;
  draw();
  if (createServerIfEmpty && !S.servers.length && !S.serversError && can("server.import.manage")) {
    createServerWizard(S.serverType, main);
  }
  const refreshPlayerCounts = async () => {
    if (!cardsHost.isConnected || S.page !== "servers" || !can("server.players.view")) return;
    const running = S.servers.filter((server) => stateFor(server) === "running" &&
      ["minecraft-java-modded", "minecraft-java-vanilla", "minecraft-java-paper", "minecraft-bedrock-vanilla", "hytale", "terraria-vanilla"].includes(serverGameType(server)));
    await Promise.all(running.map(async (server) => {
      const [result, overview] = await Promise.all([
        api(`/servers/${server.id}/players`).catch(() => null),
        api(`/servers/${server.id}/overview`).catch(() => null),
      ]);
      if (!cardsHost.isConnected || S.page !== "servers") return;
      if (result && (result.players == null || Array.isArray(result.players))) {
        const rawMax = String(overview?.max_players ?? "").trim();
        const max = /^\d+$/.test(rawMax) ? Number(rawMax) : null;
        playerCounts.set(server.id, { online: (result.players || []).filter((player) => player.online).length, max });
      } else playerCounts.delete(server.id);
      S.updateServerCard?.(server.id);
    }));
    if (cardsHost.isConnected && S.page === "servers") setTimeout(refreshPlayerCounts, 15000);
  };
  void refreshPlayerCounts();
  let portCheckVersion = 0;
  S.refreshServerPortConflicts = async () => {
    if (!cardsHost.isConnected || S.page !== "servers") return;
    const version = ++portCheckVersion;
    const crashed = S.servers.filter((server) => stateFor(server) === "crashed" && !server.directory_missing);
    const hasRunningPorts = Object.values(S.serverStates).some(
      (status) => status.state === "running" && status.detail?.endpoints?.length);
    const results = hasRunningPorts ? await Promise.all(crashed.map(async (server) => {
      const overview = await api("/servers/" + server.id + "/overview").catch(() => null);
      return [server.id, overview?.state === "crashed" ? overview.endpoints || [] : []];
    })) : [];
    if (!cardsHost.isConnected || S.page !== "servers" || version !== portCheckVersion) return;
    const previous = portConflicts;
    portConflicts = new Map(results.map(([id, endpoints]) => [id, overlappingServerPort(id, endpoints)]));
    for (const id of new Set([...previous.keys(), ...portConflicts.keys()])) {
      if ((previous.get(id) || "") !== (portConflicts.get(id) || "")) S.updateServerCard?.(id);
    }
  };
  void S.refreshServerPortConflicts();
  activatePendingServerTarget();
}

function activatePendingServerTarget() {
  if (S.page !== "servers" || S.serverTargetId == null) return false;
  const target = document.getElementById(`server-card-${S.serverTargetId}`);
  if (!target) return false;
  S.serverTargetId = null;
  activateNavigationTarget(target, "servers");
  return true;
}

const operationCardUpdates = new WeakMap();
const browserUploadCards = new Map();
const watchedServerOperations = new Map();
const operationDone = (stage) => ["completed", "failed", "cancelled"].includes(stage);
const isUpdateOperation = (op) => op.kind === "update-server" || op.kind === "rollback-server-update";

function browserUploadOwnsProgress(op) {
  if (!browserUploadCards.has(op.upload_key)) return false;
  if (["queued", "receiving_upload"].includes(op.stage)) return true;
  removeBrowserUpload(op.upload_key);
  return false;
}

function removeBrowserUpload(key) {
  const card = browserUploadCards.get(key);
  if (!card) return;
  clearScreenCaption(card);
  card.remove();
  browserUploadCards.delete(key);
  activeOperations.delete(card.dataset.op);
  renderGlobalOpsTray();
}

const isSetupOperation = (op) => /^(install-|import-)/.test(op?.kind || "") || op?.kind === "duplicate-server";
const failedSetupDismissalKey = () =>
  `bonghos.dismissedFailedSetup.${S.me?.id ?? S.me?.username ?? "account"}`;
function dismissedFailedSetup() {
  try {
    const stored = JSON.parse(localStorage.getItem(failedSetupDismissalKey()) || "{}");
    const now = Date.now();
    return Object.fromEntries(Object.entries(stored).filter(([, expiry]) => Number(expiry) > now));
  } catch { return {}; }
}
function failedSetupDismissed(op) {
  return isSetupOperation(op) && ["failed", "cancelled"].includes(op.stage) &&
    !!dismissedFailedSetup()[op.id];
}
function dismissFailedSetup(id) {
  try {
    const dismissed = dismissedFailedSetup();
    dismissed[id] = Date.now() + 7 * 24 * 60 * 60 * 1000;
    localStorage.setItem(failedSetupDismissalKey(), JSON.stringify(dismissed));
  } catch {}
}

function watchServerOperation(op, reveal = false) {
  trackActiveOperation(op);
  if (!op?.id || !S.me || S.page !== "servers" || operationDone(op.stage) || op.stage === "update_review") return;
  const host = $("#ops-host");
  let card = host?.querySelector(`[data-op="${CSS.escape(op.id)}"]`);
  if (!card && host) {
    card = opCard(op);
    host.prepend(card);
  } else if (card && isUpdateOperation(op) && !reveal) {
    operationCardUpdates.get(card)?.(op);
  }
  if (reveal && card) card.scrollIntoView({ block: "nearest" });
  const current = watchedServerOperations.get(op.id);
  if (current) {
    if (isUpdateOperation(op) && !reveal) current.revision++;
    return;
  }
  const watch = { revision: 0, missing: 0, failures: 0 };
  watchedServerOperations.set(op.id, watch);

  const poll = async () => {
    if (watchedServerOperations.get(op.id) !== watch) return;
    if (!S.me || S.page !== "servers") {
      watchedServerOperations.delete(op.id);
      return;
    }
    const revision = watch.revision;
    let snapshots;
    try {
      snapshots = await api(`/servers/${op.instance_id}/operations`);
      watch.failures = 0;
    } catch (error) {
      // A deleted project or a persistent failure must not poll forever,
      // and must not leave stale progress in the card or tray.
      if (error.status === 404 || ++watch.failures >= 5) {
        watchedServerOperations.delete(op.id);
        activeOperations.delete(op.id);
        renderGlobalOpsTray();
        const stale = $("#ops-host")?.querySelector(`[data-op="${CSS.escape(op.id)}"]`);
        if (stale) { clearScreenCaption(stale); stale.remove(); }
        // A 404 means the instance itself is gone, for example a
        // failed setup removed its unpublished project before this
        // poll saw the terminal stage. Reload so recent_failed can
        // show the failure card instead of dropping it silently.
        // Ordinary failures do not reload: the active list may
        // still carry the operation, and re-watching it with a
        // fresh failure counter would rebuild the page in a loop.
        if (error.status === 404 && S.me && S.page === "servers") renderPage();
        return;
      }
      setTimeout(poll, 900);
      return;
    }
    // A live update can arrive while an older snapshot is still in flight.
    if (watchedServerOperations.get(op.id) !== watch) return;
    if (watch.revision !== revision) {
      setTimeout(poll, 900);
      return;
    }
    const next = snapshots?.find((snapshot) => snapshot.id === op.id);
    if (next && (operationDone(next.stage) || next.stage === "update_review")) {
      if (next.stage === "completed" || (isUpdateOperation(next) && next.stage === "failed")) await rerenderServerDirectories();
      watchedServerOperations.delete(op.id);
      if (S.me) updateOperation(next, "server_operation_snapshot");
      return;
    }
    if (next) {
      watch.missing = 0;
      updateOperation(next, "server_operation_snapshot");
    } else if (++watch.missing >= 3) {
      // The operation is no longer listed for this server, for example
      // because a failed setup removed its unpublished project. Drop
      // the stale card; a failed setup reappears via recent_failed.
      watchedServerOperations.delete(op.id);
      activeOperations.delete(op.id);
      renderGlobalOpsTray();
      const stale = $("#ops-host")?.querySelector(`[data-op="${CSS.escape(op.id)}"]`);
      if (stale) { clearScreenCaption(stale); stale.remove(); }
      if (S.page === "servers") renderPage();
      return;
    }
    setTimeout(poll, 900);
  };
  setTimeout(poll, 250);
}

function opCard(op, { abortPreparation = null, cancelUpload = null } = {}) {
  const moving = op.kind === "move-server";
  const hytaleUpdate = op.kind === "hytale-update";
  const updating = hytaleUpdate || isUpdateOperation(op);
  const rollback = op.kind === "rollback-server-update";
  const name = el("strong", { class: "operation-name" });
  const stage = el("span", { class: "operation-stage", role: "status" });
  const percent = el("span", { class: "muted", "aria-hidden": "true" });
  const spinner = el("span", { class: "operation-spinner", "aria-hidden": "true", hidden: "" });
  const state = el("div", { class: "operation-state", tabindex: "0" }, spinner, stage, percent);
  const artwork = el("div", { class: "operation-artwork", "aria-hidden": "true" });
  const fill = el("div");
  const bar = el("div", { class: "progress", role: "progressbar",
    "aria-label": moving ? "Server transfer progress" : rollback ? "Server rollback progress"
      : updating ? "Server update progress" : "Operation progress" }, fill);
  const sizes = el("span");
  const speed = el("span");
  const metrics = el("div", { class: "operation-metrics muted" }, sizes, speed);
  const error = el("div", { class: "error" });
  let current = op;
  let pending = false;
  let iconSource;
  const action = async (button, path, options) => {
    if (pending) return;
    pending = true;
    button.setAttribute("aria-busy", "true");
    clearScreenCaption(button);
    try {
      const url = hytaleUpdate
        ? `/servers/${op.instance_id}/hytale-update/${path}`
        : `/operations/${encodeURIComponent(current.id)}/${path}`;
      const result = await api(url, options);
      if (hytaleUpdate) showHytaleUpdate(op.instance_id, result);
      else if (result?.id) apply(result);
    } catch (err) {
      toast(err.message, "err");
    } finally {
      pending = false;
      button.removeAttribute("aria-busy");
    }
  };
  const pause = el("button", { class: "btn ghost icon-button", type: "button",
    onclick: () => action(pause, "download", { method: "PUT", json: { paused: !current.download_paused } }) });
  attachScreenCaption(pause, () => pause.getAttribute("aria-label"));
  const cancel = attachScreenCaption(el("button", { class: "btn ghost icon-button", type: "button", "aria-label": "Cancel download",
    onclick: () => {
      if (pending) return;
      if (abortPreparation) return abortPreparation();
      if (cancelUpload) return cancelUpload();
      const send = () => action(cancel, "cancel", { method: "POST", json: {} });
      if (hytaleUpdate && current.stage === "staged") {
        confirmModal("Discard update", "Discard this downloaded Hytale update?", "Discard update", send);
      } else {
        void send();
      }
    } }, solarIcon("close-linear")),
    () => cancel.getAttribute("aria-label"));
  const dismiss = attachScreenCaption(el("button", { class: "btn ghost icon-button", type: "button",
    "aria-label": "Dismiss failed setup",
    onclick: () => {
      dismissFailedSetup(current.id);
      clearScreenCaption(card);
      card.remove();
    } }, solarIcon("close-linear")), "Dismiss failed setup");
  const applyUpdate = hytaleUpdate ? attachScreenCaption(el("button", {
    class: "btn primary icon-button operation-apply", type: "button", "aria-label": "Apply update",
    onclick: () => {
      if (pending || current.stage !== "staged") return;
      confirmHytaleUpdate(name.textContent, current.version, () => {
        if (current.stage === "staged") return action(applyUpdate, "apply", { method: "POST", json: {} });
      });
    },
  }, solarIcon("check-linear")), "Apply update") : null;
  const signIn = op.kind === "install-hytale" ? attachScreenCaption(el("button", {
    class: "btn primary icon-button", type: "button", "aria-label": "Sign in to download Hytale",
    onclick: () => showHytaleDownload(op.id),
  }, solarIcon("key-linear")), "Sign in to download Hytale") : null;
  const controls = el("div", { class: "operation-controls" }, signIn, pause, cancel, dismiss, applyUpdate);
  const card = el("div", { class: "card list-card operation-card transfer-pixels"
    + (updating ? " operation-update" : ""), "data-op": op.id },
    artwork, el("div", { class: "operation-body" },
      name, state, el("div", { class: "operation-progress-row" }, bar, metrics), error),
    controls);

  function apply(next) {
    const sameStage = current.stage === next.stage;
    current = next;
    if (abortPreparation && next.id) card.dataset.op = next.id;
    const downloading = next.stage === "downloading";
    const paused = downloading && next.download_paused;
    const finished = operationDone(next.stage);
    const checking = (updating || cancelUpload) && ["resolving_source", "verifying_download", "verifying_update_backup", "validating_installation"].includes(next.stage);
    const total = checking ? 0 : Number(next.total_bytes) || 0;
    const done = checking ? 0 : Number(next.bytes_processed) || 0;
    const knownTotal = total > 0;
    const pct = knownTotal ? Math.max(0, Math.min(100, hytaleUpdate && Number.isFinite(next.percentage) ? next.percentage : done / total * 100)) : 0;
    const serverID = next.instance_id || op.instance_id;
    const server = serverID ? S.servers.find((entry) => entry.id === serverID) : null;
    const kinds = { "install-hytale": "Hytale", "install-vanilla-java": "Minecraft Java", "install-bedrock": "Minecraft Bedrock", "install-terraria": "Terraria", "import-url": "Server archive" };
    const gameTypes = { "install-hytale": "hytale", "install-vanilla-java": "minecraft-java-vanilla", "install-paper": "minecraft-java-paper", "install-modded-loader": "minecraft-java-modded", "install-bedrock": "minecraft-bedrock-vanilla", "install-terraria": "terraria-vanilla" };
    const fallbackType = next.detail?.server_type || op.detail?.server_type || gameTypes[next.kind] || "other";
    const nextIconSource = server
      ? `${server.id}:${server.icon_revision}:${server.demo_icon}:${serverGameType(server)}`
      : fallbackType;
    if (iconSource !== nextIconSource) {
      artwork.replaceChildren(serverCardIcon(server || { server_type: fallbackType }, { fallbackOnly: !server }));
      iconSource = nextIconSource;
    }
    const titles = { awaiting_authorization: "Sign in to Hytale", receiving_upload: cancelUpload ? "Uploading" : "Receiving files", verifying_download: "Verifying",
      validating_installation: "Checking files", moving_to_destination: next.kind === "duplicate-server" ? "Copying" : moving ? "Moving" : "Installing",
      detecting_server_root: "Finding files", detecting_startup_script: "Checking startup",
      detecting_java: "Checking Java", detecting_jvm_configuration: "Checking JVM",
      preparing_move: "Preparing", copying_move: "Copying", finalizing_move: "Finalizing",
      preparing_update: "Preparing", copying_update_source: "Copying", stopping_for_update: "Stopping",
      preparing_backup: "Preparing backup", archiving: "Creating backup",
      verifying: "Verifying backup", backing_up_update: "Backing up", verifying_update_backup: "Verifying backup",
      applying_update: rollback ? "Rolling back" : "Updating", finalizing_update: "Finalizing",
      starting_after_update: "Starting", staged: "Ready to apply" };
    if (updating) Object.assign(titles, { receiving_upload: "Uploading", resolving_source: "Checking release",
      verifying_download: "Verifying", validating_installation: "Checking files" });
    name.textContent = next.display_name || server?.display_name || next.detail?.display_name ||
      op.display_name || kinds[next.kind] || (next.kind || "Operation").replace(/[-_]/g, " ");
    name.title = name.textContent;
    const stageLabel = paused ? "Paused" : titles[next.stage] || next.stage.replace(/_/g, " ").replace(/^./, char => char.toUpperCase());
    if (stage.textContent !== stageLabel) stage.textContent = stageLabel;
    const staged = next.stage === "staged";
    bar.classList.toggle("indeterminate", !knownTotal && !paused && !finished && !staged);
    bar.classList.toggle("is-paused", !!paused);
    fill.style.width = knownTotal ? `${pct}%` : paused ? "35%" : (next.stage === "completed" || staged) ? "100%" : "0%";
    const reportedPct = knownTotal ? Math.floor(pct) : next.stage === "completed" ? 100 : null;
    percent.textContent = reportedPct === null ? "" : `${reportedPct}%`;
    const finalizing = ["finalizing_move", "finalizing_update", "starting_after_update"].includes(next.stage);
    percent.hidden = reportedPct === null || finalizing;
    spinner.hidden = !finalizing;
    const description = finished ? "" : next.status_message || next.message
      || (hytaleUpdate && next.version ? `Hytale ${next.version}` : sameStage ? state.title : "");
    state.title = description;
    state.setAttribute("aria-label", [stageLabel, description].filter(Boolean).join(". "));
    if (finalizing) {
      bar.classList.remove("indeterminate");
      fill.style.width = "100%";
    }
    bar.setAttribute("aria-valuetext", percent.hidden ? stageLabel : `${stageLabel} ${reportedPct}%`);
    if (finalizing || staged) bar.setAttribute("aria-valuenow", "100");
    else if (reportedPct === null) bar.removeAttribute("aria-valuenow");
    else bar.setAttribute("aria-valuenow", String(reportedPct));
    const canManage = can("server.import.manage");
    pause.hidden = !canManage || !next.can_pause_download;
    const canCancel = hytaleUpdate
      ? can("server.console.use") && canCancelHytaleUpdate(next)
      : canManage && (abortPreparation || next.cancellable);
    cancel.hidden = finished || !canCancel;
    dismiss.hidden = !(isSetupOperation(next) && ["failed", "cancelled"].includes(next.stage));
    if (applyUpdate) {
      const serverState = S.serverStates[serverID];
      const running = next.running ?? (serverState?.state === "running");
      const supported = next.can_apply ?? (DEMO_MODE || serverState?.detail?.hytale_updates);
      applyUpdate.hidden = !staged || !running || !supported || next.supported === false
        || !can("server.console.use") || !can("server.restart");
    }
    if (signIn) signIn.hidden = next.stage !== "awaiting_authorization" || !canManage;
    controls.hidden = pause.hidden && cancel.hidden && dismiss.hidden && (!applyUpdate || applyUpdate.hidden) && (!signIn || signIn.hidden);
    const pauseLabel = paused ? "Resume download" : "Pause download";
    if (pause.getAttribute("aria-label") !== pauseLabel) {
      pause.setAttribute("aria-label", pauseLabel);
      pause.replaceChildren(solarIcon(paused ? "play-linear" : "pause-linear"));
    }
    cancel.setAttribute("aria-label", hytaleUpdate && staged ? "Discard update" : updating ? "Cancel update"
      : downloading ? "Cancel download" : cancelUpload ? "Cancel upload" : "Cancel operation");
    sizes.textContent = knownTotal ? `${fmtBytes(done)} / ${fmtBytes(total)}` : done ? fmtBytes(done) : "";
    const rate = Number(next.current_speed_bytes_per_second) || 0;
    speed.textContent = !paused && !finished && rate > 0 ? `${(rate / 1_000_000).toFixed(1)} MB/s` : "";
    speed.hidden = !speed.textContent;
    metrics.hidden = !sizes.textContent && speed.hidden;
    metrics.title = rate > 0 && next.estimated_seconds_remaining > 0 ? `About ${fmtDur(next.estimated_seconds_remaining)} remaining` : "";
    error.textContent = next.error || "";
    error.hidden = !error.textContent;
  }
  operationCardUpdates.set(card, apply);
  apply(op);
  return card;
}

function updateOperation(op, type) {
  if (type === "directory_changed") {
    if (S.page === "servers") renderPage();
    else refreshServers();
    return;
  }
  if (type === "installed") { toast("Server installed: " + (op.display_name || op.slug), "ok"); refreshServers().then(() => { if (S.page === "servers") renderPage(); }); return; }
  if (browserUploadOwnsProgress(op)) return;
  trackActiveOperation(op);
  if (isUpdateOperation(op) && op.stage === "update_review") {
    watchedServerOperations.delete(op.id);
    const card = $(`#ops-host [data-op="${CSS.escape(op.id)}"]`);
    if (card) {
      clearScreenCaption(card);
      card.remove();
    }
    return;
  }
  if ((op.kind === "move-server" || isUpdateOperation(op)) && type === "operation") {
    const preparation = updatePreparations.get(op.instance_id);
    if (preparation && op.kind === "update-server" && op.cancellable) {
      preparation(op);
      return;
    }
    watchServerOperation(op);
    return;
  }
  if (op.kind === "move-server" && can("server.import.manage")) {
    if (op.stage === "completed") toast(DEMO_MODE ? "Server moved in demo" : "Server moved", "ok");
    if (op.stage === "failed") toast(op.error || "Could not move the server.", "err");
  }
  if (isUpdateOperation(op) && type === "server_operation_snapshot" && can("server.import.manage")) {
    if (op.stage === "completed") toast(op.kind === "update-server" ? "Server updated" : "Server rolled back", "ok");
    if (op.stage === "failed") toast(op.error || "Server update failed", "err");
  }
  if (["hytale-rollback", "hytale-repair-layout"].includes(op.kind) && op.stage === "completed") {
    toast(op.kind === "hytale-rollback" ? "Hytale rolled back" : "Hytale layout repaired", "ok");
    if (S.page === "servers") renderPage();
  }
  const host = $("#ops-host");
  if (!host) return;
  if (failedSetupDismissed(op)) return;
  const existing = host.querySelector(`[data-op="${CSS.escape(op.id)}"]`);
  const card = existing || opCard(op);
  if (existing) operationCardUpdates.get(existing)?.(op);
  else host.prepend(card);
  if (["completed", "failed", "cancelled"].includes(op.stage) &&
      !(isSetupOperation(op) && ["failed", "cancelled"].includes(op.stage))) {
    const removeCard = () => {
      // Do not pull a finished card out from under keyboard focus.
      if (card.contains(document.activeElement)) { setTimeout(removeCard, 8000); return; }
      clearScreenCaption(card);
      card.remove();
    };
    setTimeout(removeCard, 8000);
  }
}

function deleteProject(s2) {
  const delFiles = el("input", { type: "checkbox" });
  const linked = !!s2.external_directory;
  const error = el("p", { class: "error hidden", role: "alert" });
  modal(linked ? "Remove linked server" : "Delete project", [
    el("p", {}, `${linked ? "Remove" : "Delete"} "${s2.display_name}"? Backups are kept unless removed separately.`),
    linked
      ? el("p", { class: "muted" }, "The folder stays on disk and can be linked again manually.")
      : el("label", { class: "check-row" }, delFiles, " Also delete the server files on disk"),
    error,
  ], [
    ["Cancel", "ghost", (c) => c()],
    [linked ? "Remove" : "Delete", "danger", async (c, event) => {
      const button = event.currentTarget;
      button.disabled = true;
      error.classList.add("hidden");
      try {
        await api(`/servers/${s2.id}?delete_files=${delFiles.checked}`, { method: "DELETE" });
        c();
        toast(linked ? "Linked server removed" : "Project deleted", "ok");
        void rerenderServerDirectories();
      } catch (e) {
        error.textContent = e.message;
        error.classList.remove("hidden");
        button.disabled = false;
      }
    }]]);
}

function uploadCreateArchive(file, displayName, serverType, settings) {
  if (DEMO_MODE) { toast("Archive uploads are unavailable in the demo.", "err"); return; }
  const uploadKey = Array.from(crypto.getRandomValues(new Uint8Array(16)),
    byte => byte.toString(16).padStart(2, "0")).join("");
  const started = Date.now();
  let lastTime = started, lastLoaded = 0, rate = 0;
  let cancelled = false;
  let retried = false;
  const xhr = new XMLHttpRequest();
  const op = { id: "browser-upload-" + uploadKey, kind: "import-upload", stage: "receiving_upload",
    display_name: displayName.trim() || file.name, detail: { server_type: serverType },
    status_message: file.name, total_bytes: file.size, cancellable: true };
  const card = opCard(op, { cancelUpload: () => {
    cancelled = true;
    closeCard();
    xhr.abort();
    toast("Upload cancelled", "ok");
  } });
  const closeCard = () => removeBrowserUpload(uploadKey);
  browserUploadCards.set(uploadKey, card);
  trackActiveOperation(op);
  $("#ops-host")?.prepend(card);

  xhr.upload.addEventListener("progress", (event) => {
    const total = event.lengthComputable ? event.total : 0;
    const now = Date.now();
    const elapsed = (now - lastTime) / 1000;
    if (elapsed >= 0.5) {
      rate = (event.loaded - lastLoaded) / elapsed;
      lastTime = now;
      lastLoaded = event.loaded;
    }
    const average = event.loaded / Math.max(0.001, (now - started) / 1000);
    operationCardUpdates.get(card)?.({ ...op, bytes_processed: event.loaded, total_bytes: total,
      current_speed_bytes_per_second: rate || average,
      estimated_seconds_remaining: rate > 0 && total > event.loaded ? (total - event.loaded) / rate : 0 });
  });

  xhr.addEventListener("load", () => {
    let result = {};
    try { result = JSON.parse(xhr.responseText); } catch {}
    if (!retried && isCSRFRejection(xhr.status, result)) {
      retried = true;
      void send();
      return;
    }
    closeCard();
    if (xhr.status >= 200 && xhr.status < 300) {
      toast("Upload complete. The host is extracting and installing the archive.", "ok");
    } else {
      toast(result.error || "Upload failed (HTTP " + xhr.status + ")", "err");
    }
  });
  xhr.addEventListener("error", () => {
    closeCard();
    toast("Upload failed: connection lost", "err");
  });

  const body = new FormData();
  body.append("upload_key", uploadKey);
  body.append("display_name", displayName);
  if (serverType) body.append("server_type", serverType);
  if (settings) body.append("settings", JSON.stringify(settings));
  body.append("archive", file);
  async function send() {
    try {
      const token = await requestCSRF(retried);
      if (cancelled) return;
      xhr.open("POST", "/api/imports/upload");
      xhr.withCredentials = true;
      xhr.setRequestHeader("X-Bonghos-CSRF", token);
      xhr.send(body);
    } catch (error) {
      if (cancelled) return;
      closeCard();
      toast(error.message, "err");
    }
  }
  void send();
}

function serverSourceFields({ create = false, vanilla = false, onFile }) {
  const method = el("select", {},
    create ? el("option", { value: "hytale-download", hidden: "", disabled: "" }, "Download from Hytale") : null,
    create || vanilla ? el("option", { value: "official" }, "Download from Minecraft") : null,
    el("option", { value: "url" }, "Download from URL"),
    create ? el("option", { value: "bedrock-zip", hidden: "" }, "Use a Bedrock ZIP on the host") : null,
    el("option", { value: "upload" }, create ? "Upload archive from this device" : "Upload from this device"),
    el("option", { value: "local" }, "Existing archive on host"),
    el("option", { value: "dir" }, "Existing folder on host"));
  const url = el("input", { placeholder: vanilla ? "https://…/server.jar" : "https://…/server-pack.zip" });
  const localPath = el("input", { placeholder: vanilla ? pathHint("/home/user/Downloads/server.jar", "D:\\Downloads\\server.jar") : pathHint("/home/user/Downloads/pack.tar.gz", "D:\\Downloads\\pack.zip") });
  const dirPath = el("input", { placeholder: pathHint("/home/user/existing-server", "D:\\Servers\\existing-server") });
  const accept = ".zip,.mrpack,.tar,.gz,.tgz,.xz,.zst,.7z,.rar" + (vanilla ? ",.jar" : "");
  const fileInput = el("input", { type: "file", accept, hidden: "" });
  const chosen = el("div", { class: "hint mono", role: "status" });
  const prompt = vanilla ? "Drag a server JAR or archive here" : "Drag a server-pack archive here";
  const dropzone = el("div", { class: "dropzone", onclick: () => fileInput.click() },
    el("p", {}, prompt),
    el("p", { class: "muted" }, "or"),
    el("button", { class: "btn ghost", type: "button" }, vanilla ? "Choose file" : "Choose Archive"),
    chosen);
  let file = null;
  function setChosen(selected) {
    file = selected;
    chosen.textContent = file ? `${file.name} (${fmtBytes(file.size)})` : "";
    onFile(file);
  }
  fileInput.addEventListener("change", () => setChosen(fileInput.files[0]));
  ["dragenter", "dragover"].forEach((ev) => dropzone.addEventListener(ev, (e) => {
    e.preventDefault(); e.stopPropagation(); dropzone.classList.add("dragover");
  }));
  ["dragleave", "drop"].forEach((ev) => dropzone.addEventListener(ev, (e) => {
    e.preventDefault(); e.stopPropagation(); dropzone.classList.remove("dragover");
  }));
  dropzone.addEventListener("drop", (e) => {
    const file = e.dataTransfer?.files[0];
    if (file) setChosen(file);
  });
  const rows = {
    upload: el("div", { class: "field-row" },
      el("span", { class: "field-label" }, vanilla ? "Server JAR or archive" : "Archive (.zip, .tar.gz, .tar.xz, .tar.zst, .7z, .rar)"), dropzone, fileInput),
    url: el("div", { class: "field-row" }, el("label", {}, "URL", url)),
    local: el("div", { class: "field-row" }, el("label", {}, vanilla ? "Absolute path to JAR or archive" : "Absolute path to archive", localPath)),
    dir: el("div", { class: "field-row" }, el("label", {}, "Absolute path to directory", dirPath)),
  };
  const showMethod = () => {
    for (const [key, row] of Object.entries(rows)) row.classList.toggle("hidden", method.value !== key);
  };
  method.addEventListener("change", showMethod);
  showMethod();
  return { method, url, localPath, dirPath, rows, selectedFile: () => file };
}

async function createServerWizard(initialType, sourcePage = $("#main")) {
  const types = await api("/game-types").catch((e) => {toast(e.message,"err");return [];});
  if (!types.length || !sourcePage?.isConnected || S.page !== "servers" || !can("server.import.manage")) return;
  const game = el("select",{"aria-label":"Game"},...types.map((p)=>el("option",{value:p.id},p.name)));
  const name = el("input", { placeholder: "My Minecraft Server", maxlength: "100" });
  const linkedPaths = [...new Set((S.serverDirectories || []).filter((dir) => dir.linked && dir.path).map((dir) => dir.path))];
  const serverPath = el("input", { placeholder: pathHint("/mnt/HDD1/servers", "D:\\Servers"), autocomplete: "off", role: "combobox", "aria-autocomplete": "list", "aria-expanded": "false", "aria-controls": "create-server-linked-paths" });
  const linkedPathSuggestions = el("div", { id: "create-server-linked-paths", class: "path-suggestions", role: "listbox", hidden: "" });
  let matchingPaths = [];
  let highlightedPath = -1;
  const hidePathSuggestions = () => { linkedPathSuggestions.hidden = true; serverPath.setAttribute("aria-expanded", "false"); serverPath.removeAttribute("aria-activedescendant"); highlightedPath = -1; };
  const choosePath = (path) => { serverPath.value = path; serverPath.dispatchEvent(new Event("input", { bubbles: true })); hidePathSuggestions(); serverPath.focus(); };
  const drawPathSuggestions = () => {
    const query = serverPath.value.trim().toLowerCase();
    matchingPaths = [...new Set([defaultServerPath, ...linkedPaths].filter(Boolean))]
      .filter((path) => path.toLowerCase().includes(query) || (path === defaultServerPath && "bonghos storage".includes(query)));
    highlightedPath = -1;
    serverPath.removeAttribute("aria-activedescendant");
    linkedPathSuggestions.replaceChildren(...matchingPaths.map((path, index) => el("div", {
      id: `create-server-path-option-${index}`, class: "path-suggestion", role: "option", "aria-selected": "false",
      onmousedown: (event) => event.preventDefault(), onclick: () => choosePath(path),
    }, path === defaultServerPath ? el("span", { class: "path-suggestion-storage" }, el("span", {}, path), el("span", { class: "path-suggestion-storage-label" }, "Bonghos Storage")) : path)));
    linkedPathSuggestions.hidden = !matchingPaths.length;
    serverPath.setAttribute("aria-expanded", String(!!matchingPaths.length));
  };
  serverPath.addEventListener("focus", drawPathSuggestions);
  serverPath.addEventListener("input", drawPathSuggestions);
  serverPath.addEventListener("blur", () => setTimeout(hidePathSuggestions, 150));
  serverPath.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !linkedPathSuggestions.hidden) { event.preventDefault(); event.stopPropagation(); hidePathSuggestions(); return; }
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      if (linkedPathSuggestions.hidden) drawPathSuggestions();
      if (!matchingPaths.length) return;
      event.preventDefault();
      highlightedPath = event.key === "ArrowDown" ? (highlightedPath + 1) % matchingPaths.length : (highlightedPath <= 0 ? matchingPaths.length - 1 : highlightedPath - 1);
      [...linkedPathSuggestions.children].forEach((item, index) => item.setAttribute("aria-selected", String(index === highlightedPath)));
      const active = linkedPathSuggestions.children[highlightedPath];
      serverPath.setAttribute("aria-activedescendant", active.id);
      active.scrollIntoView({ block: "nearest" });
    } else if (event.key === "Enter" && !linkedPathSuggestions.hidden && highlightedPath >= 0) {
      event.preventDefault(); choosePath(matchingPaths[highlightedPath]);
    }
  });
  let defaultServerPath = "";
  const serverPathRow = el("div", { class: "field-row official-install" },
    el("label", {}, "Server path", el("span", { class: "path-suggestions-wrap" }, serverPath, linkedPathSuggestions)),
    el("span", { class: "hint" }, "The server folder will be created in this parent folder"));
  const slugPrev = el("div", { class: "hint mono" }, "");
  name.addEventListener("input", async () => {
    if (!name.value.trim()) { slugPrev.textContent = ""; return; }
    try { const d = await api("/servers/slug-preview", { method: "POST", json: { name: name.value } });
      slugPrev.textContent = "Folder name: " + d.slug; } catch {}
  });
  const { method, url, localPath, dirPath, rows, selectedFile } = serverSourceFields({
    create: true,
    onFile(file) {
      if (file && !name.value.trim()) {
        name.value = file.name.replace(/\.(zip|tar|tgz|gz|xz|zst|7z|rar)$/i, "").replace(/[._]+/g, " ").trim();
        name.dispatchEvent(new Event("input"));
      }
    },
  });
  const dirMode = el("select", {},
    el("option", { value: "copy" }, "Copy into Bonghos (source untouched)"),
    el("option", { value: "move" }, "Move into Bonghos"),
    el("option", { value: "link" }, "Link in place (advanced, excluded from migration)"));
  rows.dir.append(el("label", {}, "Mode", dirMode));
  const moddedMotd = el("input", { placeholder: "Use server pack setting", maxlength: "160" });
  const moddedPort = el("input", { type: "number", min: "1", max: "65535", placeholder: "Use server pack setting" });
  const moddedPlayers = el("input", { type: "number", min: "1", max: "10000", placeholder: "Use server pack setting" });
  const moddedSettings = el("div", { class: "field-row hidden" },
    el("label", {}, "MOTD", moddedMotd),
    el("div", { class: "grid cols-2" },
      el("label", {}, "Game port", moddedPort), el("label", {}, "Max players", moddedPlayers)));
  const importLicense = el("input", { type: "checkbox" });
  const importEULA = el("div", { class: "field-row hidden" },
    el("label", { class: "inline-option check-row" }, importLicense, el("span", {},
      "I accept the ", el("a", { href: "https://www.minecraft.net/eula", target: "_blank", rel: "noopener noreferrer" }, "Minecraft EULA"),
      " for this imported server.")),
    el("span", { class: "hint" }, "Optional. Leave unchecked to accept later in Configuration. Existing eula.txt files are kept."));
  const javaID = "minecraft-java-vanilla";
  const paperID = "minecraft-java-paper";
  const moddedID = "minecraft-java-modded";
  const bedrockID = "minecraft-bedrock-vanilla";
  const terrariaID = "terraria-vanilla";
  const hytaleID = "hytale";
  const officialChoice = method.querySelector('[value="official"]');
  const version = el("select");
  const bedrockZip = method.querySelector('[value="bedrock-zip"]');
  const zipPath = el("input", { placeholder: "/path/to/bedrock-server-1.26.66.1.zip" });
  const zipRow = el("label", { hidden: "" }, "Absolute path to Bedrock ZIP", zipPath);
  const older = el("input", { placeholder: "1.26.63.1", inputmode: "decimal", maxlength: "23" });
  const olderRow = el("label", { hidden: "" }, "Exact Bedrock version", older);
  const versionStatus = el("span", { class: "hint", role: "status" });
  const world = el("input", { value: "world", maxlength: "64" });
  const message = el("input", { placeholder: "Uses the server folder name by default", maxlength: "160" });
  const port = el("input", { type: "number", min: "1", max: "65535", value: "25565" });
  const ipv6Port = el("input", { type: "number", min: "1", max: "65535", value: "19133" });
  const ipv6Row = el("label", { hidden: "" }, "IPv6 port (RakNet)", ipv6Port);
  const players = el("input", { type: "number", min: "1", max: "10000", value: "20" });
  const options = (values) => el("select", {}, ...values.map((value) =>
    el("option", { value: value.toLowerCase() }, value)));
  const mode = options(["Survival", "Creative", "Adventure", "Spectator"]);
  const difficulty = options(["Peaceful", "Easy", "Normal", "Hard"]);
  difficulty.value = "easy";
  // Phase 1 creation options: Java seed/type/generator/hardcore,
  // Bedrock seed/allow-cheats/default permission (not a Java copy).
  const mcSeed = el("input", { maxlength: "256", placeholder: "Random" });
  const levelType = el("select", {},
    el("option", { value: "normal" }, "Normal"),
    el("option", { value: "flat" }, "Flat"),
    el("option", { value: "large_biomes" }, "Large biomes"),
    el("option", { value: "amplified" }, "Amplified"),
    el("option", { value: "single_biome_surface" }, "Single biome"));
  const generatorSettings = el("input", { maxlength: "8192", placeholder: "Optional JSON, e.g. flat layers" });
  const hardcore = el("input", { type: "checkbox" });
  const allowCheats = el("input", { type: "checkbox" });
  const defaultPermission = el("select", {},
    el("option", { value: "visitor" }, "Visitor"),
    el("option", { value: "member", selected: "" }, "Member"),
    el("option", { value: "operator" }, "Operator"));
  const allowList = el("input", { type: "checkbox", checked: "" });
  const allowListWarning = el("span", { class: "hint hidden", role: "status" },
    "Whitelist off: anyone who can reach this server can join.");
  const bedrockCreationWarning = el("span", { class: "hint hidden", role: "status" },
    "World name and seed are creation settings. Choose them before first start.");
  // Phase 2: Paper pinned build note, mod loader adapter choice, and
  // pack guidance (mrpack / CurseForge server pack / Velocity defer).
  const loader = el("select", {},
    el("option", { value: "fabric" }, "Fabric"),
    el("option", { value: "forge" }, "Forge"),
    el("option", { value: "neoforge" }, "NeoForge"));
  const loaderVersion = el("input", { maxlength: "64", placeholder: "Latest stable" });
  const paperHint = el("span", { class: "hint hidden", role: "status" },
    "Paper: pinned stable build, SHA-256 verified. Edit Paper YAML in Files.");
  const packHint = el("span", { class: "hint hidden", role: "status" },
    "Modded: install a loader, or import a Modrinth .mrpack or CurseForge server pack. Pack scripts never run during import.");
  const license = el("input", { type: "checkbox" });
  const versionRow = el("label", {}, "Minecraft version", version);
  const terrariaChoice = (items) => el("select", {}, items.map(([value, title]) => el("option", { value }, title)));
  const worldSize = terrariaChoice(TERRARIA_SIZES);
  const worldDifficulty = terrariaChoice(TERRARIA_DIFFICULTY);
  const worldSeed = el("input", { maxlength: "512", placeholder: "Random" });
  const worldEvil = terrariaChoice(TERRARIA_EVIL);
  const joinPassword = el("input", { type: "password", autocomplete: "new-password", placeholder: "Optional" });
  const rowVersion = el("div", { class: "field-row official-install hidden" },
    versionRow, zipRow, olderRow, versionStatus,
    el("label", {}, "World name", world),
    el("label", {}, "MOTD", message),
    el("div", { class: "grid cols-2" },
      el("label", {}, "Game mode", mode), el("label", {}, "Difficulty", difficulty),
      el("label", {}, "World size", worldSize), el("label", {}, "Difficulty", worldDifficulty),
      el("label", {}, "Seed", worldSeed), el("label", {}, "World evil", worldEvil), el("label", {}, "Server password", passwordField(joinPassword, { label: "server password" })),
      el("label", {}, "Seed", mcSeed), el("label", {}, "Level type", levelType),
      el("label", {}, "Generator settings", generatorSettings),
      el("label", {}, "Mod loader", loader),
      el("label", {}, "Loader version (blank = latest stable)", loaderVersion),
      el("label", {}, "Default player permission", defaultPermission),
      el("label", {}, "Game port", port), ipv6Row,
      el("label", {}, "Max players", players)),
    el("label", { class: "inline-option check-row" }, hardcore, "Hardcore (Java: survival, hard difficulty, one life)"),
    el("label", { class: "inline-option check-row" }, allowCheats, "Allow cheats (Bedrock)"),
    el("label", { class: "inline-option check-row" }, allowList, "Require an allowlist (recommended)"),
    allowListWarning, bedrockCreationWarning, paperHint, packHint,
    el("label", { class: "inline-option check-row" }, license, el("span", {},
      "I accept the ", el("a", { href: "https://www.minecraft.net/eula", target: "_blank", rel: "noopener noreferrer" }, "Minecraft EULA"),
      " and have read the ", el("a", { href: "https://privacy.microsoft.com/privacystatement", target: "_blank", rel: "noopener noreferrer" }, "Microsoft Privacy Statement"), ".")));

  const hytaleJava = el("select", {}, el("option", { value: "auto" }, "Automatic (Java 25 or newer)"));
  const hytaleJavaStatus = el("span", { class: "hint", role: "status" });
  const hytalePort = el("input", { type: "number", min: "1", max: "65535", placeholder: "5520" });
  const hytalePortRow = el("label", {}, "Game port (UDP)", hytalePort);
  const hytaleSourceHint = el("p", { class: "hint" });
  const hytaleSetup = el("div", { class: "field-row official-install hidden" },
    el("div", { class: "grid cols-2" },
      el("label", {}, "Java installation", hytaleJava, hytaleJavaStatus), hytalePortRow),
    el("span", { class: "hint" }, "If Hytale asks you to sign in on first start, run ", el("code", {}, "/auth login device"), " in Console."));

  let hytaleJavaRequested = false;
  async function loadHytaleJava() {
    if (hytaleJavaRequested || !can("server.configuration.manage")) return;
    hytaleJavaRequested = true;
    try {
      const installs = await api("/java?server_type=hytale");
      for (const install of installs) {
        hytaleJava.append(el("option", { value: install.path }, `Java ${install.version} · ${install.path}`));
      }
      if (!installs.length) hytaleJavaStatus.textContent = "Install Java 25 or newer on the host before starting the server.";
    } catch {
      hytaleJavaRequested = false;
      hytaleJavaStatus.textContent = "Couldn’t look up installed Java runtimes.";
    }
  }
  const syncImportEULA = () => {
    const javaLike = [javaID, paperID, moddedID].includes(game.value);
    const importing = ["upload", "url", "local", "dir"].includes(method.value);
    const link = method.value === "dir" && dirMode.value === "link";
    importEULA.classList.toggle("hidden", !javaLike || !importing || link);
    if (!javaLike || !importing || link) importLicense.checked = false;
  };
  const syncHytaleSource = () => {
    const hytale = game.value === hytaleID;
    hytaleSourceHint.hidden = !hytale;
    hytaleSetup.classList.toggle("hidden", !hytale);
    if (!hytale) return;
    const folder = method.value === "dir";
    hytalePortRow.hidden = folder && dirMode.value === "link";
    if (method.value === "hytale-download") {
      hytaleSourceHint.textContent = "Sign in with Hytale to download the latest release. The downloader’s credentials are discarded after installation.";
      return;
    }
    hytaleSourceHint.replaceChildren(...(folder
      ? ["Choose the folder containing ", el("code", {}, "Assets.zip"), " and ", el("code", {}, "Server/HytaleServer.jar"), ". Flat layouts also work."]
      : ["Use the server archive produced by the ",
        el("a", { href: "https://support.hytale.com/hc/en-us/articles/45326769420827-Hytale-Server-Manual", target: "_blank", rel: "noopener noreferrer" }, "official Hytale Downloader guide"),
        ". The archive needs the server JAR and ", el("code", {}, "Assets.zip"), "."]));
  };
  dirMode.addEventListener("change", () => { syncHytaleSource(); syncImportEULA(); });

  let catalogRequest = 0;
  const catalogs = new Map();
  function updateVersionHint() {
    const catalog = catalogs.get(game.value);
    olderRow.hidden = version.value !== "older";
    let hint = olderRow.hidden ? "" : "Exact versions install while Minecraft still hosts the archive for this platform.";
    if (game.value === javaID && catalog?.latest_java_major && catalog.recommended !== catalog.latest) {
      if (version.value === catalog.recommended) hint = `${catalog.latest} requires Java ${catalog.latest_java_major}. This release matches the installed Java.`;
      else if (version.value === catalog.latest) hint = `This release requires Java ${catalog.latest_java_major} on the host.`;
    }
    versionStatus.textContent = hint;
  }
  version.addEventListener("change", updateVersionHint);
  async function loadVersions() {
    const edition = game.value;
    const request = ++catalogRequest;
    version.disabled = true;
    version.replaceChildren(el("option", {}, "Loading versions…"));
    olderRow.hidden = true;
    versionStatus.textContent = "";
    try {
      const catalog = catalogs.get(edition) || await api(`/official-versions?server_type=${encodeURIComponent(edition)}`);
      if (request !== catalogRequest) return;
      catalogs.set(edition, catalog);
      const entries = catalog.versions || [];
      const ordered = [javaID, moddedID].includes(edition) ? entries.filter((entry) => entry.channel === "release") : entries;
      version.replaceChildren(...ordered.map(({ id, channel }) => el("option", { value: id },
        id + (id === catalog.latest ? " (latest)" : ["release", "stable"].includes(channel) ? "" : ` (${channel})`))));
      if (edition === bedrockID) version.append(el("option", { value: "older" }, "Specific Bedrock release…"));
      if (catalog.latest) version.value = catalog.recommended || catalog.latest;
      version.disabled = ordered.length === 0;
      updateVersionHint();
    } catch (error) {
      if (request !== catalogRequest) return;
      version.replaceChildren(el("option", {}, "Versions unavailable"));
      versionStatus.textContent = error.message;
    }
  }
  const syncGame = () => {
    const useDefaultPath = !serverPath.value.trim() || serverPath.value === defaultServerPath;
    defaultServerPath = defaultServerStoragePath(game.value);
    if (useDefaultPath) serverPath.value = defaultServerPath;
    const java = game.value === javaID;
    const paper = game.value === paperID;
    const modded = game.value === moddedID;
    const javaLike = java || paper || modded;
    const bedrock = game.value === bedrockID;
    const hytale = game.value === hytaleID;
    const terraria = game.value === terrariaID;
    const hasOfficialDownload = javaLike || bedrock || terraria;
    officialChoice.textContent = terraria ? "Download from Terraria"
      : paper ? "Download from PaperMC" : modded ? "Install mod loader" : "Download from Minecraft";
    versionRow.firstChild.nodeValue = terraria ? "Terraria version" : "Minecraft version";
    for (const input of [mode, difficulty, allowList, license]) input.closest("label").hidden = terraria;
    for (const input of [worldSize, worldDifficulty, worldSeed, worldEvil, joinPassword]) input.closest("label").hidden = !terraria;
    for (const input of [levelType, generatorSettings, hardcore]) input.closest("label").hidden = !javaLike;
    for (const input of [loader, loaderVersion]) input.closest("label").hidden = !modded;
    paperHint.classList.toggle("hidden", !paper);
    packHint.classList.toggle("hidden", !modded);
    for (const input of [allowCheats, defaultPermission]) input.closest("label").hidden = !bedrock;
    mcSeed.closest("label").hidden = !(javaLike || bedrock);
    port.closest("label").firstChild.nodeValue = terraria ? "Game port (TCP)" : "Game port";
    players.max = terraria ? "255" : "10000";
    message.placeholder = terraria ? "Optional" : "Uses the server folder name by default";
    const downloader = method.querySelector('[value="hytale-download"]');
    downloader.hidden = downloader.disabled = !hytale;
    officialChoice.hidden = !hasOfficialDownload;
    officialChoice.disabled = !hasOfficialDownload;
    bedrockZip.hidden = !bedrock;
    bedrockZip.disabled = !bedrock;
    name.placeholder = terraria ? "My Terraria Server" : hytale ? "My Hytale Server" : "My Minecraft Server";
    method.querySelector('[value="local"]').textContent = "Existing archive on host";
    localPath.placeholder = hytale ? pathHint("/path/to/game.zip", "D:\\Downloads\\game.zip") : pathHint("/home/user/Downloads/pack.tar.gz", "D:\\Downloads\\pack.zip");
    dirPath.placeholder = hytale ? pathHint("/path/to/hytale-server", "D:\\Servers\\hytale-server") : pathHint("/home/user/existing-server", "D:\\Servers\\existing-server");
    method.value = hasOfficialDownload?"official":hytale?"upload":"url";
    if (hytale) loadHytaleJava();
    port.value = terraria ? "7777" : bedrock ? "19132" : "25565";
    players.value = terraria ? "8" : bedrock ? "10" : "20";
    ipv6Row.hidden = !bedrock;
    // New Java and Bedrock servers are private by default. The first
    // Bedrock player is added from Players, so the allowlist default
    // does not lock the owner out.
    bedrockCreationWarning.classList.toggle("hidden", !bedrock);
    allowList.checked = javaLike || bedrock;
    allowListWarning.classList.toggle("hidden", !(javaLike || bedrock) || allowList.checked);
    mode.querySelector('[value="spectator"]').hidden = !javaLike;
    if (!javaLike && mode.value === "spectator") mode.value = "survival";
    method.dispatchEvent(new Event("change"));
  };
  allowList.addEventListener("change", () => {
    allowListWarning.classList.toggle("hidden", ![javaID, paperID, moddedID, bedrockID].includes(game.value) || allowList.checked);
  });
  game.addEventListener("change", syncGame);
  method.addEventListener("change", () => {
    const official = method.value === "official";
    const local = method.value === "bedrock-zip";
    serverPathRow.classList.toggle("hidden", game.value === hytaleID || (!DEMO_MODE && !official && !local));
    rowVersion.classList.toggle("hidden", !official && !local);
    moddedSettings.classList.toggle("hidden", game.value !== "minecraft-java-modded" || official);
    syncImportEULA();
    versionRow.hidden = local;
    zipRow.hidden = !local;
    olderRow.hidden = !local;
    versionStatus.textContent = local ? "The version can be read from the official ZIP filename." : "";
    syncHytaleSource();
    if (official) loadVersions();
    else catalogRequest++;
  });
  if (types.some((type) => type.id === initialType)) game.value = initialType;
  else if (types.some((type) => type.id === javaID)) game.value = javaID;

  const gameStrip = el("div", { class: "server-type-strip create-game-strip", role: "group", "aria-label": "Game" });
  const gameTypes = [...types].sort((a, b) => {
    const index = (id) => {
      const position = SERVER_TYPES.findIndex((type) => type.id === id);
      return position < 0 ? SERVER_TYPES.length : position;
    };
    return index(a.id) - index(b.id);
  });
  for (const type of gameTypes) {
    const art = SERVER_TYPES.find((item) => item.id === type.id) || {};
    const button = el("button", { type: "button", class: `server-type-card${art.logo ? " has-art" : ""}`,
      "data-server-type": art.id || type.id, "aria-label": type.name, "aria-pressed": String(game.value === type.id),
      onclick: () => {
        game.value = type.id;
        gameStrip.querySelectorAll("button").forEach((item) => item.setAttribute("aria-pressed", String(item === button)));
        game.dispatchEvent(new Event("change"));
      } },
      el("span", { class: `server-type-art ${art.theme || "other"}`, "aria-hidden": "true" }),
      art.badge ? el("span", { class: "server-type-badges", "aria-hidden": "true" }, el("span", { class: "server-type-badge" }, art.badge)) : null,
      art.logo ? el("img", { class: "server-type-logo", src: art.logo.replace("-logo.png", "-modal-logo.webp"), alt: "", draggable: "false",
          onload: (e) => e.currentTarget.closest(".server-type-card")?.classList.add("logo-loaded"),
          onerror: (e) => e.currentTarget.closest(".server-type-card")?.classList.add("logo-failed") }) : null,
      el("strong", { class: "server-type-name" }, type.name));
    attachScreenCaption(button, type.name);
    gameStrip.append(button);
  }

  modal("Create Server", [
    el("div", { class: "field-row" }, el("span", {}, "Game"), gameStrip),
    el("div", { class: "field-row create-server-name" }, el("label", {}, "Server folder name", name), slugPrev),
    serverPathRow,
    el("div", { class: "field-row" }, el("label", {}, "Method", method), hytaleSourceHint),
    rowVersion, ...Object.values(rows), moddedSettings, importEULA, hytaleSetup,
  ], [
    ["Cancel", "ghost", (c) => c()],
    ["Create Server", "primary", async (c, event) => {
      try {
        const modded = game.value === "minecraft-java-modded";
        const hytale = game.value === hytaleID;
        const link = method.value === "dir" && dirMode.value === "link";
        if (hytale) {
          if (!name.value.trim()) throw new Error("Enter a server folder name.");
          if (method.value === "local" && !absoluteHostPath(localPath.value.trim())) throw new Error("Enter the absolute path of the Hytale archive.");
          if (method.value === "dir" && !absoluteHostPath(dirPath.value.trim())) throw new Error("Enter the absolute path of the Hytale folder.");
          if (!link && !hytalePort.checkValidity()) throw new Error("Enter a valid Hytale UDP port.");
        }
        const javaLike = [javaID, paperID, moddedID].includes(game.value);
        let settings = modded ? {
          motd: moddedMotd.value, port: moddedPort.value, max_players: moddedPlayers.value,
        } : hytale ? { port: link ? "" : hytalePort.value, java_selection: hytaleJava.value } : undefined;
        if (javaLike && importLicense.checked && !link &&
            ["upload", "url", "local", "dir"].includes(method.value)) {
          settings = { ...(settings || {}), accept_eula: true };
        }
        if (modded && ![moddedPort, moddedPlayers].every((input) => input.checkValidity())) {
          throw new Error("Enter a valid game port and player limit.");
        }
        if (hytale && method.value === "hytale-download") {
          if (DEMO_MODE) throw new Error("Hytale sign-in requires a real host.");
          const submit = event.currentTarget;
          submit.disabled = true;
          try {
            const op = await api("/imports/hytale", { method: "POST", json: { display_name: name.value, settings } });
            c();
            showHytaleDownload(op.operation_id);
          } finally { submit.disabled = false; }
        } else if (["official", "bedrock-zip"].includes(method.value)) {
          const local = method.value === "bedrock-zip";
          if (!local && version.disabled) throw new Error("Wait for the version list to load.");
          if (local && !zipPath.value.trim()) throw new Error("Enter the absolute path of the Bedrock ZIP.");
          if (game.value !== terrariaID && !license.checked) throw new Error("Accept the Minecraft EULA to continue.");
          const selectedVersion = local || version.value === "older" ? older.value.trim() : version.value;
          if (!local && !selectedVersion) throw new Error("Choose a server version.");
          if (![port, players, ...(game.value === bedrockID ? [ipv6Port] : [])].every(input => input.value && input.checkValidity())) {
            throw new Error("Enter valid listener ports and a player limit.");
          }
          const button = event.currentTarget;
          button.disabled = true;
          try {
            await api("/servers/official", { method: "POST", json: {
              display_name: name.value, server_type: game.value, version: selectedVersion,
              ...(serverPath.value.trim() && serverPath.value.trim() !== defaultServerPath ? { server_path: serverPath.value.trim() } : {}),
              world_name: world.value, server_message: message.value, port: Number(port.value), max_players: Number(players.value),
              ...(game.value === terrariaID
                ? { world_size: worldSize.value, difficulty: worldDifficulty.value, seed: worldSeed.value, world_evil: worldEvil.value, password: joinPassword.value }
                : { game_mode: mode.value, difficulty: difficulty.value, ipv6_port: Number(ipv6Port.value), allow_list: allowList.checked, accept_eula: true,
                    seed: mcSeed.value.trim(),
                    ...([javaID, paperID, moddedID].includes(game.value) ? { level_type: levelType.value, generator_settings: generatorSettings.value.trim(), hardcore: hardcore.checked } : {}),
                    ...(game.value === moddedID ? { loader: loader.value, loader_version: loaderVersion.value.trim() } : {}),
                    ...(game.value === bedrockID ? { allow_cheats: allowCheats.checked, default_permission: defaultPermission.value } : {}) }),
              ...(local ? { archive_path: zipPath.value.trim() } : {}),
            }});
          } finally { button.disabled = false; }
          c(); navigate("servers");
        } else if (method.value === "upload") {
          const f = selectedFile();
          if (!f) throw new Error("Choose or drop an archive file first.");
          if (!name.value.trim()) throw new Error("Enter a display name for the project.");
          c(); navigate("servers");
          uploadCreateArchive(f, name.value, game.value, settings);
        } else if (method.value === "url") {
          await api("/imports/url", { method: "POST", json: { url: url.value, display_name: name.value, server_type: game.value, settings } });
          c(); navigate("servers");
          toast("Download started on the host. You can close this page.", "ok");
        } else if (method.value === "local") {
          await api("/imports/local-archive", { method: "POST", json: { path: hytale ? localPath.value.trim() : localPath.value, display_name: name.value, server_type: game.value, settings } });
          c(); navigate("servers");
        } else {
          if (dirMode.value === "link") {
            confirmModal("Link external directory",
              "Linked folders are not included in exports or migration. Files are used in place. Continue?",
              "Link it", async () => {
                await api("/imports/existing-directory", { method: "POST", json: { path: hytale ? dirPath.value.trim() : dirPath.value, display_name: name.value, server_type: game.value, mode: "link", confirm_link: true, settings } });
                c();
                navigate("servers");
              });
            return;
          }
          await api("/imports/existing-directory", { method: "POST", json: { path: hytale ? dirPath.value.trim() : dirPath.value, display_name: name.value, server_type: game.value, mode: dirMode.value, settings } });
          c(); navigate("servers");
        }
      } catch (e) { toast(e.message, "err"); }
    }]], () => clearScreenCaption(gameStrip));
  syncGame();
}

function importWizard() {
  const name = el("input", { placeholder: "My Awesome Server" });
  const slugPrev = el("div", { class: "hint mono" }, "");
  name.addEventListener("input", async () => {
    if (!name.value.trim()) { slugPrev.textContent = ""; return; }
    try { const d = await api("/servers/slug-preview", { method: "POST", json: { name: name.value } });
      slugPrev.textContent = "directory: servers/minecraft-java/modded/" + d.slug; } catch {}
  });
  const method = el("select", {},
    el("option", { value: "upload" }, "Upload archive from this device"),
    el("option", { value: "url" }, "Download from URL (host downloads it)"),
    el("option", { value: "local" }, "Archive already on this host"),
    el("option", { value: "dir" }, "Existing server directory on this host"));
  const url = el("input", { placeholder: "https://…/server-pack.zip" });
  const localPath = el("input", { placeholder: pathHint("/home/user/Downloads/pack.tar.gz", "D:\\Downloads\\pack.zip") });
  const dirPath = el("input", { placeholder: pathHint("/home/user/existing-server", "D:\\Servers\\existing-server") });
  const dirMode = el("select", {},
    el("option", { value: "copy" }, "Copy into Bonghos (source untouched)"),
    el("option", { value: "move" }, "Move into Bonghos"),
    el("option", { value: "link" }, "Link in place (advanced, excluded from migration)"));
  const fileInput = el("input", { type: "file", accept: ".zip,.mrpack,.tar,.gz,.tgz,.zst", style: "display:none" });
  const chosen = el("div", { class: "hint mono" }, "");
  const dropzone = el("div", { class: "dropzone", onclick: () => fileInput.click() },
    el("p", {}, "Drag a server-pack archive here"),
    el("p", { class: "muted" }, "or"),
    el("button", { class: "btn ghost", type: "button", onclick: (e) => { e.preventDefault(); fileInput.click(); } }, "Choose Archive"),
    chosen);

  function setChosen(f) {
    if (!f) { chosen.textContent = ""; return; }
    chosen.textContent = `${f.name} (${fmtBytes(f.size)})`;
    if (!name.value.trim()) {
      // Offer the archive name as a starting display name.
      name.value = f.name.replace(/\.(zip|tar|tgz|gz|zst)$/i, "").replace(/[._]+/g, " ").trim();
      name.dispatchEvent(new Event("input"));
    }
  }
  fileInput.addEventListener("change", () => setChosen(fileInput.files[0]));
  ["dragenter", "dragover"].forEach((ev) => dropzone.addEventListener(ev, (e) => {
    e.preventDefault(); e.stopPropagation(); dropzone.classList.add("dragover");
  }));
  ["dragleave", "drop"].forEach((ev) => dropzone.addEventListener(ev, (e) => {
    e.preventDefault(); e.stopPropagation(); dropzone.classList.remove("dragover");
  }));
  dropzone.addEventListener("drop", (e) => {
    const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (!f) return;
    // DataTransfer files cannot be assigned to an input in every browser, so
    // keep the dropped file separately and prefer it when submitting.
    dropzone.droppedFile = f;
    setChosen(f);
  });
  const rowUpload = el("div", { class: "field-row" },
    el("label", {}, "Archive (.zip, .mrpack, .tar, .tar.gz, .tar.zst)", dropzone), fileInput);
  const rowURL = el("div", { class: "field-row hidden" }, el("label", {}, "URL", url));
  const rowLocal = el("div", { class: "field-row hidden" }, el("label", {}, "Absolute path to archive", localPath));
  const rowDir = el("div", { class: "field-row hidden" }, el("label", {}, "Absolute path to directory", dirPath), el("label", {}, "Mode", dirMode));
  method.addEventListener("change", () => {
    rowUpload.classList.toggle("hidden", method.value !== "upload");
    rowURL.classList.toggle("hidden", method.value !== "url");
    rowLocal.classList.toggle("hidden", method.value !== "local");
    rowDir.classList.toggle("hidden", method.value !== "dir");
  });

  modal("Import server", [
    el("div", { class: "field-row" }, el("label", {}, "Display name", name), slugPrev),
    el("div", { class: "field-row" }, el("label", {}, "Method", method)),
    rowUpload, rowURL, rowLocal, rowDir,
  ], [
    ["Cancel", "ghost", (c) => c()],
    ["Import", "primary", async (c) => {
      try {
        if (method.value === "upload") {
          const f = dropzone.droppedFile || fileInput.files[0];
          if (!f) throw new Error("Choose or drop an archive file first.");
          if (!name.value.trim()) throw new Error("Enter a display name for the project.");
          c(); navigate("servers");
          if (DEMO_MODE) {
            toast("Demo import simulated for " + f.name, "ok");
            return;
          }
          uploadCreateArchive(f, name.value);
        } else if (method.value === "url") {
          await api("/imports/url", { method: "POST", json: { url: url.value, display_name: name.value } });
          c(); navigate("servers");
          toast("Download started on the host. You can close this page.", "ok");
        } else if (method.value === "local") {
          await api("/imports/local-archive", { method: "POST", json: { path: localPath.value, display_name: name.value } });
          c(); navigate("servers");
        } else {
          if (dirMode.value === "link") {
            confirmModal("Link external directory",
              "Linked folders are not included in exports or migration. Files are used in place. Continue?",
              "Link it", async () => {
                await api("/imports/existing-directory", { method: "POST", json: { path: dirPath.value, display_name: name.value, mode: "link", confirm_link: true } });
                c();
                navigate("servers");
              });
            return;
          }
          await api("/imports/existing-directory", { method: "POST", json: { path: dirPath.value, display_name: name.value, mode: dirMode.value } });
          c(); navigate("servers");
        }
      } catch (e) { toast(e.message, "err"); }
    }]]);
}


const SECURITY_ACTIVITY_ACTION = /^(login_|passkey_|invitation_|role_|account_|sessions_|user_|turnstile_)/;
const isSecurityActivity = (event) => SECURITY_ACTIVITY_ACTION.test(String(event?.action || ""));

async function pageActivity(main) {
  const PAGE_SIZE = 50;
  let list = [];
  let total = 0;
  let page = 0;
  let filterMode = "newest";
  let query = "";
  const requests = createLatestRequestGuard();
  main.innerHTML = "";
  const activityRow = (event) => el("tr", {},
    el("td", {}, fmtTime(event.at)), el("td", {}, event.username), el("td", {}, event.action.replace(/_/g, " ")),
    el("td", { class: "mono" }, event.target || ""), el("td", { class: "muted" }, event.detail || "",
      S.me.role === "owner" && event.remote_addr ? el("div", { class: "mono" }, `IP ${event.remote_addr}`) : null));
  const tbody = el("tbody", {}, el("tr", {}, el("td", { colspan: "5", class: "muted" }, "Loading activity…")));
  const pagination = el("nav", { class: "pagination-row", "aria-label": "Activity pages" });
  const draw = () => {
    const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
    page = Math.min(Math.max(page, 0), pages - 1);
    pagination.replaceChildren(...paginationButtons(page, pages, (target) => {
      page = target;
      void load();
    }));
    tbody.replaceChildren(...(list.length
      ? list.map(activityRow)
      : [el("tr", {}, el("td", { colspan: "5", class: "muted" }, total || query || filterMode !== "newest" ? "No matching activity." : "No audit events recorded yet."))]));
  };
  const load = async () => {
    const seq = requests.next();
    const params = new URLSearchParams({
      limit: String(PAGE_SIZE), offset: String(page * PAGE_SIZE), filter: filterMode,
    });
    if (query) params.set("q", query);
    try {
      const data = await api(`/activity?${params}`);
      if (!requests.isCurrent(seq) || !main.isConnected || S.page !== "activity") return;
      // Tolerate a bare-array response from an older panel during updates.
      list = Array.isArray(data) ? data : (data?.events || []);
      total = Array.isArray(data) ? data.length : (data?.total ?? list.length);
      const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
      if (page > pages - 1) { page = pages - 1; void load(); return; }
      draw();
    } catch (error) {
      if (requests.isCurrent(seq)) toast(error.message, "err");
    }
  };
  let searchTimer = null;
  const search = pageSearchInput("activity", (value) => {
    query = value;
    page = 0;
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void load(), 250);
  });
  const filter = pageFilterMenu("Filter activity", [
    ["newest", "Date: Newest"],
    ["oldest", "Date: Oldest"],
    ["user-asc", "User: A-Z"],
    ["user-desc", "User: Z-A"],
    ["action-asc", "Action: A-Z"],
    ["action-desc", "Action: Z-A"],
    ["mine", "My activity only"],
    ["security", "Security only"],
    ["server-management", "Server management only"],
  ], (value) => { filterMode = value; page = 0; void load(); }, filterMode);
  main.append(
    pageHeader("Activity", "Account and server actions.", [
      el("div", { class: "page-search-filter-controls" }, search, filter),
    ]),
    el("div", { class: "table-wrap activity-table" },
      el("table", {},
        el("thead", {}, el("tr", {}, el("th", {}, "When"), el("th", {}, "User"), el("th", {}, "Action"), el("th", {}, "Target"), el("th", {}, "Detail"))),
        tbody)),
    pagination);
  await load();
}


function groupedPermissionCatalog(catalog) {
  const groups = new Map();
  for (const definition of catalog || []) {
    if (!groups.has(definition.group)) groups.set(definition.group, []);
    groups.get(definition.group).push(definition);
  }
  return [...groups.entries()];
}

const ROLE_PERMISSION_DESCRIPTIONS = {
  owner: "Full access is permanent. Owner permissions cannot be changed.",
  admin: "Runs and manages Bonghos. Only an Owner can change this role.",
  member: "Operates the server with permissions granted by an Owner or authorized Admin.",
  viewer: "Read-only. Viewer can receive view permissions only.",
};
const ROLE_RANK = { owner: 4, admin: 3, member: 2, viewer: 1 };

async function manageRolePermissions() {
  let data;
  try { data = await api("/roles/permissions"); }
  catch (error) { return toast(error.message, "err"); }

  const roleOrder = ["owner", "admin", "member", "viewer"];
  let activeRole = roleOrder.find((role) => data.roles?.[role]?.editable) || "owner";
  const roleTabs = el("div", { class: "role-permission-tabs", role: "tablist", "aria-label": "Roles" });
  const permissionPane = el("div", { class: "role-permission-pane" });
  let saveButton = null;
  const drafts = Object.fromEntries(roleOrder.map((role) =>
    [role, new Set(data.roles?.[role]?.permissions || [])]));

  const samePermissionSelection = (left, right) => {
    if (left.size !== right.size) return false;
    return [...left].every((permission) => right.has(permission));
  };
  const roleIsDirty = (role) => !samePermissionSelection(
    drafts[role], new Set(data.roles?.[role]?.permissions || []));
  const captureActiveDraft = () => {
    const inputs = [...permissionPane.querySelectorAll("input[data-permission]")];
    if (!inputs.length) return;
    drafts[activeRole] = new Set(inputs.filter((input) => input.checked)
      .map((input) => input.dataset.permission));
  };
  const updateDraftState = () => {
    const roleInfo = data.roles[activeRole];
    const editable = !!roleInfo?.editable;
    const dirty = editable && roleIsDirty(activeRole);
    const stateTag = permissionPane.querySelector(".role-permission-state-tag");
    if (stateTag) stateTag.textContent = dirty
      ? "Unsaved"
      : (!editable ? "Fixed" : roleInfo.customized ? `Customized · r${roleInfo.revision}` : "Defaults");
    if (saveButton) {
      saveButton.disabled = !dirty;
      setButtonLabel(saveButton, `Save ${capitalizeFirst(activeRole)}`);
    }
  };

  const permissionInput = (permission) => permissionPane.querySelector(`input[data-permission="${CSS.escape(permission)}"]`);
  const applyDependencyChange = (changed, definitions) => {
    const byID = new Map(definitions.map((definition) => [definition.id, definition]));
    if (changed.checked) {
      const requirePermission = (permission, seen = new Set()) => {
        if (seen.has(permission)) return true;
        seen.add(permission);
        const input = permissionInput(permission);
        if (!input) return false;
        if (input.disabled && !input.checked) return false;
        for (const required of byID.get(permission)?.requires || []) {
          if (!requirePermission(required, seen)) return false;
        }
        input.checked = true;
        return true;
      };
      if (!requirePermission(changed.dataset.permission)) {
        changed.checked = false;
        toast("This permission requires access that cannot be granted by your account.", "err");
      }
      return;
    }
    const removeDependents = (permission, seen = new Set()) => {
      if (seen.has(permission)) return;
      seen.add(permission);
      for (const definition of definitions) {
        if (!(definition.requires || []).includes(permission)) continue;
        const input = permissionInput(definition.id);
        if (input && !input.disabled) input.checked = false;
        removeDependents(definition.id, seen);
      }
    };
    removeDependents(changed.dataset.permission);
  };

  const draw = () => {
    const roleInfo = data.roles[activeRole];
    const selected = drafts[activeRole] || new Set(roleInfo.permissions || []);
    const defaults = new Set(roleInfo.defaults || []);
    const editable = !!roleInfo.editable;
    const definitions = data.catalog || [];
    const groups = groupedPermissionCatalog(definitions);
    const canUseDefaults = S.me.role === "owner" || [...defaults].every((permission) =>
      can(permission) || selected.has(permission));
    roleTabs.querySelectorAll("button").forEach((button) => {
      const current = button.dataset.role === activeRole;
      button.classList.toggle("active", current);
      button.setAttribute("aria-selected", String(current));
    });
    permissionPane.replaceChildren(
      el("div", { class: "role-permission-heading" },
        el("div", {},
          el("div", { class: "role-permission-title-row" },
            el("h3", {}, capitalizeFirst(activeRole)),
            el("span", { class: "tag role-permission-state-tag" })),
          el("p", { class: "muted" }, ROLE_PERMISSION_DESCRIPTIONS[activeRole])),
        editable ? el("button", {
          class: "btn ghost role-defaults-button", type: "button",
          disabled: canUseDefaults ? null : "disabled",
          title: canUseDefaults ? "Restore the shipped permission choices" : "You do not hold every permission required by this role's defaults",
          onclick: () => {
          permissionPane.querySelectorAll("input[data-permission]").forEach((input) => {
            if (!input.disabled) input.checked = defaults.has(input.dataset.permission);
          });
          captureActiveDraft();
          updateDraftState();
          },
        }, "Use defaults") : el("span")),
      ...groups.map(([group, permissions]) => el("section", { class: "role-permission-group" },
        el("h4", {}, group),
        el("div", { class: "role-permission-options" }, ...permissions.map((definition) => {
          const permission = definition.id;
          const actorCanGrant = S.me.role === "owner" || can(permission) || selected.has(permission);
          const allowedForRole = (definition.assignable_roles || []).includes(activeRole);
          const disabled = !editable || !actorCanGrant || !allowedForRole;
          let disabledReason = "";
          if (!editable) disabledReason = "Owner permissions are fixed.";
          else if (!allowedForRole) disabledReason = `This permission cannot be assigned to ${capitalizeFirst(activeRole)}.`;
          else if (!actorCanGrant) disabledReason = "You cannot grant a permission you do not have.";
          const prerequisites = (definition.requires || []).map((required) =>
            definitions.find((candidate) => candidate.id === required)?.label || required);
          return el("label", {
            class: `check-row role-permission-option${disabled ? " is-disabled" : ""}`,
            title: disabledReason || null,
          },
            el("input", {
              type: "checkbox", checked: selected.has(permission) ? "" : null,
              disabled: disabled ? "" : null, "data-permission": permission,
              onchange(event) {
                applyDependencyChange(event.currentTarget, definitions);
                captureActiveDraft();
                updateDraftState();
              },
            }),
            el("span", {},
              el("strong", {}, definition.label),
              el("small", {}, definition.description),
              prerequisites.length ? el("small", { class: "role-permission-requires" }, `Requires: ${prerequisites.join(", ")}`) : null));
        })))));
    updateDraftState();
  };

  roleTabs.append(...roleOrder.map((role) => el("button", {
    class: "role-permission-tab", type: "button", role: "tab", "data-role": role,
    onclick: () => { captureActiveDraft(); activeRole = role; draw(); },
  }, capitalizeFirst(role))));

  modal("Role permissions", [
    el("p", { class: "role-permission-intro" }, "Roles are panel-wide. They apply to all servers, not one server. Changes apply to every user with that role."),
    el("div", { class: "role-permission-manager" }, roleTabs, permissionPane),
    el("p", { class: "hint role-permission-footnote" }, "Closing discards unsaved drafts."),
  ], [
    ["Close", "ghost", (close) => close()],
    ["Save permissions", "primary", async () => {
      if (!data.roles[activeRole]?.editable) return;
      captureActiveDraft();
      if (!roleIsDirty(activeRole)) return;
      saveButton.disabled = true;
      try {
        const permissions = [...drafts[activeRole]];
        const revision = data.roles[activeRole].revision;
        data = await api(`/roles/${activeRole}/permissions`, { method: "PUT", json: { permissions, revision } });
        drafts[activeRole] = new Set(data.roles[activeRole].permissions || []);
        toast(`${capitalizeFirst(activeRole)} permissions saved`, "ok");
        draw();
      } catch (error) {
        if (error.status === 409 || /changed elsewhere/i.test(error.message)) {
          try {
            data = await api("/roles/permissions");
            drafts[activeRole] = new Set(data.roles[activeRole].permissions || []);
          }
          catch { /* Keep the current view if refresh also fails. */ }
          toast("Role permissions changed elsewhere. The latest settings were loaded; review and save again.", "err");
          draw();
          return;
        }
        toast(error.message, "err");
        draw();
      }
    }],
  ], null, "role-permissions-modal");
  saveButton = [...document.querySelectorAll(".role-permissions-modal .actions .btn")]
    .find((button) => button.textContent.trim() === "Save permissions");
  draw();
}

async function pageUsers(main) {
  const canManageUsers = can("users.manage");
  const users = canManageUsers ? await api("/users") : [];
  if (!main.isConnected || S.page !== "users") return;
  const invitationList = el("div", { class: "card account-management-list" });
  const invitations = el("section", { class: "flow-section", hidden: "", "aria-labelledby": "pending-invitations-title" },
    el("h2", { id: "pending-invitations-title", class: "section-title" }, "Pending invites"), invitationList);
  const refreshInvitations = () => renderPendingInvitations(invitations, invitationList);
  main.innerHTML = "";
  const userRow = (u) => el("tr", {},
    el("td", {}, el("div", { class: "user-identity" },
      el("strong", {}, u.Username),
      el("span", { class: "mobile-only mobile-row-detail" }, `${capitalizeFirst(u.Role)} · ${u.Disabled ? "Disabled" : "Active"}`))),
    el("td", {}, el("span", { class: "tag" }, capitalizeFirst(u.Role))),
    el("td", {}, u.Disabled ? "Disabled" : "Active"),
    el("td", { class: "table-actions" }, userActions(u)));
  const tbody = el("tbody");
  const PAGE_SIZE = 50;
  let page = 0;
  const pagination = el("nav", { class: "pagination-row", "aria-label": "Users pages" });
  let filterMode = "name-asc";
  const byName = (a, b) => String(a.Username || "").localeCompare(String(b.Username || ""), undefined, { sensitivity: "base" });
  const draw = (query = "") => {
    let visible = (users || []).filter((user) => recordMatchesSearch(user, query, user.Disabled ? "disabled" : "active"));
    if (filterMode === "active-only") visible = visible.filter((user) => !user.Disabled);
    if (filterMode === "disabled-only") visible = visible.filter((user) => user.Disabled);
    if (/^role-(owner|admin|member|viewer)$/.test(filterMode)) {
      visible = visible.filter((user) => String(user.Role || "").toLowerCase() === filterMode.slice(5));
    }
    visible.sort((a, b) => {
      if (filterMode === "role-owner-first") {
        const ownerOrder = Number(String(b.Role || "").toLowerCase() === "owner") - Number(String(a.Role || "").toLowerCase() === "owner");
        return ownerOrder || String(a.Role || "").localeCompare(String(b.Role || ""), undefined, { sensitivity: "base" }) || byName(a, b);
      }
      if (filterMode === "name-desc") return -byName(a, b);
      if (filterMode === "active-first") return Number(a.Disabled) - Number(b.Disabled) || byName(a, b);
      if (filterMode === "disabled-first") return Number(b.Disabled) - Number(a.Disabled) || byName(a, b);
      return byName(a, b);
    });
    const pages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
    page = Math.min(Math.max(page, 0), pages - 1);
    pagination.replaceChildren(...paginationButtons(page, pages, (target) => {
      page = target;
      draw(search.value.trim().toLowerCase());
    }));
    const pageRows = visible.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE);
    tbody.replaceChildren(...(pageRows.length
      ? pageRows.map(userRow)
      : [el("tr", {}, el("td", { colspan: "4", class: "muted" }, (users || []).length ? "No matching users." : "No users returned by the API."))]));
  };
  const search = pageSearchInput("users", (query) => { page = 0; draw(query); });
  const filter = pageFilterMenu("Filter users", [
    ["name-asc", "Username: A-Z"],
    ["name-desc", "Username: Z-A"],
    ["role-owner-first", "Role: Owner first"],
    ["active-first", "Status: Active first"],
    ["disabled-first", "Status: Disabled first"],
    ["active-only", "Active only"],
    ["disabled-only", "Disabled only"],
    ["role-owner", "Owner only"],
    ["role-admin", "Admin only"],
    ["role-member", "Member only"],
    ["role-viewer", "Viewer only"],
  ], (value) => { filterMode = value; page = 0; draw(search.value.trim().toLowerCase()); }, filterMode);
  main.append(
    pageHeader("Users", "Accounts, roles and invites. Roles are panel-wide and apply to all servers.", [
      canManageUsers ? el("div", { class: "page-search-filter-controls" }, search, filter) : null,
      can("roles.manage") ? el("button", { class: "btn ghost", onclick: manageRolePermissions }, solarIcon("shield-keyhole-linear"), "Role permissions") : null,
      canManageUsers ? el("button", { class: "btn primary", onclick: () => inviteUser(refreshInvitations) }, "Invite user") : null,
    ], null, "users-header-actions"),
    canManageUsers ? el("div", { class: "table-wrap users-table" },
      el("table", {},
        el("thead", {}, el("tr", {}, el("th", {}, "Username"), el("th", {}, "Role"), el("th", {}, "Status"), el("th", {}, el("span", { class: "sr-only" }, "Actions")))),
        tbody)) : null,
    canManageUsers ? pagination : null,
    canManageUsers ? invitations : null);
  draw();
  if (canManageUsers) void refreshInvitations();
}

async function renderPendingInvitations(section, list) {
  try {
    const items = await api("/invitations/pending");
    if (!section.isConnected) return;
    const rows = items.map((item) =>
      el("div", { class: "account-management-row" },
        el("div", {}, el("strong", {}, capitalizeFirst(item.role)),
          el("div", { class: "muted" }, `Created by ${item.creator} · Expires ${fmtTime(item.expires_at)}`)),
        el("button", { class: "btn ghost small", type: "button", onclick: () =>
          confirmModal("Revoke invite", `Revoke this ${capitalizeFirst(item.role)} invite?`, "Revoke", async () => {
            await api(`/invitations/pending/${item.id}`, { method: "DELETE" });
            await renderPendingInvitations(section, list);
            toast("Invite revoked", "ok");
          }) }, "Revoke")));
    list.replaceChildren(...rows);
    section.hidden = items.length === 0;
  } catch (error) {
    if (!section.isConnected) return;
    list.replaceChildren(el("p", { class: "muted" }, error.message));
    section.hidden = false;
  }
}

function showAccountSessions(path, title, own = false) {
  closeActionMenus();
  const list = el("div", { class: "account-management-list" }, el("p", { class: "muted", role: "status" }, "Loading sessions…"));
  const revokeAll = el("button", { class: "btn danger", type: "button", disabled: "", onclick: () =>
    confirmModal("Sign out sessions", own ? "Sign out all other devices?" : "Sign out all active devices for this account?", "Sign out", async () => {
      await api(path, { method: "DELETE" });
      await refresh();
    }) }, own ? "Sign out other devices" : "Sign out all devices");
  async function refresh() {
    try {
      const sessions = await api(path);
      if (!list.isConnected) return;
      revokeAll.disabled = !sessions.some((session) => !session.current);
      list.replaceChildren(...(sessions.length ? sessions.map((session) => el("div", { class: "account-management-row" },
        el("div", {}, el("strong", {}, session.current ? "This session" : "Signed-in device"),
          session.user_agent ? el("p", { class: "muted account-session-agent" }, session.user_agent) : null,
          el("div", { class: "muted" }, `Last active ${fmtTime(session.last_seen_at)}${session.remote_addr ? " · " + session.remote_addr : ""}`)),
        session.current ? null : el("button", { class: "btn ghost small", type: "button", onclick: () =>
          confirmModal("Sign out device", "End this session?", "Sign out", async () => {
            await api(`${path}/${encodeURIComponent(session.id)}`, { method: "DELETE" });
            await refresh();
          }) }, "Sign out")))
        : [el("p", { class: "muted" }, "No active sessions.")]));
    } catch (error) {
      if (list.isConnected) list.replaceChildren(el("p", { class: "muted" }, error.message));
    }
  }
  modal(title, [list], [revokeAll, ["Done", "primary", (close) => close()]], null, "sessions-modal");
  void refresh();
}

function userActions(user) {
  if (user.ID === S.me.id) {
    const openSessions = () => showAccountSessions("/account/sessions", "Your sessions", true);
    return el("div", { class: "responsive-row-actions" },
      el("div", { class: "desktop-row-actions user-sessions-action" },
        el("button", { class: "btn ghost", type: "button", onclick: openSessions }, "Sessions")),
      overflowActionsMenu(`Actions for ${user.Username}`, [
        el("button", { class: "action-menu-item", type: "button", role: "menuitem", onclick: openSessions },
          solarIcon("laptop-linear"), "Sessions"),
      ], "mobile-row-actions"));
  }
  if (!can("users.manage")) return el("span", { class: "muted" }, "View only");
  if (S.me.role !== "owner" && ROLE_RANK[S.me.role] <= ROLE_RANK[user.Role]) {
    return el("span", { class: "muted" }, "Protected");
  }
  const toggleDisabled = async () => {
    try { await api(`/users/${user.ID}/disable`, { method: "POST", json: { disabled: !user.Disabled } }); renderPage(); }
    catch (error) { toast(error.message, "err"); }
  };
  const deleteUser = () => confirmModal("Delete user", `Delete account "${user.Username}"?`, "Delete", async () => {
    try { await api(`/users/${user.ID}`, { method: "DELETE" }); renderPage(); }
    catch (error) { toast(error.message, "err"); }
  });
  const actions = [
    { label: "Role", icon: "key-linear", run: () => changeRole(user) },
    { label: user.Disabled ? "Enable" : "Disable", icon: user.Disabled ? "check-circle-linear" : "close-circle-linear", run: toggleDisabled },
    { label: "Sessions", icon: "laptop-linear", run: () => showAccountSessions(`/users/${user.ID}/sessions`, `Sessions for ${user.Username}`) },
    { label: "Delete", icon: "trash-bin-trash-linear", danger: true, run: deleteUser },
  ];
  const desktop = el("div", { class: "desktop-row-actions user-action-grid" },
    ...actions.map((action) => el("button", { class: "btn " + (action.danger ? "danger" : "ghost"), title: action.danger ? "Delete" : null, "aria-label": action.danger ? `Delete user ${user.Username}` : null, onclick: action.run }, action.danger ? solarIcon(action.icon) : action.label)));
  const mobile = overflowActionsMenu(`Actions for ${user.Username}`,
    actions.map((action) => el("button", {
      class: "action-menu-item" + (action.danger ? " danger" : ""), type: "button", role: "menuitem", onclick: action.run,
    }, solarIcon(action.icon), action.label)), "mobile-row-actions");
  return el("div", { class: "responsive-row-actions" }, desktop, mobile);
}

function inviteUser(onCreated) {
  const availableRoles = [["admin", "Admin"], ["member", "Member"], ["viewer", "Viewer"]]
    .filter(([value]) => S.me.role === "owner" || ROLE_RANK[value] < ROLE_RANK[S.me.role]);
  const role = el("select", {},
    ...availableRoles.map(([v, r]) => el("option", { value: v }, r)));
  modal("Invite user", [
    el("div", { class: "field-row" }, el("label", {}, "Role", role),
      el("span", { class: "hint" }, "This role is panel-wide and applies to all servers. The invite link is valid for 72 hours and works once. The new user sets their own password and authenticator during activation.")),
  ], [
    ["Cancel", "ghost", (c) => c()],
    ["Create invite", "primary", async (c) => {
      try {
        const d = await api("/users/invite", { method: "POST", json: { role: role.value } });
        c();
        void onCreated?.();
        const link = location.origin + d.activation_path;
        modal("Invite created", [
          el("p", {}, "Share this one-time link with the new user:"),
          el("div", { class: "activation-secret-row invite-link-row" },
            el("input", { value: link, readonly: "", onclick: (e) => e.target.select() }),
            el("button", {
              class: "btn ghost small icon-button", type: "button", title: "Copy invite link",
              "aria-label": "Copy invite link", onclick: () => copyText(link, "Invite link copied"),
            }, solarIcon("copy-linear"))),
          el("p", { class: "muted modal-control-note" }, "Expires " + fmtTime(d.expires_at) + "."),
        ], [["Done", "primary", (c2) => c2()]]);
      } catch (e) { toast(e.message, "err"); }
    }]]);
}

function changeRole(u) {
  const availableRoles = [["owner", "Owner"], ["admin", "Admin"], ["member", "Member"], ["viewer", "Viewer"]]
    .filter(([value]) => S.me.role === "owner" || ROLE_RANK[value] < ROLE_RANK[S.me.role]);
  const role = el("select", {},
    ...availableRoles
      .map(([v, r]) => el("option", { value: v, selected: v === u.Role ? "" : null }, r)));
  modal("Change role", [el("div", { class: "field-row" }, el("label", {}, "Role", role))], [
    ["Cancel", "ghost", (c) => c()],
    ["Save", "primary", async (c) => {
      c();
      try { await api(`/users/${u.ID}/role`, { method: "POST", json: { role: role.value } }); renderPage(); }
      catch (e) { toast(e.message, "err"); }
    }]]);
}

function accountHasLocalPasskey(passkeys) {
  const currentRP = location.hostname.toLowerCase();
  return passkeys.some((passkey) => String(passkey.rp_id || "").toLowerCase() === currentRP);
}

function verifyAccountAction(purpose, hasLocalPasskey, onVerified) {
  const password = el("input", {
    type: "password", autocomplete: "current-password", required: "",
    value: DEMO_MODE ? "demo-password" : "",
  });
  const code = el("input", {
    class: "account-reauth-code", autocomplete: "one-time-code", maxlength: "32", required: "",
    placeholder: "6-digit code or recovery code", value: DEMO_MODE ? "123456" : "",
  });
  const finish = async (close, actionToken) => {
    close();
    try { await onVerified(actionToken); }
    catch (error) { toast(error.message, "err"); }
  };
  const usePasskey = async (close) => {
    if (!passkeysSupported()) return toast("Passkeys require HTTPS or localhost.", "err");
    const button = document.activeElement;
    if (button instanceof HTMLButtonElement) button.disabled = true;
    try {
      const started = await api("/account/reauth/passkey/begin", { method: "POST", json: { purpose } });
      const credential = await navigator.credentials.get({
        publicKey: passkeyRequestOptions(started.options.publicKey),
      });
      const verified = await api(`/account/reauth/passkey/finish`, { headers: { "X-Bonghos-Flow": started.flow },
        method: "POST", json: passkeyCredentialJSON(credential),
      });
      await finish(close, verified.action_token);
    } catch (error) {
      toast(passkeyError(error, "Passkey verification failed."), "err");
    } finally {
      if (button instanceof HTMLButtonElement && button.isConnected) button.disabled = false;
    }
  };
  modal("Verify it’s you", [
    el("p", { class: "muted" }, "Sensitive account changes require a fresh identity check."),
    el("div", { class: "field-row" }, el("label", {}, "Current password", passwordField(password))),
    el("div", { class: "field-row" }, el("label", {}, "Authenticator or recovery code", code),
      el("span", { class: "hint" }, "A recovery code is one-time and will be consumed.")),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ...(hasLocalPasskey && !DEMO_MODE
      ? [["Use passkey", "ghost", usePasskey]]
      : []),
    ["Verify", "primary", async (close) => {
      if (!password.value || !code.value.trim()) {
        toast("Enter your current password and authentication code.", "err");
        return;
      }
      const button = document.activeElement;
      if (button instanceof HTMLButtonElement) button.disabled = true;
      try {
        const verified = await api("/account/reauth/password", { method: "POST", json: {
          purpose, password: password.value, code: code.value.trim(),
        }});
        password.value = "";
        code.value = "";
        await finish(close, verified.action_token);
      } catch (error) {
        toast(error.message, "err");
      } finally {
        if (button instanceof HTMLButtonElement && button.isConnected) button.disabled = false;
      }
    }],
  ]);
}

function openPasswordChange(hasLocalPasskey) {
  verifyAccountAction("change_password", hasLocalPasskey, async (actionToken) => {
    const password = el("input", { type: "password", autocomplete: "new-password", minlength: "10", required: "" });
    const confirm = el("input", { type: "password", autocomplete: "new-password", minlength: "10", required: "" });
    modal("Change password", [
      el("p", { class: "muted" }, "Identity verified. Enter your new password. Every other signed-in device will be signed out."),
      el("div", { class: "field-row" }, el("label", {}, "New password", passwordField(password, { label: "new password" }))),
      el("div", { class: "field-row" }, el("label", {}, "Confirm new password", passwordField(confirm, { label: "confirm new password" }))),
    ], [
      ["Cancel", "ghost", (close) => close()],
      ["Change password", "primary", async (close) => {
        if (password.value.length < 10) return toast("Password must be at least 10 characters.", "err");
        if (password.value !== confirm.value) return toast("Passwords do not match.", "err");
        const button = document.activeElement;
        if (button instanceof HTMLButtonElement) button.disabled = true;
        try {
          await api("/account/password", { method: "POST", json: {
            action_token: actionToken, new_password: password.value,
          }});
          password.value = "";
          confirm.value = "";
          close();
          toast("Password changed. Other sessions were signed out.", "ok");
          renderPage();
        } catch (error) {
          toast(error.message, "err");
        } finally {
          if (button instanceof HTMLButtonElement && button.isConnected) button.disabled = false;
        }
      }],
    ]);
  });
}

function recoveryCodesModal(title, codes, message) {
  const value = (codes || []).join("\n");
  modal(title, [
    el("div", { class: "alert danger" }, message || "Save these now. Bonghos cannot show these codes again."),
    el("div", { class: "activation-recovery-codes account-recovery-plaintext" },
      el("pre", { class: "mono" }, value),
      el("button", {
        class: "btn ghost small icon-button", type: "button", title: "Copy recovery codes",
        "aria-label": "Copy recovery codes", onclick: () => copyText(value, "Recovery codes copied"),
      }, solarIcon("copy-linear"))),
  ], [["Done", "primary", (close) => { close(); renderPage(); }]]);
}

function showTOTPEnrollment(setup) {
  const code = el("input", {
    class: "otp-input", inputmode: "numeric", pattern: "[0-9]{6}", maxlength: "6",
    autocomplete: "one-time-code", required: "", value: DEMO_MODE ? "123456" : "",
  });
  const otpWrap = el("div", { class: "otp-wrap account-totp-code", "aria-hidden": "true" },
    ...Array.from({ length: 6 }, () => el("span", {}, "")));
  const qrBox = el("div", { class: "qr-box hidden" });
  const svgOK = typeof setup.qr_svg === "string" &&
    setup.qr_svg.startsWith("<svg ") && !/<script|onload=|xlink:href/i.test(setup.qr_svg);
  if (svgOK) {
    qrBox.innerHTML = setup.qr_svg;
    qrBox.classList.remove("hidden");
  }
  const secretRow = el("div", { class: "activation-secret-row account-totp-secret" },
    el("code", { class: "activation-secret mono" }, setup.secret),
    el("button", {
      class: "btn ghost small icon-button", type: "button", title: "Copy secret key",
      "aria-label": "Copy secret key", onclick: () => copyText(setup.secret, "Secret key copied"),
    }, solarIcon("copy-linear")));
  modal("Replace authenticator", [
    el("p", { class: "muted" }, "Scan the new QR code, then enter its six-digit code. Your current authenticator remains active until this succeeds."),
    qrBox,
    el("details", { class: "activation-manual", open: svgOK ? null : "" },
      el("summary", {}, "Can’t scan the QR code?"), secretRow),
    el("label", { class: "otp-label account-totp-label" }, "New authenticator code", otpWrap, code),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Replace authenticator", "primary", async (close) => {
      if (!/^\d{6}$/.test(code.value)) {
        otpWrap.classList.add("error");
        return toast("Enter the six-digit code from the new authenticator.", "err");
      }
      const button = document.activeElement;
      if (button instanceof HTMLButtonElement) button.disabled = true;
      try {
        const result = await api("/account/totp/finish", { method: "POST", json: {
          setup_token: setup.setup_token, code: code.value,
        }});
        close();
        recoveryCodesModal("New recovery codes", result.recovery_codes,
          "Your authenticator was replaced and every previous recovery code was revoked. Save this new set now.");
      } catch (error) {
        otpWrap.classList.add("error");
        toast(error.message, "err");
      } finally {
        if (button instanceof HTMLButtonElement && button.isConnected) button.disabled = false;
      }
    }],
  ]);
  installOTPControl(code, otpWrap);
  syncOTPCells(code, otpWrap);
}

function openTOTPChange(hasLocalPasskey) {
  verifyAccountAction("change_totp", hasLocalPasskey, async (actionToken) => {
    const setup = await api("/account/totp/begin", { method: "POST", json: { action_token: actionToken } });
    showTOTPEnrollment(setup);
  });
}

function replaceRecoveryCodes(hasLocalPasskey, hasExistingCodes) {
  const title = hasExistingCodes ? "Replace recovery codes" : "Generate recovery codes";
  const message = hasExistingCodes
    ? "Every current recovery code will be revoked. Save the new set when it appears."
    : "Generate a set of one-time recovery codes and save it somewhere safe.";
  verifyAccountAction("regenerate_recovery_codes", hasLocalPasskey, async (actionToken) => {
    confirmModal(title, message, hasExistingCodes ? "Replace codes" : "Generate codes", async () => {
      try {
        const result = await api("/account/recovery-codes/regenerate", { method: "POST", json: { action_token: actionToken } });
        recoveryCodesModal("New recovery codes", result.recovery_codes);
      } catch (error) {
        toast(error.message, "err");
      }
    }, false);
  });
}

function accountCredentialsCard(hasLocalPasskey) {
  const row = (icon, title, note, actionLabel, action) => el("div", { class: "account-security-row" },
    el("span", { class: "account-security-icon", "aria-hidden": "true" }, solarIcon(icon)),
    el("div", { class: "account-security-copy" }, el("strong", {}, title), el("span", { class: "muted" }, note)),
    el("button", { class: "btn ghost small", onclick: action }, actionLabel));
  return el("div", { class: "card account-security-list" },
    row("lock-keyhole-linear", "Password", "Changing it signs out every other device.", "Change password", () => openPasswordChange(hasLocalPasskey)),
    row("shield-keyhole-linear", "Authenticator (TOTP)", "Replace it only after the new authenticator code is confirmed.", "Change authenticator", () => openTOTPChange(hasLocalPasskey)));
}

function recoveryCodeCard(items, hasLocalPasskey) {
  if (items === null) {
    // Unknown is not empty: generating could revoke codes we failed
    // to load, so the action stays disabled until a retry succeeds.
    return el("div", { class: "card recovery-code-card" },
      el("span", { class: "account-security-icon recovery-code-icon", "aria-hidden": "true" },
        solarIcon("shield-keyhole-linear")),
      el("div", { class: "recovery-code-summary" },
        el("strong", {}, "Recovery codes unavailable"),
        el("span", { class: "muted" }, "Could not load recovery codes. Generating is disabled until this loads.")),
      el("button", { class: "btn ghost small", type: "button", disabled: "" }, "Generate codes"),
      el("button", { class: "btn ghost small", type: "button", onclick: () => renderPage() }, "Retry"));
  }
  const available = items.filter((item) => !item.used_at).length;
  const used = items.length - available;
  const created = items.length ? items[0].created_at : null;
  return el("div", { class: "card recovery-code-card" },
    el("span", { class: "account-security-icon recovery-code-icon", "aria-hidden": "true" },
      solarIcon("shield-keyhole-linear")),
    el("div", { class: "recovery-code-summary" },
      el("strong", {}, items.length ? `${available} of ${items.length} available` : "No recovery codes"),
      el("span", { class: "muted" }, created
        ? `Generated ${fmtTime(created)}${used ? ` · ${used} used` : ""}`
        : "Generate a set before you need account recovery.")),
    el("button", {
      class: "btn ghost small",
      onclick: () => replaceRecoveryCodes(hasLocalPasskey, items.length > 0),
    }, solarIcon("restart-linear"), items.length ? "Replace codes" : "Generate codes"));
}

function openPasskeyEnrollment() {
  if (DEMO_MODE) {
    toast("Passkey enrollment requires a real Bonghos session over HTTPS or localhost.");
    return;
  }
  if (!passkeysSupported()) {
    toast("Passkeys require a supported browser over HTTPS or localhost.", "err");
    return;
  }
  const name = el("input", { maxlength: "80", placeholder: "Laptop, phone, or security key", autocomplete: "off" });
  const password = el("input", { type: "password", autocomplete: "current-password", required: "" });
  const code = el("input", {
    inputmode: "numeric", maxlength: "32", autocomplete: "one-time-code",
    placeholder: "6-digit code or recovery code", required: "",
  });
  modal("Add passkey", [
    el("div", { class: "passkey-enrollment-note" }, solarIcon("key-linear"),
      el("p", {}, "Your browser will let you choose this device, another device, or a USB/NFC security key.")),
    el("div", { class: "field-row" }, el("label", {}, "Passkey name (optional)", name)),
    el("div", { class: "field-row" }, el("label", {}, "Current password", passwordField(password))),
    el("div", { class: "field-row" }, el("label", {}, "Authenticator or recovery code", code),
      el("span", { class: "hint" }, "Confirm your identity before adding a new sign-in method.")),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Add passkey", "primary", async (close) => {
      if (!password.value || !code.value.trim()) {
        toast("Enter your current password and authentication code.", "err");
        return;
      }
      const button = document.activeElement;
      if (button instanceof HTMLButtonElement) button.disabled = true;
      try {
        const started = await api("/passkeys/register/begin", { method: "POST", json: {
          name: name.value.trim(), password: password.value, code: code.value.trim(),
        }});
        password.value = "";
        code.value = "";
        const credential = await navigator.credentials.create({
          publicKey: passkeyCreationOptions(started.options.publicKey),
        });
        await api(`/passkeys/register/finish`, { headers: { "X-Bonghos-Flow": started.flow },
          method: "POST",
          json: passkeyCredentialJSON(credential),
        });
        close();
        toast("Passkey added.", "ok");
        renderPage();
      } catch (error) {
        toast(passkeyError(error, "Passkey enrollment failed."), "err");
      } finally {
        if (button instanceof HTMLButtonElement && button.isConnected) button.disabled = false;
      }
    }],
  ]);
}

function renamePasskey(passkey) {
  const currentName = passkey.name || "Passkey";
  const name = el("input", {
    value: currentName, maxlength: "80", required: "", autocomplete: "off",
    placeholder: "Passkey name",
  });
  modal("Rename passkey", [
    el("div", { class: "field-row" }, el("label", {}, "Passkey name", name),
      el("span", { class: "hint" }, "This changes only the label shown in Bonghos.")),
  ], [
    ["Cancel", "ghost", (close) => close()],
    ["Rename", "primary", async (close) => {
      const nextName = name.value.trim();
      if (!nextName) {
        toast("Passkey name is required.", "err");
        name.focus();
        return;
      }
      if (nextName === currentName) {
        close();
        return;
      }
      const button = document.activeElement;
      if (button instanceof HTMLButtonElement) button.disabled = true;
      try {
        await api(`/passkeys/${passkey.id}`, { method: "PATCH", json: { name: nextName } });
        close();
        toast("Passkey renamed.", "ok");
        renderPage();
      } catch (error) {
        toast(error.message, "err");
      } finally {
        if (button instanceof HTMLButtonElement && button.isConnected) button.disabled = false;
      }
    }],
  ]);
}

function removePasskey(passkey, hasLocalPasskey) {
  const name = passkey.name || "Passkey";
  verifyAccountAction("remove_passkey", hasLocalPasskey, async (actionToken) => {
    confirmModal("Remove passkey", `Remove “${name}”? Devices using it will no longer be able to sign in.`, "Remove", async () => {
      try {
        await api(`/passkeys/${passkey.id}`, { method: "DELETE", json: { action_token: actionToken } });
        toast("Passkey removed.", "ok");
        renderPage();
      } catch (error) { toast(error.message, "err"); }
    });
  });
}

function passkeyRowActions(passkey, hasLocalPasskey) {
  const actions = [
    { label: "Rename", icon: "pen-new-square-linear", run: () => renamePasskey(passkey) },
    { label: "Remove", icon: "trash-bin-trash-linear", danger: true, run: () => removePasskey(passkey, hasLocalPasskey) },
  ];
  const desktop = el("div", { class: "row-actions desktop-row-actions" },
    ...actions.map((action) => {
      const control = el("button", {
        class: "btn " + (action.danger ? "danger passkey-remove" : "ghost") + " small",
        type: "button", "aria-label": action.danger ? `Remove ${passkey.name || "passkey"}` : null,
        onclick: action.run,
      }, action.danger ? solarIcon(action.icon) : action.label);
      return action.danger ? attachScreenCaption(control, "Remove") : control;
    }));
  const mobile = overflowActionsMenu(`Actions for ${passkey.name || "passkey"}`,
    actions.map((action) => el("button", {
      class: "action-menu-item" + (action.danger ? " danger" : ""),
      type: "button", role: "menuitem", onclick: action.run,
    }, solarIcon(action.icon), action.label)), "mobile-row-actions");
  return el("div", { class: "responsive-row-actions passkey-row-actions" }, desktop, mobile);
}

function unavailableCard(title, note) {
  return el("div", { class: "card unavailable-card", role: "alert" },
    el("div", {}, el("strong", {}, title), el("p", { class: "muted" }, note)),
    el("button", { class: "btn ghost small", type: "button", onclick: () => renderPage() }, "Retry"));
}

function securitySectionHead(title, description, action = null) {
  return el("div", { class: "security-section-head" },
    el("div", {}, el("h2", {}, title), description ? el("p", { class: "muted" }, description) : null),
    action);
}

function passkeyCard(passkeys, hasLocalPasskey) {
  if (passkeys === null) {
    return [
      securitySectionHead("Passkeys", "Use this device, another device, or a FIDO2 security key."),
      unavailableCard("Passkeys unavailable.", "Could not load passkeys."),
    ];
  }
  const supported = DEMO_MODE || passkeysSupported();
  const currentRP = location.hostname.toLowerCase();
  const addButton = el("button", {
    class: "btn primary",
    disabled: supported ? null : "",
    title: supported ? "Add a passkey" : "Passkeys require HTTPS or localhost",
    onclick: openPasskeyEnrollment,
  }, "Add passkey");
  const content = passkeys.length
    ? el("div", { class: "card passkey-list" }, passkeys.map((passkey) => {
      const passkeyRP = String(passkey.rp_id || "").toLowerCase();
      const isCurrentRP = passkeyRP === currentRP;
      const kind = passkey.backed_up
        ? "Synced passkey"
        : passkey.backup_eligible ? "Sync available" : "Device or security key";
      return el("div", { class: "passkey-row" },
        el("span", { class: "passkey-row-icon", "aria-hidden": "true" }, solarIcon("key-linear")),
        el("div", { class: "passkey-row-copy" },
          el("div", { class: "passkey-row-title" },
            el("strong", {}, passkey.name || "Passkey"),
            el("span", { class: "tag passkey-kind" }, kind),
            !isCurrentRP ? el("span", { class: "tag passkey-other-origin" }, "Different address") : null),
          el("div", { class: "passkey-row-details muted" },
            el("span", { class: "passkey-row-origin" },
              isCurrentRP ? "This panel address" : `Added on ${passkey.rp_id || "another address"}`),
            el("span", {}, `Added ${fmtTime(passkey.created_at)}`),
            el("span", {}, passkey.last_used_at ? `Last used ${fmtTime(passkey.last_used_at)}` : "Not used yet"))),
        passkeyRowActions(passkey, hasLocalPasskey));
    }))
    : el("div", { class: "card passkey-empty" },
      el("strong", {}, "No passkeys added"),
      el("p", { class: "muted" }, "Add one to sign in without entering your username, password, or TOTP code."));
  const availability = supported
    ? el("p", { class: "passkey-origin-note muted" }, solarIcon("lock-keyhole-linear"),
      el("span", {}, "Passkeys are tied to ", el("strong", {}, location.hostname), ". If you use Bonghos at another address, add a passkey there too."))
    : el("div", { class: "alert danger passkey-support-warning" },
      "Passkeys are unavailable here. Open Bonghos over HTTPS or localhost in a WebAuthn-compatible browser.");
  return [
    securitySectionHead("Passkeys", "Use this device, another device, or a FIDO2 security key.", addButton),
    availability,
    content,
  ];
}

async function pageSecurity(main) {
  const [host, passkeys, recoveryCodes, sessions] = await Promise.all([
    can("host.view") ? api("/host").catch(() => null) : Promise.resolve(null),
    api("/passkeys").catch(() => null),
    api("/account/recovery-codes").catch(() => null),
    api("/account/sessions").catch(() => null),
  ]);
  if (!main.isConnected || S.page !== "security") return;
  const runningSessions = Array.isArray(sessions) ? sessions.length : null;
  const hasLocalPasskey = accountHasLocalPasskey(passkeys || []);
  const secureConnection = location.protocol === "https:";
  const sessionHours = Number(host?.session_hours);
  const postureItem = (icon, title, status, note, warning = false) => el("div", { class: "security-posture-item" },
    el("span", { class: "security-posture-icon", "aria-hidden": "true" }, solarIcon(icon)),
    el("div", { class: "security-posture-copy" }, el("strong", {}, title), el("span", { class: "muted" }, note)),
    el("span", { class: "tag security-posture-state" + (warning ? " is-warning" : "") }, status));
  const protectionItems = [
    postureItem("shield-check-linear", "Password and TOTP", "Required", "Remain available as a fallback sign-in method after you add a passkey."),
    postureItem("lock-keyhole-linear", "Password storage", "Argon2id", "Passwords are hashed and never stored as plaintext."),
    postureItem("shield-keyhole-linear", "Sign-in throttling", "Enabled", "Repeated failed sign-ins are temporarily rate limited."),
    postureItem("shield-keyhole-linear", "Session protection",
      Number.isFinite(sessionHours) ? `${sessionHours} hours` : "Protected",
      Number.isFinite(sessionHours)
        ? `Sessions expire after ${sessionHours} hours. HttpOnly, SameSite cookies and CSRF verification protect panel actions.`
        : "HttpOnly, SameSite cookies and CSRF verification protect panel actions."),
    postureItem("key-linear", "Passkeys",
      passkeys === null ? "Unavailable" : (passkeys || []).length ? `${(passkeys || []).length} added` : "None added",
      passkeys === null ? "Could not load passkeys."
        : hasLocalPasskey ? "A passkey is available for sign-in at this address."
        : (passkeys || []).length ? "No passkey is available at this address yet."
        : "Add a passkey to sign in without your password and TOTP code.",
      passkeys === null || !(passkeys || []).length),
    postureItem(secureConnection ? "lock-keyhole-linear" : "danger-triangle-linear", "Current connection",
      secureConnection ? "HTTPS" : "HTTP",
      secureConnection ? "Traffic between this browser and the panel is encrypted." : "Traffic is not encrypted. Use HTTPS before exposing the panel.",
      !secureConnection),
  ];
  const protectionSection = el("section", {
    id: "account-protection-details",
    class: "security-protection-details hidden",
  },
    securitySectionHead("Account protection", "Protections for your sign-in and current session."),
    el("div", { class: "card security-posture-card" },
      el("div", { class: "security-posture-list" }, protectionItems)));
  const protectionToggle = dividerToggle("Show yapping", "Hide yapping", "account-protection-details",
    () => protectionSection.classList.toggle("hidden") === false);
  main.innerHTML = "";
  main.append(
    pageHeader("Security", "Sign-in methods and account protection."),
    securitySectionHead("Sign-in credentials", "Sensitive changes require your current password plus TOTP or a recovery code, or a user-verified passkey."),
    accountCredentialsCard(hasLocalPasskey),
    ...passkeyCard(passkeys, hasLocalPasskey),
    securitySectionHead("Recovery codes", "One-time fallback codes. Their plaintext is shown only when generated and cannot be viewed again."),
    recoveryCodeCard(recoveryCodes, hasLocalPasskey),
    securitySectionHead("Sessions", "Browsers and devices currently signed in to your account."),
    el("div", { class: "card recovery-code-card" },
      el("span", { class: "account-security-icon recovery-code-icon", "aria-hidden": "true" },
        solarIcon("laptop-linear")),
      el("div", { class: "recovery-code-summary" },
        el("strong", {}, runningSessions === null ? "Sessions unavailable"
          : `${runningSessions} running`),
        el("span", { class: "muted" }, runningSessions === null
          ? "Could not load your sessions."
          : runningSessions === 1 ? "This device is signed in."
          : "Includes this device. Sign out anything you do not recognise.")),
      el("button", { class: "btn ghost small", type: "button",
        onclick: () => showAccountSessions("/account/sessions", "Your sessions", true) }, "Manage sessions")),
    el("div", { class: "security-yapping-toggle-row" }, protectionToggle),
    protectionSection);
}

const BOT_EVENT_FIELDS = [
  ["notify_server_started", "Server started", "When the game server is ready", "Start"],
  ["notify_server_stopped", "Server stopping", "As soon as shutdown begins", "Stop"],
  ["notify_player_joined", "Player joins", "Includes player and server names", "Joins"],
  ["notify_player_left", "Player leaves", "Includes player and server names", "Leaves"],
];

function botProviderName(provider) {
  return provider === "telegram" ? "Telegram" : "Discord";
}

function botProviderMark(provider) {
  return el("span", { class: `bot-provider-mark ${provider}`, "aria-hidden": "true" },
    el("img", {
      class: "bot-provider-logo",
      src: provider === "telegram" ? "/Telegram.png" : "/Discord.png",
      alt: "",
    }));
}

function botPowerButton(bot, syncRoutes) {
  const button = el("button", {
    class: "bot-power" + (bot.enabled ? " is-on" : ""),
    type: "button",
    "aria-pressed": String(!!bot.enabled),
    "aria-label": `${bot.enabled ? "Turn off" : "Turn on"} ${bot.name}`,
    onclick: async () => {
      const next = !bot.enabled;
      button.disabled = true;
      try {
        const updated = await api(`/bots/${bot.id}`, { method: "PATCH", json: { enabled: next } });
        bot.enabled = updated.enabled;
        button.classList.toggle("is-on", next);
        syncRoutes?.();
        button.closest(".bot-card")?.classList.toggle("is-disabled", !next);
        button.setAttribute("aria-pressed", String(next));
        button.setAttribute("aria-label", `${next ? "Turn off" : "Turn on"} ${bot.name}`);
        button.querySelector(".bot-power-label").textContent = next ? "On" : "Off";
        toast(`${bot.name} turned ${next ? "on" : "off"}`, "ok");
      } catch (error) { toast(error.message, "err"); }
      finally { button.disabled = false; }
    },
  }, el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
  el("span", { class: "bot-power-label" }, bot.enabled ? "On" : "Off"));
  return button;
}

function botDiscoveredContainers(bot) {
  return (bot.discovered_destinations || []).filter((entry) => entry?.id &&
    (bot.provider !== "discord" || entry.type === "guild"));
}

function botDestinations(bot) {
  let configured = [];
  if (Array.isArray(bot.destinations) && bot.destinations.length) {
    configured = bot.destinations.filter((destination) => destination && destination.id);
  } else if (bot.destination_id) {
    configured = [{ id: bot.destination_id, name: "", type: "" }];
  }
  const discovered = botDiscoveredContainers(bot);
  if (!discovered.length) return configured;
  return configured.map((destination) => {
    const match = bot.provider === "discord"
      ? discovered.find((container) => String(container.guild_id || container.id) === String(destination.guild_id || ""))
      : discovered.find((container) => String(container.id) === String(destination.id));
    return match ? { ...match, ...destination, discovered_at: destination.discovered_at || match.discovered_at } : destination;
  });
}

function botGroupInitials(destination) {
  const words = String(destination?.name || "").trim().split(/\s+/).filter(Boolean);
  if (!words.length) return "#";
  return (words.length > 1 ? words[0][0] + words[1][0] : words[0].slice(0, 2)).toUpperCase();
}

function botGroupAvatar(destination, bot = null) {
  const inline = String(destination?.photo_data_url || "");
  const local = String(destination?.photo_url || "");
  let source = /^data:image\/(?:png|jpeg|webp);base64,/i.test(inline) ? inline : "";
  if (!source && local.startsWith("/")) source = local;
  if (!source && bot?.id) {
    source = `/api/bots/${encodeURIComponent(bot.id)}/telegram/destinations/${encodeURIComponent(destination.id)}/photo`;
  }
  const avatar = el("span", { class: "bot-group-avatar", "aria-hidden": "true" }, botGroupInitials(destination));
  if (source) {
    avatar.append(el("img", {
      src: source, alt: "", loading: "lazy",
      onerror: (event) => event.currentTarget.remove(),
    }));
  }
  return avatar;
}

function discordServerAvatar(destination) {
  const guildID = String(destination?.guild_id || "");
  const icon = String(destination?.guild_icon || "");
  const source = DEMO_MODE && destination?.photo_url?.startsWith("/") ? destination.photo_url :
    /^\d{10,25}$/.test(guildID) && /^[A-Za-z0-9_]+$/.test(icon)
    ? `https://cdn.discordapp.com/icons/${guildID}/${icon}.png?size=64`
    : "";
  const avatar = el("span", { class: "bot-group-avatar", "aria-hidden": "true" }, botGroupInitials({ name: destination?.guild_name }));
  if (source) avatar.append(el("img", { src: source, alt: "", loading: "lazy", onerror: (event) => event.currentTarget.remove() }));
  return avatar;
}

async function botInviteURL(bot) {
  const result = await api(`/bots/${bot.id}/invite`);
  const invite = new URL(String(result?.url || ""));
  const allowed = bot.provider === "telegram"
    ? invite.protocol === "https:" && invite.hostname === "t.me"
    : invite.protocol === "https:" && invite.hostname === "discord.com";
  if (!allowed) throw new Error("The provider returned an invalid invite link");
  if (bot.provider === "telegram") {
    return `${invite.origin}${invite.pathname}?startgroup`;
  }
  return invite.href;
}

async function inviteBot(bot) {
  const popup = window.open("about:blank", "_blank");
  if (popup) popup.opener = null;
  try {
    const inviteURL = await botInviteURL(bot);
    if (popup) popup.location.replace(inviteURL);
    else if (!window.open(inviteURL, "_blank", "noopener,noreferrer")) {
      throw new Error("Allow pop-ups to open the bot invite");
    }
  } catch (error) {
    if (popup) popup.close();
    toast(error.message, "err");
  }
}

async function copyBotInvite(bot, button) {
  button.disabled = true;
  try {
    await copyText(await botInviteURL(bot), "Bot invite link copied");
  } catch (error) {
    toast(error.message, "err");
  } finally {
    button.disabled = false;
  }
}

function botInviteControls(bot, style = "primary") {
  const buttonClass = `btn ${style} small`;
  return el("span", { class: `bot-invite-group is-${style}` },
    el("button", { class: buttonClass, onclick: () => inviteBot(bot) }, "Invite Bot"),
    el("button", {
      class: buttonClass + " bot-invite-copy",
      type: "button",
      title: "Copy invite link",
      "aria-label": "Copy invite link",
      onclick: (event) => copyBotInvite(bot, event.currentTarget),
    }, solarIcon("copy-linear")));
}

function botDate(label, timestamp) {
  return el("span", {}, timestamp
    ? [`${label} on `, el("time", { datetime: timestamp }, fmtTimeToMinute(timestamp))]
    : `${label} date unavailable`);
}

const botTestCooldowns = new Map();

function botRouteManager(bot) {
  const root = el("section", { class: "bot-route-manager", "aria-label": "Destinations" });
  const list = el("div", { class: "bot-route-list" }, el("p", { class: "muted" }, "Loading destinations…"));
  const telegram = bot.provider === "telegram";
  const routePath = `/bots/${bot.id}/routes`;
  const routeExpansion = new Map();
  const expandedDestinations = new Set();
  const expandedContainers = new Set();
  let servers = [];
  let refreshInFlight = false;
  let pendingChanges = 0;
  let syncTestButtons = [];

  async function refresh() {
    if (refreshInFlight || pendingChanges) return;
    refreshInFlight = true;
    refreshButton.disabled = true;
    try {
      const [bots, options] = await Promise.all([api("/bots"), api("/bots/options")]);
      const latest = bots.find((entry) => entry.id === bot.id);
      if (!latest) throw new Error("Notification bot not found");
      if (pendingChanges) return;
      Object.assign(bot, latest);
      servers = options.servers;
      render();
    } catch (error) {
      if (!list.querySelector(".bot-container")) list.replaceChildren(el("p", { class: "muted" }, error.message));
      toast(error.message, "err");
    } finally {
      refreshInFlight = false;
      refreshButton.disabled = false;
    }
  }

  const refreshButton = el("button", { class: "btn ghost small", type: "button", onclick: refresh }, "Refresh");
  root.append(
    el("div", { class: "bot-group-heading" }, el("span", { class: "bot-destinations-label" }, "Destinations"),
      el("div", { class: "bot-group-heading-actions" }, botInviteControls(bot, "ghost"), refreshButton)),
    el("p", { class: "hint" }, "Run ", el("span", { class: "bot-command-hint" }, "/bonghos here"), ` in the ${telegram ? "group or topic" : "channel"}, then assign a game server. Route changes save immediately.`),
    list);

  async function change(control, action, onError = null) {
    pendingChanges++;
    control.disabled = true;
    try {
      await action();
    } catch (error) {
      onError?.();
      toast(error.message, "err");
    } finally {
      pendingChanges--;
      control.disabled = false;
    }
  }

  function serverPicker(destination, routes, route = null) {
    const assigned = new Set(routes.map((entry) => entry.server_id));
    const available = servers.filter((server) => !assigned.has(server.id));
    const placeholder = available.length ? "Choose game server" : (servers.length ? "All game servers assigned" : "No game servers available");
    const select = el("select", { "aria-label": "Game server", disabled: available.length ? null : "" },
      el("option", { value: "" }, placeholder),
      available.map((server) => el("option", { value: server.id }, server.name)));
    const actionLabel = route ? "Assign game server" : "Add game server";
    const add = attachScreenCaption(el("button", {
      class: "btn ghost small bot-route-add", type: "button", disabled: "",
      "aria-label": actionLabel, title: actionLabel,
    }, solarIcon("add-circle-linear")), actionLabel);
    select.addEventListener("change", () => { add.disabled = !select.value; });
    add.addEventListener("click", () => change(add, async () => {
      const serverID = Number(select.value);
      const result = route
        ? await api(`${routePath}/${route.id}`, { method: "PATCH", json: { server_id: serverID } })
        : await api(routePath, { method: "POST", json: {
          destination_id: destination.id, thread_id: destination.thread_id || 0, server_id: serverID,
        } });
      bot.routes = route ? bot.routes.map((entry) => entry.id === result.id ? result : entry) : [...bot.routes, result];
      routeExpansion.set(result.id, !!add.closest("details")?.open);
      render();
      list.querySelector(`[data-route-id="${result.id}"] .bot-route-toggle`)?.focus({ preventScroll: true });
    }));
    return el("div", { class: "bot-route-picker" }, select, add);
  }

  function routeRow(destination, route, server, routes, destinationName) {
    const name = server?.name || (route.server_id ? "Game server unavailable" : "No game server assigned");
    const row = el("div", { class: "bot-route", "data-route-id": route.id });
    const eventsSummary = el("span", { class: "muted", "aria-live": "polite" });
    const eventAvailable = (field) => server?.events.includes(field.slice("notify_".length));
    const updateSummary = () => {
      eventsSummary.textContent = !route.enabled ? "Off" : BOT_EVENT_FIELDS
        .filter(([field]) => route[field] && eventAvailable(field)).map(([, , , label]) => label).join(", ") || "Muted";
    };
    updateSummary();

    const open = routeExpansion.get(route.id) ?? false;
    const body = el("div", { class: "bot-route-body", id: `bot-route-body-${route.id}`, hidden: open ? null : "" });
    const toggle = el("button", {
      class: "bot-route-toggle", type: "button", "aria-expanded": String(open), "aria-controls": body.id,
      onclick: () => {
        body.hidden = !body.hidden;
        toggle.setAttribute("aria-expanded", String(!body.hidden));
        routeExpansion.set(route.id, !body.hidden);
      },
    }, el("span", { class: "bot-route-identity" },
      server ? serverCardIcon(server) : null,
      el("span", { class: "bot-route-copy" }, el("strong", {}, name),
        el("span", { class: "bot-route-meta" },
          server?.created_at ? el("span", { class: "muted" }, botDate("Server added", server.created_at)) : null,
          eventsSummary))), solarIcon("alt-arrow-down-linear"));
    const testReason = () => destination.approved === false ? "Approve the destination to send a test"
      : !destination.connected ? "Reconnect the destination to send a test"
      : !server ? "Assign a game server to send a test" : !bot.enabled || !route.enabled
        ? "Turn on the bot and route to send a test" : "";
    let sending = false;
    const cooldownKey = `${bot.id}:${route.id}`;
    let cooldownTimer = null;
    const testButton = el("button", {
      class: "btn ghost small", type: "button", "aria-label": `Send test for ${name} to ${destinationName}`,
      onclick: async () => {
        sending = true;
        let reload = false;
        pendingChanges++;
        syncTest();
        try {
          await api(`${routePath}/${route.id}/test`, { method: "POST", json: {} });
          botTestCooldowns.set(cooldownKey, Date.now() + 5000);
          toast(`Test sent to ${destinationName}`, "ok");
        } catch (error) {
          toast(error.message, "err");
          reload = error.status === 409;
        } finally {
          sending = false;
          pendingChanges--;
          syncTest();
          if (reload) void refresh();
        }
      },
    }, "Send test");
    function syncTest() {
      clearTimeout(cooldownTimer);
      const reason = testReason();
      const remaining = Math.ceil(((botTestCooldowns.get(cooldownKey) || 0) - Date.now()) / 1000);
      if (remaining <= 0) botTestCooldowns.delete(cooldownKey);
      testButton.disabled = sending || !!reason || remaining > 0;
      testButton.title = reason || "Send a test notification";
      setButtonLabel(testButton, remaining > 0 ? `Send test (${remaining}s)` : "Send test");
      if (remaining > 0) cooldownTimer = setTimeout(syncTest, Math.min(1000, (botTestCooldowns.get(cooldownKey) || 0) - Date.now()));
    }
    syncTest();
    syncTestButtons.push(syncTest);

    const patch = async (values) => {
      Object.assign(route, await api(`${routePath}/${route.id}`, { method: "PATCH", json: values }));
      updateSummary();
      syncTest();
    };
    if (server) {
      const options = BOT_EVENT_FIELDS.map(([field, label, note]) => {
        const supported = eventAvailable(field);
        const input = el("input", { type: "checkbox", disabled: supported ? null : "", "aria-label": `${label} for ${name}` });
        input.checked = supported && !!route[field];
        input.addEventListener("change", () => change(input, () => patch({ [field]: input.checked }),
          () => { input.checked = !!route[field]; }));
        return el("label", { class: "bot-event-option check-row" + (supported ? "" : " is-unavailable") },
          el("span", { class: "bot-event-copy" }, el("strong", {}, label),
            el("small", {}, supported ? note : "This game doesn’t report this event yet")), input);
      });
      body.append(el("div", { class: "bot-events-title" }, "Notify when"),
        el("div", { class: "bot-event-grid", role: "group", "aria-label": `Notify when for ${name}` }, options));
    } else if (route.server_id) {
      body.append(serverPicker(destination, routes, route));
    }
    const enabled = el("input", { type: "checkbox" });
    enabled.checked = route.enabled;
    enabled.addEventListener("change", () => change(enabled, () => patch({ enabled: enabled.checked }),
      () => { enabled.checked = route.enabled; }));

    const remove = attachScreenCaption(el("button", {
      class: "btn danger small icon-button bot-route-remove", type: "button",
      "aria-label": "Remove route", title: "Remove route",
    }, solarIcon("trash-bin-trash-linear")), "Remove route");
    remove.addEventListener("click", () => {
      modal("Remove route", [
        el("p", {}, `Remove the route for “${name}” to ${destinationName}?`),
      ], [
        ["Cancel", "ghost", (close) => close()],
        ["Remove", "danger", async (close, event) => {
          const button = event.currentTarget;
          button.disabled = true;
          try {
            await api(`${routePath}/${route.id}`, { method: "DELETE" });
            bot.routes = bot.routes.filter((entry) => entry.id !== route.id);
            routeExpansion.delete(route.id);
            render();
            if (close()) refreshButton.focus({ preventScroll: true });
          } catch (error) {
            button.disabled = false;
            toast(error.message, "err");
          }
        }],
      ]);
    });
    body.append(el("div", { class: "bot-route-actions" },
      el("label", { class: "check-row" }, enabled, "Route enabled"),
      el("div", { class: "bot-route-buttons" }, remove, testButton)));
    row.append(toggle, body);
    return row;
  }

  function render() {
    syncTestButtons = [];
    const destinations = botDestinations(bot);
    const containers = new Map(botDiscoveredContainers(bot).map((entry) =>
      [String(telegram ? entry.id : entry.guild_id || entry.id), { ...entry, targets: [] }]));
    for (const destination of destinations) {
      const key = String(telegram ? destination.id : destination.guild_id || destination.id);
      if (!containers.has(key)) containers.set(key, { ...destination, targets: [] });
      containers.get(key).targets.push(destination);
    }
    if (!containers.size) {
      list.replaceChildren(el("p", { class: "muted bot-container-empty" }, "No destinations yet."));
      return;
    }
    const sections = [...containers].map(([containerKey, container]) => {
      const name = (telegram ? container.name : container.guild_name || (container.type === "guild" ? container.name : "")) ||
        (telegram ? container.id : "Discord group");
      const heading = el("summary", { class: "bot-container-heading" },
        telegram ? botGroupAvatar(container, bot) : discordServerAvatar({ ...container, guild_name: name }),
        el("span", { class: "bot-container-name" }, el("strong", {}, name),
          el("span", { class: "muted bot-container-date" },
            botDate(container.joined_at || !container.discovered_at ? "Group added" : "Group first seen",
              container.joined_at || container.discovered_at))),
        solarIcon("alt-arrow-down-linear", "bot-container-chevron"));
      const targets = container.targets.map((destination) => {
        const destinationName = telegram ? (destination.thread_id ? destination.thread_name || `Topic ${destination.thread_id}` : "General")
          : `#${String(destination.name || destination.id).replace(/^#/, "")}`;
        const routes = bot.routes.filter((route) => route.destination_id === destination.id &&
          Number(route.thread_id || 0) === Number(destination.thread_id || 0));
        const key = `${destination.id}:${destination.thread_id || 0}`;
        return el("details", {
          class: "bot-destination-panel",
          open: expandedDestinations.has(key) ? "" : null,
          ontoggle: ({ currentTarget }) => {
            if (!currentTarget.isConnected) return;
            if (currentTarget.open) {
              expandedDestinations.add(key);
              return;
            }
            expandedDestinations.delete(key);
            currentTarget.querySelectorAll('.bot-route-toggle[aria-expanded="true"]').forEach((toggle) => toggle.click());
          },
        },
          el("summary", { class: "bot-channel-heading" },
            el("span", { class: "bot-channel-copy" }, el("strong", {}, destinationName),
              el("span", { class: "muted bot-destination-meta" },
                botDate(`${telegram ? (destination.thread_id ? "Topic" : "Destination") : "Channel"} added`, destination.added_at),
                destination.connected ? (destination.approved === false ? el("span", { class: "bot-destination-status" }, "Pending approval") : null) : el("span", { class: "bot-destination-status" }, "Disconnected"))),
            solarIcon("alt-arrow-down-linear", "bot-channel-chevron")),
          el("div", { class: "bot-route-items" },
            routes.length ? null : el("span", { class: "muted" }, "No game server assigned"),
            destination.connected && destination.approved !== false ? serverPicker(destination, routes, routes.find((route) => !route.server_id)) : null,
            destination.connected && destination.approved === false ? el("button", {
              class: "btn", type: "button", onclick: async () => {
                try {
                  await api(`/bots/${bot.id}/destinations/${encodeURIComponent(destination.id)}/approve`, {
                    method: "POST", json: { thread_id: destination.thread_id || 0 },
                  });
                  toast("Notification destination approved", "ok");
                  renderPage();
                } catch (error) { toast(error.message, "err"); }
              },
            }, "Approve destination") : null,
            routes.map((route) => routeRow(destination, route, servers.find((server) => server.id === route.server_id), routes, destinationName)),
            destination.connected ? null : el("p", { class: "hint" }, "Run /bonghos here again to reconnect.")));
      });
      return el("details", {
        class: "bot-container",
        open: expandedContainers.has(containerKey) ? "" : null,
        ontoggle: ({ currentTarget }) => {
          if (!currentTarget.isConnected) return;
          if (currentTarget.open) {
            expandedContainers.add(containerKey);
            return;
          }
          expandedContainers.delete(containerKey);
          currentTarget.querySelectorAll(".bot-destination-panel[open]").forEach((channel) => { channel.open = false; });
        },
      }, heading,
        targets.length ? el("div", { class: "bot-channel-list" }, targets)
          : el("p", { class: "muted bot-container-empty" },
            container.connected === false ? "Disconnected" : "No notification destinations connected."));
    });
    list.replaceChildren(el("div", { class: "bot-containers" }, sections));
  }

  void refresh();
  return { root, syncPower: () => syncTestButtons.forEach((sync) => sync()) };
}

function botCard(bot) {
  return el("article", { class: "card bot-card" + (bot.enabled ? "" : " is-disabled") },
    el("div", { class: "bot-card-head" },
      botProviderMark(bot.provider),
      el("div", { class: "bot-card-identity" },
        el("strong", { title: bot.name }, bot.name),
        el("span", { class: "muted" }, botProviderName(bot.provider))),
      el("div", { class: "bot-card-controls" },
        attachScreenCaption(el("button", { class: "btn icon-button bot-card-primary-action", type: "button",
          "aria-label": `Edit ${bot.name}`, onclick: () => botEditor(bot) }, solarIcon("pen-new-square-linear")), "Edit"),
        botPowerButton(bot))));
}

function botEditor(existing = null, currentBots = []) {
  const name = el("input", { value: existing?.name || "", maxlength: "80", autocomplete: "off", placeholder: "Bot name" });
  const providerCounts = (currentBots || []).reduce((counts, bot) => {
    counts[bot.provider] = (counts[bot.provider] || 0) + 1;
    return counts;
  }, {});
  const availableProviders = existing
    ? [{ value: existing.provider, label: botProviderName(existing.provider) }]
    : [{ value: "telegram", label: "Telegram" }, { value: "discord", label: "Discord" }]
      .filter((option) => (providerCounts[option.value] || 0) < 2);
  if (!availableProviders.length) {
    toast("Up to two Telegram bots and two Discord bots can be connected", "err");
    return;
  }
  const provider = el("select", {}, ...availableProviders.map((option) =>
    el("option", { value: option.value }, option.label)));
  provider.value = existing?.provider || availableProviders[0].value;
  const token = el("input", {
    type: "password", autocomplete: "new-password", spellcheck: "false",
    placeholder: existing ? "Leave blank to keep the current token" : "Paste the bot token",
  });
  const tokenField = el("div", { class: "field-row" },
    el("label", {}, existing ? "New bot token (optional)" : "Bot token", passwordField(token, { label: "bot token" })));
  const dnsServer = el("input", {
    value: existing?.dns_server || "", autocomplete: "off", spellcheck: "false",
    inputmode: "text", placeholder: "System DNS (for example, 1.1.1.1)",
  });
  const dnsServerField = el("div", { class: "field-row" },
    el("label", {}, "DNS server (optional)", dnsServer));
  const advancedFields = el("div", {
    id: "bot-advanced-fields", class: "bot-advanced-fields", "aria-hidden": "true",
  }, el("div", { class: "bot-advanced-fields-inner" }, tokenField, dnsServerField));
  advancedFields.inert = true;
  const advancedOpenToggle = el("button", {
    class: "bot-more-toggle", type: "button", "aria-expanded": "false", "aria-controls": "bot-advanced-fields",
  }, el("span", {}, "Show more"), solarIcon("alt-arrow-down-linear", "bot-more-icon"));
  const advancedCloseToggle = el("button", {
    class: "bot-more-toggle hidden", type: "button", "aria-expanded": "true", "aria-controls": "bot-advanced-fields",
  }, el("span", {}, "Show less"), solarIcon("alt-arrow-up-linear", "bot-more-icon"));
  const advancedDrawer = el("div", { class: "bot-advanced-drawer" },
    advancedOpenToggle, advancedFields, advancedCloseToggle);
  let modalResizeAnimation = null;
  const applyAdvancedState = (expanded) => {
    advancedOpenToggle.classList.toggle("hidden", expanded);
    advancedCloseToggle.classList.toggle("hidden", !expanded);
    advancedFields.classList.toggle("is-expanded", expanded);
    advancedFields.setAttribute("aria-hidden", String(!expanded));
    advancedFields.inert = !expanded;
  };
  const setAdvancedExpanded = (expanded) => {
    const dialog = advancedDrawer.closest(".modal");
    const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!dialog || reducedMotion || typeof dialog.animate !== "function") {
      applyAdvancedState(expanded);
      return;
    }
    modalResizeAnimation?.cancel();
    const startHeight = dialog.getBoundingClientRect().height;
    advancedFields.classList.add("is-measuring");
    applyAdvancedState(expanded);
    const endHeight = dialog.getBoundingClientRect().height;
    applyAdvancedState(!expanded);
    void dialog.offsetHeight;
    advancedFields.classList.remove("is-measuring");
    applyAdvancedState(expanded);
    modalResizeAnimation = dialog.animate([
      { height: `${startHeight}px` },
      { height: `${endHeight}px` },
    ], { duration: 240, easing: "cubic-bezier(0.2, 0, 0, 1)" });
  };
  advancedOpenToggle.addEventListener("click", () => setAdvancedExpanded(true));
  advancedCloseToggle.addEventListener("click", () => setAdvancedExpanded(false));
  const enabled = el("input", { type: "checkbox" });
  enabled.checked = true;
  const eventInputs = {};
  provider.disabled = !!existing;
  const destinations = existing ? botRouteManager(existing) : null;

  const notificationRows = existing ? [] : BOT_EVENT_FIELDS.map(([field, label, note]) => {
    const input = el("input", { type: "checkbox" });
    input.checked = existing ? !!existing[field] : true;
    eventInputs[field] = input;
    return el("label", { class: "bot-modal-event check-row" }, input,
      el("span", {}, el("strong", {}, label), el("small", {}, note)));
  });

  modal(existing ? "Edit bot" : "Add bot", [
    existing ? el("div", { class: "bot-editor-status" }, el("span", {}, "Bot status"), botPowerButton(existing, destinations.syncPower)) : null,
    el("div", { class: "field-row" }, el("label", {}, "Name", name)),
    el("div", { class: "field-row" }, el("label", {}, "Provider", provider)),
    existing ? advancedDrawer : tokenField,
    existing ? null : dnsServerField,
    destinations?.root || el("p", { class: "hint" }, "Save and invite the bot to connect destinations."),
    existing ? null : el("label", { class: "check-row bot-enabled-row" }, enabled, " Bot enabled"),
    existing ? null : el("h3", { class: "bot-modal-heading" }, "Default notifications"),
    existing ? null : el("div", { class: "bot-modal-events" }, notificationRows),
  ], [
    ...(existing && !DEMO_DEBUG_BOTS ? [["Remove bot", "danger", (close) => removeBot(existing, close)]] : []),
    ["Cancel", "ghost", (close) => close()],
    [existing ? "Save changes" : "Add bot", "primary", async (close) => {
      if (!name.value.trim()) { toast("Bot name is required", "err"); name.focus(); return; }
      if (!token.value.trim() && !existing) {
        toast("Bot token is required", "err");
        token.focus(); return;
      }
      const body = { name: name.value.trim() };
      if (!existing) {
        body.provider = provider.value;
        body.enabled = enabled.checked;
        BOT_EVENT_FIELDS.forEach(([field]) => { body[field] = eventInputs[field].checked; });
      }
      if (token.value.trim()) body.token = token.value.trim();
      body.dns_server = dnsServer.value.trim();
      try {
        if (existing) await api(`/bots/${existing.id}`, { method: "PATCH", json: body });
        else await api("/bots", { method: "POST", json: body });
        close();
        toast(existing ? "Bot updated" : "Bot added. Run /bonghos here to connect a destination.", "ok");
        if (!existing) await renderPage();
      } catch (error) { toast(error.message, "err"); }
    }],
  ], existing ? () => void renderPage() : null, existing ? "bot-edit-modal" : "");
}

function removeBot(bot, closeEditor) {
  modal("Remove bot", [el("p", {}, `Remove “${bot.name}”? Its encrypted token and notification settings will be deleted.`)], [
    ["Cancel", "ghost", (close) => close()],
    ["Remove", "danger", async (close, event) => {
      const button = event.currentTarget;
      button.disabled = true;
      try {
        await api(`/bots/${bot.id}`, { method: "DELETE" });
        close();
        closeEditor();
        toast("Bot removed", "ok");
      } catch (error) { toast(error.message, "err"); }
      finally { button.disabled = false; }
    }],
  ]);
}

function settingsSectionHeading(id, title, subtitle, action = null) {
  return el("div", { class: "settings-section-head" },
    el("div", {}, el("h2", { id }, title), subtitle ? el("p", { class: "muted" }, subtitle) : null),
    action);
}

function admissionSettingsSection(config) {
  const number = (value, min, max) => el("input", {
    type: "number", value: String(value ?? ""), min: String(min), max: String(max),
    step: "1", inputmode: "numeric", required: "",
  });
  const warn = number(config.warn_percent, 1, 1000);
  const confirm = number(config.confirm_percent, 1, 1000);
  const bedrock = number(config.bedrock_mb, 64, 1048576);
  const terraria = number(config.terraria_mb, 64, 1048576);
  const hytale = number(config.hytale_mb, 64, 1048576);
  const modded = number(config.modded_mb, 64, 1048576);
  const save = el("button", { class: "btn primary", type: "button", onclick: async () => {
    const inputs = [warn, confirm, bedrock, terraria, hytale, modded];
    const invalid = inputs.find((input) => !input.checkValidity());
    if (invalid) { invalid.reportValidity(); invalid.focus(); return; }
    if (Number(confirm.value) < Number(warn.value)) {
      toast("Confirm percent must be at least the warn percent.", "err");
      confirm.focus();
      return;
    }
    save.disabled = true;
    try {
      await api("/admission", { method: "PUT", json: {
        warn_percent: Number(warn.value), confirm_percent: Number(confirm.value),
        bedrock_mb: Number(bedrock.value), terraria_mb: Number(terraria.value),
        hytale_mb: Number(hytale.value), modded_mb: Number(modded.value),
      } });
      toast("Memory admission settings saved", "ok");
    } catch (error) { toast(error.message, "err"); }
    finally { save.disabled = false; }
  } }, "Save admission settings");
  const hostNote = config.host_bytes
    ? ` Host RAM: ${(config.host_bytes / 1073741824).toFixed(1)} GiB.` : "";
  return el("section", { class: "settings-page-section", "aria-labelledby": "settings-admission" },
    settingsSectionHeading("settings-admission", "Memory admission",
      "Warns or asks before a start would overcommit host RAM." + hostNote),
    el("div", { class: "card server-properties-card" },
      el("section", { class: "flow-section config-group" },
        el("div", { class: "server-properties-fields" },
          el("div", { class: "field-row" }, el("label", {}, "Warn at (% of host RAM)", warn)),
          el("div", { class: "field-row" }, el("label", {}, "Confirm at (% of host RAM)", confirm)),
          el("div", { class: "field-row" }, el("label", {}, "Bedrock preset (MiB)", bedrock)),
          el("div", { class: "field-row" }, el("label", {}, "Terraria preset (MiB)", terraria)),
          el("div", { class: "field-row" }, el("label", {}, "Hytale preset (MiB)", hytale)),
          el("div", { class: "field-row" }, el("label", {}, "Modded fallback preset (MiB)", modded))),
        save)));
}


function limitsSettingsSection(config) {
  const ceiling = el("input", { type: "number", value: String(config.safety_ceiling_percent ?? 90), min: "10", max: "200", step: "1", inputmode: "numeric", required: "" });
  const swap = el("input", { type: "number", value: String(config.swap_default_mb ?? -1), min: "-1", max: "1048576", step: "256", inputmode: "numeric", required: "" });
  const save = el("button", { class: "btn primary", type: "button", onclick: async () => {
    const invalid = [ceiling, swap].find((input) => !input.checkValidity());
    if (invalid) { invalid.reportValidity(); invalid.focus(); return; }
    save.disabled = true;
    try {
      await api("/limits-settings", { method: "PUT", json: {
        safety_ceiling_percent: Number(ceiling.value), swap_default_mb: Number(swap.value) } });
      toast("Resource limits settings saved", "ok");
    } catch (error) { toast(error.message, "err"); }
    finally { save.disabled = false; }
  } }, "Save limits settings");
  const hostNote = config.host_ram_bytes
    ? ` Host RAM: ${(config.host_ram_bytes / 1073741824).toFixed(1)} GiB; current ceiling ${config.safety_ceiling_mb} MiB.` : "";
  return el("section", { class: "settings-page-section", "aria-labelledby": "settings-limits" },
    settingsSectionHeading("settings-limits", "Resource limits",
      "A RAM limit above the ceiling needs confirmation. It is never clamped silently." + hostNote),
    el("div", { class: "card server-properties-card" },
      el("section", { class: "flow-section config-group" },
        el("div", { class: "server-properties-fields" },
          el("div", { class: "field-row" }, el("label", {}, "Safety ceiling (% of host RAM)", ceiling)),
          el("div", { class: "field-row" }, el("label", {}, "Swap default (MiB, -1 = host)", swap))),
        save)));
}

function playitHostPath(path = "") {
  return `/playit${path}?scope=host`;
}

function playitState(config) {
  if (!config.enabled) return "Off";
  if (config.claim_pending) return "Waiting for approval";
  if (config.agent_online) return "Agent online";
  if (config.agent_phase === "unavailable") return "Agent unavailable";
  if (config.agent_error) return "Agent error";
  if (config.secret_configured && config.management_mode === "bonghos") return "Agent offline";
  if (config.connections?.some((route) => route.external) || config.management_mode === "external") return "External connections";
  return "Setup required";
}

function playitSettingsSection(initialConfig) {
  let config = initialConfig;
  let editorRoot = null;
  let accountTab = config.claim_account_mode || config.account_mode || "guest";
  const expandedTunnels = new Set();
  let changingTunnel = null;
  let tunnelFormOpen = false;
  let tunnelName = "";
  let tunnelType = "minecraft-java";
  let requestPending = false;
  let pollRequest;
  let pollTimer;
  let pollUntil = 0;
  const section = el("section", { class: "settings-page-section", "aria-labelledby": "playit-settings-title" });
  const hostRequest = (path = "", method = "GET", json) => api(playitHostPath(path), { method, json });
  const serverRequest = (server, path, method, json, params) => {
    const query = new URLSearchParams({ server_id: server.id, ...params });
    return api(`/playit${path}?${query}`, { method, json });
  };
  const update = (next) => {
    config = next;
    if (!config.can_manage_tunnels) {
      tunnelFormOpen = false;
      changingTunnel = null;
    }
    render();
  };
  const refresh = async () => update(await hostRequest());
  // Account and power mutations return a local snapshot. Fetch the linked
  // agent's permissions before offering tunnel controls, even while offline.
  const reloadAgent = async (next) => {
    if (!next.secret_configured) return update(next);
    const status = await hostRequest().catch(() => next);
    update({ ...status, notice: status.notice || next.notice });
  };

  const poll = async () => {
    try {
      if (config.claim_pending) {
        const result = await hostRequest("/claim/poll", "POST", {});
        if (result.state === "complete") {
          accountTab = result.config.account_mode;
          pollUntil = Date.now() + 90000;
          await reloadAgent(result.config);
          toast(accountTab === "guest" ? "Playit guest connected" : "Playit account linked", "ok");
        } else if (result.state === "rejected") {
          await refresh();
          toast("Playit did not approve the setup", "err");
        }
      } else {
        await refresh();
      }
    } catch (error) {
      if (config.claim_pending) {
        await refresh().catch(() => {});
        toast(error.message, "err");
      }
    }
  };

  function syncPolling() {
    clearTimeout(pollTimer);
    if (requestPending || pollRequest || !section.isConnected) return;
    const pendingTunnel = config.connections?.some((route) => route.tunnel_id && !route.public_address
      && (!route.status || route.pending || ["Forwarding mismatch", "paused", "configured"].includes(route.status)));
    const pendingAllocation = config.named_tunnels?.some((tunnel) => tunnel.reserved && !tunnel.public_address);
    if ((config.claim_pending || (editorRoot?.isConnected && pendingAllocation && Date.now() < pollUntil))
      || (Date.now() < pollUntil && config.enabled && config.secret_configured
      && config.management_mode === "bonghos" && ((!config.agent_online && !config.agent_error) || pendingTunnel))) {
      pollTimer = setTimeout(() => {
        if (!section.isConnected || requestPending) return;
        pollRequest = poll().finally(() => { pollRequest = null; syncPolling(); });
      }, 2000);
    }
  }

  const run = async (task, button) => {
    if (requestPending) return;
    requestPending = true;
    if (button) button.disabled = true;
    try {
      await pollRequest;
      await task();
    }
    catch (error) {
      if (error.status === 403 && config.can_manage_tunnels) await refresh().catch(() => {});
      toast(error.message, "err");
    }
    finally {
      requestPending = false;
      if (button?.isConnected) button.disabled = false;
      syncPolling();
    }
  };
  const button = (label, classes, action) => el("button", {
    class: `btn ${classes}`, type: "button", onclick: (event) => action(event.currentTarget),
  }, label);

  const iconButton = (label, icon, action, style = "ghost") => {
    const control = button(solarIcon(icon), `${style} small icon-button`, action);
    control.setAttribute("aria-label", label);
    return attachScreenCaption(control, label);
  };

  const savePower = async (enabled, managementMode = config.management_mode === "none" ? "bonghos" : config.management_mode) => {
    const next = await hostRequest("", "PUT", {
      enabled, account_mode: config.account_mode, management_mode: managementMode,
    });
    if (enabled) pollUntil = Date.now() + 90000;
    await reloadAgent(next);
  };

  const powerButton = () => el("button", {
    class: "bot-power connection-power" + (config.enabled ? " is-on" : ""), type: "button",
    "aria-pressed": String(!!config.enabled),
    "aria-label": `${config.enabled ? "Turn off" : "Turn on"} Playit.gg`,
    onclick: (event) => run(() => savePower(!config.enabled), event.currentTarget),
  }, el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
  el("span", { class: "bot-power-label" }, config.enabled ? "On" : "Off"));

  const beginClaim = (mode, control, onStarted) => run(async () => {
    const next = await hostRequest("/claim", "POST", { account_mode: mode });
    accountTab = mode;
    onStarted?.();
    update({ ...config, ...next });
  }, control);

  const logout = (closeAgent = null) => {
    const note = config.guest_saved
      ? "Your guest agent and its saved addresses will resume on this host."
      : "You can set up a guest agent from the Guest tab.";
    confirmModal("Log out of Playit", `Bonghos will stop using this account’s agent. Your tunnels remain in Playit. ${note}`,
      "Log out", () => { closeAgent?.(); return run(async () => {
        const next = await hostRequest("/account/logout", "POST", {});
        accountTab = "guest";
        pollUntil = Date.now() + 90000;
        await reloadAgent(next);
        toast("Logged out of Playit", "ok");
      }); });
  };

  const openPlayitLink = (href, classes = "", action = "Open") => el("a", {
    class: `btn ${classes}`, href, target: "_blank", rel: "noopener noreferrer",
    "aria-label": `${action} Playit.gg in a new tab`,
  }, el("span", {}, el("span", { class: "playit-link-action" }, action + " "), "Playit.gg"), solarIcon("square-arrow-right-up-linear"));

  const accountPanel = () => {
    const tabs = el("div", { class: "segmented-choice playit-choice", role: "group", "aria-label": "Playit account type" },
      ...[["guest", "Guest"], ["account", "Playit account"]].map(([mode, label]) => el("button", {
        type: "button", class: `btn${accountTab === mode ? " active" : ""}`, "aria-pressed": String(accountTab === mode),
        disabled: config.claim_pending ? "disabled" : null,
        "data-playit-focus": `account-${mode}`,
        "aria-description": config.secret_configured && config.account_mode === mode ? "Linked on this host" : null,
        onclick: () => {
          if (mode === "guest" && config.secret_configured && config.account_mode !== "guest") {
            toast(config.guest_saved
              ? "Log out of Playit to resume your guest account."
              : "Log out of Playit to set up a guest account.");
            return;
          }
          accountTab = mode;
          renderEditor();
        },
      }, label)));
    let content;
    if (config.claim_pending) {
      content = el("div", { class: "playit-account-state" },
        el("p", { class: "muted" }, DEMO_MODE ? "The demo approves setup automatically." : "Approve this agent on Playit.gg to let Bonghos manage its tunnels." +
          (config.claim_expires_at ? ` This link expires at ${new Date(config.claim_expires_at).toLocaleTimeString()}. Approve it promptly.` : "")),
        el("div", { class: "playit-actions" },
          DEMO_MODE ? null : openPlayitLink(config.claim_url, "primary"),
          button("Cancel setup", "ghost", (control) => run(async () => {
            await hostRequest("/claim", "DELETE");
            await refresh();
          }, control))));
    } else if (config.secret_configured && config.account_mode === accountTab) {
      const manage = accountTab === "guest"
        ? button("Manage guest account", "", (control) => run(async () => {
            const { url } = await hostRequest("/guest-login", "POST", {});
            if (!control.isConnected) return;
            modal("Guest account", [el("p", {}, "Open Playit.gg and sign in as this guest?")], [
              ["Cancel", "ghost", (close) => close()],
              ["Visit", "primary", (close) => { window.open(url, "_blank", "noopener,noreferrer"); close(); }],
            ]);
          }, control))
        : config.management_mode === "bonghos" ? null : openPlayitLink("https://playit.gg/account");
      content = manage ? el("div", { class: "playit-account-state" },
        el("div", { class: "playit-actions playit-account-actions" }, manage)) : null;
    } else if (accountTab === "guest" && config.secret_configured) {
      content = null;
    } else {
      const guest = accountTab === "guest";
      const connect = button(guest ? "Set up guest" : "Link Playit account", "primary", (control) => {
        if (guest || !config.secret_configured) return beginClaim(accountTab, control);
        confirmModal("Link Playit account", "Linking switches this host to the account’s agent. Guest addresses are saved and resume when you log out.",
          "Continue", async () => {
            accountTab = "account";
            await beginClaim("account");
          }, false);
      });
      connect.disabled = !config.daemon_available;
      content = el("div", { class: "playit-account-state" },
        el("p", { class: "muted" }, guest
          ? "No sign-up needed."
          : "Use your existing tunnels and plan."),
        el("div", { class: "playit-actions" }, connect));
    }
    return el("section", { class: "playit-account-panel", "aria-label": "Account" }, tabs, content);
  };

  const removeRoute = (server, route) => {
    const title = route.external ? "Remove external address" : "Delete Playit tunnel";
    const serverName = server?.name || "this server";
    const message = route.named || route.target_mode === "port" ? (route.name ? `Delete “${route.name}”?` : "Delete this tunnel?")
      : route.external ? `Remove the public address for ${serverName} from Bonghos?`
        : `Delete the public tunnel for ${serverName}? Players will lose access through this address.`;
    modal(title, [el("p", {}, message)], [
      ["Cancel", "ghost", (close) => close()],
      [route.external ? "Remove address" : "Delete tunnel", "danger", (close, event) => run(async () => {
        if (route.named) await hostRequest(`/named-tunnels/${route.id}`, "DELETE");
        else if (route.target_mode === "port") await hostRequest(`/tunnel/target/${encodeURIComponent(route.tunnel_id)}`, "DELETE");
        else await serverRequest(server, route.external ? "/external" : "/tunnel", "DELETE");
        close();
        await refresh();
      }, event.currentTarget)],
    ]);
  };

  const availableServers = (currentServerID, type) => (config.servers || []).filter((server) => {
    if (server.id !== currentServerID && config.connections?.some((route) => route.server_id === server.id)) return false;
    const project = S.servers.find((item) => item.id === server.id);
    const game = serverGameType(project || server);
    return type === "terraria" ? game === "terraria-vanilla" : type === "hytale" ? game === "hytale" : type === "minecraft-bedrock" ? game === "minecraft-bedrock-vanilla" : game.startsWith("minecraft-java-");
  });

  const canManageTunnels = () => config.management_mode === "bonghos" && config.secret_configured
    && !!config.agent_id && config.can_manage_tunnels === true;
  const tunnelKey = (route) => route.named ? `named-${route.id}` : route.tunnel_id || route.id || `external-${route.server_id}`;

  function tunnelServerPicker(servers, actionLabel, action, selectedID, key, editing = false) {
    const localAddress = el("span", { class: "muted mono playit-server-preview", "aria-live": "polite", hidden: "" });
    const select = el("select", { "aria-label": "Game server", disabled: servers.length ? null : "",
      "data-playit-focus": `server-${key}` },
      el("option", { value: "" }, servers.length ? "Choose game server" : "No eligible game servers"),
      servers.map((server) => el("option", { value: server.id }, server.name)));
    const add = attachScreenCaption(el("button", {
      class: "btn ghost small bot-route-add", type: "button", disabled: "", "aria-label": actionLabel,
      onclick: () => {
        const server = servers.find((item) => String(item.id) === select.value);
        if (server) action(server, add);
      },
    }, editing ? solarIcon("diskette-linear") : solarIcon("add-circle-linear")), actionLabel);
    const updateSelection = () => {
      add.disabled = !select.value;
      const address = servers.find((server) => String(server.id) === select.value)?.local_address;
      localAddress.hidden = !address;
      localAddress.textContent = address || "";
      select.classList.toggle("has-local-address", !!address);
      select.style.setProperty("--local-address-width", address ? `${address.length}ch` : "0ch");
      const selected = servers.find((server) => String(server.id) === select.value);
      select.title = selected ? (address ? `${selected.name} · ${address}` : selected.name) : "";
    };
    select.value = servers.some((server) => String(server.id) === selectedID) ? selectedID : "";
    select.addEventListener("change", updateSelection);
    updateSelection();
    return el("div", { class: "bot-route-picker playit-server-picker" }, select, add, localAddress);
  }

  const saveTunnel = (server, control, params) => run(async () => {
    const result = await serverRequest(server, "/tunnel", "POST", {}, params);
    const id = result.tunnel_id || result.connections?.find((route) => route.server_id === server.id)?.tunnel_id;
    if (id) expandedTunnels.add(id);
    if (params?.named_tunnel_id) expandedTunnels.delete(`named-${params.named_tunnel_id}`);
    pollUntil = Date.now() + 90000;
    await refresh();
    if (id) {
      const panel = editorRoot?.querySelector(`[data-tunnel-key="${CSS.escape(id)}"]`);
      panel?.querySelector("summary")?.focus({ preventScroll: true });
    }
  }, control);

  function tunnelTargetPicker(route, server, key, prior) {
    const assigned = !!server || route.target_mode === "port";
    let mode = prior?.querySelector("[data-target-mode][aria-pressed=true]")?.dataset.targetMode
      || (route.target_mode === "port" ? "port" : "server");
    let selectedID = prior?.querySelector("select")?.value || String(server?.id || "");
    let portValue = prior?.querySelector("input")?.value ?? String(route.local_port || "");
    const form = el("div", { class: "playit-tunnel-target", "data-tunnel-target-picker": "" });
    const save = (target, control) => run(async () => {
      const source = route.named ? { named_tunnel_id: route.id } : { tunnel_id: key };
      const result = await hostRequest("/tunnel/target", "PUT", { ...source, ...target });
      changingTunnel = null;
      if (key !== result.tunnel_id) expandedTunnels.delete(key);
      expandedTunnels.add(result.tunnel_id);
      pollUntil = Date.now() + 90000;
      await refresh();
      editorRoot.querySelector(`[data-tunnel-key="${CSS.escape(result.tunnel_id)}"] summary`)?.focus({ preventScroll: true });
      toast(result.notice || "Tunnel target saved", result.notice ? "err" : "ok");
    }, control);
    const renderTarget = (focus) => {
      const choices = el("div", { class: "segmented-choice playit-choice", role: "group", "aria-label": "Tunnel target type" },
        [["server", "Game server"], ["port", "Local port"]].map(([value, label]) => el("button", {
          type: "button", class: `btn${mode === value ? " active" : ""}`,
          "data-target-mode": value, "data-playit-focus": `target-${key}-${value}`,
          "aria-pressed": String(mode === value),
          onclick: () => {
            if (value === mode) return;
            selectedID = form.querySelector("select")?.value ?? selectedID;
            portValue = form.querySelector("input")?.value ?? portValue;
            mode = value;
            renderTarget(true);
          },
        }, label)));
      if (mode === "server") {
        const match = availableServers(server?.id, route.tunnel_type).map((entry) => entry.id === server?.id && !entry.local_address && route.local_port
          ? { ...entry, local_address: `127.0.0.1:${route.local_port}` } : entry);
        const picker = tunnelServerPicker(match, assigned ? "Save game server target" : "Assign game server",
          (selected, control) => save({ server_id: selected.id }, control), selectedID, key, assigned);
        form.replaceChildren(choices, picker);
      } else {
        const port = el("input", {
          type: "number", inputmode: "numeric", min: 1, max: 65535, step: 1, required: "",
          placeholder: "Local port", "aria-label": "Local port", "data-playit-focus": `port-${key}`, value: portValue,
          oninput: () => { add.disabled = !port.validity.valid; },
        });
        const label = assigned ? "Save local port target" : "Assign local port";
        const add = attachScreenCaption(el("button", {
          class: "btn ghost small bot-route-add", type: "submit", "aria-label": label,
          disabled: port.validity.valid ? null : "",
        }, assigned ? solarIcon("diskette-linear") : solarIcon("add-circle-linear")), label);
        const portField = el("span", { class: "playit-port-field" }, port,
          el("span", { class: "muted playit-port-protocol", "aria-hidden": "true" },
            ["hytale", "minecraft-bedrock"].includes(route.tunnel_type) ? "UDP" : "TCP"));
        form.replaceChildren(choices, el("form", {
          class: "bot-route-picker playit-port-picker",
          onsubmit: (event) => {
            event.preventDefault();
            save({ local_port: port.valueAsNumber }, add);
          },
        }, portField, add));
      }
      if (focus) choices.querySelector("[aria-pressed=true]").focus({ preventScroll: true });
    };
    renderTarget(false);
    return form;
  }

  function tunnelRow(route, server) {
    const key = tunnelKey(route);
    const project = server && S.servers.find((item) => item.id === server.id);
    const gameState = server && S.serverStates[server.id]?.state;
    const localAddress = server && !route.external && route.local_port ? `127.0.0.1:${route.local_port}` : "";
    const portTarget = route.target_mode === "port";
    const game = route.tunnel_type === "terraria" ? "Terraria" : route.tunnel_type === "hytale" ? "Hytale" : route.tunnel_type === "minecraft-bedrock" ? "Minecraft Bedrock" : route.tunnel_type === "minecraft-java" ? "Minecraft Java" : "";
    const editable = canManageTunnels();
    const dashboardPort = !editable && !route.external && !route.server_id && route.local_port
      ? `${["hytale", "minecraft-bedrock"].includes(route.tunnel_type) ? "UDP" : game ? "TCP" : "Port"} ${route.local_port}` : "";
    const status = route.external ? "External address"
      : editable && (route.named || (!server && !portTarget && route.assignable)) ? "Unassigned"
      : route.status === "missing" ? "Tunnel missing"
      : !config.enabled ? ""
      : route.forwarding_paused || route.status === "paused" ? "Forwarding paused"
      : route.status === "Forwarding mismatch" ? route.status
      : route.public_address && ["stopped", "crashed"].includes(gameState) ? "Server offline"
      : route.public_address ? (config.agent_online ? "Ready" : "")
      : !route.status || ["configured", "pending"].includes(route.status) ? "Activating tunnel" : route.status;
    const title = route.name || route.public_address || (route.external ? "External address" : "Playit tunnel");
    const removeLabel = route.external ? "Remove address" : "Delete tunnel";
    const repair = server && !route.external && editable && config.enabled && config.agent_online
      && (route.status === "missing" || route.status === "Forwarding mismatch");
    const hasTarget = !!server || portTarget;
    const assignable = !hasTarget && editable && (route.named || route.assignable);
    const canChangeTarget = hasTarget && editable && route.tunnel_id && !route.external && !route.pending
      && route.status !== "missing";
    const changingTarget = canChangeTarget && changingTunnel === key;
    const prior = editorRoot.querySelector(`[data-tunnel-key="${CSS.escape(key)}"] [data-tunnel-target-picker]`);
    const panel = el("details", {
      class: "bot-container playit-tunnel-row",
      "data-tunnel-key": key,
      open: expandedTunnels.has(key) ? "" : null,
      ontoggle: ({ currentTarget }) => {
        if (!currentTarget.isConnected) return;
        if (currentTarget.open) expandedTunnels.add(key);
        else {
          expandedTunnels.delete(key);
          if (changingTunnel === key) {
            changingTunnel = null;
            renderEditor();
          }
        }
      },
    });
    const actions = el("div", { class: "bot-route-buttons playit-server-actions" },
      repair && !changingTarget ? button("Repair tunnel", "ghost small", (control) => saveTunnel(server, control)) : null,
      canChangeTarget ? attachScreenCaption(el("button", {
        class: "btn ghost small icon-button playit-change-target", type: "button",
        "aria-label": changingTarget ? "Cancel changing target" : "Change target",
        onclick: () => {
          changingTunnel = changingTarget ? null : key;
          renderEditor();
          const row = editorRoot.querySelector(`[data-tunnel-key="${CSS.escape(key)}"]`);
          row?.querySelector(changingTarget ? ".playit-change-target" : "[data-target-mode][aria-pressed=true]")?.focus();
        },
      }, solarIcon(changingTarget ? "close-linear" : "pen-new-square-linear")),
        changingTarget ? "Cancel" : "Change target") : null,
      !changingTarget && (route.external || editable) && (hasTarget || route.named) ? attachScreenCaption(el("button", {
        class: "btn danger small icon-button bot-route-remove", type: "button", "aria-label": removeLabel,
        onclick: () => removeRoute(server, route),
      }, solarIcon("trash-bin-trash-linear")), removeLabel) : null);
    panel.append(
      el("summary", { class: "bot-container-heading", "data-playit-focus": `tunnel-${key}` },
        el("span", { class: "server-card-icon playit-tunnel-icon" }, solarIcon("cloud-bold")),
        el("span", { class: "bot-container-name" }, el("strong", { title }, title),
          el("span", { class: "muted bot-container-date" }, [game === title ? "" : game, dashboardPort, status].filter(Boolean).join(" · "))),
        solarIcon("alt-arrow-down-linear", "bot-container-chevron")),
      el("div", { class: "bot-channel-list playit-tunnel-thread" },
        route.public_address ? el("div", { class: "playit-tunnel-address" },
          el("div", { class: "playit-tunnel-address-head" },
            el("span", { class: "muted" }, "Public address"), actions),
          copyAddressButton(route.public_address, "Playit address")) : actions,
        route.reserved && !route.public_address ? el("p", { class: "muted", role: "status" }, "Waiting for an address…") : null,
        hasTarget && !changingTarget ? el("div", { class: "playit-tunnel-target" },
          portTarget ? el("span", { class: "muted" }, "Local port") : null,
          portTarget ? el("span", { class: "mono" }, `127.0.0.1:${route.local_port}`)
            : el("div", { class: "bot-route-identity playit-assigned-server" }, project ? serverCardIcon(project) : null,
              el("span", { class: "bot-route-copy" },
                el("span", { class: "playit-assigned-title" }, el("strong", { title: server.name }, server.name),
                  localAddress ? el("span", { class: "muted mono playit-assigned-address", title: "Local server address" }, localAddress) : null),
                gameState ? el("span", { class: "bot-route-meta" },
                  el("span", { class: "muted" }, capitalizeFirst(gameState))) : null)))
          : null,
        assignable || changingTarget ? tunnelTargetPicker(route, server, key, prior)
          : !hasTarget && editable ? el("p", { class: "muted" }, "Manage this tunnel on Playit.gg.")
          : !route.public_address && !editable && !hasTarget ? el("p", { class: "muted" }, "No public address available.") : null));
    return panel;
  }

  function tunnelNameForm() {
    const input = el("input", {
      id: "playit-tunnel-name", "data-playit-focus": "tunnel-name",
      maxlength: "100", required: "", value: tunnelName,
      oninput: (event) => {
        tunnelName = event.currentTarget.value;
        add.disabled = !tunnelName.trim();
      },
    });
    const add = attachScreenCaption(el("button", {
      class: "btn ghost small bot-route-add", type: "submit", "aria-label": "Create tunnel", disabled: tunnelName.trim() ? null : "",
    }, solarIcon("add-circle-linear")), "Create tunnel");
    return el("form", { class: "field-row playit-tunnel-form", id: "playit-tunnel-form", hidden: tunnelFormOpen ? null : "",
      onsubmit: (event) => {
      event.preventDefault();
      const name = tunnelName.trim();
      if (!name) return;
      run(async () => {
        const form = input.form;
        form.setAttribute("aria-busy", "true");
        try {
          const draft = await hostRequest("/named-tunnels", "POST", { name, tunnel_type: tunnelType });
          const key = tunnelKey({ ...draft, named: true });
          expandedTunnels.add(key);
          tunnelName = "";
          tunnelFormOpen = false;
          pollUntil = Date.now() + 90000;
          await refresh();
          editorRoot?.querySelector(`[data-tunnel-key="${CSS.escape(key)}"] summary`)?.focus();
        } finally {
          form.removeAttribute("aria-busy");
        }
      }, add);
    } },
    el("div", { class: "field-row" },
      el("label", { for: "playit-tunnel-type" }, "Tunnel type"),
      el("select", { id: "playit-tunnel-type", "data-playit-focus": "tunnel-type", onchange: (event) => { tunnelType = event.target.value; } },
        [["minecraft-java", "Minecraft Java (TCP)"], ["minecraft-bedrock", "Minecraft Bedrock (UDP)"], ["hytale", "Hytale (UDP)"], ["terraria", "Terraria (TCP)"]].map(([value, label]) =>
          el("option", { value, selected: value === tunnelType ? "" : null }, label)))),
    el("div", { class: "field-row" }, el("label", { for: input.id }, "Tunnel name"),
      el("div", { class: "bot-route-picker playit-tunnel-name" }, input, add)));
  }

  function tunnelList() {
    const servers = config.servers || [];
    const assigned = (config.connections || []).map((route) => tunnelRow(route, servers.find((server) => server.id === route.server_id)));
    const discovered = (config.tunnels || []).map((route) => tunnelRow(route));
    const named = (config.named_tunnels || []).map((route) => tunnelRow({ ...route, named: true }));
    const feedback = el("p", { class: "muted playit-tunnel-feedback", role: "status" });
    const refreshButton = button([solarIcon("refresh-linear"), "Refresh"], "ghost small", (control) => run(async () => {
      control.setAttribute("aria-busy", "true");
      feedback.textContent = "";
      feedback.classList.remove("error");
      try {
        await refresh();
        if (document.activeElement === document.body) editorRoot?.querySelector('[data-playit-focus="refresh"]')?.focus({ preventScroll: true });
      } catch (error) {
        feedback.classList.add("error");
        feedback.textContent = `Could not refresh tunnels. ${error.message}`;
      } finally {
        control.removeAttribute("aria-busy");
      }
    }, control));
    refreshButton.dataset.playitFocus = "refresh";
    const canAdd = canManageTunnels();
    const dashboard = config.management_mode === "bonghos" && !canAdd && config.account_mode === "account"
      ? openPlayitLink("https://playit.gg/account/tunnels", "ghost small", "Edit on") : null;
    const settings = config.management_mode === "bonghos"
      ? iconButton("Agent settings", "settings-linear", openAgentSettings, "ghost") : null;
    if (settings) {
      settings.dataset.playitFocus = "agent-settings";
      settings.setAttribute("aria-haspopup", "dialog");
    }
    const showAdd = button(tunnelFormOpen ? "Cancel" : "Add tunnel", tunnelFormOpen ? "ghost small" : "primary small", () => {
      tunnelFormOpen = !tunnelFormOpen;
      renderEditor();
      editorRoot.querySelector(tunnelFormOpen ? "#playit-tunnel-name" : '[data-playit-focus="add-tunnel"]')?.focus();
    });
    showAdd.dataset.playitFocus = "add-tunnel";
    showAdd.setAttribute("aria-expanded", String(tunnelFormOpen));
    showAdd.setAttribute("aria-controls", "playit-tunnel-form");
    return el("section", { class: "playit-server-list bot-route-manager", "aria-labelledby": "playit-tunnels-title" },
      el("div", { class: "bot-group-heading playit-server-list-heading" },
        el("h3", { class: "playit-section-title", id: "playit-tunnels-title" }, "Connected tunnels"),
        el("div", { class: "bot-group-heading-actions" }, canAdd ? showAdd : dashboard, refreshButton, settings)),
      feedback,
      canAdd ? tunnelNameForm() : null,
      el("div", { class: "bot-containers" },
        named.length || assigned.length || discovered.length ? [...named, ...discovered, ...assigned]
          : el("div", { class: "bot-container playit-tunnel-row" },
            el("p", { class: "muted playit-tunnel-empty" }, "No tunnels yet."))));
  }

  function openAgentSettings(trigger) {
    let savedName = config.agent_name || "";
    let edited = false;
    const save = attachScreenCaption(el("button", {
      class: "btn icon-button playit-agent-name-save", type: "submit",
      "aria-label": "Save agent name", disabled: "",
    }, solarIcon("diskette-linear")), "Save agent name");
    const refreshSave = () => {
      const value = name.value.trim();
      save.disabled = !value || value === savedName || requestPending;
    };
    const name = el("input", {
      id: "playit-agent-name", required: "", maxlength: "100", spellcheck: "false",
      value: savedName, placeholder: savedName ? "" : "Loading…",
      oninput: () => { edited = true; refreshSave(); },
    });
    const rename = el("form", { class: "field-row playit-agent-name", onsubmit: async (event) => {
      event.preventDefault();
      const value = name.value.trim();
      if (!value || save.disabled) return;
      await run(async () => {
        const result = await hostRequest("/agent", "PUT", { name: value });
        savedName = result.agent_name || value;
        config.agent_name = savedName;
        if (name.value.trim() === value) name.value = savedName;
        toast("Playit agent renamed", "ok");
      }, save);
      refreshSave();
    } }, el("label", { for: name.id }, "Agent name"),
    el("div", { class: "bot-route-picker" }, name, save));
    const relink = button([solarIcon("link-linear"), "Relink agent"], "small", (control) => confirmModal("Relink Playit agent",
      "This disconnects assigned addresses in Bonghos. Your tunnels stay on Playit.gg.",
      "Relink agent", () => beginClaim(config.account_mode, control, close), true, "link-linear"));
    const signOut = config.account_mode === "account"
      ? button([solarIcon("logout-2-linear"), "Log out"], "danger small playit-agent-logout",
        () => logout(close)) : null;
    const content = el("div", { class: "playit-agent-settings" }, rename,
      el("div", { class: "playit-agent-details" },
        config.agent_version ? el("span", { class: "muted" }, `Version ${config.agent_version}`) : null,
        el("div", { class: "playit-agent-actions" }, relink,
          config.account_mode === "account" ? openPlayitLink("https://playit.gg/account", "small") : null,
          signOut)));
    const close = modal("Agent settings", [content], [], () => {
      if (!trigger.isConnected) {
        editorRoot?.querySelector('[data-playit-focus="agent-settings"]')?.focus({ preventScroll: true });
      }
    }, "playit-agent-modal");
    hostRequest("/agent").then((result) => {
      if (name.isConnected && !edited && result.agent_name) {
        savedName = result.agent_name;
        name.value = savedName;
      }
    }).catch(() => {}).finally(() => {
      name.placeholder = savedName ? "" : "Name unavailable";
    });
  }

  function renderEditor() {
    if (!editorRoot) return;
    const focused = editorRoot.contains(document.activeElement) ? document.activeElement.dataset.playitFocus : null;
    const managedAgent = config.secret_configured && config.management_mode === "bonghos" && !config.claim_pending;
    const externalAgents = (config.detections || []).filter((agent) => agent?.externally_managed);
    const switchToManaged = config.secret_configured && config.management_mode === "external" && !config.claim_pending;
    const offline = managedAgent && config.enabled && !config.agent_online;
    const external = externalAgents.length || switchToManaged ? el("div", { class: "playit-external-detection" },
      externalAgents.length ? el("p", { class: "muted" }, "External Playit agent detected.") : null,
      switchToManaged ? button("Use Bonghos-managed agent", "ghost small",
        (control) => run(() => savePower(config.enabled, "bonghos"), control))
        : !managedAgent ? el("p", { class: "muted" }, "Set up the built-in agent to manage tunnels here.") : null) : null;
    const notice = (config.daemon_available && config.agent_error) || config.notice;
    const status = powerButton();
    status.dataset.playitFocus = "power";
    clearScreenCaption(editorRoot);
    const content = [
      el("div", { class: "bot-editor-status playit-editor-status" },
        el("span", {}, config.enabled && config.secret_configured && !config.claim_pending ? playitState(config) : "Playit status"),
        el("div", { class: "playit-actions" },
          offline && config.daemon_available ? iconButton("Restart agent", "restart-linear", (control) => run(() => savePower(true), control)) : null,
          status)),
      !config.daemon_available ? el("div", { class: "notice playit-inline-notice" },
        "Playit agent required. ",
        el("a", { href: "https://packages.playit.gg/", target: "_blank", rel: "noopener noreferrer" }, "Installation guide")) : null,
      notice ? el("p", { class: "notice playit-inline-notice", role: "status" }, notice) : null,
      external, accountPanel(),
      config.secret_configured && !config.claim_pending ? tunnelList() : null,
    ];
    editorRoot.replaceChildren(...content.filter(Boolean));
    if (focused) editorRoot.querySelector(`[data-playit-focus="${CSS.escape(focused)}"]`)?.focus({ preventScroll: true });
  }

  function openEditor() {
    if (config.named_tunnels?.some((tunnel) => tunnel.reserved && !tunnel.public_address)) {
      pollUntil = Date.now() + 90000;
    }
    const root = el("div", { class: "playit-editor" });
    editorRoot = root;
    renderEditor();
    modal("Playit.gg", [root], [["Done", "primary", (close) => close()]], () => {
      if (editorRoot !== root) return;
      editorRoot = null;
      syncPolling();
    }, "playit-editor-modal");
    syncPolling();
  }

  function render() {
    const hasBedrockServer = (config.servers || []).some((server) =>
      serverGameType(S.servers.find((item) => item.id === server.id) || server) === "minecraft-bedrock-vanilla");
    section.replaceChildren(settingsSectionHeading(
      "playit-settings-title", "Playit.gg", "Public access without port forwarding."),
    hasBedrockServer ? el("p", { class: "notice", role: "status" },
      "Bedrock: managed UDP tunnels need transport=raknet. NetherNet needs Playit's experimental NetherNet tunnel plus WaterdogPE, not managed yet.") : null,
    el("div", { class: "card connection-settings-card" },
      el("div", { class: "settings-row" },
        el("div", {}, el("h3", {}, "Connection"), el("p", { class: "muted" }, playitState(config))),
        el("div", { class: "connection-status-line" },
          el("div", { class: "connection-actions" }, attachScreenCaption(el("button", { class: "btn icon-button", type: "button",
            "aria-label": "Edit Playit.gg", onclick: () => {
            expandedTunnels.clear();
            changingTunnel = null;
            tunnelFormOpen = false;
            tunnelName = "";
            tunnelType = "minecraft-java";
            openEditor();
          } }, solarIcon("pen-new-square-linear")), "Edit"), powerButton())))));
    if (editorRoot?.isConnected) renderEditor();
  }

  if (config.enabled && config.secret_configured && !config.agent_online) pollUntil = Date.now() + 90000;
  render();
  queueMicrotask(syncPolling);
  return section;
}

function botsSettingsSection(bots) {
  const providerCounts = bots.reduce((counts, bot) => {
    counts[bot.provider] = (counts[bot.provider] || 0) + 1;
    return counts;
  }, {});
  const canAddBot = bots.length < 4 && ["telegram", "discord"].some((provider) => (providerCounts[provider] || 0) < 2);
  return el("section", { class: "settings-page-section", "aria-labelledby": "bots-settings-title" },
    settingsSectionHeading("bots-settings-title", "Bots", "Send server and player activity to Telegram or Discord.",
      DEMO_DEBUG_BOTS
        ? el("span", { class: "muted mono" }, ".env.development")
        : canAddBot
          ? el("button", { class: "btn primary", onclick: () => botEditor(null, bots) }, "Add bot")
          : el("span", { class: "muted mono" }, "4/4 connected")),
    bots.length
      ? el("div", { class: "bot-grid" }, ...bots.map(botCard))
      : el("div", { class: "card bot-empty" }, solarIcon("send-square-linear"),
        el("strong", {}, DEMO_DEBUG_BOTS ? "No development bots configured" : "No notification bots yet"),
        el("p", { class: "muted" }, DEMO_DEBUG_BOTS
          ? "Add a Telegram or Discord credential pair to .env.development, then restart the development server."
          : "Add a Telegram or Discord bot to receive server alerts."),
        DEMO_DEBUG_BOTS ? null : el("button", { class: "btn", onclick: () => botEditor(null, bots) }, "Add bot")));
}

function turnstileSettingsSection(config) {
  let enabledValue = !!config.enabled;
  let savedConfig = { ...config };
  let saveTimer = null;
  const summaryStatus = el("p", { class: "muted" }, enabledValue ? "On" : "Off");
  const enabled = el("button", {
    class: "bot-power connection-power" + (enabledValue ? " is-on" : ""),
    type: "button",
    "aria-pressed": String(enabledValue),
    "aria-label": `${enabledValue ? "Turn off" : "Turn on"} login protection`,
    onclick: () => {
      enabledValue = !enabledValue;
      syncEnabled();
      scheduleSave();
    },
  }, el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
  el("span", { class: "bot-power-label" }, enabledValue ? "On" : "Off"));
  const siteKey = el("input", {
    value: config.site_key || "", autocomplete: "off", spellcheck: "false",
    placeholder: "Turnstile site key",
  });
  const secretKey = el("input", {
    type: "password", autocomplete: "new-password", spellcheck: "false",
    placeholder: config.secret_configured ? "Configured. Leave blank to keep." : "Turnstile secret key",
  });
  const status = el("p", { class: "hint turnstile-settings-status" },
    config.secret_configured ? "Secret key configured" : "Secret key not configured");

  function syncEnabled() {
    enabled.classList.toggle("is-on", enabledValue);
    enabled.setAttribute("aria-pressed", String(enabledValue));
    enabled.setAttribute("aria-label", `${enabledValue ? "Turn off" : "Turn on"} login protection`);
    enabled.querySelector(".bot-power-label").textContent = enabledValue ? "On" : "Off";
    summaryStatus.textContent = enabledValue ? "On" : "Off";
  }

  function scheduleSave() {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(saveSettings, 0);
  }

  function scheduleCredentialSave() {
    const hasCompleteNewCredentials = !!siteKey.value.trim() && !!secretKey.value.trim();
    if (savedConfig.secret_configured || hasCompleteNewCredentials) scheduleSave();
  }

  async function saveSettings() {
    const previousEnabled = !!savedConfig.enabled;
    enabled.disabled = true;
    siteKey.disabled = true;
    secretKey.disabled = true;
    status.textContent = "Saving…";
    try {
      const payload = { enabled: enabledValue, site_key: siteKey.value.trim() };
      if (secretKey.value.trim()) payload.secret_key = secretKey.value.trim();
      const saved = await api("/security/turnstile", { method: "PUT", json: payload });
      savedConfig = { ...saved };
      enabledValue = !!saved.enabled;
      syncEnabled();
      secretKey.value = "";
      secretKey.placeholder = saved.secret_configured ? "Configured. Leave blank to keep." : "Turnstile secret key";
      status.textContent = saved.secret_configured ? "Secret key configured" : "Secret key not configured";
      const message = saved.enabled !== previousEnabled
        ? `Login protection ${saved.enabled ? "enabled" : "disabled"}`
        : "Turnstile settings saved";
      toast(message, "ok");
    } catch (error) {
      enabledValue = !!savedConfig.enabled;
      siteKey.value = savedConfig.site_key || "";
      syncEnabled();
      status.textContent = error.message;
      toast(error.message, "err");
    } finally {
      enabled.disabled = false;
      siteKey.disabled = false;
      secretKey.disabled = false;
    }
  }

  siteKey.addEventListener("change", scheduleCredentialSave);
  secretKey.addEventListener("change", scheduleCredentialSave);

  const openEditor = () => modal("Cloudflare Turnstile", [
    el("div", { class: "turnstile-editor" },
      el("p", { class: "muted" }, "Managed browser checks without member emails."),
      el("div", { class: "notice turnstile-editor-notice" },
        "After enabling, keep this session open and test sign-in in a private window."),
      el("div", { class: "turnstile-settings-form" },
        el("label", {}, "Site key", siteKey),
        el("label", {}, "Secret key", passwordField(secretKey, { label: "secret key" })),
        status)),
  ], [["Done", "primary", (close) => close()]], null, "turnstile-editor-modal");

  return el("section", { class: "settings-page-section", "aria-labelledby": "login-protection-title" },
    settingsSectionHeading("login-protection-title", "Login protection", null),
    el("div", { class: "card connection-settings-card" },
      el("div", { class: "settings-row" },
        el("div", {},
          el("h3", {}, "Cloudflare Turnstile (CAPTCHA)"),
          summaryStatus),
        el("div", { class: "connection-status-line" },
          el("div", { class: "connection-actions" },
            attachScreenCaption(el("button", { class: "btn icon-button", type: "button",
              "aria-label": "Edit Cloudflare Turnstile", onclick: openEditor }, solarIcon("pen-new-square-linear")), "Edit"), enabled)))));
}

function copyAddressButton(address, label) {
  return el("button", {
    class: "copy-value mono", type: "button", title: `Copy ${label}`,
    "aria-label": `Copy ${label} ${address}`,
    onclick: () => copyText(address, `${label} copied`),
  }, el("span", {}, address), solarIcon("copy-linear"));
}

function pageAppearance(main) {
  const selected = themeChoice();
  const makeThemeButton = (value, label) => el("button", {
    class: "btn ghost" + (selected === value ? " active" : ""),
    type: "button",
    "aria-pressed": String(selected === value),
    "data-theme-choice": value,
    onclick: () => setTheme(value),
  }, label);
  const corners = cornersChoice();
  const makeCornersButton = (value, label) => el("button", {
    class: "btn ghost" + (corners === value ? " active" : ""),
    type: "button",
    "aria-pressed": String(corners === value),
    "data-corners-choice": value,
    onclick: () => setCorners(value),
  }, label);
  const uiSize = uiSizeChoice();
  const makeUiSizeButton = (value, label) => el("button", {
    class: "btn ghost" + (uiSize === value ? " active" : ""),
    type: "button",
    "aria-pressed": String(uiSize === value),
    "data-ui-size-choice": value,
    onclick: () => setUiSize(value),
  }, label);
  main.innerHTML = "";
  main.append(
    pageHeader("Appearance", null),
    el("div", { class: "card" },
      el("div", { class: "settings-row" },
        el("div", {}, el("h3", {}, "Theme"), el("p", { class: "muted theme-settings-description" }, "System follows your device’s color scheme.")),
        el("div", { class: "segmented-choice theme-choice", role: "group", "aria-label": "Theme" },
          makeThemeButton("system", "System"),
          makeThemeButton("dark", "Dark"),
          makeThemeButton("light", "Light"))),
      el("div", { class: "settings-row" },
        el("div", {}, el("h3", {}, "Corners"), el("p", { class: "muted theme-settings-description" }, "Pointy squares every corner; Rounded keeps the soft edges.")),
        el("div", { class: "segmented-choice corners-choice", role: "group", "aria-label": "Corners" },
          makeCornersButton("pointy", "Pointy"),
          makeCornersButton("rounded", "Rounded"))),
      // Mobile only: PC already uses the Comfortable sizes.
      window.matchMedia("(max-width: 980px)").matches
        ? el("div", { class: "settings-row mobile-ui-size-row" },
          el("div", {}, el("h3", {}, "UI size"), el("p", { class: "muted theme-settings-description" }, "Comfortable matches PC sizes; Compact is smaller still.")),
          el("div", { class: "segmented-choice ui-size-choice", role: "group", "aria-label": "UI size" },
            makeUiSizeButton("comfortable", "Comfortable"),
            makeUiSizeButton("compact", "Compact")))
        : null));
}

function updateSettingsGroup(initial) {
  let channel = initial?.channel === "prerelease" ? "prerelease" : "stable";
  let savedChannel = channel;
  const status = el("p", { class: "muted update-status", role: "status" },
    initial?.current ? `Current version ${initial.current}.` : "Check for a newer Bonghos release.");
  const warning = el("p", { class: "muted update-warning" },
    "Prerelease builds may be less tested.");
  const result = el("div", { class: "update-result" });
  const check = el("button", { class: "btn primary", type: "button" }, "Check for updates");
  const buttons = {};
  const render = () => {
    for (const [value, button] of Object.entries(buttons)) {
      button.classList.toggle("active", channel === value);
      button.setAttribute("aria-pressed", String(channel === value));
    }
    warning.classList.toggle("hidden", channel !== "prerelease");
  };
  for (const [value, label] of [["stable", "Release"], ["prerelease", "Prerelease"]]) {
    buttons[value] = el("button", {
      class: "btn ghost", type: "button", "aria-pressed": "false",
      onclick: () => { channel = value; result.replaceChildren(); render(); },
    }, label);
  }
  const runCheck = async () => {
    check.disabled = true;
    status.textContent = "Checking…";
    result.replaceChildren();
    try {
      const data = await api("/system/update/check", { method: "POST", json: { channel } });
      if (data.saved_channel) savedChannel = data.saved_channel;
      if (!data.update_available) {
        status.textContent = `Bonghos ${data.current} is up to date on the ${channel === "prerelease" ? "Prerelease" : "Release"} channel.`;
        return;
      }
      status.textContent = `${data.available}${data.prerelease ? " (prerelease)" : ""} is available. Current version ${data.current}.`;
      const update = el("button", { class: "btn primary", type: "button" }, "Update…");
      const switching = channel !== savedChannel;
      update.onclick = () => confirmModal(
        switching
          ? `Switch to ${channel === "prerelease" ? "Prerelease" : "Release"} and update to ${data.available}?`
          : `Update to ${data.available}?`,
        (switching && channel !== "prerelease"
          ? "Future updates will only include stable releases. Updates never downgrade. "
          : "") +
        `Bonghos will restart during the update and running games may stop. ` +
        `Run “${data.update_command || "bonghos update"}” on the host to download, verify the signed release, and apply it.`,
        "Show command",
        async () => {
          const confirmed = await api("/system/update/check",
            { method: "POST", json: { channel, confirm: true } });
          savedChannel = channel;
          await copyText(confirmed.update_command || data.update_command || "bonghos update",
            "Update command copied");
        },
        false);
      result.replaceChildren(
        ...(data.notes ? [el("pre", { class: "update-notes" }, data.notes)] : []),
        el("div", { class: "update-actions" }, update,
          data.release_url ? el("a", { class: "btn ghost", href: data.release_url, target: "_blank", rel: "noopener noreferrer" }, "Release notes") : null));
    } catch (error) {
      status.textContent = error.message;
    } finally {
      check.disabled = false;
    }
  };
  // Checking needs no confirmation and never switches the stored
  // channel; only confirming an update does.
  check.onclick = runCheck;
  render();
  return el("section", { class: "about-group update-group" },
    el("h3", {}, "Updates"),
    el("div", { class: "segmented-choice update-choice", role: "group", "aria-label": "Update channel" },
      buttons.stable, buttons.prerelease),
    warning,
    el("div", { class: "update-check-row" }, status, check), result);
}

function aboutSettingsSection(versionResponse, host, canViewHost, updateInfo = null) {
  const repository = "https://github.com/Chansovisoth/Bonghos";
  const version = configurationValue(versionResponse?.version) || configurationValue(host?.version);
  const release = version?.split("+", 1)[0];
  const port = Number(host?.port);
  const bind = configurationValue(host?.bind_address);
  const listenAddress = bind && Number.isInteger(port) && port > 0 && port <= 65535
    ? `${bind.includes(":") ? "[" + bind + "]" : bind}:${port}` : "";
  const loopbackOnly = !configurationValue(host?.lan_bind_address)
    && (bind === "localhost" || bind === "::1" || bind?.startsWith("127."));
  const gameCount = Number.isInteger(host?.running_servers) && host.running_servers >= 0 ? host.running_servers : null;
  const services = {
    active: ["Running", "running"], activating: ["Starting", "starting"],
    deactivating: ["Stopping", "stopping"], inactive: ["Stopped", "stopped"], failed: ["Failed", "crashed"],
  };
  const [serviceLabel, serviceTone] = host?.systemd === false && !host.windows_service ? ["Unmanaged"]
    : services[host?.service_bonghos_state] || ["Unavailable"];
  const serviceStatus = () => el("span", { class: "about-status" + (serviceTone ? " is-" + serviceTone : "") },
    el("span", { class: "about-status-dot", "aria-hidden": "true" }), serviceLabel);

  const fact = (label, value, action = null) => el("div", { class: "about-fact" },
    el("dt", {}, label), el("dd", {}, value ?? el("span", { class: "muted" }, "Unavailable"), action));
  const technicalFact = (label, raw, fallback = "Unavailable") => {
    const value = configurationValue(raw);
    if (!value) return fact(label, el("span", { class: "muted" }, fallback));
    const action = "Copy " + label[0].toLowerCase() + label.slice(1);
    // Prefer breaks between path and build components without changing copied text.
    const parts = value.split(/(?<=[/.+])/).flatMap((part, i) => i ? [el("wbr"), part] : [part]);
    return fact(label, el("span", { class: "mono" }, parts),
      attachScreenCaption(el("button", {
        class: "btn ghost small icon-button about-copy", type: "button", "aria-label": action,
        onclick: () => copyText(value, label + " copied"),
      }, solarIcon("copy-linear")), action));
  };
  const group = (title, ...rows) => el("section", { class: "about-group" },
    el("h3", {}, title), el("dl", { class: "about-facts" }, rows));
  const external = (label, href) => el("a", { href, target: "_blank", rel: "noopener noreferrer" }, label);

  return el("section", { class: "settings-page-section", "aria-labelledby": "about-settings-title" },
    settingsSectionHeading("about-settings-title", "About"),
    el("div", { class: "about-panel" },
      el("header", { class: "about-intro" },
        el("div", { class: "about-identity" }, authBrandLogo(),
          el("p", { class: "muted" }, "Self-hosted game server panel")),
        release ? el("div", { class: "about-version" },
          el("span", { class: "about-version-label" }, "Version"),
          el("span", { class: "mono" }, release)) : null),
      el("div", { class: "about-columns" },
        group("Installation",
          // Header already shows the release; only repeat it when build metadata adds detail.
          version && version !== release ? technicalFact("Build version", version) : null,
          host ? technicalFact("Data directory", host.home) : null),
        host ? group("Network", technicalFact("Listen address", listenAddress),
          technicalFact("Direct LAN address", host.direct_lan_address, loopbackOnly ? "Loopback only" : "Unavailable")) : null,
        host ? group("Runtime",
          fact("Panel service", host.systemd === false && !host.windows_service ? el("span", { class: "muted" }, "None")
            : configurationValue(host.service_bonghos_name) ? el("span", { class: "mono" }, host.service_bonghos_name) : null),
          fact("Service status", serviceStatus()),
          fact("Running game servers", gameCount === null ? null : el("span", { class: "mono" }, gameCount))) : null,
        updateInfo ? updateSettingsGroup(updateInfo) : null),
      !host && canViewHost ? el("p", { class: "muted about-unavailable" }, "Host details couldn’t be loaded.") : null,
      el("footer", { class: "settings-footer" },
      el("div", { class: "settings-footer-line" },
        external("Docs", "https://chansovisoth.github.io/Bonghos/index.html"), " · ",
        external("Release notes", repository + "/releases"), " · ",
        external("Source", repository), " · ",
        external("Issues", repository + "/issues"), " · ",
        external("License", repository + "/blob/main/LICENSE")),
      el("div", { class: "settings-footer-line settings-footer-author" },
        el("i", { class: "fa fa-github", "aria-hidden": "true" }), "Made by ",
        external("Chansovisoth", "https://github.com/Chansovisoth")),
        el("div", { class: "settings-footer-line" }, `Bonghos © ${new Date().getFullYear()} · GNU AGPL v3`))));
}

// Path hints follow the server OS, even when the browser runs elsewhere.
function pathHint(linux, windows) {
  return S.me?.host_os === "windows" ? windows : linux;
}

function absoluteHostPath(value) {
  return value.startsWith("/") || /^[A-Za-z]:[\\/]/.test(value);
}

function lifecycleSection(startup) {
  async function request(action, label) {
    const servers = await api("/system/lifecycle");
    const names = servers.map((server) => server.Name).join(", ");
    const detail = action === "restart-web" ? "Running games stay online."
      : (names ? "Games that will stop: " + names + ". " : "") +
        (action === "restart" ? "Bonghos will restart these games." : "Start Bonghos again from the host.");
    confirmModal(label + "?", detail, label, async () => {
      if (DEMO_MODE) { toast("Demo only. No server changes are made."); return; }
      await api("/system/lifecycle", { method: "POST", json: { action, servers } });
      if (action === "shutdown") {
        modal("Bonghos is shutting down", [el("p", {}, "Start Bonghos on the host to reconnect.")], []);
        return;
      }
      toast("Restarting Bonghos…");
      for (let attempt = 0; attempt < 60; attempt++) {
        await new Promise((resolve) => setTimeout(resolve, 1000));
        try {
          await api("/health");
          location.reload();
          return;
        } catch { /* Wait for the new listener. */ }
      }
      toast("Panel is still offline. Check the host logs.", "err");
    }, action !== "restart-web");
  }
  const actions = [["restart-web", "Restart Web UI", "refresh-linear"], ["restart", "Restart", "restart-linear"], ["shutdown", "Shutdown", "power-linear"]];
  let startupState = startup || { supported: false, detail: "Startup state unavailable." };
  const startupSwitch = el("button", {
    class: "bot-power" + (startupState.enabled ? " is-on" : ""), role: "switch",
    "aria-checked": String(!!startupState.enabled), "aria-label": "Run Bonghos on startup",
    disabled: startupState.supported ? null : "",
    onclick: async () => {
      startupSwitch.disabled = true;
      try {
        startupState = await api("/system/startup", { method: "PUT", json: { enabled: !startupState.enabled } });
        startupSwitch.classList.toggle("is-on", !!startupState.enabled);
        startupSwitch.setAttribute("aria-checked", String(!!startupState.enabled));
        startupSwitch.querySelector(".bot-power-label").textContent = startupState.enabled ? "On" : "Off";
        toast(startupState.enabled ? "Bonghos will run on startup" : "Bonghos will not run on startup", "ok");
      } catch (error) { toast(error.message, "err"); }
      finally { startupSwitch.disabled = !startupState.supported; }
    },
  }, el("span", { class: "bot-power-track", "aria-hidden": "true" }, el("span", {})),
  el("span", { class: "bot-power-label" }, startupState.enabled ? "On" : "Off"));
  return el("section", { class: "settings-page-section", "aria-labelledby": "lifecycle-title" },
    settingsSectionHeading("lifecycle-title", "Panel controls", "Web UI restart keeps games online. The others stop them."),
    el("div", { class: "card connection-settings-card" },
      el("div", { class: "settings-row" },
        el("div", {}, el("h3", {}, "Run Bonghos on startup"),
          startupState.detail ? el("p", { class: "muted" }, startupState.detail) : null),
        el("div", { class: "connection-status-line" }, startupSwitch)),
      el("div", { class: "settings-row lifecycle-row" },
        el("div", {}, el("h3", {}, "Restart or shut down")),
        el("div", { class: "lifecycle-actions" }, ...actions.map(([action, label, icon]) =>
          el("button", { class: action === "shutdown" ? "btn danger" : "btn ghost",
            onclick: () => request(action, label).catch((error) => toast(error.message, "err")) },
            solarIcon(icon), label))))));
}

async function pageSettings(main) {
  const canViewHost = can("host.view");
  const [version, rawPlayit, rawBots, host, turnstile, updateInfo, admission, limitsSettings, startup] = await Promise.all([
    api("/version").catch(() => null),
    can("playit.manage") ? api(playitHostPath()).catch(() => null) : Promise.resolve(null),
    can("bots.manage") ? api("/bots").catch(() => null) : Promise.resolve([]),
    canViewHost ? api("/host?check_lan=1").catch(() => null) : Promise.resolve(null),
    can("security.manage") ? api("/security/turnstile").catch(() => null) : Promise.resolve(null),
    S.me?.role === "owner" && can("host.manage") && (!DEMO_MODE || SCREENSHOT_MODE)
      ? api("/system/update").catch(() => null) : Promise.resolve(null),
    can("host.manage") ? api("/admission").catch(() => null) : Promise.resolve(null),
    can("host.manage") ? api("/limits-settings").catch(() => null) : Promise.resolve(null),
    S.me?.role === "owner" && can("host.manage") ? api("/system/startup").catch(() => null) : Promise.resolve(null),
  ]);
  if (!main.isConnected || S.page !== "settings") return;
  const bots = Array.isArray(rawBots) ? rawBots : null;
  const unavailable = (id, title) => el("section",
    { class: "settings-page-section", "aria-labelledby": id },
    settingsSectionHeading(id, title, ""),
    unavailableCard(`${title} unavailable.`, "Could not load this section."));
  main.replaceChildren(
    pageHeader("Settings", null),
    ...(can("playit.manage") ? [rawPlayit ? playitSettingsSection(rawPlayit) : unavailable("playit-settings-title", "Playit.gg")] : []),
    ...(can("bots.manage") ? [bots ? botsSettingsSection(bots) : unavailable("bots-settings-title", "Bots")] : []),
    ...(can("security.manage") ? [turnstile ? turnstileSettingsSection(turnstile) : unavailable("login-protection-title", "Login protection")] : []),
    ...(can("host.manage") ? [admission ? admissionSettingsSection(admission) : unavailable("settings-admission", "Memory admission")] : []),
    ...(can("host.manage") ? [limitsSettings ? limitsSettingsSection(limitsSettings) : unavailable("settings-limits", "Resource limits")] : []),
    ...(S.me?.role === "owner" && can("host.manage") ? [lifecycleSection(startup)] : []),
    aboutSettingsSection(version, host, canViewHost, updateInfo));
}

function authBrandLogo() {
  const symbol = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  symbol.setAttribute("class", "brand-symbol");
  symbol.setAttribute("viewBox", "0 0 24 24");
  symbol.setAttribute("aria-hidden", "true");
  const empty = document.createElementNS("http://www.w3.org/2000/svg", "path");
  empty.setAttribute("d", "M0 0h24v24H0z");
  empty.setAttribute("fill", "none");
  const mark = document.createElementNS("http://www.w3.org/2000/svg", "path");
  mark.setAttribute("fill", "currentColor");
  mark.setAttribute("d", "M23 11v2h-1v1h-7v1h-1v2h-1v1h-1v2h-1v1h-1v1H7v-3h1v-3h1v-2H5v1H4v1H3v1H1v-3h1v-4H1V7h2v1h1v1h1v1h4V8H8V5H7V2h3v1h1v1h1v2h1v1h1v2h1v1h7v1z");
  symbol.append(empty, mark);
  return el("div", { class: "brand brand-logo", "aria-label": "Bonghos" },
    el("span", { class: "brand-name" }, ">BONGHOS"), symbol);
}

async function invitationApi(path, opts = {}) {
  if (DEMO_MODE) return demoApi(path, opts);
  const method = opts.method || "GET";
  const headers = { ...(opts.headers || {}) };
  const request = { ...opts, method, headers, credentials: "same-origin" };
  if (opts.json !== undefined) {
    headers["Content-Type"] = "application/json";
    request.body = JSON.stringify(opts.json);
    delete request.json;
  }
  const response = await fetchWithCSRF("/api" + path, request);
  let data = null;
  try { data = await response.json(); } catch { /* empty response */ }
  if (!response.ok) throw new Error(data?.error || response.statusText || "Invite request failed.");
  return data;
}

function base64URLToBytes(value) {
  const base64 = String(value || "").replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64 + "=".repeat((4 - base64.length % 4) % 4);
  const binary = atob(padded);
  return Uint8Array.from(binary, (char) => char.charCodeAt(0));
}

function bytesToBase64URL(value) {
  if (value === null || value === undefined) return null;
  const bytes = new Uint8Array(value);
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

function passkeyCreationOptions(json) {
  if (typeof PublicKeyCredential?.parseCreationOptionsFromJSON === "function") {
    return PublicKeyCredential.parseCreationOptionsFromJSON(json);
  }
  const options = { ...json, user: { ...json.user } };
  options.challenge = base64URLToBytes(json.challenge);
  options.user.id = base64URLToBytes(json.user.id);
  options.excludeCredentials = (json.excludeCredentials || []).map((item) => ({ ...item, id: base64URLToBytes(item.id) }));
  return options;
}

function passkeyRequestOptions(json) {
  if (typeof PublicKeyCredential?.parseRequestOptionsFromJSON === "function") {
    return PublicKeyCredential.parseRequestOptionsFromJSON(json);
  }
  const options = { ...json };
  options.challenge = base64URLToBytes(json.challenge);
  options.allowCredentials = (json.allowCredentials || []).map((item) => ({ ...item, id: base64URLToBytes(item.id) }));
  return options;
}

function passkeyCredentialJSON(credential) {
  if (typeof credential?.toJSON === "function") return credential.toJSON();
  const response = credential.response;
  const jsonResponse = {
    clientDataJSON: bytesToBase64URL(response.clientDataJSON),
  };
  if (response.attestationObject) {
    jsonResponse.attestationObject = bytesToBase64URL(response.attestationObject);
    jsonResponse.transports = typeof response.getTransports === "function" ? response.getTransports() : [];
  } else {
    jsonResponse.authenticatorData = bytesToBase64URL(response.authenticatorData);
    jsonResponse.signature = bytesToBase64URL(response.signature);
    jsonResponse.userHandle = bytesToBase64URL(response.userHandle);
  }
  return {
    id: credential.id,
    rawId: bytesToBase64URL(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment || undefined,
    response: jsonResponse,
    clientExtensionResults: credential.getClientExtensionResults(),
  };
}

function passkeysSupported() {
  return !!(window.isSecureContext && window.PublicKeyCredential && navigator.credentials);
}

function passkeyError(error, fallback) {
  if (error?.name === "NotAllowedError") return "The passkey request was cancelled or timed out.";
  if (error?.name === "InvalidStateError") return "That passkey is already registered here.";
  if (error?.name === "SecurityError") return "Passkeys require this panel to use HTTPS on the same hostname.";
  return error?.message || fallback;
}

async function activationFlow(token) {
  document.body.innerHTML = "";
  const wrap = el("div", { class: "login-wrap" });
  document.body.append(wrap, el("div", { id: "toast-host" }), el("div", { id: "modal-host" }));
  try {
    const info = await invitationApi(`/invitations/${token}`);
    const user = el("input", { autocomplete: "username", required: "", value: DEMO_MODE ? "invited-admin" : "" });
    const p1 = el("input", { type: "password", autocomplete: "new-password", minlength: "10", required: "", value: DEMO_MODE ? "demo-password" : "" });
    const p2 = el("input", { type: "password", autocomplete: "new-password", minlength: "10", required: "", value: DEMO_MODE ? "demo-password" : "" });
    const code = el("input", {
      id: "activation-code", class: "otp-input", inputmode: "numeric", pattern: "[0-9]{6}",
      maxlength: "6", autocomplete: "one-time-code", "aria-label": "Six-digit authenticator code", disabled: "",
    });
    const otpWrap = el("div", { class: "otp-wrap", "aria-hidden": "true" },
      ...Array.from({ length: 6 }, () => el("span")));
    const qrBox = el("div", { class: "qr-box hidden" });
    const secretBox = el("pre", { class: "activation-secret muted mono" });
    const manualSetup = el("details", { class: "activation-manual" },
      el("summary", {}, "Can't scan the QR code?"),
      el("div", { class: "activation-secret-row" },
        secretBox,
        el("button", {
          class: "btn ghost small icon-button", type: "button", title: "Copy authenticator secret",
          "aria-label": "Copy authenticator secret",
          onclick: () => secret && copyText(secret, "Authenticator secret copied"),
        }, solarIcon("copy-linear"))));
    const accountStep = el("div", { class: "activation-step" });
    const qrStep = el("div", { class: "activation-step hidden" });
    const verificationStep = el("div", { class: "activation-step hidden" });
    const verificationIntro = el("p", { class: "muted" });
    let secret = "";
    let currentStep = 1;
    const nextButton = el("button", { class: "btn primary", type: "submit" }, "Next");
    const showAccountStep = () => {
      currentStep = 1;
      secret = "";
      code.value = "";
      code.disabled = true;
      code.required = false;
      syncOTPCells(code, otpWrap);
      otpWrap.classList.remove("error", "focus");
      qrBox.replaceChildren();
      qrBox.classList.add("hidden");
      secretBox.textContent = "";
      manualSetup.open = false;
      accountStep.classList.remove("hidden");
      qrStep.classList.add("hidden");
      verificationStep.classList.add("hidden");
      setTimeout(() => user.focus(), 30);
    };
    const showOTPSetup = async () => {
      if (p1.value !== p2.value) {
        p2.setCustomValidity("Passwords do not match");
        p2.reportValidity();
        return;
      }
      p2.setCustomValidity("");
      nextButton.disabled = true;
      nextButton.textContent = "Preparing…";
      try {
        const d = await invitationApi(`/invitations/${token}/totp`, {
          method: "POST", json: { username: user.value },
        });
        secret = d.secret;
      // The QR is generated server-side, so the browser needs no QR library
      // and this page keeps working offline. Without it the secret below is
      // still everything an authenticator app needs.
      // The SVG is built by Bonghos from integer coordinates and contains no
      // user input, but it arrives as markup, so refuse anything that does not
      // look like the plain shape we generate.
        const svgOK = typeof d.qr_svg === "string" &&
          d.qr_svg.startsWith("<svg ") && !/<script|onload=|xlink:href/i.test(d.qr_svg);
        if (svgOK) {
          qrBox.innerHTML = d.qr_svg;
          qrBox.classList.remove("hidden");
        }
        secretBox.textContent = d.secret;
        manualSetup.open = !svgOK;
        currentStep = 2;
        accountStep.classList.add("hidden");
        qrStep.classList.remove("hidden");
      } catch (error) {
        secret = "";
        toast(error.message, "err");
      } finally {
        nextButton.disabled = false;
        nextButton.textContent = "Next";
      }
    };
    const showQRStep = () => {
      currentStep = 2;
      code.disabled = true;
      code.required = false;
      otpWrap.classList.remove("error", "focus");
      verificationStep.classList.add("hidden");
      qrStep.classList.remove("hidden");
    };
    const showVerificationStep = () => {
      currentStep = 3;
      code.disabled = false;
      code.required = true;
      code.value = DEMO_MODE ? "123456" : "";
      verificationIntro.textContent = `Enter the code for ${user.value.trim() || "your account"}.`;
      qrStep.classList.add("hidden");
      verificationStep.classList.remove("hidden");
      syncOTPCells(code, otpWrap);
      setTimeout(() => code.focus(), 30);
    };
    const form = el("form", { class: "login-card", onsubmit: async (e) => {
      e.preventDefault();
      if (currentStep === 1) return showOTPSetup();
      if (currentStep === 2) return showVerificationStep();
      if (!secret) return toast("Generate the authenticator secret first", "err");
      try {
        const d = await invitationApi(`/invitations/${token}/activate`, { method: "POST", json: {
          username: user.value, password: p1.value, totp_secret: secret, totp_code: code.value,
        } });
        const recoveryCodes = (d.recovery_codes || []).join("\n");
        form.innerHTML = "";
        form.append(
          authBrandLogo(),
          el("h1", { class: "activation-title" }, "Account created"),
          el("p", {}, "Save these recovery codes. Use the next code from your authenticator to sign in."),
          el("div", { class: "activation-recovery-codes" },
            el("pre", { class: "mono" }, recoveryCodes),
            el("button", {
              class: "btn ghost small icon-button", type: "button", title: "Copy recovery codes",
              "aria-label": "Copy recovery codes",
              onclick: () => recoveryCodes && copyText(recoveryCodes, "Recovery codes copied"),
            }, solarIcon("copy-linear"))),
          el("a", { class: "btn primary", href: DEMO_MODE ? "/?demo=login" : "/", style: "text-align:center" }, "Go to Login"));
      } catch (error) {
        otpWrap.classList.add("error");
        toast(error.message, "err");
      }
    } },
      authBrandLogo(),
      el("p", { class: "muted activation-intro" }, `${DEMO_MODE ? "Demo invite · " : ""}You are joining as ${info.role}.`),
      accountStep,
      qrStep,
      verificationStep);
    accountStep.append(
      el("span", { class: "activation-step-kicker" }, "Step 1 of 3"),
      el("h1", { class: "activation-title" }, "Create your account"),
      el("label", {}, "Username", user),
      el("label", {}, "Password (min 10 chars)", passwordField(p1)),
      el("label", {}, "Confirm password", passwordField(p2, { label: "confirm password" })),
      nextButton);
    p1.addEventListener("input", () => p2.setCustomValidity(""));
    p2.addEventListener("input", () => p2.setCustomValidity(""));
    code.addEventListener("input", () => otpWrap.classList.remove("error"));
    qrStep.append(
      el("span", { class: "activation-step-kicker" }, "Step 2 of 3"),
      el("h1", { class: "activation-title" }, "Scan QR code"),
      el("p", { class: "muted" }, "Scan this code with your authenticator app."),
      qrBox,
      manualSetup,
      el("div", { class: "auth-actions" },
        el("button", { class: "btn ghost", type: "button", onclick: showAccountStep }, "Back"),
        el("button", { class: "btn primary", type: "submit" }, "Next")));
    verificationStep.append(
      el("span", { class: "activation-step-kicker" }, "Step 3 of 3"),
      el("h1", { class: "activation-title" }, "Enter authenticator code"),
      verificationIntro,
      otpWrap,
      code,
      el("p", { class: "hint" }, "Enter the six-digit code shown in your authenticator app."),
      el("div", { class: "auth-actions" },
        el("button", { class: "btn ghost", type: "button", onclick: showQRStep }, "Back"),
        el("button", { class: "btn primary", type: "submit" }, "Activate")));
    installOTPControl(code, otpWrap);
    wrap.append(form);
  } catch (e) {
    wrap.append(el("div", { class: "login-card" },
      authBrandLogo(),
      el("h1", { class: "activation-title" }, "Invite unavailable"),
      el("p", { class: "error" }, e.message || "This invite is invalid or expired.")));
  }
}


const activateMatch = location.pathname.match(/^\/activate\/([A-Za-z0-9_-]+)/);
if (DEMO_MODE && (DEMO_VIEW === "invite" || activateMatch)) activationFlow(DEMO_INVITE_TOKEN);
else if (activateMatch) activationFlow(activateMatch[1]);
else {
  installOTPControl();
  boot();
}
startConnectivityMonitor();


function eulaNotice(accepted, projectId = S.selectedServerId || S.activeId) {
  if (accepted !== false) return null;
  return el("div", { class: "notice" },
    "The Minecraft EULA has not been accepted for this project. The server will not start until it is. ",
    can("server.configuration.manage")
      ? el("button", { class: "btn", style: "margin-left:8px", onclick: () => showEULADialog(projectId) }, "Review & accept")
      : "Ask an owner or administrator to review and accept it.");
}

function refreshEULANotice() {
  const region = $("#eula-region");
  if (region) {
    const notice = eulaNotice(S.status.eula);
    region.replaceChildren(...(notice ? [notice] : []));
  }
}

function hytaleAuthNotice() {
  const serverId = S.selectedServerId;
  if (!serverId || S.status.hytale_auth !== "required") return null;
  const running = S.status.state === "running";
  const signIn = el("button", { class: "btn", type: "button", onclick: () => showHytaleDeviceDialog(serverId) }, "Sign in");
  return el("div", { class: "notice hytale-auth-notice" },
    el("span", {}, el("strong", {}, "Hytale sign-in required. "), "Sign in to enable online play and updates. Sign-in expires after about 30 days stopped, so a long-stopped server may need it again. ",
      !can("server.console.use") ? "Ask a server operator to sign in." : !running ? "Start the server to sign in." : ""),
    running && can("server.console.use") ? signIn : null);
}

const HYTALE_DEVICE_VERIFY = "https://accounts.hytale.com/device";

function hytaleVerificationURL(raw, code) {
  if (!raw) return null;
  try {
    const url = new URL(raw);
    if (url.protocol !== "https:" || url.username || url.password || url.hash || url.port) return null;
    if (!(url.hostname === "accounts.hytale.com" && url.pathname === "/device") &&
        !(url.hostname === "oauth.accounts.hytale.com" && url.pathname === "/oauth2/device/verify")) return null;
    const params = [...url.searchParams];
    if (params.length && (params.length !== 1 || params[0][0] !== "user_code" || params[0][1] !== code)) return null;
    return url;
  } catch { return null; }
}

function clearHytaleDeviceFlow() {
  const flow = hytaleDeviceFlow;
  if (!flow) return;
  hytaleDeviceFlow = null;
  clearTimeout(flow.timer);
  flow.code = "";
  flow.close?.();
  syncConsoleAuthSubscription();
}

function setHytaleDevicePhase(flow, phase, message = "") {
  clearTimeout(flow.timer);
  flow.phase = phase;
  flow.message = message;
  if (phase !== "waiting") {
    flow.code = "";
    flow.verification = null;
  }
  flow.render?.();
  syncConsoleAuthSubscription();
}

function receiveHytaleDeviceCode(serverId, line) {
  const flow = hytaleDeviceFlow;
  if (!flow || flow.serverId !== serverId || !["requesting", "waiting"].includes(flow.phase)) return;
  const message = line.trim().replace(/^(?:\[\d{4}\/\d{2}\/\d{2}\s+\d{2}:\d{2}:\d{2}(?:\.\d+)?\s+[A-Z]+\]\s*)?(?:\[AbstractCommand\]\s*)?/, "");
  const link = /^(?:Or )?Visit:\s*(https:\/\/\S+)$/i.exec(message)?.[1];
  if (link) {
    const verification = hytaleVerificationURL(link, flow.code);
    if (verification) {
      flow.verification = verification.href;
      if (flow.code) flow.render?.();
    }
    return;
  }
  const expiry = /^Waiting for authorization \(expires in (\d+) seconds\)\.{3}$/.exec(message)?.[1];
  if (expiry && flow.phase === "waiting") {
    scheduleHytaleCodeExpiry(flow, Number(expiry));
    return;
  }
  const code = /^(?:\[AbstractCommand\]\s*)?Enter code:\s*([A-Za-z0-9-]{4,40})$/.exec(message)?.[1];
  if (!code || code === flow.code) return;
  flow.code = code;
  setHytaleDevicePhase(flow, "waiting", "Keep the server running until Hytale confirms sign-in.");
  scheduleHytaleCodeExpiry(flow, 900);
}

function scheduleHytaleCodeExpiry(flow, seconds) {
  clearTimeout(flow.timer);
  flow.timer = setTimeout(() => {
    if (hytaleDeviceFlow === flow) setHytaleDevicePhase(flow, "retry", "This code has expired. Request a new one to try again.");
  }, Math.min(900, seconds) * 1000);
}

function completeHytaleDeviceFlow(serverId, auth) {
  const flow = hytaleDeviceFlow;
  if (flow?.serverId === serverId && auth === "authenticated") {
    setHytaleDevicePhase(flow, "complete", "Hytale is signed in.");
    if (!flow.render) clearHytaleDeviceFlow();
  }
}

function renderHytaleVerification(code, verification, codeField, actions) {
  const url = hytaleVerificationURL(verification, code);
  const verifyLink = (href, label, accessibleLabel, cls) => el("a", {
    href, class: cls, "aria-label": accessibleLabel, target: "_blank", rel: "noopener noreferrer",
  }, label);
  const copy = attachScreenCaption(el("button", {
    class: "btn icon-button", type: "button", "aria-label": "Copy verification code",
    onclick: () => copyText(code, "Verification code copied"),
  }, solarIcon("copy-linear")), "Copy verification code");
  codeField.append(el("span", { class: "field-label" }, "Verification code"),
    el("div", { class: "hytale-device-code" }, el("code", {}, code), copy));
  if (url?.search) {
    actions.append(verifyLink(url.origin + url.pathname, "Enter code manually", "Enter code manually", "btn"),
      verifyLink(url.href, "Verify", "Verify on Hytale", "btn primary"));
  } else {
    actions.append(verifyLink(url?.href || HYTALE_DEVICE_VERIFY, "Open Hytale", "Open Hytale to enter the code", "btn primary"));
  }
}

function showHytaleDownload(id) {
  const field = el("div", { class: "hytale-device-field" });
  const status = el("p", { class: "muted", role: "status" }, "Preparing the Hytale Downloader…");
  let timer, previous;
  const body = el("div", { class: "hytale-dialog-content" }, field, status);
  const close = modal("Download from Hytale", [
    body,
  ], [["Cancel", "ghost", async (dismiss) => {
    try { await api("/operations/" + id + "/cancel", { method: "POST", json: {} }); dismiss(); }
    catch (error) { toast(error.message, "err"); }
  }]], () => { clearTimeout(timer); clearScreenCaption(field); }, "hytale-device-modal hytale-download-modal");
  const poll = async () => {
    try {
      const result = await api("/imports/hytale/" + id, { cache: "no-store" });
      if (!status.isConnected) return;
      if (!["queued", "connecting", "awaiting_authorization"].includes(result.stage)) {
        close();
        if (result.error) toast(result.error, "err");
        return;
      }
      if (result.code && result.code !== previous) {
        previous = result.code;
        status.textContent = "Approve this download in your browser. The server will ask for its own sign-in on first start.";
        const actions = body.nextElementSibling;
        clearScreenCaption(field);
        field.replaceChildren();
        actions.querySelectorAll("a").forEach(link => link.remove());
        renderHytaleVerification(result.code, result.verification_url, field, actions);
      }
    } catch (error) { status.textContent = error.message; }
    if (status.isConnected) timer = setTimeout(poll, 1200);
  };
  void poll();
}

function showHytaleDeviceDialog(serverId) {
  if (serverId !== S.selectedServerId || !can("server.console.use")) return;
  const existing = hytaleDeviceFlow;
  if (existing?.render) return;
  const flow = existing?.serverId === serverId ? existing : { serverId, phase: "new" };
  hytaleDeviceFlow = flow;
  const codeField = el("div", { class: "hytale-device-field" });
  const status = el("p", { class: "muted", role: "status" });
  const body = el("div", { class: "hytale-dialog-content" }, codeField, status);
  const requestCode = async () => {
    const retry = flow.phase === "retry";
    setHytaleDevicePhase(flow, "requesting", "Requesting a verification code…");
    if (retry) {
      try {
        await api(`/servers/${serverId}/command`, { method: "POST", json: { command: "auth cancel" } });
      } catch (error) {
        if (hytaleDeviceFlow === flow) setHytaleDevicePhase(flow, "retry", error.message);
        return;
      }
      if (hytaleDeviceFlow !== flow || S.selectedServerId !== serverId) return;
    }
    // The scoped socket processes the protected subscription before the
    // command, so a fast reply cannot arrive before the popup is listening.
    if (!wsSend({ action: "console_command", command: "auth login device" })) {
      setHytaleDevicePhase(flow, "retry", "The console connection is unavailable. Try again once it reconnects.");
      return;
    }
    flow.timer = setTimeout(() => setHytaleDevicePhase(flow, "retry", "Hytale hasn’t sent a code yet. Check whether the server is running and try again."), 15_000);
  };
  flow.close = modal("Sign in to Hytale", [body], [], () => {
    flow.render = null;
    flow.close = null;
    if (flow.phase === "complete") clearHytaleDeviceFlow();
  }, "hytale-device-modal");
  const actions = body.nextElementSibling;
  flow.render = () => {
    const focus = document.activeElement;
    clearScreenCaption(codeField);
    codeField.replaceChildren();
    actions.replaceChildren();
    status.textContent = flow.message || "";
    if (flow.phase === "retry") {
      actions.append(el("button", { class: "btn primary", type: "button", onclick: requestCode }, "Request new code"));
    } else if (flow.phase === "waiting") {
      renderHytaleVerification(flow.code, flow.verification, codeField, actions);
    } else if (flow.phase === "complete") {
      actions.append(el("button", { class: "btn", type: "button", onclick: flow.close }, "Done"));
    }
    if (!focus?.isConnected) (actions.querySelector(".primary, button") || body.parentElement.querySelector(".modal-close")).focus();
  };
  if (flow.phase === "new") requestCode();
  else flow.render();
}

function hytaleAuthRegion() {
  return el("div", { id: "hytale-auth-region", "aria-live": "polite" }, hytaleAuthNotice());
}

function refreshHytaleAuthNotice() {
  const region = $("#hytale-auth-region");
  if (region) {
    const notice = hytaleAuthNotice();
    region.replaceChildren(...(notice ? [notice] : []));
  }
}

function showEULADialog(projectId = S.activeId) {
  confirmModal("Accept Minecraft EULA",
    "By accepting, you agree to the Minecraft EULA (aka.ms/MinecraftEULA).",
    "I accept the EULA", async () => {

      try {
        await api("/configuration/eula?server_id=" + encodeURIComponent(projectId), { method: "POST", json: { accept: true } });
        if (projectId === S.selectedServerId) S.status.eula = true;
        toast("EULA accepted", "ok");
        refreshEULANotice();
        if (S.page === "configuration") renderPage();
      } catch (e) { toast(e.message, "err"); }
    }, false);
}
