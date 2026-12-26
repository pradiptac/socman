// Package mail defines how the platform sends email and provides an SMTP adapter.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"strings"
	"time"
)

type Message struct {
	To, Subject, Text string
}

// ErrRefused means that this recipient cannot be reached, so that trying again is pointless.
var ErrRefused = errors.New("the recipient was refused")

// Sender is the port. Providers other than SMTP implement it too.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

type SMTP struct {
	Addr, User, Password string
	From                 string
	// RequireTLS refuses to send when the server does not offer STARTTLS.
	RequireTLS bool
}

const timeout = 15 * time.Second

func (s SMTP) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("sender address: %w", err)
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	host, _, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return fmt.Errorf("SMTP address: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = c.Close() }()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if s.RequireTLS {
		return errors.New("SMTP server does not offer STARTTLS")
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return without(err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		var answer *textproto.Error
		if errors.As(err, &answer) && answer.Code/100 == 5 {
			return fmt.Errorf("%w: %w", ErrRefused, without(err))
		}
		return without(err)
	}
	w, err := c.Data()
	if err != nil {
		return without(err)
	}
	if _, err := w.Write(render(from, to, m, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return without(err)
	}
	return c.Quit()
}

var enhanced = regexp.MustCompile(`^[245]\.\d{1,3}\.\d{1,3}$`)

// without takes the words out of what a mail server answered. They often repeat the address, which belongs in no log.
func without(err error) error {
	var answer *textproto.Error
	if !errors.As(err, &answer) {
		return err
	}
	code, _, _ := strings.Cut(answer.Msg, " ")
	if !enhanced.MatchString(code) {
		return fmt.Errorf("the mail server answered %d", answer.Code)
	}
	return fmt.Errorf("the mail server answered %d %s", answer.Code, code)
}

func render(from, to *mail.Address, m Message, now time.Time) []byte {
	_, domain, _ := strings.Cut(from.Address, "@")
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\n", from, to)
	// Q-encoding also removes line breaks, so a subject cannot add headers.
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(m.Subject), " ")))
	fmt.Fprintf(&b, "Date: %s\r\nMessage-ID: <%s@%s>\r\n", now.Format(time.RFC1123Z), rand.Text(), domain)
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	q := quotedprintable.NewWriter(&b)
	_, _ = q.Write([]byte(m.Text))
	_ = q.Close()
	return b.Bytes()
}
