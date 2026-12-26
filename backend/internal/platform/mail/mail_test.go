package mail

import (
	"errors"
	"io"
	"net/textproto"
	"testing"
)

func TestAnswersOfServersNameNobody(t *testing.T) {
	for _, c := range []struct {
		given error
		want  string
	}{
		{&textproto.Error{Code: 550, Msg: "5.1.1 <rita@example.com>: unknown"}, "the mail server answered 550 5.1.1"},
		{&textproto.Error{Code: 451, Msg: "rita@example.com is busy"}, "the mail server answered 451"},
		{io.EOF, "EOF"},
	} {
		if got := without(c.given); got.Error() != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	if !errors.Is(without(io.EOF), io.EOF) {
		t.Error("the cause is lost")
	}
}
