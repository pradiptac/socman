package adapter

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestStandardReadsWhatAKindCanSend(t *testing.T) {
	for _, c := range []struct {
		kind, message string
		want          Reading
	}{
		{CodeReader, `{"token":"abc"}`, Reading{Kind: Code, Value: "abc"}},
		{CardReader, `{"card_number":"04A3"}`, Reading{Kind: Card, Value: "04A3"}},
		{PlateCamera, `{"plate":"KA 01 AB 1234"}`, Reading{Kind: Plate, Value: "KA 01 AB 1234"}},
		{Attendance, `{"staff_number":7,"direction":"in"}`, Reading{Kind: ClockIn, StaffNumber: 7, Direction: "in"}},
		{Sensor, `{"note":"Water","alarm":true}`, Reading{Kind: Measured, Note: "Water", Alarm: true}},
	} {
		got, err := standard{}.Read(c.kind, json.RawMessage(c.message))
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v", c.kind, got, err)
		}
		if !(standard{}).Capabilities(c.kind).CanRead(got.Kind) {
			t.Errorf("%s reads %s, which is not among its capabilities", c.kind, got.Kind)
		}
	}
	for kind, message := range map[string]string{
		CodeReader: `{"card_number":"04A3"}`, // the field of another kind
		CardReader: `{"card_number":""}`,
		Attendance: `{"staff_number":7,"direction":"sideways"}`,
		Sensor:     `{}`,
		Barrier:    `{"token":"abc"}`,
		Camera:     `{"note":"abc"}`,
		"unknown":  `not json`,
	} {
		if _, err := (standard{}).Read(kind, json.RawMessage(message)); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s read %s: %v", kind, message, err)
		}
	}
}

func TestStandardWritesAnOrder(t *testing.T) {
	id, until := uuid.New(), time.Date(2026, 1, 5, 8, 30, 0, 0, time.UTC)
	message, err := standard{}.Write(Open{ID: id, ExpiresAt: until})
	if want := `{"id":"` + id.String() + `","do":"open","expires_at":"2026-01-05T08:30:00Z"}`; err != nil || string(message) != want {
		t.Errorf("got %s, %v", message, err)
	}
}
