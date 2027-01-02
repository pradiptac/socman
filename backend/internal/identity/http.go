package identity

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
)

const (
	accessCookie  = "cos_access"
	refreshCookie = "cos_refresh"
	// The refresh token goes only to the endpoints that use it.
	refreshPath = "/api/v1/auth"
)

func (s *Service) Routes() []httpx.Route {
	return []httpx.Route{
		{Method: "POST", Path: "/auth/login", Access: httpx.Public, Handler: s.postLogin},
		{Method: "POST", Path: "/auth/logout", Access: httpx.Public, Handler: s.postLogout},
		{Method: "POST", Path: "/auth/refresh", Access: httpx.Public, Handler: s.postRefresh},
		{Method: "POST", Path: "/auth/password/forgot", Access: httpx.Public, Handler: s.postForgot},
		{Method: "POST", Path: "/auth/password/reset", Access: httpx.Public, Handler: s.postReset},
		{Method: "POST", Path: "/auth/mfa/enrol", Access: httpx.SignedIn, Handler: s.postEnrol},
		{Method: "POST", Path: "/auth/mfa/verify", Access: httpx.HalfSignedIn, Handler: s.postVerify},
		{Method: "GET", Path: "/auth/sessions", Access: httpx.SignedIn, Handler: s.getSessions},
		{Method: "DELETE", Path: "/auth/sessions/{sessionId}", Access: httpx.SignedIn, Handler: s.deleteSession},
		{Method: "GET", Path: "/me", Access: httpx.HalfSignedIn, Handler: s.getMe},
		{Method: "PUT", Path: "/me/language", Access: httpx.HalfSignedIn, Handler: s.putLanguage},
		{Method: "GET", Path: "/me/home", Access: httpx.SignedIn, Handler: endpoint.Mine(s.StartPage)},
		{Method: "PUT", Path: "/me/home", Access: httpx.SignedIn, Handler: endpoint.MineAct(s.SetStartPage)},
		{Method: "GET", Path: "/me/deletion", Access: httpx.SignedIn, Handler: s.getDeletion},
		{Method: "POST", Path: "/me/deletion", Access: httpx.SignedIn, Handler: s.postDeletion},
		{Method: "GET", Path: "/me/contexts", Access: httpx.SignedIn, Handler: s.getContexts},
		{Method: "POST", Path: "/me/contexts/switch", Access: httpx.SignedIn, Handler: s.postSwitch},
	}
}

// AccessToken reads the token of the current request.
func (s *Service) AccessToken(r *http.Request) string { return cookie(r, accessCookie) }

func cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Service) setCookies(w http.ResponseWriter, t Tokens) {
	set := func(name, value, path string, ttl time.Duration) {
		age := int(ttl.Seconds())
		if value == "" {
			age = -1
		}
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows PUBLIC_URL, which production requires to be https.
			Name: name, Value: value, Path: path, MaxAge: age, HttpOnly: true,
			Secure: s.publicURL.Scheme == "https", SameSite: http.SameSiteStrictMode,
		})
	}
	set(accessCookie, t.Access, "/api/v1", accessTTL)
	set(refreshCookie, t.Refresh, refreshPath, refreshTTL)
}

// Me describes the signed-in user to the client.
type Me struct {
	User        meUser    `json:"user"`
	Context     meContext `json:"context"`
	Roles       []string  `json:"roles"`
	Permissions []string  `json:"permissions"`
	MFA         meMFA     `json:"mfa"`
	// Language is the one to use, and OwnLanguage what the person chose, if they did.
	Language    string  `json:"language"`
	OwnLanguage *string `json:"own_language"`
}

type meUser struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
}

type meContext struct {
	Context
	// Currency is empty outside a society.
	Currency string `json:"currency"`
	ReadOnly bool   `json:"read_only"`
	// LogoID names the picture of the society, and is null without one. GET /societies/{societyId}/logo links to it.
	LogoID *uuid.UUID `json:"logo_id"`
	// SupportUntil is set for our own staff while the customer lets them look.
	SupportUntil *time.Time `json:"support_until"`
}

type meMFA struct {
	Enrolled bool `json:"enrolled"`
	Verified bool `json:"verified"`
	// Needed means that a role in this context does nothing until the session is verified.
	Needed bool `json:"needed"`
}

func describe(p *authorization.Principal) Me {
	language := language.Pick(p.Language, p.SocietyLanguage)
	return Me{
		User: meUser{p.UserID, p.DisplayName, p.Email},
		Context: meContext{Context{
			p.Context, authorization.Ref(p.TenantID), p.TenantName,
			authorization.Ref(p.SocietyID), p.SocietyName,
		}, p.Currency, p.ReadOnly, p.SocietyLogo, p.SupportUntil},
		Roles:       p.Roles(),
		Permissions: p.Permissions(),
		MFA:         meMFA{p.MFAEnrolled, p.MFAVerifiedAt != nil, p.MFANeeded() || p.MFAPending()},
		Language:    language, OwnLanguage: p.Language,
	}
}

func (s *Service) postLogin(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}
	tokens, p, err := s.Login(r.Context(), strings.TrimSpace(in.Email), in.Password)
	if err != nil {
		return err
	}
	s.setCookies(w, tokens)
	return httpx.OK(w, r, http.StatusOK, describe(p))
}

func (s *Service) postLogout(w http.ResponseWriter, r *http.Request) error {
	if err := s.Logout(r.Context(), Tokens{cookie(r, accessCookie), cookie(r, refreshCookie)}); err != nil {
		return err
	}
	s.setCookies(w, Tokens{})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) postRefresh(w http.ResponseWriter, r *http.Request) error {
	tokens, err := s.Refresh(r.Context(), cookie(r, refreshCookie))
	if err != nil {
		return err
	}
	s.setCookies(w, tokens)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) postForgot(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Email string `json:"email"`
	}](w, r)
	if err != nil {
		return err
	}
	if err := s.ForgotPassword(r.Context(), strings.TrimSpace(in.Email)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

func (s *Service) postReset(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}
	if err := s.SetPassword(r.Context(), in.Token, in.Password); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) postEnrol(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}
	out, err := s.EnrolMFA(r.Context(), authorization.FromContext(r.Context()), in.Password)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

func (s *Service) postVerify(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Code string `json:"code"`
	}](w, r)
	if err != nil {
		return err
	}
	out, err := s.VerifyMFA(r.Context(), authorization.FromContext(r.Context()), in.Code)
	if err != nil {
		return err
	}
	s.setCookies(w, out.Tokens)
	return httpx.OK(w, r, http.StatusOK, map[string]any{"recovery_codes": append([]string{}, out.RecoveryCodes...)})
}

func (s *Service) getSessions(w http.ResponseWriter, r *http.Request) error {
	list, err := s.Sessions(r.Context(), authorization.FromContext(r.Context()))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, list)
}

func (s *Service) deleteSession(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "sessionId", "session")
	if err != nil {
		return err
	}
	if err := s.RevokeSession(r.Context(), authorization.FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) getMe(w http.ResponseWriter, r *http.Request) error {
	return httpx.OK(w, r, http.StatusOK, describe(authorization.FromContext(r.Context())))
}

func (s *Service) getContexts(w http.ResponseWriter, r *http.Request) error {
	list, err := s.Contexts(r.Context(), authorization.FromContext(r.Context()))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, list)
}

func (s *Service) postSwitch(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Kind      string     `json:"kind"`
		TenantID  *uuid.UUID `json:"tenant_id"`
		SocietyID *uuid.UUID `json:"society_id"`
	}](w, r)
	if err != nil {
		return err
	}
	if err := s.SwitchContext(r.Context(), authorization.FromContext(r.Context()), in.Kind, in.TenantID, in.SocietyID); err != nil {
		return err
	}
	p, err := s.Authenticate(r.Context(), s.AccessToken(r))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, describe(p))
}

type LanguageChoice struct {
	// Language is empty to follow the society.
	Language *string `json:"language"`
}

func (s *Service) putLanguage(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[LanguageChoice](w, r)
	if err != nil {
		return err
	}
	if err := s.SetLanguage(r.Context(), authorization.FromContext(r.Context()), in.Language); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
