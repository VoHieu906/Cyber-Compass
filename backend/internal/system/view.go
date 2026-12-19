package system

import "cybercompass/internal/system/apigen"

func healthView(h Health) apigen.Health {
	v := apigen.Health{Status: "ok", Database: "ok", Version: h.Version, Sha: h.Commit, BuiltAt: h.BuiltAt}
	if !h.DatabaseUp {
		v.Status, v.Database = "degraded", "down"
	}
	return v
}
