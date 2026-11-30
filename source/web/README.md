# Bonghos Web UI

The frontend is a vanilla JavaScript single-page application: no framework,
bundler, npm install, or runtime CDN. All assets are embedded in the single
binary and work offline.

Source files live in `web/src/`. "Building" the frontend is a copy:

    cp web/src/* cmd/bonghos/webdist/

The Go binary embeds `cmd/bonghos/webdist` via go:embed.

## File syntax highlighting

`editor.js` adds a highlighted layer behind the native file-editing textarea.
Filename extensions and script shebangs select the initial language; users can
override it or select Plain text. Saving always reads the textarea value.
Files over 200,000 characters use plain text to keep typing responsive.
`server.properties` uses the Properties grammar. `variables.txt` and `eula.txt`
are recognized by filename and use key/value highlighting for comments, setting
names, quoted strings, numbers and boolean values. Other `.txt` files keep their
plain-text default.

Startup scripts include `.sh`, `.bash`, `.zsh`, `.ksh`, `.command`, Windows
`.bat`/`.cmd`, PowerShell `.ps1`/`.psm1`/`.psd1`/`.pssc`/`.psrc`, `.vbs` and
`.awk`. Shell startup dotfiles such as `.bashrc`, `.profile` and `.zshrc` are
recognized too. Extensionless scripts can use their interpreter shebang,
including Bash, Python, PowerShell, AWK, Node.js and TypeScript runners.

`src/highlight.min.js` vendors Highlight.js **11.11.1**, with its common-language
browser build followed by the Properties, PowerShell, Dockerfile, Groovy, DOS,
VBScript and AWK grammars from the same version (43 registered languages).
No code is fetched at runtime. The BSD-3-Clause
license is included in `src/highlight.LICENSE.txt` and embedded with the UI.

Upstream sources (concatenated in this order with `\n;\n` separators):

- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/highlight.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/properties.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/powershell.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/dockerfile.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/groovy.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/dos.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/vbscript.min.js
- https://raw.githubusercontent.com/highlightjs/cdn-release/11.11.1/build/languages/awk.min.js
- License: https://raw.githubusercontent.com/highlightjs/highlight.js/11.11.1/LICENSE

SHA-256 of the combined `highlight.min.js`:
`83c827a98da743e99e0c4f7e4fedd41e2a753a4239c389689dd970baafc911f8`.
