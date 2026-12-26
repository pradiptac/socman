package document

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

// MaxSize is the largest file that is accepted.
const MaxSize = 10 << 20

const maxName = 200

var errNoFile = apperr.NotFound("file")

// What a file contains decides its type, not its name or what the sender claims.
var extensions = map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png"}

// Upload is a file that was received and checked but not stored yet.
type Upload struct {
	Name, ContentType string
	Body              []byte
	// redrawn means that nothing is left of the bytes that were sent. See Photo.
	redrawn bool
}

// Files at the same time, for everyone and for one person.
const (
	manyUploads = 24
	ownUploads  = 4
)

type uploads struct {
	sync.Mutex
	all int
	of  map[uuid.UUID]int
}

var under = uploads{of: map[uuid.UUID]int{}}

// enter makes room for one upload until the request ends.
func (u *uploads) enter(ctx context.Context) error {
	var id uuid.UUID
	if p := authorization.FromContext(ctx); p != nil {
		id = p.UserID
	}
	u.Lock()
	defer u.Unlock()
	if u.of[id] >= ownUploads || u.all >= manyUploads {
		return apperr.New(http.StatusTooManyRequests, "TOO_MANY_UPLOADS", "Too many files are being sent at the moment. Try again shortly.")
	}
	u.all++
	u.of[id]++
	context.AfterFunc(ctx, func() {
		u.Lock()
		defer u.Unlock()
		u.all--
		if u.of[id]--; u.of[id] == 0 {
			delete(u.of, id)
		}
	})
	return nil
}

// ReceiveBytes reads the single part named "file" of a multipart form, whatever it holds.
// It stays in memory until the request ends, so only a few can arrive at the same time.
func ReceiveBytes(w http.ResponseWriter, r *http.Request, limit int64, tooBigMessage string) (name string, body []byte, err error) {
	if err := under.enter(r.Context()); err != nil {
		return "", nil, err
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+64<<10)
	form, err := r.MultipartReader()
	if err != nil {
		return "", nil, apperr.BadRequest("Send the file as a form.")
	}
	part, err := form.NextPart()
	if err != nil || part.FormName() != "file" {
		return "", nil, apperr.BadRequest("The form needs a single part named file.")
	}
	body, err = io.ReadAll(io.LimitReader(part, limit+1))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) || int64(len(body)) > limit {
		return "", nil, apperr.New(http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", tooBigMessage)
	}
	if err != nil {
		return "", nil, apperr.BadRequest("The file did not arrive completely. Try again.")
	}
	return part.FileName(), body, nil
}

// Receive is ReceiveBytes for documents and pictures.
func Receive(w http.ResponseWriter, r *http.Request) (Upload, error) {
	name, body, err := ReceiveBytes(w, r, MaxSize, "Choose a file of at most 10 MB.")
	if err != nil {
		return Upload{}, err
	}
	contentType := http.DetectContentType(body)
	extension, ok := extensions[contentType]
	if !ok {
		return Upload{}, apperr.Invalid(apperr.Detail{Field: "file", Message: "Choose a PDF, JPEG or PNG file."})
	}
	return Upload{Name: cleanName(name, extension), ContentType: contentType, Body: body}, nil
}

// cleanName keeps a readable name with the extension that fits the content.
func cleanName(name, extension string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_()", r) {
			return r
		}
		return -1
	}, name))
	if name == "" {
		name = "file"
	}
	if runes := []rune(name); len(runes) > maxName-len(extension) {
		name = string(runes[:maxName-len(extension)])
	}
	return name + extension
}

// Save stores the bytes and returns the row that the caller inserts together with its own change. If
// that insert fails, the bytes stay behind without a row, where nobody can reach them.
func (u Upload) Save(ctx context.Context, store Store, p *authorization.Principal, societyID uuid.UUID) (dbgen.CreateFileParams, error) {
	id := uuid.New()
	sum := sha256.Sum256(u.Body)
	key := p.TenantID.String() + "/" + societyID.String() + "/" + id.String()
	scan := scanWaiting
	if u.redrawn {
		scan = scanNotNeeded
	}
	return dbgen.CreateFileParams{
		Scan: scan, ID: id, TenantID: p.TenantID, SocietyID: societyID, StorageKey: key, FileName: u.Name,
		ContentType: u.ContentType, SizeBytes: int64(len(u.Body)), Sha256: sum[:], UploadedBy: p.UserID,
	}, store.Put(ctx, key, u.ContentType, u.Body)
}

// Download is a link that works for a short time.
type Download struct {
	URL       string    `json:"url"`
	FileName  string    `json:"file_name"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Open makes a link to a stored file. The caller has checked the permission and records the access. A file
// that was not checked for viruses, or that has one, stays closed for everyone.
func Open(ctx context.Context, store Store, f dbgen.DocumentsFile) (Download, error) {
	switch f.Scan {
	case scanWaiting:
		return Download{}, apperr.Conflict("FILE_WAITING", "This file is still being checked for viruses. Try again in a minute.")
	case scanInfected:
		return Download{}, apperr.Conflict("FILE_INFECTED", "This file holds a virus, so nobody can open it.")
	}
	expires := time.Now().Add(LinkLifetime).UTC().Truncate(time.Second)
	link, err := store.Link(ctx, f.StorageKey, f.FileName, f.ContentType)
	return Download{URL: link, FileName: f.FileName, ExpiresAt: expires}, err
}
