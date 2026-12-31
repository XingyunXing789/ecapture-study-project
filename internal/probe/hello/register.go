// Self-registration with the factory (see internal/factory).
package hello

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	factory.MustRegister(factory.ProbeTypeHello, NewProbe)
}
