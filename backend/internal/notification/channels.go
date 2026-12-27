package notification

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/message"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/push"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	codeLifetime = 15 * time.Minute
	codeTries    = 5
	codesADay    = 5
)

// ChannelState is one of the channels that cost money.
type ChannelState struct {
	// Connected means that the installation has a provider for it.
	Connected bool `json:"connected"`
	On        bool `json:"on"`
	// People counts who agreed to get urgent messages this way.
	People int64 `json:"people"`
}

type ChannelSettings struct {
	SMS      ChannelState `json:"sms"`
	WhatsApp ChannelState `json:"whatsapp"`
}

func channelsOn(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (dbgen.GetChannelSettingsRow, error) {
	row, err := q.GetChannelSettings(ctx, societyID)
	if database.IsNoRows(err) {
		return row, nil
	}
	return row, err
}

func (s *Service) ChannelSettings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out ChannelSettings, err error) {
	err = s.inOffice(ctx, p, societyID, authorization.ChannelManage, func(q *dbgen.Queries) error {
		on, err := channelsOn(ctx, q, societyID)
		if err != nil {
			return err
		}
		out = ChannelSettings{ChannelState{Connected: s.connected[SMS], On: on.Sms}, ChannelState{Connected: s.connected[WhatsApp], On: on.Whatsapp}}
		people, err := q.CountPhones(ctx, societyID)
		for _, r := range people {
			if r.Channel == SMS {
				out.SMS.People = r.People
			} else {
				out.WhatsApp.People = r.People
			}
		}
		return err
	})
	return out, err
}

type ChannelChoice struct {
	SMS      bool `json:"sms"`
	WhatsApp bool `json:"whatsapp"`
}

func (s *Service) SetChannelSettings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in ChannelChoice) error {
	return s.inOffice(ctx, p, societyID, authorization.ChannelManage, func(q *dbgen.Queries) error {
		if in.SMS && !s.connected[SMS] || in.WhatsApp && !s.connected[WhatsApp] {
			return apperr.Conflict("NOT_CONNECTED", "No company that sends these messages is connected yet.")
		}
		before, err := channelsOn(ctx, q, societyID)
		if err != nil || before.Sms == in.SMS && before.Whatsapp == in.WhatsApp {
			return err
		}
		if err := q.SetChannelSettings(ctx, dbgen.SetChannelSettingsParams{TenantID: p.TenantID, SocietyID: societyID, Sms: in.SMS, Whatsapp: in.WhatsApp, UpdatedBy: p.UserID}); err != nil {
			return err
		}
		return record(ctx, q, p, societyID, "communications.channels.update", "society", societyID, map[string]any{"sms": in.SMS, "whatsapp": in.WhatsApp})
	})
}

// Phone is where a person gets urgent messages of the active society.
type Phone struct {
	// Offered lists what the society has turned on.
	Offered []string `json:"offered"`
	Channel *string  `json:"channel"`
	// Ending is the last digits of the number. The rest is not shown again.
	Ending *string `json:"ending"`
	// AgreedAt is null until the person proved that the number is theirs.
	AgreedAt *time.Time `json:"agreed_at"`
}

func (s *Service) Phone(ctx context.Context, p *authorization.Principal) (out Phone, err error) {
	err = s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		on, err := channelsOn(ctx, q, p.SocietyID)
		if err != nil {
			return err
		}
		out.Offered = []string{}
		if on.Sms && s.connected[SMS] {
			out.Offered = append(out.Offered, SMS)
		}
		if on.Whatsapp && s.connected[WhatsApp] {
			out.Offered = append(out.Offered, WhatsApp)
		}
		row, err := q.GetMessagePhone(ctx, dbgen.GetMessagePhoneParams{SocietyID: p.SocietyID, UserID: p.UserID})
		if database.IsNoRows(err) || err == nil && row.NumberSealed == nil {
			return nil
		}
		out.Channel, out.Ending, out.AgreedAt = &row.Channel, row.Ending, row.AgreedAt
		return err
	})
	return out, err
}

type NewPhone struct {
	Channel string `json:"channel"`
	Number  string `json:"number"`
}

var numberPattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// phoneOwner binds a sealed number to its row.
func phoneOwner(societyID, userID uuid.UUID) []byte { return append(societyID[:], userID[:]...) }

type phoneEvent struct {
	SocietyID uuid.UUID `json:"society_id"`
}

// SetPhone keeps a number and has a code sent to it. Nothing else goes there until the person enters the code.
func (s *Service) SetPhone(ctx context.Context, p *authorization.Principal, in NewPhone) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		number := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(in.Number)
		var v validate.Validator
		v.OneOf("channel", in.Channel, SMS, WhatsApp)
		v.Check(numberPattern.MatchString(number), "number", "Enter the number with the country code, such as +91 98765 43210.")
		if err := v.Err(); err != nil {
			return err
		}
		on, err := channelsOn(ctx, q, p.SocietyID)
		if err != nil {
			return err
		}
		if !s.connected[in.Channel] || in.Channel == SMS && !on.Sms || in.Channel == WhatsApp && !on.Whatsapp {
			return apperr.Conflict("CHANNEL_OFF", "Your society does not send messages this way.")
		}
		n, err := q.SetMessagePhone(ctx, dbgen.SetMessagePhoneParams{
			TenantID: p.TenantID, SocietyID: p.SocietyID, UserID: p.UserID, Channel: in.Channel,
			NumberSealed: s.box.Seal([]byte(number), phoneOwner(p.SocietyID, p.UserID)), Ending: number[len(number)-4:], CodesADay: codesADay,
		})
		if err == nil && n == 0 {
			err = apperr.Conflict("TOO_MANY_CODES", "You asked for several codes today. Try again tomorrow.")
		}
		if err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &p.TenantID, Type: EventPhoneCode, AggregateType: "user", AggregateID: p.UserID, Payload: phoneEvent{p.SocietyID},
		}); err != nil {
			return err
		}
		return record(ctx, q, p, p.SocietyID, "notification.phone.add", "user", p.UserID, map[string]any{"channel": in.Channel})
	})
}

type PhoneCode struct {
	Code string `json:"code"`
}

// codeHash keeps a code of a few digits from being read out of the database.
func codeHash(box *secure.Box, societyID, userID uuid.UUID, code string) []byte {
	return box.Fingerprint("phone code", societyID.String()+userID.String()+code)
}

// ConfirmPhone is the moment at which the person agrees to get urgent messages on this number.
func (s *Service) ConfirmPhone(ctx context.Context, p *authorization.Principal, in PhoneCode) error {
	// A wrong code has to be counted, so it must not undo the transaction.
	wrong := false
	err := s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		row, err := q.GetMessagePhone(ctx, dbgen.GetMessagePhoneParams{SocietyID: p.SocietyID, UserID: p.UserID})
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		if row.CodeHash == nil || time.Now().After(*row.CodeExpiresAt) || row.WrongCodes >= codeTries {
			return apperr.Conflict("CODE_EXPIRED", "This code is no longer valid. Ask for a new one.")
		}
		if subtle.ConstantTimeCompare(row.CodeHash, codeHash(s.box, p.SocietyID, p.UserID, strings.TrimSpace(in.Code))) != 1 {
			wrong = true
			return q.CountWrongPhoneCode(ctx, dbgen.CountWrongPhoneCodeParams{SocietyID: p.SocietyID, UserID: p.UserID})
		}
		if err := q.ConfirmMessagePhone(ctx, dbgen.ConfirmMessagePhoneParams{SocietyID: p.SocietyID, UserID: p.UserID}); err != nil {
			return err
		}
		return record(ctx, q, p, p.SocietyID, "notification.phone.agree", "user", p.UserID, map[string]any{"channel": row.Channel})
	})
	if err == nil && wrong {
		return apperr.Invalid(apperr.Detail{Field: "code", Message: "This is not the code that we sent."})
	}
	return err
}

func (s *Service) RemovePhone(ctx context.Context, p *authorization.Principal) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		n, err := q.ClearMessagePhone(ctx, dbgen.ClearMessagePhoneParams{SocietyID: p.SocietyID, UserID: p.UserID})
		if err != nil || n == 0 {
			return err
		}
		return record(ctx, q, p, p.SocietyID, "notification.phone.remove", "user", p.UserID, nil)
	})
}

// sendCode makes the code here rather than when it was asked for, so that the event holds no secret.
func sendCode(ctx context.Context, q *dbgen.Queries, c Channels, e dbgen.IntegrationsOutboxEvent) error {
	var in phoneEvent
	if err := json.Unmarshal(e.Payload, &in); err != nil {
		return err
	}
	row, err := q.GetMessagePhone(ctx, dbgen.GetMessagePhoneParams{SocietyID: in.SocietyID, UserID: e.AggregateID})
	if err != nil || row.NumberSealed == nil || row.AgreedAt != nil {
		return err
	}
	society, err := q.GetSociety(ctx, in.SocietyID)
	if err != nil {
		return err
	}
	number, err := c.Box.Open(row.NumberSealed, phoneOwner(in.SocietyID, e.AggregateID))
	if err != nil {
		return err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code, expires := fmt.Sprintf("%06d", n), time.Now().Add(codeLifetime)
	if err := q.SetPhoneCode(ctx, dbgen.SetPhoneCodeParams{
		CodeHash: codeHash(c.Box, in.SocietyID, e.AggregateID, code), CodeExpiresAt: &expires, SocietyID: in.SocietyID, UserID: e.AggregateID,
	}); err != nil {
		return err
	}
	sender := c.phone(row.Channel)
	if sender != nil {
		err = sender.Send(ctx, message.Message{
			Key: e.ID.String(), To: string(number), Text: code + " is your CommunityOS code for urgent messages from " + society.Name + ". Do not pass it on.",
		})
	}
	if sender == nil || errors.Is(err, message.ErrRefused) {
		if _, err := q.ClearMessagePhone(ctx, dbgen.ClearMessagePhoneParams{SocietyID: in.SocietyID, UserID: e.AggregateID}); err != nil {
			return err
		}
		return Announce(ctx, q, row.TenantID, Announcement{
			SocietyID: in.SocietyID, Topic: Requests, Title: "We could not send a code to the number that ends in " + *row.Ending, Path: "/emails",
			SubjectType: "user", SubjectID: e.AggregateID, UserID: &e.AggregateID,
		})
	}
	return err
}

// PushDevice says whether the browser of this sign-in shows messages.
type PushDevice struct {
	PublicKey string `json:"public_key"`
	// Apps lists the services for the apps from the stores that the installation can use.
	Apps []string `json:"apps"`
	On   bool     `json:"on"`
	// Until is when the sign-in ends, and the messages with it.
	Until time.Time `json:"until"`
}

func (s *Service) PushDevice(ctx context.Context, p *authorization.Principal) (out PushDevice, err error) {
	out.PublicKey, out.Apps, out.Until = s.pushKey, s.apps, p.SessionEnds
	err = s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		now, err := q.GetPushDevice(ctx, dbgen.GetPushDeviceParams{UserID: p.UserID, SessionID: p.SessionID})
		out.On = now != ""
		return err
	})
	return out, err
}

type NewPushDevice struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

// AddPushDevice lasts as long as the sign-in. It is for all societies of the person.
func (s *Service) AddPushDevice(ctx context.Context, p *authorization.Principal, in NewPushDevice) error {
	d := push.Device{Service: push.WebService, Endpoint: in.Endpoint, P256dh: in.P256dh, Auth: in.Auth}
	if err := d.Check(); err != nil {
		return apperr.Invalid(apperr.Detail{Field: "endpoint", Message: "This browser uses a service that we do not know."})
	}
	return s.addDevice(ctx, p, d)
}

// NewPushApp is an app from a store, at the service of its phone.
type NewPushApp struct {
	Service string `json:"service"`
	Token   string `json:"token"`
}

// AddPushApp is AddPushDevice for the apps. They call it at each start, because the token can change.
func (s *Service) AddPushApp(ctx context.Context, p *authorization.Principal, in NewPushApp) error {
	d := push.Device{Service: in.Service, Endpoint: in.Token}
	if !slices.Contains(s.apps, in.Service) {
		return apperr.Conflict("NOT_CONNECTED", "Messages in the app are not set up yet.")
	}
	if err := d.Check(); err != nil {
		return apperr.Invalid(apperr.Detail{Field: "token", Message: "This is not a token of a phone."})
	}
	return s.addDevice(ctx, p, d)
}

func (s *Service) addDevice(ctx context.Context, p *authorization.Principal, d push.Device) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		if now, err := q.GetPushDevice(ctx, dbgen.GetPushDeviceParams{UserID: p.UserID, SessionID: p.SessionID}); err != nil || now == d.Endpoint {
			return err
		}
		if err := q.RemovePushDevices(ctx, dbgen.RemovePushDevicesParams{UserID: p.UserID, SessionID: p.SessionID}); err != nil {
			return err
		}
		if err := q.ReleasePushDevice(ctx, d.Endpoint); err != nil {
			return err
		}
		if err := q.AddPushDevice(ctx, dbgen.AddPushDeviceParams{UserID: p.UserID, SessionID: p.SessionID, Service: d.Service, Endpoint: d.Endpoint, P256dh: d.P256dh, Auth: d.Auth}); err != nil {
			return err
		}
		return record(ctx, q, p, p.SocietyID, "notification.device.add", "user", p.UserID, nil)
	})
}

func (s *Service) RemovePushDevice(ctx context.Context, p *authorization.Principal) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		if err := q.RemovePushDevices(ctx, dbgen.RemovePushDevicesParams{UserID: p.UserID, SessionID: p.SessionID}); err != nil {
			return err
		}
		return record(ctx, q, p, p.SocietyID, "notification.device.remove", "user", p.UserID, nil)
	})
}
