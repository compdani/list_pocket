package main

import (
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/auth"
)

var processStartedAt = time.Now()

func (a *App) GetDashboardWidgets(re *pbcore.RequestEvent) error {
	user := auth.GetUserRE(re)
	out := map[string]any{}
	if user.HasPerm(auth.PermCampaignsGetAll) || user.HasPerm(auth.PermCampaignsGet) {
		all, ids := user.GetPermittedLists(auth.PermTypeGet | auth.PermTypeManage)
		rows, err := a.core.RecentCampaigns(all || user.HasPerm(auth.PermCampaignsGetAll), ids)
		if err != nil {
			return err
		}
		out["campaigns"] = rows
	}
	if user.HasPerm(auth.PermSettingsGet) {
		out["system"] = dashboardSystemStats()
	}
	return okJSON(re, out)
}

type dashboardSystem struct {
	Uptime      int64     `json:"uptime"`
	CPUs        int       `json:"cpus"`
	Heap        uint64    `json:"heap"`
	MemoryTotal uint64    `json:"memory_total,omitempty"`
	MemoryUsed  uint64    `json:"memory_used"`
	Load        []float64 `json:"load,omitempty"`
}

func dashboardSystemStats() dashboardSystem {
	samples := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(samples)
	stats := dashboardSystem{Uptime: int64(time.Since(processStartedAt) / time.Second), CPUs: runtime.NumCPU(), Heap: samples[0].Value.Uint64()}
	if runtime.GOOS == "linux" {
		mem, _ := os.ReadFile("/proc/meminfo")
		load, _ := os.ReadFile("/proc/loadavg")
		stats.readHost(string(mem), string(load))
	}
	return stats
}

// The optional host metrics describe the host visible through procfs, not
// the process's CPU utilization or a container's resource limits.
func (s *dashboardSystem) readHost(mem, load string) {
	var total, available uint64
	var found bool
	for _, line := range strings.Split(mem, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[2] != "kB" {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 54)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total = n
		case "MemAvailable:":
			available = n
			found = true
		}
	}
	if found && available <= total {
		s.MemoryTotal = total * 1024
		s.MemoryUsed = (total - available) * 1024
	}
	fields := strings.Fields(load)
	if len(fields) < 3 {
		return
	}
	values := make([]float64, 3)
	for i := range values {
		n, err := strconv.ParseFloat(fields[i], 64)
		if err != nil || !(n >= 0 && n < 1e9) {
			return
		}
		values[i] = n
	}
	s.Load = values
}
