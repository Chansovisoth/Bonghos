/* Local syntax highlighting over a native textarea: editing, selection, undo,
   and saved content remain owned by the browser's plain-text control. */
"use strict";

window.BonghosEditor = (() => {
  const limit = 200000;
  const extensions = {
    json: "json", jsonc: "json", json5: "javascript", py: "python", pyw: "python",
    js: "javascript", mjs: "javascript", cjs: "javascript", jsx: "javascript",
    ts: "typescript", tsx: "typescript", java: "java", kt: "kotlin", kts: "kotlin",
    sh: "bash", bash: "bash", zsh: "bash", ksh: "bash", command: "bash",
    bat: "dos", cmd: "dos", ps1: "powershell", psm1: "powershell", psd1: "powershell",
    pssc: "powershell", psrc: "powershell", ps1xml: "xml", clixml: "xml",
    vbs: "vbscript", wsf: "xml", awk: "awk",
    yaml: "yaml", yml: "yaml", toml: "ini", ini: "ini", cfg: "ini",
    properties: "properties", lang: "properties", env: "bash", xml: "xml", html: "xml", htm: "xml", svg: "xml",
    css: "css", scss: "scss", less: "less", sql: "sql", md: "markdown", markdown: "markdown",
    go: "go", rs: "rust", c: "c", h: "c", cc: "cpp", cpp: "cpp", cxx: "cpp", hpp: "cpp",
    cs: "csharp", rb: "ruby", php: "php", pl: "perl", pm: "perl", lua: "lua", r: "r",
    swift: "swift", graphql: "graphql", gql: "graphql", diff: "diff", patch: "diff",
    groovy: "groovy", gradle: "groovy", dockerfile: "dockerfile", mk: "makefile",
  };
  const configLabels = new Map([["variables.txt", "Server variables"], ["eula.txt", "EULA settings"], ["serverconfig.txt", "Terraria settings"]]);
  const shellFiles = new Set([
    ".bashrc", ".bash_profile", ".bash_login", ".bash_logout", ".profile",
    ".zshrc", ".zprofile", ".zshenv", ".zlogin", ".zlogout", ".kshrc",
  ]);

  function detectLanguage(path, content) {
    const name = path.split("/").pop().toLowerCase();
    // These server .txt files contain settings, so distinguish their keys,
    // strings, numbers and booleans without guessing for arbitrary text files.
    if (configLabels.has(name)) return "ini";
    if (shellFiles.has(name)) return "bash";
    if (/^(?:dockerfile|containerfile)(?:\.|$)/.test(name)) return "dockerfile";
    if (/^(?:gnu)?makefile$/.test(name)) return "makefile";
    if (name === ".env" || name.startsWith(".env.")) return "bash";
    const extension = name.includes(".") ? name.split(".").pop() : "";
    if (Object.hasOwn(extensions, extension)) return extensions[extension];
    const firstLine = content.replace(/^\uFEFF/, "").split("\n", 1)[0];
    if (firstLine.startsWith("#!")) {
      if (/\bpython[\d.]*\b/.test(firstLine)) return "python";
      if (/\b(?:bash|sh|zsh|ksh)\b/.test(firstLine)) return "bash";
      if (/\b(?:pwsh|powershell)\b/.test(firstLine)) return "powershell";
      if (/\b(?:gawk|mawk|nawk|awk)\b/.test(firstLine)) return "awk";
      if (/\b(?:deno|ts-node|tsx)\b/.test(firstLine)) return "typescript";
      if (/\b(?:node|nodejs|bun)\b/.test(firstLine)) return "javascript";
      if (/\bruby\b/.test(firstLine)) return "ruby";
      if (/\bperl\b/.test(firstLine)) return "perl";
    }
    return "plaintext";
  }

  function create(path, content) {
    const root = document.createElement("div");
    root.className = "syntax-editor";
    const controls = document.createElement("div");
    controls.className = "toolbar editor-controls";
    const label = document.createElement("label");
    const select = document.createElement("select");
    select.setAttribute("aria-label", "Syntax language");
    const highlighter = window.hljs;
    const detected = detectLanguage(path, content);
    const languageName = (id) => highlighter?.getLanguage(id)?.name || "Plain text";
    const detectedName = configLabels.get(path.split("/").pop().toLowerCase()) || languageName(detected);
    const languages = highlighter ? highlighter.listLanguages().sort((a, b) => languageName(a).localeCompare(languageName(b))) : ["plaintext"];
    for (const [value, text] of [["auto", "Auto (" + detectedName + ")"],
      ...languages.map((id) => [id, languageName(id)])]) {
      select.append(new Option(text, value));
    }
    label.append(select);
    const note = document.createElement("span");
    note.className = "muted";
    note.setAttribute("role", "status");
    controls.append(label, note);

    const surface = document.createElement("div");
    surface.className = "editor-surface";
    const preview = document.createElement("pre");
    preview.className = "editor-highlight";
    preview.setAttribute("aria-hidden", "true");
    const code = document.createElement("code");
    preview.append(code);
    const textarea = document.createElement("textarea");
    textarea.className = "editor";
    textarea.setAttribute("aria-label", "File content: " + path);
    textarea.setAttribute("spellcheck", "false");
    textarea.setAttribute("autocomplete", "off");
    textarea.setAttribute("autocapitalize", "off");
    textarea.setAttribute("autocorrect", "off");
    textarea.setAttribute("wrap", "off");
    textarea.value = content;
    const gutter = document.createElement("div");
    gutter.className = "editor-gutter";
    gutter.setAttribute("aria-hidden", "true");
    const activeLine = document.createElement("div");
    activeLine.className = "editor-active-line";
    activeLine.setAttribute("aria-hidden", "true");
    const measureShell = document.createElement("div");
    measureShell.className = "editor-measure-shell";
    measureShell.setAttribute("aria-hidden", "true");
    const measure = document.createElement("div");
    measure.className = "editor-line-measure";
    measureShell.append(measure);
    surface.append(gutter, activeLine, preview, textarea, measureShell);
    root.append(controls, surface);

    let offsets = [0, 20];
    let lineStarts = [0];
    let layoutKey = "";
    function paintActiveLine() {
      const caret = textarea.selectionDirection === "backward" ? textarea.selectionStart : textarea.selectionEnd;
      let low = 0, high = lineStarts.length - 1;
      while (low < high) {
        const mid = Math.floor((low + high + 1) / 2);
        if (lineStarts[mid] <= caret) low = mid;
        else high = mid - 1;
      }
      const start = offsets[low];
      const end = offsets[low + 1];
      const top = Math.max(0, 12 + start - textarea.scrollTop);
      const bottom = Math.min(textarea.clientHeight, 12 + end - textarea.scrollTop);
      activeLine.style.top = top + "px";
      activeLine.style.height = Math.max(0, bottom - top) + "px";
    }
    function paintNumbers() {
      const top = textarea.scrollTop;
      let low = 0, high = offsets.length - 1;
      while (low < high) {
        const mid = Math.floor((low + high + 1) / 2);
        if (offsets[mid] <= top) low = mid;
        else high = mid - 1;
      }
      const fragment = document.createDocumentFragment();
      for (let i = Math.max(0, low - 1); i < offsets.length - 1 && offsets[i] < top + textarea.clientHeight; i++) {
        const number = document.createElement("div");
        number.className = "editor-gutter-row";
        number.textContent = String(i + 1);
        number.style.transform = `translateY(${12 + offsets[i] - top}px)`;
        fragment.append(number);
      }
      gutter.replaceChildren(fragment);
    }
    function layoutNumbers(force = false) {
      const wrapped = surface.classList.contains("is-wrapped");
      const key = textarea.clientWidth + "/" + wrapped;
      if (!force && key === layoutKey) return;
      const lines = textarea.value.split("\n");
      surface.style.setProperty("--editor-gutter-digits", Math.max(3, String(lines.length).length));
      const width = textarea.clientWidth - 24;
      if (width <= 0) return; // initial construction before the editor is attached
      layoutKey = textarea.clientWidth + "/" + wrapped;
      const sample = document.createElement("div");
      sample.textContent = "x";
      measure.replaceChildren(sample);
      const lineHeight = sample.getBoundingClientRect().height || parseFloat(getComputedStyle(textarea).lineHeight);
      const heights = new Map();
      if (wrapped) {
        measure.style.width = width + "px";
        const fragment = document.createDocumentFragment();
        for (const line of new Set(lines)) {
          const row = document.createElement("div");
          row.textContent = line || "\u200b";
          fragment.append(row);
          heights.set(line, row);
        }
        measure.replaceChildren(fragment);
        for (const [line, row] of heights) heights.set(line, row.getBoundingClientRect().height);
      }
      offsets = [0];
      lineStarts = [];
      let start = 0;
      for (const line of lines) {
        lineStarts.push(start);
        start += line.length + 1;
        offsets.push(offsets[offsets.length - 1] + (heights.get(line) || lineHeight));
      }
      measure.replaceChildren();
      paintNumbers();
    }
    const syncScroll = () => {
      preview.style.width = textarea.clientWidth + "px";
      code.style.transform = `translate(${-textarea.scrollLeft}px, ${-textarea.scrollTop}px)`;
      paintNumbers();
      paintActiveLine();
    };
    function render() {
      const language = select.value === "auto" ? detectLanguage(path, textarea.value) : select.value;
      const large = textarea.value.length > limit;
      let highlighted = false;
      if (!large && language !== "plaintext" && highlighter?.getLanguage(language)) {
        try {
          // highlight() escapes source text before adding its own token spans.
          // The rendered layer never supplies the value sent to the save API.
          code.innerHTML = highlighter.highlight(textarea.value + "\n", { language, ignoreIllegals: true }).value;
          highlighted = true;
        } catch { /* A failed grammar must never make the editor unreadable. */ }
      }
      if (!highlighted) code.replaceChildren();
      surface.classList.toggle("is-highlighted", highlighted);
      const message = large ? "Plain text for large files (over 200,000 characters)."
        : highlighted ? "" : "Plain text";
      if (note.textContent !== message) note.textContent = message;
      note.hidden = !message;
      layoutNumbers(true);
      syncScroll();
    }
    // Coalesce input events without delaying visible edits or changing native
    // typing/undo behavior. Large files use the textarea without tokenization.
    let frame = 0;
    textarea.addEventListener("input", () => {
      if (!frame) frame = requestAnimationFrame(() => { frame = 0; render(); });
    });
    textarea.addEventListener("scroll", syncScroll);
    for (const event of ["focus", "selectionchange", "keyup", "click"]) {
      textarea.addEventListener(event, paintActiveLine);
    }
    select.addEventListener("change", render);
    new ResizeObserver(() => { layoutNumbers(); syncScroll(); }).observe(textarea);
    new MutationObserver(() => { layoutNumbers(); syncScroll(); }).observe(surface, { attributes: true, attributeFilter: ["class"] });
    render();
    return { element: root, textarea };
  }

  return { create, detectLanguage };
})();
