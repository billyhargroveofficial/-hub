import React, { useEffect, useMemo, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Activity,
  AlertTriangle,
  Bell,
  Copy,
  Download,
  Gauge,
  GitBranch,
  KeyRound,
  Layers,
  Lock,
  Monitor,
  Moon,
  Network,
  Plus,
  RefreshCcw,
  Rocket,
  Server,
  Settings,
  ShieldCheck,
  Sun,
  Users,
  Wifi,
} from "lucide-react";
import "./styles.css";

type RouteKey = "overview" | "servers" | "devices" | "profiles" | "rollouts" | "topology" | "incidents" | "downloads" | "settings";
type Theme = "dark" | "light" | "system";

type Stats = {
  device_count: number;
  online_count: number;
  node_count: number;
  online_nodes: number;
  unhealthy: number;
  rx_bytes: number;
  tx_bytes: number;
  by_platform: Record<string, number>;
  by_status: Record<string, number>;
  last_updated_at: string;
};

type Device = {
  id: string;
  name?: string;
  hostname: string;
  os: string;
  arch: string;
  platform: string;
  agent_version: string;
  profile: string;
  config_version: string;
  status: string;
  last_error: string;
  last_ip: string;
  last_seen_at?: string;
  rx_bytes: number;
  tx_bytes: number;
};

type NodeRecord = {
  id: string;
  name: string;
  hostname: string;
  public_ip: string;
  role: string;
  region: string;
  provider: string;
  os: string;
  arch: string;
  agent_version: string;
  status: string;
  last_error: string;
  last_ip: string;
  last_seen_at?: string;
  rx_bytes: number;
  tx_bytes: number;
  active_services: number;
  listener_count: number;
  established: number;
  peer_count: number;
};

type EventRecord = {
  id: number;
  ts: string;
  kind: string;
  message: string;
  remote_ip?: string;
};

type InviteRecord = {
  id: string;
  label: string;
  profile: string;
  platform: string;
  uses: number;
  max_uses: number;
  created_at: string;
  expires_at?: string;
  last_used_at?: string;
  revoked_at?: string;
};

type DownloadAsset = {
  name: string;
  url: string;
  platform: string;
  arch: string;
  kind: string;
  size: number;
  sha256: string;
  modified_at: string;
};

type DownloadManifest = {
  channel: string;
  generated_at: string;
  assets: DownloadAsset[];
};

type AdminData = {
  stats: Stats;
  devices: Device[];
  nodes: NodeRecord[];
  events: EventRecord[];
  invites: InviteRecord[];
  downloads: DownloadManifest;
};

const emptyStats: Stats = {
  device_count: 0,
  online_count: 0,
  node_count: 0,
  online_nodes: 0,
  unhealthy: 0,
  rx_bytes: 0,
  tx_bytes: 0,
  by_platform: {},
  by_status: {},
  last_updated_at: new Date(0).toISOString(),
};

const emptyData: AdminData = {
  stats: emptyStats,
  devices: [],
  nodes: [],
  events: [],
  invites: [],
  downloads: { channel: "stable", generated_at: new Date(0).toISOString(), assets: [] },
};

const nav: Array<{ key: RouteKey; label: string; icon: React.ReactNode }> = [
  { key: "overview", label: "Overview", icon: <Gauge size={17} /> },
  { key: "servers", label: "Servers", icon: <Server size={17} /> },
  { key: "devices", label: "Devices", icon: <Monitor size={17} /> },
  { key: "profiles", label: "Profiles", icon: <Layers size={17} /> },
  { key: "rollouts", label: "Rollouts", icon: <Rocket size={17} /> },
  { key: "topology", label: "Topology", icon: <Network size={17} /> },
  { key: "incidents", label: "Incidents", icon: <Bell size={17} /> },
  { key: "downloads", label: "Downloads", icon: <Download size={17} /> },
  { key: "settings", label: "Settings", icon: <Settings size={17} /> },
];

function App() {
  const [token, setToken] = useState(localStorage.getItem("hub_admin_token") || "");
  const [draftToken, setDraftToken] = useState(token);
  const [route, setRoute] = useState<RouteKey>((localStorage.getItem("hub_route") as RouteKey) || "overview");
  const [theme, setTheme] = useTheme();
  const [data, setData] = useState<AdminData>(emptyData);
  const [error, setError] = useState("");
  const [lastLoadedAt, setLastLoadedAt] = useState<Date | null>(null);

  const authed = token.length > 0;

  async function load() {
    if (!token) return;
    setError("");
    try {
      const headers = { Authorization: `Bearer ${token}` };
      const [statsRes, devicesRes, nodesRes, eventsRes, invitesRes, downloadsRes] = await Promise.all([
        fetch("/api/admin/stats", { headers }),
        fetch("/api/admin/devices", { headers }),
        fetch("/api/admin/nodes", { headers }),
        fetch("/api/admin/events", { headers }),
        fetch("/api/admin/invites", { headers }),
        fetch("/api/public/downloads/manifest"),
      ]);
      if (!statsRes.ok || !devicesRes.ok || !nodesRes.ok || !eventsRes.ok || !invitesRes.ok) throw new Error("admin token rejected");
      setData({
        stats: await statsRes.json(),
        devices: await devicesRes.json(),
        nodes: await nodesRes.json(),
        events: await eventsRes.json(),
        invites: await invitesRes.json(),
        downloads: downloadsRes.ok ? await downloadsRes.json() : emptyData.downloads,
      });
      setLastLoadedAt(new Date());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }

  useEffect(() => {
    localStorage.setItem("hub_route", route);
  }, [route]);

  useEffect(() => {
    load();
    const timer = window.setInterval(load, 5000);
    return () => window.clearInterval(timer);
  }, [token]);

  useEffect(() => {
    if (!token) return;
    const live = new EventSource(`/api/admin/live?token=${encodeURIComponent(token)}`);
    ["heartbeat", "node.heartbeat", "device.enrolled", "node.enrolled", "invite.created"].forEach((event) => {
      live.addEventListener(event, load);
    });
    live.onerror = () => live.close();
    return () => live.close();
  }, [token]);

  if (!authed) {
    return (
      <LoginPage
        draftToken={draftToken}
        setDraftToken={setDraftToken}
        onSubmit={() => {
          localStorage.setItem("hub_admin_token", draftToken);
          setToken(draftToken);
        }}
      />
    );
  }

  return (
    <AppShell
      route={route}
      setRoute={setRoute}
      theme={theme}
      setTheme={setTheme}
      data={data}
      error={error}
      lastLoadedAt={lastLoadedAt}
      onRefresh={load}
      onLock={() => {
        localStorage.removeItem("hub_admin_token");
        setToken("");
      }}
    >
      {route === "overview" && <OverviewPage data={data} />}
      {route === "servers" && <ServersPage nodes={data.nodes} />}
      {route === "devices" && <DevicesPage devices={data.devices} />}
      {route === "profiles" && <ProfilesPage />}
      {route === "rollouts" && <RolloutsPage />}
      {route === "topology" && <TopologyPage nodes={data.nodes} />}
      {route === "incidents" && <IncidentsPage events={data.events} nodes={data.nodes} devices={data.devices} />}
      {route === "downloads" && <DownloadsPage token={token} manifest={data.downloads} invites={data.invites} onChanged={load} />}
      {route === "settings" && <SettingsPage theme={theme} setTheme={setTheme} data={data} />}
    </AppShell>
  );
}

function LoginPage({ draftToken, setDraftToken, onSubmit }: { draftToken: string; setDraftToken: (value: string) => void; onSubmit: () => void }) {
  return (
    <main className="login">
      <section className="loginPanel">
        <ShieldCheck size={34} />
        <h1>VPN Hub</h1>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            onSubmit();
          }}
        >
          <label htmlFor="token">Admin token</label>
          <div className="tokenRow">
            <KeyRound size={18} />
            <input
              id="token"
              value={draftToken}
              onChange={(event) => setDraftToken(event.target.value)}
              type="password"
              autoComplete="current-password"
            />
          </div>
          <button type="submit">Open Dashboard</button>
        </form>
      </section>
    </main>
  );
}

function AppShell({
  route,
  setRoute,
  theme,
  setTheme,
  data,
  error,
  lastLoadedAt,
  onRefresh,
  onLock,
  children,
}: {
  route: RouteKey;
  setRoute: (route: RouteKey) => void;
  theme: Theme;
  setTheme: (theme: Theme) => void;
  data: AdminData;
  error: string;
  lastLoadedAt: Date | null;
  onRefresh: () => void;
  onLock: () => void;
  children: React.ReactNode;
}) {
  const activeTitle = nav.find((item) => item.key === route)?.label || "Overview";
  return (
    <main className="appFrame">
      <aside className="sidebar">
        <div className="brand">
          <div className="brandMark"><ShieldCheck size={20} /></div>
          <div>
            <strong>VPN Hub</strong>
            <span>Family control plane</span>
          </div>
        </div>
        <nav className="navList">
          {nav.map((item) => (
            <button key={item.key} className={item.key === route ? "navItem active" : "navItem"} onClick={() => setRoute(item.key)}>
              {item.icon}
              {item.label}
            </button>
          ))}
        </nav>
        <div className="sidebarFoot">
          <StatusLine label="Nodes" value={`${data.stats.online_nodes}/${data.stats.node_count}`} tone={data.stats.online_nodes === data.stats.node_count ? "ok" : "warn"} />
          <StatusLine label="Devices" value={`${data.stats.online_count}/${data.stats.device_count}`} tone={data.stats.online_count === data.stats.device_count ? "ok" : "warn"} />
        </div>
      </aside>

      <section className="workspace">
        <header className="topbar">
          <div>
            <p className="eyebrow">Fleet control</p>
            <h1>{activeTitle}</h1>
          </div>
          <div className="topbarMeta">
            <span>{lastLoadedAt ? `Updated ${lastLoadedAt.toLocaleTimeString()}` : "Waiting for data"}</span>
            <button onClick={() => setTheme(nextTheme(theme))} aria-label="Toggle theme" title="Toggle theme">
              {theme === "light" ? <Sun size={17} /> : <Moon size={17} />}
              {theme}
            </button>
            <button onClick={onRefresh} aria-label="Refresh">
              <RefreshCcw size={17} />
              Refresh
            </button>
            <button onClick={onLock}>
              <Lock size={17} />
              Lock
            </button>
          </div>
        </header>
        {error && (
          <div className="banner">
            <AlertTriangle size={18} />
            {error}
          </div>
        )}
        {children}
      </section>
    </main>
  );
}

function OverviewPage({ data }: { data: AdminData }) {
  const platforms = useMemo(() => Object.entries(data.stats.by_platform || {}), [data.stats.by_platform]);
  const recentEvents = data.events.slice(0, 6);
  return (
    <div className="pageStack">
      <section className="metrics">
        <Metric icon={<Wifi />} label="Devices Online" value={`${data.stats.online_count}/${data.stats.device_count}`} detail="desktop agents" />
        <Metric icon={<Server />} label="Servers Online" value={`${data.stats.online_nodes}/${data.stats.node_count}`} detail="node agents" />
        <Metric icon={<Activity />} label="Unhealthy" value={data.stats.unhealthy.toString()} detail="needs attention" tone={data.stats.unhealthy > 0 ? "bad" : "ok"} />
        <Metric icon={<Gauge />} label="Traffic" value={formatBytes(data.stats.rx_bytes + data.stats.tx_bytes)} detail="reported total" />
        <Metric icon={<ShieldCheck />} label="Inventory" value={platforms.map(([k, v]) => `${k}:${v}`).join(" ") || "none"} detail="current labels" wide />
      </section>

      <section className="splitGrid">
        <Panel title="Server Plane" subtitle="Node health and inferred mobile activity">
          <div className="statusGrid">
            {data.nodes.map((node) => (
              <CompactNode key={node.id} node={node} />
            ))}
            {data.nodes.length === 0 && <EmptyState label="No servers reporting yet" />}
          </div>
        </Panel>
        <Panel title="Live Events" subtitle={`${recentEvents.length} latest events`}>
          <EventList events={recentEvents} />
        </Panel>
      </section>
    </div>
  );
}

function ServersPage({ nodes }: { nodes: NodeRecord[] }) {
  return (
    <Panel title="Servers" subtitle="Server-side telemetry for phones and shared VPN endpoints">
      <DataTable
        columns={["Node", "Status", "Role", "Services", "Ports", "Traffic", "Last Seen"]}
        empty="No VPN servers reporting yet."
        rows={nodes.map((node) => [
          <NameCell title={node.name || node.hostname || node.id} subtitle={`${node.public_ip || node.last_ip} · ${node.hostname}`} />,
          <StatusCell status={node.status} error={node.last_error} />,
          <NameCell title={node.role || "server"} subtitle={[node.region, node.provider].filter(Boolean).join(" / ")} />,
          <NameCell title={`${node.active_services} active`} subtitle={`${node.peer_count} peers`} />,
          <NameCell title={`${node.listener_count} listening`} subtitle={`${node.established} established`} />,
          formatBytes(node.rx_bytes + node.tx_bytes),
          node.last_seen_at ? relativeTime(node.last_seen_at) : "never",
        ])}
      />
    </Panel>
  );
}

function DevicesPage({ devices }: { devices: Device[] }) {
  return (
    <Panel title="Devices" subtitle="Desktop agents and managed client inventory">
      <DataTable
        columns={["Device", "Status", "Platform", "Profile", "Traffic", "Last Seen", "IP"]}
        empty="No devices enrolled yet."
        rows={devices.map((device) => [
          <NameCell title={device.hostname || device.name || device.id} subtitle={device.id} />,
          <StatusCell status={device.status} error={device.last_error} />,
          `${device.os}/${device.arch}`,
          device.profile || "default",
          formatBytes(device.rx_bytes + device.tx_bytes),
          device.last_seen_at ? relativeTime(device.last_seen_at) : "never",
          device.last_ip,
        ])}
      />
    </Panel>
  );
}

function ProfilesPage() {
  return (
    <div className="pageStack">
      <Panel title="Profiles" subtitle="Route graph based profiles are the next control-plane layer">
        <div className="blueprintGrid">
          <BlueprintCard title="Family Default" status="planned" lines={["sing-box target", "device -> relay -> exit", "signed bundle"]} />
          <BlueprintCard title="Mobile Relay" status="planned" lines={["raw TCP relay", "server-inferred telemetry", "QR/subscription export"]} />
          <BlueprintCard title="Emergency Direct" status="planned" lines={["single exit", "fast rollback", "small blast radius"]} />
        </div>
      </Panel>
      <Panel title="Data Needed" subtitle="Backend entities required before profile editing becomes real">
        <div className="checkList">
          {["people", "endpoints", "profiles", "profile_versions", "secret_refs", "bundle_builds", "profile_assignments"].map((item) => (
            <span key={item}><GitBranch size={15} />{item}</span>
          ))}
        </div>
      </Panel>
    </div>
  );
}

function RolloutsPage() {
  return (
    <Panel title="Rollouts" subtitle="Staged config and binary adoption">
      <div className="timeline">
        <Step title="Created" detail="profile version selected" />
        <Step title="Canary" detail="one device or owner group" />
        <Step title="Observing" detail="heartbeats and apply reports" />
        <Step title="Expanding" detail="more people and platforms" />
        <Step title="Completed" detail="all selected devices in sync" />
      </div>
    </Panel>
  );
}

function TopologyPage({ nodes }: { nodes: NodeRecord[] }) {
  return (
    <Panel title="Topology" subtitle="Current server graph, profile edges come next">
      <div className="topology">
        {nodes.map((node) => (
          <article key={node.id} className="topologyNode">
            <strong>{node.name}</strong>
            <span>{node.role} · {node.region || "unknown"}</span>
            <small>{node.public_ip}</small>
            <StatusCell status={node.status} />
          </article>
        ))}
      </div>
    </Panel>
  );
}

function IncidentsPage({ events, nodes, devices }: { events: EventRecord[]; nodes: NodeRecord[]; devices: Device[] }) {
  const derived = [
    ...nodes.filter((node) => node.status !== "ok" || isStale(node.last_seen_at)).map((node) => ({
      id: `node-${node.id}`,
      title: node.name,
      detail: node.last_error || (isStale(node.last_seen_at) ? "stale heartbeat" : "node degraded"),
      tone: node.status === "ok" ? "warn" : "bad",
    })),
    ...devices.filter((device) => device.status !== "ok" || isStale(device.last_seen_at)).map((device) => ({
      id: `device-${device.id}`,
      title: device.hostname || device.id,
      detail: device.last_error || (isStale(device.last_seen_at) ? "stale heartbeat" : "device degraded"),
      tone: device.status === "ok" ? "warn" : "bad",
    })),
  ];
  return (
    <div className="pageStack">
      <Panel title="Incidents" subtitle="Derived from current fleet status">
        {derived.length === 0 ? <EmptyState label="No active incidents" /> : (
          <div className="incidentList">
            {derived.map((item) => <StatusLine key={item.id} label={item.title} value={item.detail} tone={item.tone as "ok" | "warn" | "bad"} />)}
          </div>
        )}
      </Panel>
      <Panel title="Event Stream" subtitle="Recent durable hub events">
        <EventList events={events} />
      </Panel>
    </div>
  );
}

function DownloadsPage({ token, manifest, invites, onChanged }: { token: string; manifest: DownloadManifest; invites: InviteRecord[]; onChanged: () => void }) {
  const [label, setLabel] = useState("");
  const [platform, setPlatform] = useState("");
  const [profile, setProfile] = useState("default");
  const [createdCode, setCreatedCode] = useState("");
  const [busy, setBusy] = useState(false);
  const publicBase = window.location.origin;

  async function createInvite(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    try {
      const res = await fetch("/api/admin/invites", {
        method: "POST",
        headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}` },
        body: JSON.stringify({ label, platform, profile, max_uses: 1, expires_in_minutes: 1440 }),
      });
      if (!res.ok) throw new Error("invite create failed");
      const data = await res.json();
      setCreatedCode(data.code);
      setLabel("");
      await onChanged();
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="pageStack">
      <Panel title="Downloads" subtitle={`Public stable channel · ${manifest.assets.length} assets`}>
        <div className="assetGrid">
          {manifest.assets.map((asset) => (
            <article className="assetCard" key={asset.name}>
              <div>
                <strong>{asset.platform} {asset.arch}</strong>
                <span>{asset.kind}</span>
              </div>
              <code>{asset.name}</code>
              <small>{formatBytes(asset.size)} · sha256 {asset.sha256.slice(0, 16)}...</small>
              <div className="cardActions">
                <a className="buttonLink" href={asset.url}>
                  <Download size={16} />
                  Download
                </a>
                <button onClick={() => copyText(`${publicBase}${asset.url}`)}>
                  <Copy size={16} />
                  Copy URL
                </button>
              </div>
            </article>
          ))}
          {manifest.assets.length === 0 && <EmptyState label="No public artifacts published yet" />}
        </div>
      </Panel>

      <section className="splitGrid">
        <Panel title="Create Invite" subtitle="Invite code is shown once and is not embedded into downloads">
          <form className="inviteForm" onSubmit={createInvite}>
            <label>
              Label
              <input value={label} onChange={(event) => setLabel(event.target.value)} placeholder="Billy MacBook, Mom Windows, Brother Linux" />
            </label>
            <label>
              Platform
              <input value={platform} onChange={(event) => setPlatform(event.target.value)} placeholder="darwin, windows, linux" />
            </label>
            <label>
              Profile
              <input value={profile} onChange={(event) => setProfile(event.target.value)} />
            </label>
            <button disabled={busy} type="submit">
              <Plus size={16} />
              Create Invite
            </button>
          </form>
          {createdCode && (
            <div className="secretBox">
              <span>Invite code</span>
              <code>{createdCode}</code>
              <button onClick={() => copyText(createdCode)}><Copy size={16} />Copy</button>
            </div>
          )}
        </Panel>
        <Panel title="Invites" subtitle={`${invites.length} recent`}>
          <div className="inviteList">
            {invites.map((invite) => (
              <article key={invite.id} className="inviteRow">
                <strong>{invite.label || invite.id}</strong>
                <span>{invite.profile} · {invite.platform || "any platform"}</span>
                <small>{invite.uses}/{invite.max_uses} used · expires {invite.expires_at ? relativeTime(invite.expires_at) : "never"}</small>
              </article>
            ))}
            {invites.length === 0 && <EmptyState label="No invites yet" />}
          </div>
        </Panel>
      </section>
    </div>
  );
}

function SettingsPage({ theme, setTheme, data }: { theme: Theme; setTheme: (theme: Theme) => void; data: AdminData }) {
  return (
    <div className="pageStack">
      <Panel title="Settings" subtitle="Local console preferences and hub facts">
        <div className="settingsGrid">
          <label>
            Theme
            <select value={theme} onChange={(event) => setTheme(event.target.value as Theme)}>
              <option value="dark">dark</option>
              <option value="light">light</option>
              <option value="system">system</option>
            </select>
          </label>
          <ReadOnly label="API" value={window.location.origin} />
          <ReadOnly label="Downloads" value={`${data.downloads.assets.length} stable assets`} />
          <ReadOnly label="Telemetry" value="mixed confidence, summary v1" />
        </div>
      </Panel>
    </div>
  );
}

function Panel({ title, subtitle, children }: { title: string; subtitle?: string; children: React.ReactNode }) {
  return (
    <section className="panel">
      <div className="sectionTitle">
        <h2>{title}</h2>
        {subtitle && <span>{subtitle}</span>}
      </div>
      {children}
    </section>
  );
}

function Metric({ icon, label, value, detail, tone, wide }: { icon: React.ReactNode; label: string; value: string; detail?: string; tone?: "ok" | "warn" | "bad"; wide?: boolean }) {
  return (
    <article className={`metric ${tone || ""} ${wide ? "wide" : ""}`}>
      <div className="metricIcon">{icon}</div>
      <span>{label}</span>
      <strong>{value}</strong>
      {detail && <small>{detail}</small>}
    </article>
  );
}

function DataTable({ columns, rows, empty }: { columns: string[]; rows: React.ReactNode[][]; empty: string }) {
  return (
    <div className="tableWrap">
      <table>
        <thead>
          <tr>{columns.map((column) => <th key={column}>{column}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((row, idx) => (
            <tr key={idx}>{row.map((cell, i) => <td key={i}>{cell}</td>)}</tr>
          ))}
          {rows.length === 0 && (
            <tr><td colSpan={columns.length} className="empty">{empty}</td></tr>
          )}
        </tbody>
      </table>
    </div>
  );
}

function NameCell({ title, subtitle }: { title: string; subtitle?: string }) {
  return <span className="nameCell"><strong>{title}</strong>{subtitle && <small>{subtitle}</small>}</span>;
}

function StatusCell({ status, error }: { status: string; error?: string }) {
  const tone = status === "ok" ? "ok" : status === "unknown" ? "unknown" : "bad";
  return <span className="statusCell"><span className={`pill ${tone}`}>{status || "unknown"}</span>{error && <small>{error}</small>}</span>;
}

function CompactNode({ node }: { node: NodeRecord }) {
  return (
    <article className="compactNode">
      <div>
        <strong>{node.name}</strong>
        <small>{node.public_ip}</small>
      </div>
      <StatusCell status={node.status} />
      <span>{node.established} sessions</span>
      <span>{formatBytes(node.rx_bytes + node.tx_bytes)}</span>
    </article>
  );
}

function EventList({ events }: { events: EventRecord[] }) {
  if (events.length === 0) return <EmptyState label="No events yet" />;
  return (
    <div className="events">
      {events.map((event) => (
        <article key={event.id} className="eventRow">
          <strong>{event.kind}</strong>
          <span>{event.message}</span>
          <small>{new Date(event.ts).toLocaleString()} {event.remote_ip ? `from ${event.remote_ip}` : ""}</small>
        </article>
      ))}
    </div>
  );
}

function EmptyState({ label }: { label: string }) {
  return <div className="empty">{label}</div>;
}

function BlueprintCard({ title, status, lines }: { title: string; status: string; lines: string[] }) {
  return (
    <article className="blueprintCard">
      <div><strong>{title}</strong><span className="pill unknown">{status}</span></div>
      {lines.map((line) => <small key={line}>{line}</small>)}
    </article>
  );
}

function Step({ title, detail }: { title: string; detail: string }) {
  return <article className="step"><strong>{title}</strong><small>{detail}</small></article>;
}

function StatusLine({ label, value, tone }: { label: string; value: string; tone: "ok" | "warn" | "bad" }) {
  return <div className={`statusLine ${tone}`}><span>{label}</span><strong>{value}</strong></div>;
}

function ReadOnly({ label, value }: { label: string; value: string }) {
  return <div className="readOnly"><span>{label}</span><strong>{value}</strong></div>;
}

function useTheme(): [Theme, (theme: Theme) => void] {
  const [theme, setTheme] = useState<Theme>((localStorage.getItem("hub_theme") as Theme) || "dark");
  useEffect(() => {
    localStorage.setItem("hub_theme", theme);
    const resolved = theme === "system" ? (window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark") : theme;
    document.documentElement.dataset.theme = resolved;
    document.documentElement.dataset.themeMode = theme;
  }, [theme]);
  return [theme, setTheme];
}

function nextTheme(theme: Theme): Theme {
  if (theme === "dark") return "light";
  if (theme === "light") return "system";
  return "dark";
}

function isStale(value?: string) {
  if (!value) return true;
  return Date.now() - new Date(value).getTime() > 90_000;
}

function relativeTime(value: string) {
  const diff = Date.now() - new Date(value).getTime();
  const abs = Math.abs(diff);
  if (abs < 60_000) return `${Math.round(diff / 1000)}s ago`;
  if (abs < 3_600_000) return `${Math.round(diff / 60_000)}m ago`;
  if (abs < 86_400_000) return `${Math.round(diff / 3_600_000)}h ago`;
  return new Date(value).toLocaleDateString();
}

function formatBytes(value: number) {
  if (!Number.isFinite(value) || value <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let n = value;
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i += 1;
  }
  return `${n.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

async function copyText(value: string) {
  await navigator.clipboard.writeText(value);
}

createRoot(document.getElementById("root")!).render(<App />);
