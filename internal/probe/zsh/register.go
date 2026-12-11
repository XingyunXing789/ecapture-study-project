// Self-registration: importing this package (via the cli command) inserts
// the zsh probe into the factory registry, like every other module.
package zsh

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	_ = factory.RegisterProbe(factory.ProbeTypeZsh, NewProbe)
}
