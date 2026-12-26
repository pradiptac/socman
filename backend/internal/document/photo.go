package document

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // Screenshots arrive as PNG.
	"net/http"

	"golang.org/x/image/draw"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

const (
	// Longest side of a stored photo, enough to read a label on a machine.
	photoSide = 2000
	// A picture of this many bytes once unpacked is no photo from a phone.
	maxUnpacked = 160 << 20
)

// Unpacking takes a lot of memory for a moment, so only a few photos are unpacked at a time.
var unpacking = make(chan struct{}, 3)

func errPhoto(message string) error {
	return apperr.Invalid(apperr.Detail{Field: "file", Message: message})
}

// Photo draws the picture again, upright and at a sensible size. Only what can be seen survives: the
// place, time and phone that cameras write into a file do not, and neither does anything hidden in it.
func (u Upload) Photo(ctx context.Context) (Upload, error) {
	if u.ContentType != "image/jpeg" && u.ContentType != "image/png" {
		return Upload{}, errPhoto("Choose a photo, as a JPEG or PNG file.")
	}
	unreadable := errPhoto("This photo cannot be read. Try another one.")
	head, kind, err := image.DecodeConfig(bytes.NewReader(u.Body))
	if err != nil || head.Width <= 0 || head.Height <= 0 {
		return Upload{}, unreadable
	}
	perPixel := int64(3)
	if kind == "png" {
		perPixel = 8
	}
	if int64(head.Width)*int64(head.Height)*perPixel > maxUnpacked {
		return Upload{}, errPhoto("This photo is too large. Choose a smaller one.")
	}
	select {
	case unpacking <- struct{}{}:
		defer func() { <-unpacking }()
	case <-ctx.Done():
		return Upload{}, apperr.New(http.StatusServiceUnavailable, "BUSY", "Too many photos are arriving right now. Try again.")
	}
	src, _, err := image.Decode(bytes.NewReader(u.Body))
	if err != nil {
		return Upload{}, unreadable
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, upright(shrink(src), orientation(u.Body)), &jpeg.Options{Quality: 82}); err != nil {
		return Upload{}, err
	}
	return Upload{Name: "photo.jpg", ContentType: "image/jpeg", Body: out.Bytes(), redrawn: true}, nil
}

func shrink(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if longest := max(w, h); longest > photoSide {
		w, h = max(1, w*photoSide/longest), max(1, h*photoSide/longest)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

// upright turns and mirrors a picture as its EXIF orientation says, which phones use instead of turning
// the picture themselves.
func upright(src *image.RGBA, orientation int) image.Image {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if orientation >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	dst := image.NewRGBA(size)
	for y := range size.Dy() {
		for x := range size.Dx() {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(dst.Pix[dst.PixOffset(x, y):][:4], src.Pix[src.PixOffset(sx, sy):][:4])
		}
	}
	return dst
}

// orientation reads the one thing that is needed from the EXIF block of a JPEG file, or returns 0.
func orientation(file []byte) int {
	for at := 2; at+4 <= len(file) && file[at] == 0xFF; {
		marker, size := file[at+1], int(binary.BigEndian.Uint16(file[at+2:]))
		if marker == 0xDA || size < 2 || at+2+size > len(file) {
			return 0
		}
		block := file[at+4 : at+2+size]
		if tiff, ok := bytes.CutPrefix(block, []byte("Exif\x00\x00")); marker == 0xE1 && ok {
			return orientationIn(tiff)
		}
		at += 2 + size
	}
	return 0
}

func orientationIn(tiff []byte) int {
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.LittleEndian
	if tiff[0] == 'M' {
		order = binary.BigEndian
	}
	start := int64(order.Uint32(tiff[4:]))
	if start+2 > int64(len(tiff)) {
		return 0
	}
	entries := tiff[start+2:]
	for range order.Uint16(tiff[start:]) {
		if len(entries) < 12 {
			return 0
		}
		if order.Uint16(entries) == 0x0112 {
			return int(order.Uint16(entries[8:]))
		}
		entries = entries[12:]
	}
	return 0
}
