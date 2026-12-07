// Self-registration: importing this package (via the cli command) inserts
// the bash probe into the factory registry, exactly like upstream
// internal/probe/bash/register.go.
package bash

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	_ = factory.RegisterProbe(factory.ProbeTypeBash, NewProbe)
}
