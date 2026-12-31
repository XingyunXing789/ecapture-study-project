// Self-registration with the factory.
package tls

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	factory.MustRegister(factory.ProbeTypeTLS, NewProbe)
}
