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
