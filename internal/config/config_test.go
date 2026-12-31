package config

import "testing"

func TestValidateDefaultsOutputFormat(t *testing.T) {
	c := &CommonConfig{}
	if err := c.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if c.OutputFormat != "text" {
		t.Fatalf("default format = %q, want text", c.OutputFormat)
	}
}

func TestValidateAcceptsCSV(t *testing.T) {
	c := &CommonConfig{OutputFormat: "csv"}
	if err := c.Validate(); err != nil {
		t.Fatalf("csv should be valid: %v", err)
	}
}

func TestValidateRejectsUnknownFormat(t *testing.T) {
	c := &CommonConfig{OutputFormat: "yaml"}
	if err := c.Validate(); err == nil {
		t.Fatal("yaml should be rejected")
	}
}

func TestValidateCompilesFilter(t *testing.T) {
	c := &CommonConfig{Filter: "curl|wget"}
	if err := c.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if c.GetFilter() == nil {
		t.Fatal("expected compiled filter regexp")
	}
	if !c.GetFilter().MatchString("curl https://x") {
		t.Fatal("filter should match curl")
	}
}

func TestValidateRejectsBadFilter(t *testing.T) {
	c := &CommonConfig{Filter: "([unclosed"}
	if err := c.Validate(); err == nil {
		t.Fatal("invalid regex should be rejected")
	}
}

func TestValidateRejectsLongComm(t *testing.T) {
	c := &CommonConfig{Comm: "abcdefghijklmnop"} // 16 chars > TASK_COMM_LEN-1
	if err := c.Validate(); err == nil {
		t.Fatal("comm longer than 15 chars should be rejected")
	}
}

func TestGetters(t *testing.T) {
	c := &CommonConfig{Pid: 4242, Comm: "redis", DryRun: true, Debug: true}
	if c.GetPid() != 4242 || c.GetComm() != "redis" || !c.GetDryRun() || !c.GetDebug() {
		t.Fatalf("getters returned unexpected values: %+v", c)
	}
}

// A negative --max-events used to reach events.Limit, where n <= 0 disables
// the limit, so the capture silently ran forever. Validate must reject it.
func TestValidateRejectsNegativeMaxEvents(t *testing.T) {
	c := &CommonConfig{OutputFormat: "text", MaxEvents: -1}
	if err := c.Validate(); err == nil {
		t.Fatal("negative max-events should be rejected, not treated as unlimited")
	}
}

// Zero still means unlimited, and positive limits are accepted.
func TestValidateAcceptsNonNegativeMaxEvents(t *testing.T) {
	for _, n := range []int{0, 1, 100} {
		c := &CommonConfig{OutputFormat: "text", MaxEvents: n}
		if err := c.Validate(); err != nil {
			t.Fatalf("max-events %d should be valid: %v", n, err)
		}
	}
}

// Validate may run on the same struct several times. Clearing Filter must also
// clear the compiled regexp from the previous validation; otherwise a reused
// config keeps filtering with a pattern it no longer contains.
func TestValidateClearsStaleFilterRegexpOnReuse(t *testing.T) {
	c := &CommonConfig{OutputFormat: "text", Filter: "curl"}
	if err := c.Validate(); err != nil {
		t.Fatalf("first validate: %v", err)
	}
	c.Filter = ""
	if err := c.Validate(); err != nil {
		t.Fatalf("second validate: %v", err)
	}
	if c.GetFilter() != nil {
		t.Fatalf("stale filter regexp %q survived after Filter was cleared", c.GetFilter().String())
	}
}

// Replacing the pattern must recompile, not keep the old regexp when the new
// pattern is invalid (the error is returned and no stale regexp is kept).
func TestValidateRejectsInvalidFilterAfterReuse(t *testing.T) {
	c := &CommonConfig{OutputFormat: "text", Filter: "curl"}
	if err := c.Validate(); err != nil {
		t.Fatalf("first validate: %v", err)
	}
	c.Filter = "([unclosed"
	if err := c.Validate(); err == nil {
		t.Fatal("invalid replacement filter should be rejected")
	}
	if c.GetFilter() != nil {
		t.Fatalf("failed validation left stale filter regexp %q", c.GetFilter().String())
	}
}
