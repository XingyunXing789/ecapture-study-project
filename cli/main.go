// cli package: the command-line entry layer.
// Mirrors eCapture's cli package: main.go -> cli.Start() -> cmd.Execute()
package cli

import (
	"github.com/XingyunXing789/ecapture-study-project/cli/cmd"
)

func Start() {
	cmd.Execute()
}
