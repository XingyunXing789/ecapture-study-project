// Package extpoints declares enterprise extension contracts for a future
// commercial or self-hosted edition. Interfaces only — no implementation,
// no wiring, no behaviour. Nothing in this CLI depends on this package.
//
// Scope guard: the public repository deliberately contains no SSO, billing,
// tenant backend or auth server logic. Commercial core development happens
// outside this repository (see README, "License").
package extpoints

import "context"

// AuditEvent is one structured record of tool activity: who, when, what,
// how long (for example "who ran which capture, on which host, for how
// long"). Implementations may persist, forward or drop it.
type AuditEvent struct {
	Actor      string
	Action     string // e.g. "capture_start", "capture_stop"
	WhenUnixMS int64
	DurationMS int64
	Details    map[string]string
}

// AuditSink receives audit events. Implementations must not panic into
// the capture pipeline.
type AuditSink interface {
	Observe(ctx context.Context, event AuditEvent)
}

// Principal is an authenticated caller identity.
type Principal struct {
	Subject     string
	DisplayName string
	Groups      []string
}

// Authenticator verifies a raw credential into a Principal, or returns nil.
// A deployment that exposes the CLI over a shared gateway would implement
// this instead of trusting local users.
type Authenticator interface {
	Authenticate(ctx context.Context, credential string) (*Principal, error)
}

// Authorizer decides whether a principal may run a capture or read its
// output (captures expose sensitive traffic data, so read access is the
// permission that matters most).
type Authorizer interface {
	Authorize(ctx context.Context, principal *Principal, action, resource string) (bool, error)
}

// Tenant is one isolated customer space on a shared deployment.
type Tenant struct {
	ID          string
	DisplayName string
}

// TenantResolver maps execution context to a tenant, or nil for
// single-tenant deployments.
type TenantResolver interface {
	Resolve(ctx context.Context, requestContext map[string]string) (*Tenant, error)
}
