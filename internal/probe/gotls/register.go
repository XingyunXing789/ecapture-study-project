package gotls

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	factory.MustRegister(factory.ProbeTypeGoTLS, NewProbe)
}
