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

## Optional notification testing

Use a test bot and a private destination. This mode contacts real providers and can send messages. From the repository root, copy the sample file once.

```bash
cp -n .env.development.example .env.development
```

Add test credentials only to the ignored `.env.development` file, then run `node scripts/dev-web.js`. Open [the bot preview](http://127.0.0.1:8000/?demo&debug-bots) and use **Settings**. An administrator can run `/bonghos here` in the destination, `/bonghos where` to verify it and `/bonghos disconnect` to remove it. **Send test** reaches all linked destinations.

Restart the relay after changing credentials. Temporary relay settings reset on restart. Keep tokens out of source, URLs, screenshots and fixtures. The standard demo stays mocked.

When an Owner enables Cloudflare Turnstile in a live installation, the login page loads the provider’s challenge script.
