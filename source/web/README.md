# Web interface

Edit `source/web/src/`. The Go build embeds a copy of the HTML, CSS, JavaScript and local assets. Generated files in `source/cmd/bonghos/webdist/` are overwritten on build.

## Preview with sample data

Start the preview from the repository root.

```bash
cd source/web/src
python3 -m http.server 8000 --bind 127.0.0.1
```

Open [the local demo](http://127.0.0.1:8000/?demo). It uses sample data. Test authentication, persistence and server actions separately with a development installation.

## Build and check

Check JavaScript syntax and build from the repository root.

```bash
cd source
node --check web/src/app.js
make build
```

`make web` copies the files for embedding. `make build` performs that step and compiles `bin/bonghos`. No npm installation or bundler is needed.

Check keyboard focus, narrow screens, light and dark themes and loading or empty states. Keep local asset credits up to date in the [font](FONT-LICENSES.md) and [icon](ICON-LICENSES.md) records.

## File editor

`editor.js` highlights a display layer behind the native textarea. Reading, saving, copying and undo use the textarea value. Files over 200,000 characters use plain text.

Extensions and script shebangs select the initial language. Users can override the choice. The editor recognizes `server.properties`, `variables.txt` and `eula.txt` by name. Other text files default to plain text.

The bundled [Highlight.js](src/highlight.min.js) 11.11.1 build includes 43 languages. It runs locally under the [BSD-3-Clause license](src/highlight.LICENSE.txt).

<details>
<summary>Reproduce the vendored Highlight.js bundle</summary>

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

</details>
