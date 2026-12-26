package httpx

import "net/http"

// Access is what a route demands before its handler runs.
type Access int

const (
	// Public routes need no session.
	Public Access = iota
	// HalfSignedIn routes accept a session that still has to pass two-step verification.
	HalfSignedIn
	// SignedIn routes need a complete session and concern only the user's own account.
	SignedIn
	// Permitted routes also need Route.Permission.
	Permitted
	// ByDevice routes are for devices such as readers and barriers. Their handler checks a signature.
	ByDevice
)

func (a Access) String() string {
	return [...]string{"public", "half_signed_in", "signed_in", "permitted", "device"}[a]
}

type HandlerFunc func(http.ResponseWriter, *http.Request) error

// Route declares an endpoint with its requirement, so that none can be added without one. The contract
// test compares the declarations with the OpenAPI document.
type Route struct {
	Method, Path string
	Access       Access
	Permission   string
	// InClub is a permission of a club that opens the route as well, for the books of that club.
	InClub  string
	Handler HandlerFunc
}
