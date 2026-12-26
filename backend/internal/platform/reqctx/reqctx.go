// Package reqctx carries facts about the current request to the audit trail and the logs.
package reqctx

import (
	"context"
	"net/netip"
)

type Info struct {
	RequestID string
	IP        netip.Addr
	UserAgent string
	// Language is what the answer should be in. It decides nothing else.
	Language string
}

type key struct{}

func With(ctx context.Context, info Info) context.Context { return context.WithValue(ctx, key{}, info) }

// From returns the zero Info outside a request.
func From(ctx context.Context) Info {
	info, _ := ctx.Value(key{}).(Info)
	return info
}

// Network is what limits count by. Whoever has one IPv6 address has a whole /64 of them, so they count together.
func (i Info) Network() string {
	if ip := i.IP.Unmap(); ip.Is6() {
		if p, err := ip.WithZone("").Prefix(64); err == nil {
			return p.String()
		}
	}
	return i.IP.Unmap().String()
}

// Columns returns the values as nullable database columns.
func (i Info) Columns() (requestID *string, ip *netip.Addr, userAgent *string) {
	if i.RequestID != "" {
		requestID = &i.RequestID
	}
	if i.IP.IsValid() {
		ip = &i.IP
	}
	if i.UserAgent != "" {
		userAgent = &i.UserAgent
	}
	return requestID, ip, userAgent
}
