/* Sample data for the panel's browser-only demo. */
"use strict";

export default function createDemo() {
  const minute = 60_000;
  const gib = 1024 ** 3;
  const mib = 1024 ** 2;
  const at = (minutesAgo = 0) => new Date(Date.now() - minutesAgo * minute).toISOString();
  const artwork = {
    "minecraft-java-modded": "/demo-server-bio1.png",
    "minecraft-java-vanilla": "/demo-server-creative-lab.png",
    "minecraft-bedrock-vanilla": "/minecraft-bedrock-cover.png",
    "terraria-vanilla": "/terraria-cover.png",
    hytale: "/hytale-cover-art.png",
  };
  const games = [
    { id: "minecraft-java-modded", name: "Modded Java" },
    { id: "minecraft-java-vanilla", name: "Vanilla Java" },
    { id: "minecraft-bedrock-vanilla", name: "Minecraft Bedrock" },
    { id: "terraria-vanilla", name: "Terraria" },
    { id: "hytale", name: "Hytale" },
  ];
  const servers = [];
  const states = {};
  const storage = new Map();
  let defaultId = 1;
  let lastId = 0;
  let publish = () => {};
  const address = (inst) => inst.id === 1 ? "survival.example.com:25565" : "";
  const owner = {
    id: 1, username: "demo-owner", role: "owner",
    permissions: ["server.view", "server.performance.view", "server.start", "server.stop", "server.restart",
      "server.force_stop", "server.console.view", "server.console.use", "server.players.view", "server.players.manage",
      "server.files.manage", "server.configuration.manage", "server.import.manage", "server.backups.view",
      "server.backups.create", "server.backups.restore", "server.schedules.manage", "activity.view", "users.manage",
      "roles.manage", "playit.manage", "bots.manage", "host.view", "security.manage"],
  };
  const users = [
    { ID: 1, Username: owner.username, Role: "owner", Disabled: false },
    { ID: 2, Username: "build-admin", Role: "admin", Disabled: false },
    { ID: 3, Username: "world-viewer", Role: "viewer", Disabled: true },
  ];
  const playerNames = ["Alex", "Steve", "RiverBuilder", "OfflineMiner"];
  const bots = [
    { id: 1, name: "Survival alerts", provider: "telegram", server_id: 1, enabled: true, token_configured: true,
      notify_server_started: true, notify_server_stopped: true, notify_player_joined: true, notify_player_left: true,
      destinations: [{ id: "-1000000000011", name: "Survival staff", type: "supergroup", discovered_at: at(2160) }], created_at: at(2400) },
    { id: 2, name: "Creative channel", provider: "discord", server_id: 2, enabled: false, token_configured: true,
      notify_server_started: true, destinations: [{ id: "100000000000000111", name: "build-updates", type: "channel",
        guild_id: "100000000000000222", guild_name: "Creative Lab", discovered_at: at(5000) }], created_at: at(5000) },
  ];
  const playitUpdates = new Map();
  let turnstile = { enabled: false, secret_configured: false };

  function addServer(name, type, version, port, options = {}) {
    const id = ++lastId;
    const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "demo-server-" + id;
    const java = type.startsWith("minecraft-java");
    const inst = {
      id, slug, display_name: name, server_type: type, minecraft_version: version,
      modloader: java ? "vanilla" : "", startup_script: type === "minecraft-java-modded" ? "run.sh" : "",
      java_selection: java ? "auto" : "", jvm_xms: java ? "2G" : "", jvm_xmx: java ? "6G" : "",
      server_directory: "servers/" + slug, autostart_enabled: false, boot_delay_seconds: 10,
      restart_policy: "on-failure", recover_after_unclean_shutdown: true,
      updated_at: at(140), created_at: at(10080), ...options.instance,
    };
    const game = games.find((game) => game.id === type)?.name || "Game server";
    const configPath = type === "terraria-vanilla" ? "serverconfig.txt" : type === "hytale" ? "config.json" : "server.properties";
    const properties = {
      motd: name + " — Demo world", "server-port": String(port), "max-players": "20", difficulty: "normal",
      gamemode: "survival", "white-list": "false", pvp: "true", "view-distance": "10", "online-mode": "true",
    };
    const conf = type === "hytale" ? JSON.stringify({ ServerName: name, MaxPlayers: 20, MOTD: "An example Hytale server" }, null, 2) :
      Object.entries(properties).map(([key, value]) => key + "=" + value).join("\n") + "\n";
    const files = new Map([[configPath, conf], ["world", null], ["logs", null], ["logs/latest.log", ""], ["world/readme.txt", "Example world data.\n"]]);
    if (type === "hytale") {
      files.set("hytale-network.properties", "port=" + port + "\nbind-address=0.0.0.0\n");
      files.set("mods", null);
      files.set("mods/example-mod.jar", "Example mod.\n");
      files.set("mods/extra-pack.zip.disabled", "Disabled example mod.\n");
    }
    if (java) {
      files.set("eula.txt", "eula=true\n");
      files.set("user_jvm_args.txt", "# Sample JVM configuration\n-Xms2G\n-Xmx6G\n");
    }
    if (inst.startup_script) {
      files.set(inst.startup_script, "#!/bin/sh\n# Example startup script\njava @user_jvm_args.txt -jar server.jar nogui\n");
      files.set("mods", null);
    }
    const logs = [
      "[18:01:01] [INFO]: Loading " + name,
      "[18:01:08] [INFO]: Preparing the world",
      "[18:01:14] [INFO]: Listening on port " + port,
      "[18:01:16] [INFO]: Server is ready and accepting players",
      "[18:02:33] [WARN]: Example chunk generation ran behind",
    ];
    files.set("logs/latest.log", logs.join("\n"));
    const info = { inst, game, java, configPath, properties, port, files, logs, publicAddress: address(inst), eula: true,
      events: [
        { event: "ready", message: "Server is ready and accepting players", severity: "info", occurred_at: at(40) },
        { event: "start", message: "Game process started", severity: "info", occurred_at: at(41) },
        { event: "backup_verified", message: "Nightly backup verified", severity: "info", occurred_at: at(84) },
      ],
      schedules: [
        { id: 1, name: "Nightly world backup", enabled: true, action: "backup", schedule_type: "daily",
          schedule_expression: "04:00", timezone: Intl.DateTimeFormat().resolvedOptions().timeZone, next_run_at: at(-265),
          last_result: "success", action_payload: { type: "world" }, offline_policy: "run_anyway", missed_run_policy: "skip" },
        { id: 2, name: "Weekly restart", enabled: false, action: "restart_server", schedule_type: "weekly",
          schedule_expression: "sun 05:00", timezone: Intl.DateTimeFormat().resolvedOptions().timeZone, last_result: "skipped" },
      ],
      backups: [
        { backup_id: slug + "-world-nightly", backup_type: "world_and_player_data", consistency_mode: "online",
          trigger_type: "schedule", compressed_size: 724 * mib, verification_status: "verified", created_at: at(84), protected: true },
        { backup_id: slug + "-manual-full", backup_type: "full_server", consistency_mode: "offline",
          trigger_type: "manual", compressed_size: 2.2 * gib, verification_status: "verified", created_at: at(1440), protected: false },
      ],
      retention: { max_count: 12, max_age_days: 30, max_storage_mb: 20480 },
    };
    servers.push(inst);
    states[id] = { server_id: id, state: options.running ? "running" : "stopped", eula: true };
    storage.set(id, info);
    return inst;
  }

  addServer("Survival SMP", "minecraft-java-modded", "1.21.1", 25565, {
    running: true, instance: { modloader: "neoforge", modloader_version: "21.1.247", autostart_enabled: true },
  });
  addServer("Creative Lab", "minecraft-java-vanilla", "1.21.11", 25566, { running: true });
  addServer("Bedrock Realm", "minecraft-bedrock-vanilla", "1.26.66.1", 19132, {
    instance: { external_directory: true, server_directory: "/mnt/demo/servers/bedrock/bedrock-realm" },
  });
  addServer("Terraria Caverns", "terraria-vanilla", "1.4.5", 7777);
  addServer("Hytale Workshop", "hytale", "Example build", 5520);

  function sample(info, index, offset = 59 - index) {
    const running = states[info.inst.id].state === "running";
    return {
      collected_at: at(offset), uptime_seconds: running ? 11_400 + index * 60 : 0,
      process_pid: running ? 4200 + info.inst.id : 0, cpu_percent: running ? 19 + 10 * Math.sin(index / 6) : 0,
      host_cpu_percent: 18 + 9 * Math.sin(index / 5) + (index % 9),
      rss_bytes: running ? (2.1 + info.inst.id * 0.45 + index / 250) * gib : 0,
      host_mem_total: 32 * gib, host_mem_avail: (18 + Math.sin(index / 12)) * gib,
      load1: 1.08 + 0.2 * Math.sin(index / 9), disk_total: 512 * gib, disk_free: (184 - index / 14) * gib,
      online_players: running && info.java ? 3 : 0,
    };
  }

  function fileListing(info, path) {
    const prefix = path ? path + "/" : "";
    return [...info.files].flatMap(([file, text]) => {
      if (!file.startsWith(prefix) || file.slice(prefix.length).includes("/")) return [];
      return [{ name: file.slice(prefix.length), is_dir: text === null, size: text?.length || 0, modified: at(180) }];
    });
  }

  const activity = (inst) => [
    { username: owner.username, action: "login_success", at: at(8), target: "Panel" },
    { username: "build-admin", action: "backup_created", at: at(84), target: inst.display_name, detail: "Scheduled world backup verified" },
    { username: "build-admin", action: "configuration_saved", at: at(120), target: inst.display_name, detail: "Updated player limit" },
  ];
  const serverChoices = () => servers.map((server) => ({ id: server.id, name: server.display_name, server_type: server.server_type }));
  const playitConfig = (id) => ({
    server_id: id, servers: serverChoices(), enabled: id === 1, management_mode: id === 1 ? "external" : "none",
    account_mode: "account", agent_online: false, detections: [], public_address: id === 1 ? "survival.example.com:25565" : "",
    local_port: storage.get(id)?.port || 25565, ...playitUpdates.get(id),
  });

  function lifecycle(info, state) {
    const id = info.inst.id;
    states[id] = { server_id: id, state, eula: info.eula };
    queueMicrotask(() => {
      publish({ topic: "servers", type: "server_status", data: states[id] });
      publish({ topic: "overview", type: "status", server_id: id, data: states[id] });
    });
  }

  function read(path, query, info) {
    if (path === "/auth/me") return owner;
    if (path === "/auth/csrf") return { csrf: "demo" };
    if (path === "/auth/turnstile" || path === "/security/turnstile") return turnstile;
    if (path === "/servers") return { servers, active_id: defaultId, states };
    if (path === "/game-types") return games;
    if (path === "/operations") return [];
    if (path === "/version") return { version: "Demo" };
    if (path === "/users") return users;
    if (path === "/bots") return bots;
    if (path === "/bots/options") return { servers: serverChoices(), max_bots: 12, max_per_provider: 6 };
    if (path === "/playit") return playitConfig(Number(query.get("server_id")) || info.inst.id);
    if (path === "/host") return {
      bind_address: "127.0.0.1", port: 8080, home: "/srv/bonghos-demo", systemd: true, service_bonghos: "active",
      running_servers: Object.values(states).filter((server) => server.state === "running").length, version: "Demo",
      mem_total: 32 * gib, mem_available: 18 * gib, disk_total: 512 * gib, disk_free: 181 * gib, load1: 1.24,
      note: "Example host and service information.",
    };
    if (path === "/official-versions") {
      const bedrock = query.get("server_type") === "minecraft-bedrock-vanilla";
      const versions = bedrock ? ["1.26.66.1", "1.26.63.1"] : ["1.21.11", "1.21.8", "1.21.1"];
      return { latest: versions[0], recommended: versions[0], versions: versions.map((id) => ({ id, channel: "release" })) };
    }
    if (path === "/overview") return {
      ...states[info.inst.id], instance: info.inst, sample: sample(info, 59), game: info.game,
      player_management: info.java, motd: info.properties.motd, port: info.port, max_players: info.properties["max-players"],
      lan_ip: "192.0.2.10", public_address: info.publicAddress, last_backup: info.backups[0], next_schedule_at: info.schedules[0]?.next_run_at,
      endpoints: [{ protocol: info.inst.server_type === "hytale" || info.inst.server_type === "minecraft-bedrock-vanilla" ? "udp" : "tcp", port: info.port }],
    };
    if (path === "/metrics") return Array.from({ length: 60 }, (_, i) => sample(info, i));
    if (path === "/events") return { events: info.events };
    if (path === "/diagnostics") return { findings: [] };
    if (path === "/console/history") return info.logs;
    if (path === "/players") return { players: info.java ? playerNames.map((username, i) => ({
      username, online: i < 3 && states[info.inst.id].state === "running", last_seen_at: at(i < 3 ? 1 : 200),
      observed_playtime_seconds: 3600 - i * 900,
    })) : [] };
    if (path === "/configuration") return {
      instance: info.inst, game: info.game, has_java: info.java || info.inst.server_type === "hytale",
      configuration_path: info.configPath, properties: info.properties,
      configuration_files: info.inst.server_type === "hytale" ? ["config.json", "hytale-network.properties"] : undefined,
      mods_path: info.inst.server_type === "hytale" ? "mods" : undefined,
      jvm: info.java ? { xms: info.inst.jvm_xms, xmx: info.inst.jvm_xmx, source_file: "user_jvm_args.txt", source_kind: "args_file" } : null,
      scripts: info.inst.startup_script ? [{ path: info.inst.startup_script, modloader: info.inst.modloader, score: 100 }] : [],
      java: [{ version: 21, path: "/usr/lib/jvm/java-21/bin/java" }],
    };
    if (path === "/files") return fileListing(info, query.get("path") || "");
    if (path === "/files/content") return { content: fileContent(info, query.get("path")) };
    if (path === "/backups") return info.backups;
    if (path === "/backups/retention") return info.retention;
    if (path === "/schedules") return info.schedules;
    if (path === "/activity") return activity(info.inst);
    throw new Error("This view is unavailable in the demo.");
  }

  function fileContent(info, path) {
    const content = info.files.get(path);
    if (typeof content !== "string") throw new Error("This sample file is unavailable.");
    return content;
  }

  function write(path, method, query, info, data, body) {
    if (path === "/servers/slug-preview") return { slug: (data.name || "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") };
    if (path === "/servers/official") {
      const inst = addServer(data.display_name || "New demo project", data.server_type, data.version, Number(data.port) || 25565);
      return { server: inst, operation_id: "demo-install-" + inst.id };
    }
    if (path === "/project/select") { defaultId = info.inst.id; return { ok: true }; }
    if (path === "/project" && method === "PATCH") return Object.assign(info.inst, data);
    if (path === "/start" || path === "/restart") lifecycle(info, "running");
    else if (path === "/stop" || path === "/force-stop") lifecycle(info, "stopped");
    else if (path === "/command") {
      const line = "> " + (data.command || "");
      info.logs.push(line);
      publish({ topic: "console", type: "line", server_id: info.inst.id, data: { line } });
    } else if (path === "/connection") info.publicAddress = data.public_address;
    else if (path === "/configuration/jvm") {
      info.inst.jvm_xms = data.xms;
      info.inst.jvm_xmx = data.xmx;
    } else if (path === "/configuration/startup-script") info.inst.startup_script = data.script;
    else if (path === "/configuration/property") info.properties[data.key] = data.value;
    else if (path === "/files/content") info.files.set(data.path, data.content);
    else if (path === "/files/mkdir") info.files.set(data.path, null);
    else if (path === "/files/rename") {
      if (!info.files.has(data.from)) throw new Error("This sample file does not exist.");
      info.files.set(data.to, info.files.get(data.from));
      info.files.delete(data.from);
    } else if (path === "/files/delete") info.files.delete(data.path);
    else if (path === "/files/upload") {
      const dir = query.get("path") || "";
      const uploaded = body?.getAll?.("file") || [];
      for (const file of uploaded) info.files.set((dir ? dir + "/" : "") + file.name, "Uploaded in the demo.\n");
      return { saved: uploaded.map((file) => file.name) };
    }
    else if (path === "/backups/retention") Object.assign(info.retention, data);
    else if (path === "/security/turnstile") {
      turnstile = { enabled: !!data.enabled, secret_configured: false };
      return turnstile;
    } else if (path === "/playit") {
      const id = Number(query.get("server_id")) || info.inst.id;
      playitUpdates.set(id, { ...playitUpdates.get(id), ...data });
      return playitConfig(id);
    } else {
      const bot = path.match(/^\/bots\/(\d+)$/);
      if (bot && method === "PATCH") {
        const existing = bots.find((item) => item.id === Number(bot[1]));
        if (existing) {
          const { token: _token, ...settings } = data;
          return Object.assign(existing, settings);
        }
      }
      throw new Error("This action is unavailable in the demo.");
    }
    return { ok: true };
  }

  async function request(path, options = {}) {
    const url = new URL(path, location.origin);
    const scoped = url.pathname.match(/^\/servers\/(\d+)(\/.*)?$/);
    const id = Number(scoped?.[1] || defaultId);
    const info = storage.get(id);
    if (!info) throw new Error("This sample server does not exist.");
    let route = scoped ? scoped[2] || "/project" : url.pathname;
    if (scoped && route === "/select") route = "/project/select";
    const method = options.method || "GET";
    const result = method === "GET" ? read(route, url.searchParams, info) :
      write(route, method, url.searchParams, info, options.json || {}, options.body);
    return structuredClone(result);
  }

  function download(serverId, path) {
    const url = URL.createObjectURL(new Blob([fileContent(storage.get(serverId), path)], { type: "text/plain" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = path.split("/").pop();
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  return { request, download, setPublisher: (fn) => { publish = fn; },
    serverIcon: (server) => artwork[server.server_type] || "/server-placeholder.png",
    avatar: (name) => "/demo-player-" + Math.max(0, playerNames.indexOf(name) % 3) + ".png",
  };
}
