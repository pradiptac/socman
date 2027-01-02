package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

const (
	totpPeriod    = 30
	recoveryCodes = 10
)

var sixDigits = regexp.MustCompile(`^[0-9]{6}$`)

// Enrolment is what an authenticator app needs. It is shown once.
type Enrolment struct {
	Secret string `json:"secret"`
	URI    string `json:"otpauth_uri"`
}

// EnrolMFA prepares a new secret. Nothing changes until VerifyMFA proves that the app has it. The
// password is asked again because a borrowed session must not be enough to take over the account.
func (s *Service) EnrolMFA(ctx context.Context, p *authorization.Principal, password string) (Enrolment, error) {
	forget, err := s.confirm(ctx, p, password)
	if err != nil {
		return Enrolment{}, err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "CommunityOS", AccountName: p.Email, Period: totpPeriod})
	if err != nil {
		return Enrolment{}, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		return errors.Join(forget(ctx, q), q.StartMFAFactor(ctx, dbgen.StartMFAFactorParams{
			UserID:            p.UserID,
			PendingCiphertext: s.box.Seal([]byte(key.Secret()), p.UserID[:]),
		}))
	})
	return Enrolment{Secret: key.Secret(), URI: key.URL()}, err
}

// Confirm asks for the password again, for what another package wants to be sure about.
func (s *Service) Confirm(ctx context.Context, p *authorization.Principal, password string) error {
	forget, err := s.confirm(ctx, p, password)
	if err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error { return forget(ctx, q) })
}

// confirm asks for the password again. The function that it returns forgets the attempts after a success.
func (s *Service) confirm(ctx context.Context, p *authorization.Principal, password string) (func(context.Context, *dbgen.Queries) error, error) {
	forget, err := s.throttle(ctx, loginLimits(ctx, p.Email))
	if err != nil {
		return nil, err
	}
	var hash string
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		hash, err = q.GetPasswordHash(ctx, p.UserID)
		return err
	}); err != nil && !database.IsNoRows(err) {
		return nil, err
	}
	ok, err := s.hasher.Verify(ctx, password, hash)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.Invalid(apperr.Detail{Field: "password", Message: "This password is not correct."})
	}
	return forget, nil
}

// Verified is the result of a correct code. RecoveryCodes is set only when a factor was just added.
type Verified struct {
	Tokens        Tokens
	RecoveryCodes []string
}

// VerifyMFA accepts a code from the authenticator app, or a recovery code. It also completes an
// enrolment. The session gets new tokens, because its privileges have grown.
func (s *Service) VerifyMFA(ctx context.Context, p *authorization.Principal, code string) (Verified, error) {
	forget, err := s.throttle(ctx, mfaLimits(p.UserID))
	if err != nil {
		return Verified{}, err
	}
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))

	var out Verified
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		factor, err := q.GetMFAFactor(ctx, p.UserID)
		if database.IsNoRows(err) {
			return apperr.Conflict("MFA_NOT_SET_UP", "Set up two-step verification first.")
		}
		if err != nil {
			return err
		}
		method, err := s.checkCode(ctx, q, p, factor, code)
		if err != nil {
			return err
		}
		if method == "enrolled" {
			if out.RecoveryCodes, err = s.newRecoveryCodes(ctx, q, p); err != nil {
				return err
			}
			if err := q.RevokeOtherSessions(ctx, dbgen.RevokeOtherSessionsParams{Reason: "mfa_changed", UserID: p.UserID, KeepID: &p.SessionID}); err != nil {
				return err
			}
			if err := outbox.Add(ctx, q, outbox.Event{Type: EventSecondStepAdded, AggregateType: "user", AggregateID: p.UserID}); err != nil {
				return err
			}
		}
		if err := errors.Join(forget(ctx, q), q.MarkSessionMFAVerified(ctx, p.SessionID)); err != nil {
			return err
		}
		if out.Tokens, err = s.rotate(ctx, q, p.SessionID); err != nil {
			return err
		}
		return audit.RecordSecurity(ctx, q, &p.UserID, "mfa", audit.Success, map[string]any{"method": method})
	})
	if errors.Is(err, errBadCode) {
		err = errors.Join(err, s.securityEvent(ctx, &p.UserID, "mfa", audit.Failure))
	}
	return out, err
}

func (s *Service) checkCode(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, f dbgen.IdentityMfaFactor, code string) (string, error) {
	// A half signed-in session must prove the existing factor. It cannot swap in a new one.
	if f.PendingCiphertext != nil && !p.MFAPending() {
		step, ok, err := s.matchTOTP(p, f.PendingCiphertext, code)
		if err != nil {
			return "", err
		}
		if ok {
			return "enrolled", q.ConfirmMFAFactor(ctx, dbgen.ConfirmMFAFactorParams{Step: step, UserID: p.UserID})
		}
	}
	if f.SecretCiphertext == nil {
		return "", errBadCode
	}
	if !sixDigits.MatchString(code) {
		n, err := q.UseRecoveryCode(ctx, dbgen.UseRecoveryCodeParams{UserID: p.UserID, CodeHash: secure.HashToken(code)})
		if err == nil && n == 0 {
			err = errBadCode
		}
		return "recovery_code", err
	}
	step, ok, err := s.matchTOTP(p, f.SecretCiphertext, code)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errBadCode
	}
	n, err := q.AcceptMFAStep(ctx, dbgen.AcceptMFAStepParams{Step: step, UserID: p.UserID})
	if err == nil && n == 0 {
		err = errBadCode // Someone already used this code.
	}
	return "totp", err
}

// matchTOTP allows one period of clock drift each way and reports which time step matched.
func (s *Service) matchTOTP(p *authorization.Principal, sealed []byte, code string) (int64, bool, error) {
	secret, err := s.box.Open(sealed, p.UserID[:])
	if err != nil {
		return 0, false, err
	}
	now := time.Now().Unix() / totpPeriod
	for _, step := range []int64{now, now - 1, now + 1} {
		ok, err := hotp.ValidateCustom(code, uint64(step), string(secret), //nolint:gosec // Time steps are positive.
			hotp.ValidateOpts{Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if errors.Is(err, otp.ErrValidateInputInvalidLength) {
			return 0, false, nil
		}
		if err != nil || ok {
			return step, ok, err
		}
	}
	return 0, false, nil
}

func (s *Service) newRecoveryCodes(ctx context.Context, q *dbgen.Queries, p *authorization.Principal) ([]string, error) {
	if err := q.DeleteRecoveryCodes(ctx, p.UserID); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodes)
	for i := range codes {
		c := rand.Text()[:16] // 80 random bits.
		codes[i] = c[:4] + "-" + c[4:8] + "-" + c[8:12] + "-" + c[12:]
		if err := q.AddRecoveryCode(ctx, dbgen.AddRecoveryCodeParams{UserID: p.UserID, CodeHash: secure.HashToken(c)}); err != nil {
			return nil, err
		}
	}
	return codes, nil
}
