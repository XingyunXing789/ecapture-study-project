// Self-registration with the factory.
package redis

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	factory.MustRegister(factory.ProbeTypeRedis, NewProbe)
}
