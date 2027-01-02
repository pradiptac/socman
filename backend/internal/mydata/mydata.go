// Package mydata writes one file with what the application holds about a person, for that person. What belongs to them is spread over the
// societies of several customers, so this reads across them, always for the one login that asks. See ADR-0083.
package mydata

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
)

const (
	// kept is how long the file stays with us. The link to it works for a minute only.
	kept = time.Hour
	// perDay is how many copies one person can have within 24 hours.
	perDay   = 5
	fileName = "my-data.html"
	fileType = "text/html; charset=utf-8"
)

type Service struct {
	db     *database.DB
	files  document.Store
	people *identity.Service
}

func NewService(db *database.DB, files document.Store, people *identity.Service) *Service {
	return &Service{db, files, people}
}

func (s *Service) Routes() []httpx.Route {
	return []httpx.Route{{Method: "POST", Path: "/me/data", Access: httpx.SignedIn, Handler: s.post}}
}

func (s *Service) post(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}
	out, err := s.Copy(r.Context(), authorization.FromContext(r.Context()), in.Password)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

// Copy makes the file and returns a link to it.
func (s *Service) Copy(ctx context.Context, p *authorization.Principal, password string) (out document.Download, err error) {
	if err := s.people.Confirm(ctx, p, password); err != nil {
		return out, err
	}
	id := uuid.New()
	key := "copies/" + p.UserID.String() + "/" + id.String() + ".html"
	var page []byte
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if err := q.LockCopies(ctx, p.UserID); err != nil {
			return err
		}
		n, err := q.CountCopiesToday(ctx, p.UserID)
		if err != nil {
			return err
		}
		if n >= perDay {
			return apperr.Conflict("TOO_MANY", "You have downloaded your data several times today. Try again tomorrow.")
		}
		if page, err = write(ctx, q, p.UserID); err != nil {
			return err
		}
		// Noted before the file is stored, so that none is ever forgotten.
		if err := q.AddDataCopy(ctx, dbgen.AddDataCopyParams{ID: id, UserID: p.UserID, StorageKey: key, ExpiresAt: time.Now().Add(kept)}); err != nil {
			return err
		}
		return audit.RecordSecurity(ctx, q, &p.UserID, "data_copy", audit.Success, nil)
	}); err != nil {
		return out, err
	}
	if err := s.files.Put(ctx, key, fileType, page); err != nil {
		return out, err
	}
	out = document.Download{FileName: fileName, ExpiresAt: time.Now().Add(document.LinkLifetime).UTC().Truncate(time.Second)}
	out.URL, err = s.files.Link(ctx, key, fileName, fileType)
	return out, err
}

// RemoveExpired deletes the files whose time is up. That they existed stays.
func RemoveExpired(ctx context.Context, q *dbgen.Queries, files document.Store) error {
	rows, err := q.LockExpiredDataCopies(ctx)
	if err != nil {
		return err
	}
	var failed error
	for _, r := range rows {
		if err := files.Remove(ctx, r.StorageKey); err != nil {
			failed = errors.Join(failed, err) // The others need not wait for this one.
		} else if err := q.DataCopyRemoved(ctx, r.ID); err != nil {
			return err
		}
	}
	return failed
}

// kind is a table of the file. The query names it by its code and gives as many cells as there are heads. Below a head with a star
// stand words of ours, which are translated. Everything else stays as somebody wrote it.
type kind struct {
	code, title string
	heads       []string
}

var kinds = []kind{
	{"roles", "Your roles", []string{"*Role", "From", "Until", "*Status"}},
	{"details", "Your details in the list of residents", []string{"Name", "Email", "Phone", "Entered"}},
	{"homes", "Homes", []string{"Home", "*As", "From", "Until"}},
	{"consents", "What you agreed to", []string{"*For", "Agreed", "Withdrawn"}},
	{"checks", "Identity papers that were checked", []string{"*Kind", "Checked"}},
	{"contacts", "People to call in an emergency", []string{"Relationship", "Entered"}},
	{"vehicles", "Vehicles", []string{"*Kind", "Number", "Description", "Entered", "Removed"}},
	{"pets", "Pets that you entered", []string{"Name", "*Kind", "Entered", "Removed"}},
	{"cards", "Access cards", []string{"Last characters", "Given", "Blocked"}},
	{"passes", "Visitor passes that you made", []string{"Made", "*For", "People", "First day", "Last day"}},
	{"answers", "Visits that you answered", []string{"When", "*For", "*Status"}},
	{"requests", "Maintenance requests that you wrote", []string{"Number", "Title", "Description", "Written", "*Status"}},
	{"comments", "What you wrote about maintenance requests", []string{"Number", "When", "Text"}},
	{"moves", "Requests about your household", []string{"Home", "*For", "Planned for", "Note", "Written", "*Status"}},
	{"alarms", "Alarms that you raised", []string{"When", "*Kind", "Place", "Closed"}},
	{"bookings", "Bookings of shared places", []string{"Place", "From", "Until", "*Status", "Price"}},
	{"bills", "Bills for homes that you own", []string{"Bill", "Home", "Date", "Due", "Amount", "Open", "*Status"}},
	{"payments", "Payments for homes that you own", []string{"Number", "Home", "Date", "*How", "Reference", "Amount", "*Status"}},
	{"reported", "Payments that you reported", []string{"Date", "*How", "Reference", "Amount", "*Status"}},
	{"adverts", "Adverts and shops of yours", []string{"Title", "Text", "Written", "*Status"}},
	{"messages", "Messages that you wrote about adverts", []string{"When", "Text"}},
	{"orders", "Orders from shops of neighbours", []string{"Number", "When", "Amount", "Note", "*Status"}},
	{"polls", "Polls in which you took part", []string{"Poll", "Closed"}},
	{"notices", "Notices that you read", []string{"Notice", "Read", "Confirmed"}},
	{"clubs", "Club memberships", []string{"Club", "Number", "Membership", "*Status", "Since"}},
	{"club_bookings", "Bookings at clubs", []string{"Club", "From", "Until", "People", "*Status", "Price"}},
	{"club_bills", "Bills of clubs", []string{"Club", "Number", "For", "Date", "Amount", "Open"}},
	{"vendors", "You as the contact of a company", []string{"Company", "Name", "Email", "Phone", "Entered", "Removed"}},
	{"work", "Your work here", []string{"Number", "Name", "Job", "Email", "Phone", "From", "Until"}},
	{"attendance", "Attendance", []string{"When", "*Kind", "*How", "*Remark"}},
	{"leave", "Leave", []string{"Kind", "First day", "Last day", "Days", "Note", "*Status"}},
	{"pay", "Pay", []string{"Month", "Days present", "Days expected", "Amount"}},
	{"shifts", "Shifts", []string{"Place", "From", "Until"}},
	{"letters", "Letters that you asked for", []string{"Number", "Letter", "Home", "For", "Asked for", "Issued", "*Status"}},
	{"handovers", "Offices that you handed over or took over", []string{"Office", "*You", "Begun", "*Status"}},
	{"works", "Renovation work that you asked for", []string{"Home", "Work", "Details", "Company", "Workers", "Asked for", "*Status"}},
	{"tasks", "Tasks that were given to you", []string{"Task", "Until", "Given", "*Status"}},
	{"problems", "Problems that you reported", []string{"When", "Screen", "Text", "*Status"}},
	{"told", "Messages that the application sent you", []string{"Month", "How many"}},
}

var loginKinds = []kind{
	{"sessions", "Where you signed in", []string{"Signed in", "Last used", "Network address", "Browser"}},
	{"security", "Security events of your login", []string{"When", "*What", "*Result", "Network address", "Browser"}},
}

// words say in full what the database keeps as a short name. Others only get a capital letter.
var words = map[string]string{ //nolint:gosec // Names of events, no passwords.
	"directory": "Being in the list of neighbours", "directory_phone": "Showing the phone number to neighbours", "directory_email": "Showing the email address to neighbours",
	"gate_calls": "Calls from the gate", "join": "Join the household", "leave": "Leave the household", "turned_away": "Turned away", "left": "Has gone",
	"lift": "Stuck in the lift", "in": "Came to work", "out": "Went home", "self": "By yourself", "supervisor": "By a supervisor", "device": "By a machine",
	"transfer": "Bank transfer", "upi": "UPI", "login": "Signing in", "logout": "Signing out", "mfa": "Second step of signing in", "data_copy": "Copy of the own data",
	"context_switched": "Change of the workspace", "refresh_token_reused": "An old sign-in was used again", "session_revoked": "A device was signed out", "password_set": "New password",
	"two_step_removed": "Two-step verification removed", "account_deleted": "Login deleted", "success": "Worked", "failure": "Did not work", "denied": "Refused",
}

// code is how we write a short name. What a society wrote, such as the name of a role of its own, does not look like this.
var code = regexp.MustCompile(`^[a-z][a-z_]*( [a-z]+)*$`)

// ours gives a word of ours as people read it.
func ours(cell string) string {
	if full, ok := words[cell]; ok {
		return full
	}
	if !code.MatchString(cell) {
		return cell
	}
	return strings.ToUpper(cell[:1]) + strings.ReplaceAll(cell[1:], "_", " ")
}

// leftOut tells what the file does not say, so that nobody takes silence for an answer.
var leftOut = []string{
	"Names of other people and what they wrote. Where something of yours is about them too, only your part is here.",
	"How you voted in a secret poll. It is not stored with your name.",
	"Small records of daily work at the gate and in your home, such as things that were taken out, incidents and the pay of household help. The application shows them.",
	"Passwords and codes. They are stored so that nobody can read them, and not even we can show them.",
	"Letters that the office wrote without being asked by you. Ask the office for them.",
	"Files such as documents and photos. You find them in the application where you added them.",
	"Records of who changed what. They are kept for safety. Ask the office of your society about them.",
	"What is kept outside this application, such as papers in the office.",
}

type table struct {
	Title string
	Heads []string
	Rows  [][]string
}

type part struct {
	Name   string
	Tables []table
}

type page struct {
	Language, Title, Made, Intro, Mine, Login, Missing string
	Account                                            [][2]string
	Logins                                             []table
	Parts                                              []part
	LeftOut                                            []string
	Empty                                              string
}

//go:embed page.html
var source string

var layout = template.Must(template.New("page").Parse(source))

// stamp is how the database writes a moment as text.
var stamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(\.\d+)?[+-]\d{2}$`)

// local shows a moment at the clock of the society.
func local(cell string, loc *time.Location) string {
	if !stamp.MatchString(cell) {
		return cell
	}
	t, err := time.Parse("2006-01-02 15:04:05.999999-07", cell)
	if err != nil {
		return cell
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

func write(ctx context.Context, q *dbgen.Queries, userID uuid.UUID) ([]byte, error) {
	in := reqctx.From(ctx).Language
	say := func(text string) string { return language.Say(in, text) }
	u, err := q.AccountForCopy(ctx, userID)
	if err != nil {
		return nil, err
	}
	yes := map[bool]string{true: say("Yes"), false: say("No")}
	out := page{
		Language: in, Title: say("What is stored about you"), Made: time.Now().UTC().Format("2006-01-02 15:04") + " UTC",
		Intro: say("This file holds what the application has stored about you, at every society where you are known."),
		Mine:  say("Your login"), Login: say("Times in this part are in UTC."), Missing: say("What is not in this file"), Empty: say("Nothing about you was found at a society."),
		Account: [][2]string{
			{say("Name"), u.DisplayName},
			{say("Email"), text(u.PrimaryEmail)},
			{say("Phone"), text(u.PrimaryPhone)},
			{say("Language"), text(u.Language)},
			{say("Since"), u.CreatedAt.UTC().Format(time.DateOnly)},
			{say("Email address confirmed"), yes[u.EmailVerifiedAt != nil]},
			{say("Two-step verification"), yes[u.SecondStep]},
		},
	}
	if out.Language == "" {
		out.Language = "en"
	}
	for _, t := range leftOut {
		out.LeftOut = append(out.LeftOut, say(t))
	}
	tables := func(kinds []kind, rows map[string][][]string) (all []table) {
		for _, k := range kinds {
			if len(rows[k.code]) == 0 {
				continue
			}
			t := table{Title: say(k.title), Rows: rows[k.code]}
			for i, h := range k.heads {
				h, own := strings.CutPrefix(h, "*")
				t.Heads = append(t.Heads, say(h))
				for _, cells := range t.Rows {
					if own {
						cells[i] = say(ours(cells[i]))
					}
				}
			}
			all = append(all, t)
		}
		return all
	}

	signIns, err := q.SignInsForCopy(ctx, userID)
	if err != nil {
		return nil, err
	}
	found := map[string][][]string{}
	for _, r := range signIns {
		found[r.Section] = append(found[r.Section], r.Cells)
	}
	out.Logins = tables(loginKinds, found)

	rows, err := q.RecordsForCopy(ctx, userID)
	if err != nil {
		return nil, err
	}
	for start := 0; start < len(rows); {
		place := rows[start].Place
		loc, err := time.LoadLocation(rows[start].Timezone)
		if err != nil {
			loc = time.UTC
		}
		found, end := map[string][][]string{}, start
		for ; end < len(rows) && rows[end].SocietyID == rows[start].SocietyID; end++ {
			cells := rows[end].Cells
			for i := range cells {
				cells[i] = local(cells[i], loc)
			}
			found[rows[end].Section] = append(found[rows[end].Section], cells)
		}
		if place == "" {
			place = say("Those who run the application")
		}
		out.Parts = append(out.Parts, part{place, tables(kinds, found)})
		start = end
	}
	var b bytes.Buffer
	err = layout.Execute(&b, out)
	return b.Bytes(), err
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
