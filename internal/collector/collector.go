package collector

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/uptriva/proxmox-connector/internal/config"
	"github.com/uptriva/proxmox-connector/internal/model"
	"github.com/uptriva/proxmox-connector/internal/pve"
)

const inventoryMaxItems = 500

type Collector struct {
	cfg    *config.Config
	client *pve.Client

	mu       sync.Mutex
	lastSeen map[string]string
}

func New(cfg *config.Config) *Collector {
	timeout := time.Duration(cfg.Proxmox.TimeoutSeconds) * time.Second
	return &Collector{
		cfg:      cfg,
		client:   pve.NewClient(cfg.Proxmox.URL, cfg.Proxmox.APIToken, cfg.Proxmox.InsecureSkipVerify, timeout),
		lastSeen: map[string]string{},
	}
}

func (c *Collector) Start(ctx context.Context, out chan<- model.Item) error {
	if _, err := c.client.Nodes(); err != nil {
		return fmt.Errorf("initial proxmox api check failed: %w", err)
	}
	log.Printf("proxmox api reachable: %s", c.cfg.Proxmox.URL)

	var loops []struct {
		name    string
		section config.SectionCollect
		run     func(context.Context, chan<- model.Item)
	}
	if c.cfg.Collect.Inventory.Enabled {
		loops = append(loops, struct {
			name    string
			section config.SectionCollect
			run     func(context.Context, chan<- model.Item)
		}{"inventory", c.cfg.Collect.Inventory, c.runInventory})
	}
	if c.cfg.Collect.Metrics.Enabled {
		loops = append(loops, struct {
			name    string
			section config.SectionCollect
			run     func(context.Context, chan<- model.Item)
		}{"metrics", c.cfg.Collect.Metrics, c.runMetrics})
	}
	if c.cfg.Collect.Events.Enabled {
		loops = append(loops, struct {
			name    string
			section config.SectionCollect
			run     func(context.Context, chan<- model.Item)
		}{"events", c.cfg.Collect.Events, c.runEvents})
	}
	if c.cfg.Collect.Backups.Enabled {
		loops = append(loops, struct {
			name    string
			section config.SectionCollect
			run     func(context.Context, chan<- model.Item)
		}{"backup_freshness", c.cfg.Collect.Backups, c.runBackupFreshness})
	}
	if len(loops) == 0 {
		return fmt.Errorf("all collectors disabled")
	}
	for _, l := range loops {
		interval := time.Duration(l.section.IntervalSeconds) * time.Second
		if interval < 10*time.Second {
			interval = 10 * time.Second
		}
		go func(name string, run func(context.Context, chan<- model.Item), iv time.Duration) {
			run(ctx, out)
			ticker := time.NewTicker(iv)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					run(ctx, out)
				}
			}
		}(l.name, l.run, interval)
		log.Printf("collector %s every %s", l.name, interval)
	}
	return nil
}

func guestKey(kind, node string, vmid any) string {
	return fmt.Sprintf("%s/%s/%v", kind, node, vmid)
}

func (c *Collector) snapshot() ([]map[string]any, map[string]map[string]any, error) {
	nodes, err := c.client.Nodes()
	if err != nil {
		return nil, nil, err
	}
	items := []map[string]any{}
	states := map[string]map[string]any{}
	nodeNames := []string{}
	for _, n := range nodes {
		name := pve.Str(n["node"])
		if name == "" {
			continue
		}
		nodeNames = append(nodeNames, name)
		state := strings.ToLower(pve.Str(n["status"]))
		if state == "" {
			state = "unknown"
		}
		item := map[string]any{
			"itype":  "node",
			"name":   name,
			"state":  state,
			"uptime": n["uptime"],
		}
		if v, ok := pve.Float(n["cpu"]); ok {
			item["cpu_percent"] = v * 100
		}
		if v, ok := pve.Float(n["mem"]); ok {
			item["mem_used"] = int64(v)
		}
		if v, ok := pve.Float(n["maxmem"]); ok {
			item["mem_total"] = int64(v)
		}
		items = append(items, item)
		states["node/"+name] = item
	}
	for _, node := range nodeNames {
		for _, kind := range []string{"qemu", "lxc"} {
			guests, err := c.client.Guests(node, kind)
			if err != nil {
				continue
			}
			for _, g := range guests {
				if t, ok := pve.Float(g["template"]); ok && t == 1 {
					continue
				}
				name := pve.Str(g["name"])
				vmid := g["vmid"]
				if name == "" {
					name = fmt.Sprintf("%v", vmid)
				}
				state := strings.ToLower(pve.Str(g["status"]))
				if state == "" {
					state = "unknown"
				}
				item := map[string]any{
					"itype":  kind,
					"name":   name,
					"vmid":   vmid,
					"node":   node,
					"state":  state,
					"uptime": g["uptime"],
				}
				if v, ok := pve.Float(g["cpu"]); ok {
					item["cpu_percent"] = v * 100
				}
				if v, ok := pve.Float(g["mem"]); ok {
					item["mem_used"] = int64(v)
				}
				if v, ok := pve.Float(g["maxmem"]); ok {
					item["mem_total"] = int64(v)
				}
				items = append(items, item)
				states[guestKey(kind, node, vmid)] = item
				if len(items) >= inventoryMaxItems {
					return items, states, nil
				}
			}
		}
		storage, err := c.client.Storage(node)
		if err != nil {
			continue
		}
		for _, s := range storage {
			name := pve.Str(s["storage"])
			if name == "" {
				continue
			}
			state := "active"
			if v, ok := pve.Float(s["active"]); ok && v == 0 {
				state = "inactive"
			}
			if v, ok := pve.Float(s["enabled"]); ok && v == 0 {
				state = "disabled"
			}
			item := map[string]any{
				"itype": "storage",
				"name":  name,
				"node":  node,
				"state": state,
				"type":  pve.Str(s["type"]),
				"used":  s["used"],
				"total": s["total"],
			}
			items = append(items, item)
			states["storage/"+node+"/"+name] = item
			if len(items) >= inventoryMaxItems {
				return items, states, nil
			}
		}
	}
	jobs, err := c.client.BackupJobs()
	if err == nil {
		for _, b := range jobs {
			id := pve.Str(b["id"])
			if id == "" {
				continue
			}
			state := "enabled"
			if v, ok := pve.Float(b["enabled"]); ok && v == 0 {
				state = "disabled"
			}
			item := map[string]any{
				"itype":    "backup",
				"name":     id,
				"state":    state,
				"schedule": pve.Str(b["schedule"]),
				"storage":  pve.Str(b["storage"]),
				"node":     pve.Str(b["node"]),
				"vmid":     pve.Str(b["vmid"]),
			}
			items = append(items, item)
			states["backup/"+id] = item
			if len(items) >= inventoryMaxItems {
				break
			}
		}
	}
	return items, states, nil
}

func (c *Collector) runInventory(ctx context.Context, out chan<- model.Item) {
	items, _, err := c.snapshot()
	if err != nil {
		log.Printf("inventory: %v", err)
		return
	}
	select {
	case out <- model.InventoryReport{Ts: time.Now().UTC(), Items: items}:
	case <-ctx.Done():
	}
}

func (c *Collector) runMetrics(ctx context.Context, out chan<- model.Item) {
	_, states, err := c.snapshot()
	if err != nil {
		log.Printf("metrics: %v", err)
		return
	}
	now := time.Now().UTC()
	emit := func(name string, labels map[string]string, value float64) {
		select {
		case out <- model.MetricSample{Ts: now, Name: name, Labels: labels, Value: value}:
		case <-ctx.Done():
		}
	}
	for key, item := range states {
		itype := pve.Str(item["itype"])
		switch itype {
		case "node":
			labels := map[string]string{"node": pve.Str(item["name"])}
			if v, ok := item["cpu_percent"].(float64); ok {
				emit("pve_node_cpu_percent", labels, v)
			}
			if v, ok := item["mem_used"].(int64); ok {
				emit("pve_node_memory_used_bytes", labels, float64(v))
			}
			if v, ok := item["mem_total"].(int64); ok {
				emit("pve_node_memory_total_bytes", labels, float64(v))
			}
			if u, ok := pve.Float(item["uptime"]); ok {
				emit("pve_node_uptime_seconds", labels, u)
			}
		case "qemu", "lxc":
			labels := map[string]string{
				"node":  pve.Str(item["node"]),
				"guest": pve.Str(item["name"]),
				"vmid":  fmt.Sprintf("%v", item["vmid"]),
				"kind":  itype,
			}
			if v, ok := item["cpu_percent"].(float64); ok {
				emit("pve_guest_cpu_percent", labels, v)
			}
			if v, ok := item["mem_used"].(int64); ok {
				emit("pve_guest_memory_used_bytes", labels, float64(v))
			}
			if v, ok := item["mem_total"].(int64); ok {
				emit("pve_guest_memory_total_bytes", labels, float64(v))
			}
			running := 0.0
			if pve.Str(item["state"]) == "running" {
				running = 1
			}
			emit("pve_guest_running", labels, running)
		case "storage":
			labels := map[string]string{"node": pve.Str(item["node"]), "storage": pve.Str(item["name"])}
			if v, ok := pve.Float(item["used"]); ok {
				emit("pve_storage_used_bytes", labels, v)
			}
			if v, ok := pve.Float(item["total"]); ok {
				emit("pve_storage_total_bytes", labels, v)
			}
		}
		_ = key
	}
}

func (c *Collector) runEvents(ctx context.Context, out chan<- model.Item) {
	_, states, err := c.snapshot()
	if err != nil {
		log.Printf("events: %v", err)
		return
	}
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.lastSeen) == 0 {
		c.lastSeen = map[string]string{}
		for key, item := range states {
			c.lastSeen[key] = pve.Str(item["state"])
		}
		return
	}
	emit := func(kind, severity, target, detail string) {
		select {
		case out <- model.Event{Ts: now, Kind: kind, Severity: severity, Target: target, Detail: detail}:
		case <-ctx.Done():
		}
	}
	current := map[string]string{}
	for key, item := range states {
		state := pve.Str(item["state"])
		current[key] = state
		prev, seen := c.lastSeen[key]
		if seen && prev != state {
			name := pve.Str(item["name"])
			severity := "info"
			if state == "stopped" || state == "down" || state == "inactive" || state == "disabled" {
				severity = "warning"
			}
			emit("state_change", severity, key, fmt.Sprintf("%s changed from %s to %s", name, prev, state))
		}
		if !seen {
			emit("discovered", "info", key, fmt.Sprintf("%s %s discovered (%s)", pve.Str(item["itype"]), pve.Str(item["name"]), state))
		}
	}
	for key, prev := range c.lastSeen {
		if _, ok := current[key]; !ok {
			severity := "info"
			if prev == "running" || prev == "active" || prev == "enabled" {
				severity = "warning"
			}
			emit("vanished", severity, key, fmt.Sprintf("%s vanished from inventory (was %s)", key, prev))
		}
	}
	c.lastSeen = current
}

func (c *Collector) runBackupFreshness(ctx context.Context, out chan<- model.Item) {
	nodes, err := c.client.Nodes()
	if err != nil {
		log.Printf("backup freshness: %v", err)
		return
	}
	now := time.Now().UTC()
	fresh := map[string]float64{}
	for _, n := range nodes {
		nodeName := pve.Str(n["node"])
		if nodeName == "" {
			continue
		}
		storages, err := c.client.Storage(nodeName)
		if err != nil {
			continue
		}
		for _, s := range storages {
			storageName := pve.Str(s["storage"])
			if storageName == "" {
				continue
			}
			content := pve.Str(s["content"])
			if !strings.Contains(content, "backup") {
				continue
			}
			if v, ok := pve.Float(s["active"]); ok && v == 0 {
				continue
			}
			items, err := c.client.StorageContent(nodeName, storageName)
			if err != nil {
				continue
			}
			for _, item := range items {
				if pve.Str(item["content"]) != "backup" {
					continue
				}
				vmid := fmt.Sprintf("%v", item["vmid"])
				if vmid == "" || vmid == "<nil>" {
					volid := pve.Str(item["volid"])
					vmid = parseVmidFromVolid(volid)
				}
				if vmid == "" {
					continue
				}
				ctime, ok := pve.Float(item["ctime"])
				if !ok || ctime <= 0 {
					continue
				}
				age := now.Unix() - int64(ctime)
				if age < 0 {
					age = 0
				}
				kind := backupKindFromFormat(pve.Str(item["format"]))
				key := fmt.Sprintf("%s/%s/%s", kind, nodeName, vmid)
				if prev, seen := fresh[key]; !seen || float64(age) < prev {
					fresh[key] = float64(age)
				}
			}
		}
	}
	for key, age := range fresh {
		parts := strings.SplitN(key, "/", 3)
		if len(parts) != 3 {
			continue
		}
		select {
		case out <- model.MetricSample{
			Ts:     now,
			Name:   "pve_backup_age_seconds",
			Labels: map[string]string{"kind": parts[0], "node": parts[1], "vmid": parts[2]},
			Value:  age,
		}:
		case <-ctx.Done():
			return
		}
	}
}

func parseVmidFromVolid(volid string) string {
	for _, part := range strings.FieldsFunc(volid, func(r rune) bool {
		return r == '/' || r == '-' || r == '.'
	}) {
		if len(part) >= 1 && len(part) <= 10 {
			numeric := true
			for _, r := range part {
				if r < '0' || r > '9' {
					numeric = false
					break
				}
			}
			if numeric && len(part) >= 3 {
				return part
			}
		}
	}
	return ""
}

func backupKindFromFormat(format string) string {
	if strings.Contains(format, "tar") {
		return "lxc"
	}
	return "qemu"
}
