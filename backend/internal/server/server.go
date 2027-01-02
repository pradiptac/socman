// Package server assembles the modules into the API.
package server

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/amenity"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/club"
	"github.com/pradiptac/socman/backend/internal/community"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/hr"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/intake"
	"github.com/pradiptac/socman/backend/internal/integration"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/letter"
	"github.com/pradiptac/socman/backend/internal/maintenance"
	"github.com/pradiptac/socman/backend/internal/mydata"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/organization"
	"github.com/pradiptac/socman/backend/internal/overview"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/breached"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/flood"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/tracing"
	"github.com/pradiptac/socman/backend/internal/poll"
	"github.com/pradiptac/socman/backend/internal/procurement"
	"github.com/pradiptac/socman/backend/internal/property"
	"github.com/pradiptac/socman/backend/internal/recovery"
	"github.com/pradiptac/socman/backend/internal/reporting"
	"github.com/pradiptac/socman/backend/internal/resident"
	"github.com/pradiptac/socman/backend/internal/security"
	"github.com/pradiptac/socman/backend/internal/subscription"
	"github.com/pradiptac/socman/backend/internal/support"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// BasePath prefixes every endpoint.
const BasePath = "/api/v1"

const requestTimeout = 30 * time.Second

type Server struct {
	byPerson, byAddress *flood.Limiter
	db                  *database.DB
	log                 *slog.Logger
	cfg                 config.Config
	identity            *identity.Service
	routes              []httpx.Route
	registry            *prometheus.Registry
	duration            *prometheus.HistogramVec
}

func New(cfg config.Config, db *database.DB, hasher *secure.Hasher, log *slog.Logger) (*Server, error) {
	box, err := secure.NewBox(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	signer, err := secure.NewSigner(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	pushKeys, err := secure.NewPushKeys(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	people := identity.NewService(db, hasher, box, cfg.PublicURL)
	people.Leaks = breached.New(cfg.LeakedPasswordsURL, log)
	members := authorization.NewService(db, people)
	tenants := tenancy.NewService(db, members)
	files, err := document.NewS3(document.S3Config(cfg.Storage))
	if err != nil {
		return nil, err
	}

	gates := security.NewService(db, box, signer, cfg.SMSProvider != "")
	s := &Server{
		db: db, log: log, cfg: cfg, byPerson: flood.New(cfg.PersonLimit), byAddress: flood.New(cfg.AddressLimit), identity: people, registry: newRegistry(db),
		routes: slices.Concat(people.Routes(), members.Routes(), tenants.Routes(), approval.NewService(db).Routes(),
			resident.NewService(db, members).Routes(), property.NewService(db, files).Routes(), organization.NewService(db).Routes(), letter.NewService(db).Routes(), overview.NewService(db).Routes(),
			notification.NewService(db, box, pushKeys.Public, cfg.PushApps(), cfg.SMSProvider != "", cfg.WhatsAppProvider != "").Routes(),
			document.NewService(db, files).Routes(), reporting.NewService(db, files).Routes(),
			gates.Routes(), integration.NewService(db, box, signer, gates, adapter.Known(), log).Routes(), maintenance.NewService(db, files).Routes(),
			accounting.NewService(db).Routes(), finance.NewService(db, files).Routes(), intake.NewService(db, finance.NewService(db, files)).Routes(), club.NewService(db, box).Routes(), amenity.NewService(db).Routes(), poll.NewService(db, box).Routes(), community.NewService(db, files, box).Routes(),
			procurement.NewService(db, files, box, members).Routes(), hr.NewService(db, files, members).Routes(),
			subscription.NewService(db).Routes(), support.NewService(db, files).Routes(), installation.NewService(db).Routes(),
			recovery.NewService(db, people, members).Routes(), mydata.NewService(db, files, people).Routes()),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_request_duration_seconds",
			Help: "Time to answer API requests.", Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 1.5, 2.5, 5, 10},
		},
			[]string{"method", "route", "status"}),
	}
	s.registry.MustRegister(s.duration, people.Leaks.Collector())
	return s, nil
}

// Routes lists every endpoint with its requirement.
func (s *Server) Routes() []httpx.Route { return s.routes }

// Handler is the public API.
func (s *Server) Handler() (http.Handler, error) {
	csrf := http.NewCrossOriginProtection()
	// The web server forwards API calls under its own host name, so the browser's origin is not ours.
	if err := csrf.AddTrustedOrigin(s.cfg.PublicURL.Scheme + "://" + s.cfg.PublicURL.Host); err != nil {
		return nil, err
	}
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.Fail(w, r, s.log, apperr.New(http.StatusForbidden, "CROSS_ORIGIN", "This request came from another site."))
	}))

	r := chi.NewRouter()
	r.Use(httpx.RequestInfo(s.cfg.TrustedProxies), httpx.Recover(s.log), httpx.Headers, csrf.Handler)
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { httpx.Fail(w, r, s.log, apperr.NotFound("address")) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Fail(w, r, s.log, apperr.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "This address does not support "+r.Method+"."))
	})
	for _, route := range s.routes {
		if (route.Access == httpx.Permitted) != (route.Permission != "") {
			return nil, errors.New("route " + route.Method + " " + route.Path + " declares its permission wrongly")
		}
		r.Method(route.Method, BasePath+route.Path, s.serve(route))
	}
	return r, nil
}

func (s *Server) serve(route httpx.Route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		// Whatever a caller says about its own trace is not believed: each request starts a new one.
		ctx, end := tracing.Start(ctx, route.Method+" "+route.Path)
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if v := recover(); v != nil {
				s.duration.WithLabelValues(route.Method, route.Path, "500").Observe(time.Since(start).Seconds())
				end(errPanic)
				panic(v) // Goes to httpx.Recover, which answers.
			}
		}()

		p, err := s.admit(ctx, route, r, rec)
		if err == nil {
			if p != nil {
				ctx = authorization.WithPrincipal(ctx, p)
			}
			err = route.Handler(rec, r.WithContext(ctx))
		}
		if err != nil {
			s.recordDenial(ctx, p, route, err)
			s.countFailure(ctx, p, route, err)
			httpx.Fail(rec, r.WithContext(ctx), s.log, err)
		}

		took := time.Since(start)
		if rec.status < http.StatusInternalServerError {
			err = nil
		}
		end(err)
		status := strconv.Itoa(rec.status)
		s.duration.WithLabelValues(route.Method, route.Path, status).Observe(took.Seconds())
		attrs := []any{"method", route.Method, "route", route.Path, "status", rec.status, "duration_ms", took.Milliseconds()}
		if p != nil {
			attrs = append(attrs, "user_id", p.UserID, "tenant_id", authorization.Ref(p.TenantID), "society_id", authorization.Ref(p.SocietyID))
		}
		s.log.InfoContext(ctx, "request", attrs...)
	})
}

// admit applies the route's declared requirement.
func (s *Server) admit(ctx context.Context, route httpx.Route, r *http.Request, w http.ResponseWriter) (*authorization.Principal, error) {
	if strings.Contains(r.URL.RawQuery, "%00") {
		return nil, httpx.ErrNUL()
	}
	if err := slowDown(w, route, s.byAddress, flood.Address(reqctx.From(ctx).IP)); err != nil {
		return nil, err
	}
	if route.Access == httpx.Public || route.Access == httpx.ByDevice {
		return nil, nil
	}
	p, err := s.identity.Authenticate(ctx, s.identity.AccessToken(r))
	if err != nil {
		return nil, err
	}
	if err := slowDown(w, route, s.byPerson, p.UserID.String()); err != nil {
		return p, err
	}
	if p.MFAPending() && route.Access != httpx.HalfSignedIn {
		return p, apperr.MFARequired(route.Permission)
	}
	looks := p.SupportID != uuid.Nil && route.Path != "/me" && !strings.HasPrefix(route.Path, "/me/") && !strings.HasPrefix(route.Path, "/auth/")
	if looks && route.Method != http.MethodGet {
		return p, apperr.New(http.StatusForbidden, "SUPPORT_READ_ONLY", "You are here for support. You can look but not change anything.")
	}
	if route.Access == httpx.Permitted {
		err := p.RequireSomewhere(route.Permission)
		if err != nil && route.InClub != "" {
			if inClub := p.RequireSomewhere(route.InClub); !errors.Is(inClub, apperr.Forbidden("")) {
				return p, inClub
			}
		}
		if err != nil {
			return p, err
		}
	}
	if looks {
		return p, s.recordLook(ctx, p, route)
	}
	return p, nil
}

var errTooMany = apperr.New(http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "That was too much at once. Wait a moment and try again.")

// slowDown refuses a request that is one too many. An alarm is never one too many.
func slowDown(w http.ResponseWriter, route httpx.Route, limit *flood.Limiter, key string) error {
	if strings.HasPrefix(route.Permission, "security.emergency.") {
		return nil
	}
	wait, ok := limit.Allow(key)
	if ok {
		return nil
	}
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	return errTooMany
}

// countFailure notes for a society that something did not work, and not for whom. Our staff see from it where people get stuck.
func (s *Server) countFailure(ctx context.Context, p *authorization.Principal, route httpx.Route, err error) {
	if p == nil || p.SocietyID == uuid.Nil || p.SupportID != uuid.Nil || errors.Is(err, errTooMany) || errors.Is(err, context.Canceled) {
		return
	}
	code := "INTERNAL"
	var e *apperr.Error
	if errors.As(err, &e) {
		code = e.Code
	}
	// The request may have failed because its time was over.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		return q.CountFailure(ctx, dbgen.CountFailureParams{TenantID: p.TenantID, SocietyID: p.SocietyID, Method: route.Method, Route: route.Path, Code: code})
	}); err != nil {
		s.log.ErrorContext(ctx, "could not count a failure", "error", err)
	}
}

// recordLook keeps what our own staff opened in the audit trail of the customer. Without the record there is
// no look.
func (s *Server) recordLook(ctx context.Context, p *authorization.Principal, route httpx.Route) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		return audit.Record(ctx, q, audit.Event{
			TenantID: &p.TenantID, SocietyID: &p.SocietyID, ActorID: &p.UserID, Action: "support.look", ResourceType: "support_access",
			ResourceID: &p.SupportID, Outcome: audit.Success, Metadata: map[string]any{"route": route.Path, "permission": route.Permission},
		})
	})
}

// recordDenial keeps a trace of every refused permission.
func (s *Server) recordDenial(ctx context.Context, p *authorization.Principal, route httpx.Route, err error) {
	var e *apperr.Error
	if p == nil || !errors.As(err, &e) || e.Denied == "" {
		return
	}
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		// The trail keeps everything for ever, so somebody who tries again and again must not fill it.
		times, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: "denied:" + p.UserID.String() + ":" + p.SocietyID.String() + ":" + route.Method + route.Path, TimeWindow: time.Hour})
		if err != nil || !slices.Contains([]int32{1, 10, 100, 1000, 10000, 100000}, times.Attempts) {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: authorization.Ref(p.TenantID), SocietyID: authorization.Ref(p.SocietyID),
			ActorID: &p.UserID, Action: e.Denied, ResourceType: "route", Outcome: audit.Denied,
			Metadata: map[string]any{"method": route.Method, "route": route.Path, "code": e.Code, "times": times.Attempts},
		})
	}); err != nil {
		s.log.ErrorContext(ctx, "could not record a denied request", "error", err)
	}
}

var errPanic = errors.New("panic")

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// OpsHandler serves health and metrics on a port that must stay private.
func OpsHandler(registry *prometheus.Registry, ready func(context.Context) error, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := ready(ctx); err != nil {
			log.WarnContext(ctx, "not ready", "error", err)
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	return mux
}

// Registry holds the API's metrics.
func (s *Server) Registry() *prometheus.Registry { return s.registry }

// Run serves handler until ctx ends, then lets open requests finish.
func Run(ctx context.Context, addr string, handler http.Handler, log *slog.Logger) error {
	srv := &http.Server{
		Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: requestTimeout + 5*time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.InfoContext(ctx, "listening", "addr", addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	return srv.Shutdown(stop)
}
