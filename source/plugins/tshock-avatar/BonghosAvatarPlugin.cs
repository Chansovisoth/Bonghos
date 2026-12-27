using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Reflection;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;
using Terraria;
using TerrariaApi.Server;
using TShockAPI;
using TShockAPI.Hooks;

namespace Bonghos.TShockAvatar
{
    /// <summary>
    /// Server-side only TShock plugin: records each player's last-seen
    /// appearance (hair, colors, skin variant, armor/vanity/accessory/dye
    /// item IDs) to bonghos-avatars.json in the server directory, where the
    /// Bonghos panel reads it for the Players page. Players join with a
    /// vanilla client; no client mods and no server-side characters (SSC)
    /// are required — everything recorded here is what the client already
    /// syncs to the server for other players to see.
    ///
    /// File contract (version 1), rewritten atomically on change:
    ///   {"version":1,"updated_at":"<RFC3339 UTC>","players":[
    ///     {"name":"...","updated_at":"<RFC3339 UTC>","appearance":{
    ///       "hair":0,"hair_dye":0,"skin_variant":0,"male":true,
    ///       "colors":{"hair":"#rrggbb","skin":"#rrggbb","eye":"#rrggbb",
    ///                 "shirt":"#rrggbb","undershirt":"#rrggbb",
    ///                 "pants":"#rrggbb","shoes":"#rrggbb"},
    ///       "armor":[20 item IDs],"dye":[10],"misc_equip":[5],
    ///       "misc_dye":[5],"hide_visual":[bool],"hide_misc":[bool]}}]}
    /// Offline players stay in the file (last-seen), including across
    /// restarts: existing entries are loaded on startup and preserved.
    ///
    /// Output path: $BONGHOS_AVATARS_PATH when set, otherwise
    /// bonghos-avatars.json in the parent of ServerPlugins (the server
    /// directory Bonghos manages), falling back to the working directory.
    /// Poll interval: $BONGHOS_AVATARS_POLL_SECONDS (default 5, 1-60).
    /// </summary>
    [ApiVersion(2, 1)]
    public class BonghosAvatarPlugin : TerrariaPlugin
    {
        public override string Name { get { return "Bonghos Avatar"; } }
        public override string Author { get { return "Bonghos"; } }
        public override string Description
        {
            get { return "Writes player appearances to bonghos-avatars.json for the Bonghos panel."; }
        }
        public override Version Version { get { return new Version(1, 0, 0); } }

        private readonly object _lock = new object();
        // Lower-cased name -> serialized {"name":...} entry object.
        private readonly Dictionary<string, string> _entries =
            new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        // Lower-cased name -> serialized appearance, to detect changes.
        private readonly Dictionary<string, string> _lastAppearance =
            new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        private Timer _timer;
        private string _outputPath;

        public BonghosAvatarPlugin(Main game) : base(game) { }

        public override void Initialize()
        {
            _outputPath = ResolveOutputPath();
            LoadExisting();

            GetDataHandlers.PlayerInfo += OnPlayerInfo;
            PlayerHooks.PlayerPostLogin += OnPlayerPostLogin;
            ServerApi.Hooks.NetGreetPlayer.Register(this, OnGreetPlayer);
            ServerApi.Hooks.ServerLeave.Register(this, OnServerLeave);

            int seconds = 5;
            int parsed;
            if (int.TryParse(Environment.GetEnvironmentVariable("BONGHOS_AVATARS_POLL_SECONDS"),
                    out parsed))
            {
                seconds = Math.Max(1, Math.Min(60, parsed));
            }
            // Polling is the safety net: equipment changes arrive as
            // inventory-slot packets whose hook surface varies between
            // TShock versions, but the synced TPlayer state is always
            // readable. Hooks above just make join/login appear sooner.
            _timer = new Timer(delegate { SnapshotAll(); }, null,
                TimeSpan.FromSeconds(seconds), TimeSpan.FromSeconds(seconds));
        }

        protected override void Dispose(bool disposing)
        {
            if (disposing)
            {
                GetDataHandlers.PlayerInfo -= OnPlayerInfo;
                PlayerHooks.PlayerPostLogin -= OnPlayerPostLogin;
                ServerApi.Hooks.NetGreetPlayer.Deregister(this, OnGreetPlayer);
                ServerApi.Hooks.ServerLeave.Deregister(this, OnServerLeave);
                if (_timer != null)
                {
                    _timer.Dispose();
                    _timer = null;
                }
                SnapshotAll();
            }
            base.Dispose(disposing);
        }

        // ------------------------------------------------------------ hooks

        private void OnPlayerInfo(object sender, GetDataHandlers.PlayerInfoEventArgs args)
        {
            // Field names differ across TShock versions (playerid/name vs
            // PlayerId/Name), so read them defensively. The appearance
            // fields may not be applied to TPlayer yet at this point; the
            // greet hook and the poll pick up the settled state.
            object id = GetMember(args, "playerid", "PlayerId", "playerId");
            TSPlayer player = id is int ? PlayerAt((int)id) : null;
            if (player != null)
            {
                Snapshot(player);
            }
        }

        private void OnPlayerPostLogin(PlayerPostLoginEventArgs args)
        {
            if (args != null && args.Player != null)
            {
                Snapshot(args.Player);
            }
        }

        private void OnGreetPlayer(GreetPlayerEventArgs args)
        {
            TSPlayer player = args != null ? PlayerAt(args.Who) : null;
            if (player != null)
            {
                Snapshot(player);
            }
        }

        private void OnServerLeave(LeaveEventArgs args)
        {
            // Final look before the slot is cleared; the entry stays in the
            // file as last-seen after they leave.
            TSPlayer player = args != null ? PlayerAt(args.Who) : null;
            if (player != null)
            {
                Snapshot(player);
            }
        }

        private static TSPlayer PlayerAt(int index)
        {
            try
            {
                TSPlayer[] players = TShock.Players;
                if (players != null && index >= 0 && index < players.Length)
                {
                    return players[index];
                }
            }
            catch
            {
                // Never let avatar recording break the game server.
            }
            return null;
        }

        // --------------------------------------------------------- snapshot

        private void SnapshotAll()
        {
            try
            {
                TSPlayer[] players = TShock.Players;
                if (players == null)
                {
                    return;
                }
                foreach (TSPlayer player in players)
                {
                    if (player != null && player.Active)
                    {
                        Snapshot(player);
                    }
                }
            }
            catch
            {
                // Poll again next tick.
            }
        }

        private void Snapshot(TSPlayer player)
        {
            try
            {
                string name = player.Name;
                object tplayer = GetMember(player, "TPlayer");
                if (string.IsNullOrEmpty(name) || tplayer == null)
                {
                    return;
                }
                string appearance = SerializeAppearance(tplayer);
                lock (_lock)
                {
                    string previous;
                    if (_lastAppearance.TryGetValue(name, out previous) &&
                        previous == appearance && _entries.ContainsKey(name))
                    {
                        return;
                    }
                    _lastAppearance[name] = appearance;
                    _entries[name] = "{\"name\":" + JsonString(name) +
                        ",\"updated_at\":" + JsonString(Now()) +
                        ",\"appearance\":" + appearance + "}";
                    WriteFileLocked();
                }
            }
            catch
            {
                // Appearance recording is best-effort only.
            }
        }

        private static string SerializeAppearance(object tplayer)
        {
            StringBuilder sb = new StringBuilder();
            sb.Append("{\"hair\":").Append(GetInt(tplayer, "hair"));
            sb.Append(",\"hair_dye\":").Append(GetInt(tplayer, "hairDye"));
            sb.Append(",\"skin_variant\":").Append(GetInt(tplayer, "skinVariant"));
            sb.Append(",\"male\":").Append(GetBool(tplayer, "male") ? "true" : "false");
            sb.Append(",\"colors\":{");
            AppendColor(sb, "hair", tplayer, "hairColor");
            sb.Append(',');
            AppendColor(sb, "skin", tplayer, "skinColor");
            sb.Append(',');
            AppendColor(sb, "eye", tplayer, "eyeColor");
            sb.Append(',');
            AppendColor(sb, "shirt", tplayer, "shirtColor");
            sb.Append(',');
            AppendColor(sb, "undershirt", tplayer, "underShirtColor");
            sb.Append(',');
            AppendColor(sb, "pants", tplayer, "pantsColor");
            sb.Append(',');
            AppendColor(sb, "shoes", tplayer, "shoeColor");
            sb.Append('}');
            AppendItems(sb, "armor", tplayer, "armor");
            AppendItems(sb, "dye", tplayer, "dye");
            AppendItems(sb, "misc_equip", tplayer, "miscEquip", "miscEquips");
            AppendItems(sb, "misc_dye", tplayer, "miscDye", "miscDyes");
            AppendBools(sb, "hide_visual", tplayer, "hideVisual", "hideVisuals");
            AppendBools(sb, "hide_misc", tplayer, "hideMisc");
            sb.Append('}');
            return sb.ToString();
        }

        private static void AppendColor(StringBuilder sb, string key, object tplayer, string field)
        {
            sb.Append(JsonString(key)).Append(':');
            object color = GetMember(tplayer, field);
            if (color == null)
            {
                sb.Append("\"\"");
                return;
            }
            int r = ClampByte(GetInt(color, "R"));
            int g = ClampByte(GetInt(color, "G"));
            int b = ClampByte(GetInt(color, "B"));
            sb.Append(JsonString(string.Format(CultureInfo.InvariantCulture,
                "#{0:x2}{1:x2}{2:x2}", r, g, b)));
        }

        private static void AppendItems(StringBuilder sb, string key, object tplayer,
            params string[] fields)
        {
            sb.Append(',').Append(JsonString(key)).Append(":[");
            IEnumerable items = GetMember(tplayer, fields) as IEnumerable;
            bool first = true;
            if (items != null)
            {
                foreach (object item in items)
                {
                    if (!first)
                    {
                        sb.Append(',');
                    }
                    first = false;
                    // Item.type is the Terraria item ID; 0/null = empty.
                    sb.Append(item == null ? 0 : Math.Max(0, GetInt(item, "type")));
                }
            }
            sb.Append(']');
        }

        private static void AppendBools(StringBuilder sb, string key, object tplayer,
            params string[] fields)
        {
            sb.Append(',').Append(JsonString(key)).Append(":[");
            IEnumerable values = GetMember(tplayer, fields) as IEnumerable;
            bool first = true;
            if (values != null)
            {
                foreach (object value in values)
                {
                    if (!first)
                    {
                        sb.Append(',');
                    }
                    first = false;
                    sb.Append(value is bool && (bool)value ? "true" : "false");
                }
            }
            sb.Append(']');
        }

        // ------------------------------------------------------------- file

        private string ResolveOutputPath()
        {
            string fromEnv = Environment.GetEnvironmentVariable("BONGHOS_AVATARS_PATH");
            if (!string.IsNullOrEmpty(fromEnv))
            {
                return fromEnv;
            }
            try
            {
                string assemblyDir = Path.GetDirectoryName(
                    Assembly.GetExecutingAssembly().Location);
                if (!string.IsNullOrEmpty(assemblyDir) &&
                    string.Equals(Path.GetFileName(assemblyDir), "ServerPlugins",
                        StringComparison.OrdinalIgnoreCase))
                {
                    string parent = Path.GetDirectoryName(assemblyDir);
                    if (!string.IsNullOrEmpty(parent))
                    {
                        return Path.Combine(parent, "bonghos-avatars.json");
                    }
                }
            }
            catch
            {
                // Fall through to the working directory.
            }
            return Path.Combine(Directory.GetCurrentDirectory(), "bonghos-avatars.json");
        }

        // Preserve last-seen entries from a previous run. Entries are kept
        // as raw JSON objects keyed by name; only the name is parsed.
        private void LoadExisting()
        {
            try
            {
                if (!File.Exists(_outputPath))
                {
                    return;
                }
                string text = File.ReadAllText(_outputPath);
                foreach (string entry in ExtractPlayerObjects(text))
                {
                    Match match = Regex.Match(entry, "\"name\"\\s*:\\s*\"((?:[^\"\\\\]|\\\\.)*)\"");
                    if (match.Success)
                    {
                        string name = Regex.Unescape(match.Groups[1].Value);
                        if (name.Length > 0)
                        {
                            lock (_lock)
                            {
                                _entries[name] = entry;
                            }
                        }
                    }
                }
            }
            catch
            {
                // A corrupt previous file just means starting fresh.
            }
        }

        // Yields each balanced {...} object inside the top-level
        // "players":[...] array, respecting JSON strings.
        private static IEnumerable<string> ExtractPlayerObjects(string text)
        {
            int start = text.IndexOf("\"players\"", StringComparison.Ordinal);
            if (start < 0)
            {
                yield break;
            }
            start = text.IndexOf('[', start);
            if (start < 0)
            {
                yield break;
            }
            int depth = 0;
            int objectStart = -1;
            bool inString = false;
            bool escaped = false;
            for (int i = start; i < text.Length; i++)
            {
                char c = text[i];
                if (inString)
                {
                    if (escaped)
                    {
                        escaped = false;
                    }
                    else if (c == '\\')
                    {
                        escaped = true;
                    }
                    else if (c == '"')
                    {
                        inString = false;
                    }
                    continue;
                }
                if (c == '"')
                {
                    inString = true;
                }
                else if (c == '{')
                {
                    if (depth == 0)
                    {
                        objectStart = i;
                    }
                    depth++;
                }
                else if (c == '}')
                {
                    depth--;
                    if (depth == 0 && objectStart >= 0)
                    {
                        yield return text.Substring(objectStart, i - objectStart + 1);
                        objectStart = -1;
                    }
                }
                else if (c == ']' && depth == 0)
                {
                    yield break;
                }
            }
        }

        private void WriteFileLocked()
        {
            try
            {
                StringBuilder sb = new StringBuilder();
                sb.Append("{\"version\":1,\"updated_at\":").Append(JsonString(Now()));
                sb.Append(",\"players\":[");
                bool first = true;
                foreach (KeyValuePair<string, string> entry in _entries)
                {
                    if (!first)
                    {
                        sb.Append(',');
                    }
                    first = false;
                    sb.Append(entry.Value);
                }
                sb.Append("]}\n");

                string directory = Path.GetDirectoryName(Path.GetFullPath(_outputPath));
                Directory.CreateDirectory(directory);
                string temp = Path.Combine(directory,
                    ".bonghos-avatars." + Guid.NewGuid().ToString("N") + ".tmp");
                File.WriteAllText(temp, sb.ToString(), new UTF8Encoding(false));
                // Atomic replace so Bonghos never reads a half-written file.
                if (File.Exists(_outputPath))
                {
                    File.Replace(temp, _outputPath, null);
                }
                else
                {
                    File.Move(temp, _outputPath);
                }
            }
            catch
            {
                // Next change retries; never crash the server over avatars.
            }
        }

        // ---------------------------------------------------------- helpers

        private static string Now()
        {
            return DateTime.UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ",
                CultureInfo.InvariantCulture);
        }

        private static int ClampByte(int value)
        {
            return Math.Max(0, Math.Min(255, value));
        }

        private static string JsonString(string value)
        {
            StringBuilder sb = new StringBuilder();
            sb.Append('"');
            foreach (char c in value)
            {
                switch (c)
                {
                    case '"': sb.Append("\\\""); break;
                    case '\\': sb.Append("\\\\"); break;
                    case '\b': sb.Append("\\b"); break;
                    case '\f': sb.Append("\\f"); break;
                    case '\n': sb.Append("\\n"); break;
                    case '\r': sb.Append("\\r"); break;
                    case '\t': sb.Append("\\t"); break;
                    default:
                        if (c < 0x20)
                        {
                            sb.Append(string.Format(CultureInfo.InvariantCulture,
                                "\\u{0:x4}", (int)c));
                        }
                        else
                        {
                            sb.Append(c);
                        }
                        break;
                }
            }
            sb.Append('"');
            return sb.ToString();
        }

        // Terraria/TShock field names have shifted between versions
        // (miscEquip vs miscEquips, playerid vs PlayerId), so every read
        // goes through reflection with fallbacks instead of compile-time
        // field access. Missing members yield 0/false/null, which Bonghos
        // renders as defaults.
        private static object GetMember(object target, params string[] names)
        {
            if (target == null)
            {
                return null;
            }
            Type type = target.GetType();
            foreach (string name in names)
            {
                try
                {
                    FieldInfo field = type.GetField(name,
                        BindingFlags.Public | BindingFlags.Instance);
                    if (field != null)
                    {
                        return field.GetValue(target);
                    }
                    PropertyInfo property = type.GetProperty(name,
                        BindingFlags.Public | BindingFlags.Instance);
                    if (property != null && property.CanRead)
                    {
                        return property.GetValue(target, null);
                    }
                }
                catch
                {
                    // Try the next candidate name.
                }
            }
            return null;
        }

        private static int GetInt(object target, params string[] names)
        {
            object value = GetMember(target, names);
            if (value == null)
            {
                return 0;
            }
            try
            {
                return Convert.ToInt32(value, CultureInfo.InvariantCulture);
            }
            catch
            {
                return 0;
            }
        }

        private static bool GetBool(object target, params string[] names)
        {
            object value = GetMember(target, names);
            return value is bool && (bool)value;
        }
    }
}
