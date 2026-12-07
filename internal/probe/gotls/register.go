package gotls

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

func init() {
	_ = factory.RegisterProbe(factory.ProbeTypeGoTLS, NewProbe)
}
