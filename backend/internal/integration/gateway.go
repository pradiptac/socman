package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/integration/deviceauth"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	// drift is how far the clock of a device may be off. A message that somebody copied is useless afterwards,
	// and until then it repeats what is recorded already.
	drift = 5 * time.Minute
	// longestWait is how long a barrier may keep a request open to hear of a command at once.
	longestWait = 15 * time.Second
	look        = 400 * time.Millisecond
	// most is how much fits into one message, and busiest how much one device can report in a minute.
	most    = 100
	busiest = 300
)

type Pairing struct {
	Code string `json:"code"`
	// PublicKey is the P-256 key that the device made, as an uncompressed point. The private one stays there.
	PublicKey []byte `json:"public_key"`
	// Signature is that of the code, and shows that the device has the private key.
	Signature []byte `json:"signature"`
}

type Paired struct {
	DeviceID uuid.UUID `json:"device_id"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	// ServerKey lets the device check that an answer or a command came from here.
	ServerKey []byte `json:"server_key"`
}

func (s *Service) postPair(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[Pairing](w, r)
	if err != nil {
		return err
	}
	out, err := s.Pair(r.Context(), in)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusCreated, out)
}

// Pair connects the device that somebody typed the code into.
func (s *Service) Pair(ctx context.Context, in Pairing) (out Paired, err error) {
	var v validate.Validator
	v.Check(secure.CheckPublicKey(in.PublicKey) == nil, "public_key", "This is not a key.")
	if err := v.Err(); err != nil {
		return out, err
	}
	if secure.VerifySignature(in.PublicKey, []byte(in.Code), in.Signature) != nil {
		return out, apperr.Invalid(apperr.Detail{Field: "signature", Message: "This was not signed with the key."})
	}
	if out.ServerKey, err = s.signer.PublicKey(); err != nil {
		return out, err
	}
	d, err := s.keys.Pair(ctx, s.codeHash(in.Code), in.PublicKey)
	if err != nil {
		return out, err
	}
	out.DeviceID, out.Kind, out.Name = d.ID, d.Kind, d.Name
	return out, s.db.TenantTx(ctx, d.TenantID, func(q *dbgen.Queries) error {
		return record(ctx, q, nil, "integrations.device.connect", d.TenantID, d.SocietyID, d.ID, map[string]any{"target": d.Name, "again": d.PublicKey != nil})
	})
}

// Message is what travels in both directions: JSON as text, so that the signature covers the very bytes.
type Message struct {
	DeviceID  uuid.UUID `json:"device_id"`
	Payload   string    `json:"payload"`
	Signature []byte    `json:"signature"`
}

// Report is the payload of a device. One without events says that the device works.
type Report struct {
	// RequestID comes back in the answer, so that nobody can pass off an older answer as this one.
	RequestID uuid.UUID `json:"request_id"`
	SentAt    time.Time `json:"sent_at"`
	// WaitSeconds keeps the request open until there is a command.
	WaitSeconds int           `json:"wait_seconds,omitempty"`
	Fault       *string       `json:"fault,omitempty"`
	Events      []DeviceEvent `json:"events,omitempty"`
	Results     []Result      `json:"results,omitempty"`
}

// DeviceEvent keeps its ID when the device sends it again.
type DeviceEvent struct {
	ID   uuid.UUID       `json:"id"`
	At   time.Time       `json:"at"`
	Data json.RawMessage `json:"data"`
}

// Result says what came of a command.
type Result struct {
	CommandID uuid.UUID `json:"command_id"`
	Done      bool      `json:"done"`
	Reason    string    `json:"reason,omitempty"`
	At        time.Time `json:"at"`
}

// Reply is the payload of our answer.
type Reply struct {
	RequestID uuid.UUID         `json:"request_id"`
	SentAt    time.Time         `json:"sent_at"`
	Answers   []Answer          `json:"answers"`
	Commands  []json.RawMessage `json:"commands"`
}

// Answer to an event. A device learns nobody's name.
type Answer struct {
	ID uuid.UUID `json:"id"`
	// Answer is one of the words below. After anything but tryAgain the device can forget the event.
	Answer string `json:"answer"`
}

const (
	welcome  = "welcome"
	goodbye  = "goodbye"
	seeGuard = "see_guard"
	recorded = "recorded"
	refused  = "refused"
	tryAgain = "try_again"
)

func (s *Service) postExchange(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[Message](w, r)
	if err != nil {
		return err
	}
	out, err := s.Exchange(r.Context(), in)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

// Exchange is the only thing that a connected device can do: say how it is, what it noticed and what it did, and
// hear what it should do.
func (s *Service) Exchange(ctx context.Context, in Message) (Message, error) {
	d, err := s.keys.Identify(ctx, in.DeviceID, []byte(in.Payload), in.Signature)
	if err != nil {
		return Message{}, err
	}
	var report Report
	if err := json.Unmarshal([]byte(in.Payload), &report); err != nil {
		return Message{}, apperr.BadRequest("The payload is not valid JSON for this endpoint.")
	}
	now := time.Now()
	off := now.Sub(report.SentAt)
	if off.Abs() > drift {
		return Message{}, apperr.Conflict("CLOCK_WRONG", "The clock of this device is wrong. Here it is "+now.UTC().Format(time.RFC3339)+".")
	}
	if len(report.Events) > most || len(report.Results) > most {
		return Message{}, apperr.BadRequest("Send at most 100 events and 100 results at a time.")
	}
	if slices.ContainsFunc(report.Events, func(e DeviceEvent) bool { return e.ID == uuid.Nil || e.At.IsZero() }) {
		return Message{}, apperr.BadRequest("Every event needs an ID and a time.")
	}
	var row dbgen.IntegrationsDevice
	if err := s.db.TenantTx(ctx, d.TenantID, func(q *dbgen.Queries) (err error) {
		if row, err = lock(ctx, q, d); err != nil {
			return err
		}
		if err := s.hear(ctx, q, row, report.Fault); err != nil {
			return err
		}
		n, err := q.CountRecentDeviceEvents(ctx, dbgen.CountRecentDeviceEventsParams{DeviceID: d.ID, Since: now.Add(-time.Minute)})
		if err != nil {
			return err
		}
		if n+int64(len(report.Events)) > busiest {
			return apperr.New(http.StatusTooManyRequests, "TOO_MANY_EVENTS", "This device reports too much. Wait a minute.")
		}
		return answered(ctx, q, d, report.Results, off)
	}); err != nil {
		return Message{}, err
	}

	reply := Reply{RequestID: report.RequestID, Answers: []Answer{}}
	for _, e := range report.Events {
		// Each in a transaction of its own, so that one that fails neither loses nor repeats the others.
		answer, err := s.take(ctx, d, e, off)
		if err != nil {
			s.log.ErrorContext(ctx, "an event of a device failed; the device will send it again", "device_id", d.ID, "event_id", e.ID, "error", err)
			answer = tryAgain
		}
		reply.Answers = append(reply.Answers, Answer{e.ID, answer})
	}
	wait := min(time.Duration(report.WaitSeconds)*time.Second, longestWait)
	if len(report.Events) > 0 {
		wait = 0 // Somebody stands there and waits for the answer.
	}
	if reply.Commands, err = s.commandsFor(ctx, d, row.Make, now.Add(wait)); err != nil {
		return Message{}, err
	}
	reply.SentAt = time.Now()
	payload, err := json.Marshal(reply)
	if err != nil {
		return Message{}, err
	}
	signature, err := s.signer.Sign(payload)
	return Message{d.ID, string(payload), signature}, err
}

// lock keeps the events of a device in line, and makes sure that nobody has removed it since it signed.
func lock(ctx context.Context, q *dbgen.Queries, d deviceauth.Device) (dbgen.IntegrationsDevice, error) {
	row, err := q.LockConnectedDevice(ctx, d.ID)
	if err == nil && row.RemovedAt != nil {
		err = deviceauth.ErrUnknown
	}
	return row, err
}

// commandsFor returns what the device has to do, and waits for it until the given time.
func (s *Service) commandsFor(ctx context.Context, d deviceauth.Device, maker string, until time.Time) ([]json.RawMessage, error) {
	for {
		out := []json.RawMessage{}
		if err := s.db.TenantTx(ctx, d.TenantID, func(q *dbgen.Queries) error {
			rows, err := q.ListOpenCommands(ctx, d.ID)
			if err != nil {
				return err
			}
			for _, c := range rows {
				message, err := s.makes[maker].Write(adapter.Open{ID: c.ID, ExpiresAt: c.ExpiresAt})
				if err != nil {
					return err
				}
				out = append(out, message)
			}
			return nil
		}); err != nil || len(out) > 0 || !time.Now().Add(look).Before(until) {
			return out, err
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(look):
		}
	}
}
