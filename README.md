# proxmox-connector

Read-only Proxmox VE bridge to Uptriva, webhooks and Prometheus — node, guest, storage and backup-freshness state from one static binary, outbound-only, nothing installed on the hypervisor.

## What it does

The connector polls the Proxmox VE API on any host that can reach it — a management VM, a Raspberry Pi, a container host — and turns cluster state into three things:

- **Inventory** — every node, qemu VM, LXC container, storage pool and backup job, with live state, CPU and memory context. In Uptriva each item lands in the Connection Hub, one click away from its own monitor.
- **Metrics** — per-node and per-guest CPU/memory, storage usage, and `pve_backup_age_seconds`: the age of the newest backup artifact per guest, because a vzdump artifact that exists but is nine days old is a backup you do not have.
- **Events** — state transitions detected between polls: a guest that stopped, a node that dropped off, a backup job that got disabled, guests appearing or vanishing.

## Quick start

```sh
cat > config.yaml <<'YAML'
proxmox:
  url: https://pve.example.com:8006
  api_token: "monitoring@pve!uptriva=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
outputs:
  prometheus:
    enabled: true
    listen: ":9100"
YAML

docker run -d --name proxmox-connector \
  -v "$PWD/config.yaml:/etc/proxmox-connector/config.yaml:ro" \
  -p 9100:9100 \
  ghcr.io/uptriva/proxmox-connector:latest
```

Or grab a static binary from the releases page and run `proxmox-connector -config config.yaml`. No runtime dependencies, CGO-free.

## Proxmox API token

Create a read-only token on the PVE side:

```sh
pveum user add monitoring@pve --password 'something-strong'
pveum role add UptrivaReadOnly -privs "Sys.Audit VM.Audit Datastore.Audit"
pveum acl modify / --users monitoring@pve --roles UptrivaReadOnly
pveum user token add monitoring@pve uptriva --privsep 0
```

The printed secret goes into `proxmox.api_token` in the form `monitoring@pve!uptriva=SECRET`. Audit privileges are enough for everything this connector reads; there is no write path.

Self-signed lab certificates can be tolerated with `insecure_skip_verify: true` — the connector logs that loudly at startup.

## Outputs

All three outputs can be active at once.

| Output | Purpose |
|---|---|
| `outputs.uptriva` | Pushes inventory and events to Uptriva's Connection Hub (`/api/v1/uptime/ingest/*`). Create a Proxmox connection in the hub, paste its ingest token as `token`. |
| `outputs.webhook` | Posts every batch as one JSON document (`metrics`, `events`, `inventory`) to any HTTPS endpoint, with configurable headers. |
| `outputs.prometheus` | Serves `/metrics` and `/healthz` on the configured listen address — scrape it like any exporter. |

Metrics are emitted to the webhook and Prometheus outputs. Uptriva derives monitor state from inventory and events directly.

## Backup freshness

`collect.backup_freshness` walks every backup-enabled storage on every node and computes the age of the newest vzdump artifact per guest, exported as `pve_backup_age_seconds{kind,node,vmid}`. Alert on it wherever you scrape metrics — or let Uptriva's inventory view show you which guests have no recent backup at all.

## Collected metrics

| Metric | Labels | Meaning |
|---|---|---|
| `pve_node_cpu_percent` | node | Node CPU usage |
| `pve_node_memory_used_bytes` / `pve_node_memory_total_bytes` | node | Node memory |
| `pve_node_uptime_seconds` | node | Node uptime |
| `pve_guest_cpu_percent` | node, guest, vmid, kind | Guest CPU usage |
| `pve_guest_memory_used_bytes` / `pve_guest_memory_total_bytes` | node, guest, vmid, kind | Guest memory |
| `pve_guest_running` | node, guest, vmid, kind | 1 when the guest state is `running` |
| `pve_storage_used_bytes` / `pve_storage_total_bytes` | node, storage | Storage pool usage |
| `pve_backup_age_seconds` | kind, node, vmid | Age of the newest backup artifact |

## Security posture

- **Read-only** — the connector only ever issues GET requests against the PVE API.
- **Outbound-only** — no listener except the optional Prometheus endpoint, which you can disable.
- **Token hygiene** — `api_token` supports `$ENV_VAR` expansion so secrets stay out of the file; the Uptriva output refuses plaintext-HTTP endpoints outside localhost rather than leak the bearer token.
- Runs as an unprivileged user in the container image; no host mounts required.

## Self-update

The connector watches its own GitHub releases and updates itself in place: it downloads the binary for its platform, verifies it against the release `checksums.txt`, swaps it atomically next to the running binary (keeping a `.bak` rollback copy) and restarts. If the new binary fails to start twice in a row the previous one is restored automatically.

Binary installs self-update directly on disk — use the systemd unit in [deploy/](deploy/), which runs the binary from a connector-writable `/opt/proxmox-connector/` and restarts on clean exits so the post-update process comes up. Docker deployments restart the same way through `restart: unless-stopped`; the image itself is only refreshed on re-pull, so pin tags deliberately. Set `update.enabled: false` to pin a version.

## Configuration

See [config.example.yaml](config.example.yaml) for every knob. Intervals are per collector, so backup freshness (expensive storage walks) can run every 15 minutes while state metrics poll every minute.

## License

MIT — see [LICENSE](LICENSE).
