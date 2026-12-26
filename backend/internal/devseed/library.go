package devseed

import (
	"bytes"
	"context"
	"fmt"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// page is the smallest PDF that shows one line.
func page(text string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	content := "BT /F1 24 Tf 72 720 Td (" + text + ") Tj ET"
	at := []int{}
	for i, object := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, offset := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, start)
	return b.Bytes()
}

// library gives Lakeview documents for each kind of reader. The worker checks the files as it does with all
// others.
func library(ctx context.Context, db *database.DB, files document.Store) error {
	who, err := principals(ctx, db, "joint.secretary@example.com", "lakeview.admin@example.com")
	if err != nil {
		return err
	}
	juhi, arjun := who[0], who[1]
	shelf := document.NewService(db, files)
	for _, d := range []struct {
		document.NewDocument
		versions int
	}{
		{document.NewDocument{Title: "Fire safety plan", Category: "plans", Description: ptr("Ways out, meeting points and who to call. Please keep a copy."), Audience: "everyone"}, 1},
		{document.NewDocument{Title: "Move-in form", Category: "forms", Audience: "everyone"}, 1},
		{document.NewDocument{Title: "By-laws", Category: "rules", Description: ptr("As registered, with the change on pets."), Audience: "everyone"}, 2},
		{document.NewDocument{Title: "Minutes of the annual general meeting", Category: "minutes", Audience: "owners"}, 1},
		{document.NewDocument{Title: "Lift maintenance contract", Category: "contracts", Audience: "committee"}, 1},
		{document.NewDocument{Title: "Insurance policy", Category: "contracts", Description: ptr("Names the bank account of the society."), Audience: "office", Sensitive: true}, 1},
	} {
		id, err := shelf.Create(ctx, juhi, juhi.SocietyID, d.NewDocument, "")
		if err != nil {
			return err
		}
		for n := range d.versions {
			text := d.Title
			if d.versions > 1 {
				text = fmt.Sprintf("%s, version %d", d.Title, n+1)
			}
			file, err := document.Upload{Name: d.Title + ".pdf", ContentType: "application/pdf", Body: page(text)}.Save(ctx, files, juhi, juhi.SocietyID)
			if err != nil {
				return fmt.Errorf("%w (is the file storage running?)", err)
			}
			if err := db.TenantTx(ctx, juhi.TenantID, func(q *dbgen.Queries) error {
				if _, err := q.CreateFile(ctx, file); err != nil {
					return err
				}
				_, err := q.AddDocumentVersion(ctx, dbgen.AddDocumentVersionParams{FileID: file.ID, CreatedBy: juhi.UserID, DocumentID: id})
				return err
			}); err != nil {
				return err
			}
		}
	}
	return db.TenantTx(ctx, arjun.TenantID, func(q *dbgen.Queries) error {
		// Lakeview offers both, so that people can try them. Nobody agreed yet.
		if err := q.SetChannelSettings(ctx, dbgen.SetChannelSettingsParams{TenantID: arjun.TenantID, SocietyID: arjun.SocietyID, Sms: true, Whatsapp: true, UpdatedBy: arjun.UserID}); err != nil {
			return err
		}
		return q.SetTemplate(ctx, dbgen.SetTemplateParams{
			TenantID: arjun.TenantID, SocietyID: arjun.SocietyID, Kind: notification.KindBillOverdue, Title: "Please pay your bill for {unit}: {title}",
			Body: ptr("It was due on {due_date}. If you paid in the last days, thank you, and please ignore this."), UpdatedBy: arjun.UserID,
		})
	})
}
