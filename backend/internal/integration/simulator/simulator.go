// Package simulator is a device made of software. The tests and backend/tools/device-simulator use it. It speaks
// to the gateway like a real one, over HTTPS and with a key of its own, and it can fail in the ways that
// real ones do. It is also the model for a connector in front of devices that cannot do this themselves.
package simulator

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/integration"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Send posts a body to a path of the API and returns the status and the answer.
type Send func(ctx context.Context, path string, body []byte) (int, []byte, error)

// Over sends to the API at an address such as https://example.org/api/v1.
func Over(client *http.Client, address string) Send {
	return func(ctx context.Context, path string, body []byte) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, address+path, bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer func() { _ = res.Body.Close() }()
		answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		return res.StatusCode, answer, err
	}
}

// Memory is what a device keeps when it is switched off.
type Memory struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Secret    []byte    `json:"secret"`
	ServerKey []byte    `json:"server_key"`
	// Waiting are the events that the server has not answered yet.
	Waiting []integration.DeviceEvent `json:"waiting"`
	// Results are answers to commands that the server may not have, by command. Obeyed stays, so that a command that
	// arrives again is not carried out again.
	Results []integration.Result    `json:"results"`
	Obeyed  map[uuid.UUID]time.Time `json:"obeyed"`
}

type Device struct {
	Memory
	Send Send
	// Opened counts how often the barrier went up.
	Opened int

	// What goes wrong. LoseAnswers is how many of the next answers get lost on the way back, after the server
	// did its work.
	LoseAnswers int
	Fault       *string
	Broken      string        // Why the barrier does not go up.
	ClockOff    time.Duration // How far its clock is ahead.
	Silent      bool          // It does commands without saying so.
}

// ErrLost is what a device sees when the connection fails.
var ErrLost = errors.New("no answer")

// Refused is an answer of the server that is an error.
type Refused struct {
	Status        int
	Code, Message string
}

func (r *Refused) Error() string { return fmt.Sprintf("%d %s: %s", r.Status, r.Code, r.Message) }

func (d *Device) now() time.Time { return time.Now().Add(d.ClockOff) }

func post[T any](ctx context.Context, d *Device, path string, in any) (out T, err error) {
	body, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	status, answer, err := d.Send(ctx, path, body)
	if err != nil {
		return out, err
	}
	if d.LoseAnswers > 0 {
		d.LoseAnswers--
		return out, ErrLost
	}
	var envelope struct {
		Data  T
		Error *struct{ Code, Message string }
	}
	if err := json.Unmarshal(answer, &envelope); err != nil {
		return out, fmt.Errorf("status %d: %w", status, err)
	}
	if envelope.Error != nil {
		return out, &Refused{status, envelope.Error.Code, envelope.Error.Message}
	}
	return envelope.Data, nil
}

// Pair connects a new device with the code that the administrator got. The key never leaves it.
func Pair(ctx context.Context, send Send, code string) (*Device, error) {
	d := &Device{Send: send, Memory: Memory{Secret: make([]byte, 32), Obeyed: map[uuid.UUID]time.Time{}}}
	_, _ = rand.Read(d.Secret)
	key, err := secure.NewSigner(d.Secret)
	if err != nil {
		return nil, err
	}
	in := integration.Pairing{Code: code}
	if in.PublicKey, err = key.PublicKey(); err != nil {
		return nil, err
	}
	if in.Signature, err = key.Sign([]byte(code)); err != nil {
		return nil, err
	}
	out, err := post[integration.Paired](ctx, d, "/device-gateway/pair", in)
	d.ID, d.Kind, d.Name, d.ServerKey = out.DeviceID, out.Kind, out.Name, out.ServerKey
	return d, err
}

// Notice keeps something for the next Exchange.
func (d *Device) Notice(r adapter.StandardReading) uuid.UUID { return d.NoticeAt(d.now(), r) }

func (d *Device) NoticeAt(at time.Time, r adapter.StandardReading) uuid.UUID {
	data, _ := json.Marshal(r) // Cannot fail: it is text and numbers.
	e := integration.DeviceEvent{ID: uuid.New(), At: at, Data: data}
	d.Waiting = append(d.Waiting, e)
	return e.ID
}

// Sign makes a message as this device sends it.
func (d *Device) Sign(payload []byte) (integration.Message, error) {
	key, err := secure.NewSigner(d.Secret)
	if err != nil {
		return integration.Message{}, err
	}
	signature, err := key.Sign(payload)
	return integration.Message{DeviceID: d.ID, Payload: string(payload), Signature: signature}, err
}

// Exchange sends what waits, obeys commands and returns the answers to events. After an error everything waits for the next time.
func (d *Device) Exchange(ctx context.Context, wait time.Duration) ([]integration.Answer, error) {
	const atOnce = 100
	report := integration.Report{
		RequestID: uuid.New(), SentAt: d.now(), WaitSeconds: int(wait.Seconds()), Fault: d.Fault,
		Events: d.Waiting[:min(len(d.Waiting), atOnce)], Results: d.Results[:min(len(d.Results), atOnce)],
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	message, err := d.Sign(payload)
	if err != nil {
		return nil, err
	}
	out, err := post[integration.Message](ctx, d, "/device-gateway/exchange", message)
	if err != nil {
		return nil, err
	}
	var reply integration.Reply
	if err := secure.VerifySignature(d.ServerKey, []byte(out.Payload), out.Signature); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(out.Payload), &reply); err != nil {
		return nil, err
	}
	if reply.RequestID != report.RequestID {
		return nil, errors.New("this answers another request")
	}
	d.Results = slices.Clone(d.Results[len(report.Results):])
	for _, a := range reply.Answers {
		if a.Answer != "try_again" {
			d.Waiting = slices.DeleteFunc(slices.Clone(d.Waiting), func(e integration.DeviceEvent) bool { return e.ID == a.ID })
		}
	}
	// By the clock of the server, because the one of the device may be wrong.
	return reply.Answers, d.obey(reply.Commands, reply.SentAt)
}

func (d *Device) obey(commands []json.RawMessage, now time.Time) error {
	for _, raw := range commands {
		var c adapter.StandardCommand
		if err := json.Unmarshal(raw, &c); err != nil {
			return err
		}
		if _, again := d.Obeyed[c.ID]; again || c.Do != "open" {
			continue
		}
		result := integration.Result{CommandID: c.ID, Done: true, At: d.now()}
		switch {
		case !now.Before(c.ExpiresAt):
			result.Done, result.Reason = false, "too_late"
		case d.Broken != "":
			result.Done, result.Reason = false, d.Broken
		default:
			d.Opened++
		}
		d.Obeyed[c.ID] = now
		if !d.Silent {
			d.Results = append(d.Results, result)
		}
	}
	return nil
}
