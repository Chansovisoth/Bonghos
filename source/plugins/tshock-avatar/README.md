# Bonghos Avatar (TShock plugin)

Server-side only TShock plugin that records each Terraria player's
last-seen appearance — hair style/dye, skin variant, the seven character
colors, and armor / vanity / accessory / dye / misc-equip item IDs — to
`bonghos-avatars.json` in the server directory. The Bonghos panel reads
that file and shows the appearance on the Players page.

- Players join with a **vanilla Terraria client**. No client mods.
- **Server-side characters (SSC) are not required.** The plugin only
  records what a client already syncs to the server so other players can
  see the character.
- Vanilla (non-TShock) Terraria servers don't produce the file; Bonghos
  simply shows no appearance for them.

> **Dormant for now:** Bonghos installs Terraria 1.4.6.2, but the latest
> TShock (6.2.1) targets Terraria 1.4.5.8 — there is no TShock build for
> 1.4.6 yet, and current clients/worlds won't load in it. The plugin and
> Players-page avatar stay dormant (initials fallback) until TShock
> catches up to 1.4.6.

## Build

You need the .NET SDK matching your TShock build (TShock 5.x → net6.0,
TShock 6.x → net9.0) and the DLLs from your TShock install, so the plugin
compiles against exactly your server's API version:

```bash
cd source/plugins/tshock-avatar
dotnet build -c Release -p:TShockDir=/path/to/tshock-server -p:TargetFramework=net9.0
```

`TShockDir` is the server directory containing `ServerPlugins/TShockAPI.dll`
plus `TerrariaServerAPI.dll` and `OTAPI.dll` (root or `ServerPlugins/`).
Alternatively copy those three DLLs next to the `.csproj` and use
`-p:TShockDir=.`. Adjust `TargetFramework` to your TShock version; the
project default is `net9.0` (TShock 6.x). A wrong-runtime plugin fails
to load silently, so match it exactly.

## Install

1. Copy the built `Bonghos.TShockAvatar.dll`
   (`bin/Release/<tfm>/Bonghos.TShockAvatar.dll`) into the server's
   `ServerPlugins/` folder. Copy **only** that DLL — never the
   TShock/Terraria reference DLLs.
2. Restart the TShock server.
3. Join once with any character; `bonghos-avatars.json` appears in the
   server directory (the parent of `ServerPlugins/`) and Bonghos picks it
   up on the next Players page load.

To remove it, delete the DLL from `ServerPlugins/` and restart. Bonghos
keeps showing the last stored appearances; delete `bonghos-avatars.json`
too if you want them gone for new players (already-merged records stay in
the Bonghos database).

## How it works

- Hooks `GetDataHandlers.PlayerInfo`, `PlayerHooks.PlayerPostLogin`,
  `ServerApi.Hooks.NetGreetPlayer`, and `ServerApi.Hooks.ServerLeave`,
  plus a poll every 5 seconds of the synced player state, so equipment
  swaps are captured without depending on inventory-packet hook names
  that vary between TShock versions.
- Terraria/TShock field reads go through reflection with name fallbacks
  (`miscEquip`/`miscEquips`, `playerid`/`PlayerId`, …), so a renamed
  field degrades to a default value instead of breaking the plugin.
- The file is rewritten atomically (temp file + replace) only when an
  appearance actually changes. Offline players stay in the file as
  last-seen, including across restarts.
- Every failure path is swallowed: avatar recording must never crash or
  stall the game server.

## File contract (version 1)

Written to `<server directory>/bonghos-avatars.json`, or to
`$BONGHOS_AVATARS_PATH` when that environment variable is set (Bonghos
reads the default location only). Poll interval:
`$BONGHOS_AVATARS_POLL_SECONDS` (default 5, clamped 1–60).

```json
{"version":1,"updated_at":"2026-12-28T01:00:00Z","players":[
  {"name":"Guide","updated_at":"2026-12-28T01:00:00Z","appearance":{
    "hair":42,"hair_dye":3,"skin_variant":5,"male":true,
    "colors":{"hair":"#d75a37","skin":"#ff7d5a","eye":"#695a4b",
              "shirt":"#afa58c","undershirt":"#a0b4d7",
              "pants":"#ffe6af","shoes":"#a0693c"},
    "armor":[735,736,737,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],
    "dye":[0,0,0,0,0,0,0,0,0,0],
    "misc_equip":[5130,0,0,0,0],"misc_dye":[0,0,0,0,0],
    "hide_visual":[false],"hide_misc":[false]}}]}
```

Slot order is Terraria's own: `armor` = 3 armor, 7 accessories,
3 vanity armor, 7 vanity accessories; `misc_equip`/`misc_dye` = pet,
light pet, minecart, mount, hook. Item IDs are Terraria item type IDs,
0 = empty. Colors are `#rrggbb`.

Bonghos validates and clamps everything on read (names, colors, ranges,
array lengths) and merges by `updated_at`, so restoring an older server
folder never rewinds a player's stored appearance. A malformed file
shows an `appearance_warning` in the Players API instead of hiding the
player list.
