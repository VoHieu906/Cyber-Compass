// Package engines lists the lab engines the platform ships.
package engines

import (
	"cybercompass/internal/labs/engine"
	"cybercompass/internal/labs/engines/evidence"
	"cybercompass/internal/labs/engines/firewall"
	"cybercompass/internal/labs/engines/httpinspector"
	"cybercompass/internal/labs/engines/incident"
	"cybercompass/internal/labs/engines/shell"
)

// All is every engine, in the order the lab guide describes them.
func All() []engine.Engine {
	return []engine.Engine{shell.Engine{}, firewall.Engine{}, httpinspector.Engine{}, evidence.Engine{}, incident.Engine{}}
}
