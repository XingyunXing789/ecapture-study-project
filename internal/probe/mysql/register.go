// Self-registration with the factory.
package mysql

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	factory.MustRegister(factory.ProbeTypeMySQL, NewProbe)
}
