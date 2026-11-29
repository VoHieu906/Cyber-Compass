package system

import "cybercompass/internal/system/apigen"

func healthView(h Health) apigen.Health {
	v := apigen.Health{Status: "ok", Database: "ok", Version: h.Version}
	if !h.DatabaseUp {
		v.Status, v.Database = "degraded", "down"
	}
	return v
}
