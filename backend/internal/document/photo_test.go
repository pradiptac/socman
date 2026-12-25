package document

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// halves is a picture whose top half is red and bottom half blue.
func halves(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: 255, A: 255}
			if y >= h/2 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

// withEXIF puts an EXIF block with an orientation and a place name into a JPEG file.
func withEXIF(t *testing.T, img image.Image, orientation byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	tiff := append([]byte("II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"), orientation, 0, 0, 0, 0, 0, 0, 0)
	block := append(append([]byte("Exif\x00\x00"), tiff...), "GPS 12.9716 N 77.5946 E"...)
	file := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, byte(len(block) + 2)}, block...)
	file = append(file, b.Bytes()[2:]...)
	return append(file, "hidden after the end"...)
}

func TestPhotoKeepsOnlyThePicture(t *testing.T) {
	t.Parallel()
	in := Upload{Name: "IMG_1.jpg", ContentType: "image/jpeg", Body: withEXIF(t, halves(60, 40), 6)}
	out, err := in.Photo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"Exif", "GPS", "77.5946", "hidden"} {
		if !bytes.Contains(in.Body, []byte(secret)) {
			t.Fatalf("the test file has no %q", secret)
		}
		if bytes.Contains(out.Body, []byte(secret)) {
			t.Errorf("the stored photo still holds %q", secret)
		}
	}
	img, err := jpeg.Decode(bytes.NewReader(out.Body))
	if err != nil {
		t.Fatal(err)
	}
	// Orientation 6 means that the camera was held a quarter turn: the top of the file is the right side.
	if b := img.Bounds(); b.Dx() != 40 || b.Dy() != 60 {
		t.Fatalf("got %v", b)
	}
	if r, _, _, _ := img.At(35, 30).RGBA(); r < 0xC000 {
		t.Error("the photo is not upright")
	}
	if _, _, b, _ := img.At(5, 30).RGBA(); b < 0xC000 {
		t.Error("the photo is not upright")
	}
}

func TestPhotoTurns(t *testing.T) {
	t.Parallel()
	// A red dot in the top left corner of a 3 by 2 picture, and where it belongs.
	for orientation, want := range map[int]image.Point{
		1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2},
	} {
		src := image.NewRGBA(image.Rect(0, 0, 3, 2))
		src.Set(0, 0, color.RGBA{R: 255, A: 255})
		if r, _, _, _ := upright(src, orientation).At(want.X, want.Y).RGBA(); r == 0 {
			t.Errorf("orientation %d: the dot is not at %v", orientation, want)
		}
	}
}

func TestPhotoSizes(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	if err := png.Encode(&b, halves(3000, 100)); err != nil {
		t.Fatal(err)
	}
	out, err := Upload{ContentType: "image/png", Body: b.Bytes()}.Photo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if head, err := jpeg.DecodeConfig(bytes.NewReader(out.Body)); err != nil || head.Width != photoSide || head.Height != 66 {
		t.Errorf("got %+v, %v", head, err)
	}

	// A tiny file that claims to be enormous.
	bomb := b.Bytes()
	copy(bomb[16:], []byte{0, 0, 0xFF, 0xFF, 0, 0, 0xFF, 0xFF})
	for name, u := range map[string]Upload{
		"bomb": {ContentType: "image/png", Body: bomb}, "document": {ContentType: "application/pdf", Body: []byte("%PDF-1.7")},
		"broken": {ContentType: "image/jpeg", Body: []byte{0xFF, 0xD8, 0xFF}},
	} {
		if _, err := u.Photo(t.Context()); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestOrientationOfDamagedFiles(t *testing.T) {
	t.Parallel()
	whole := withEXIF(t, halves(8, 8), 3)
	if orientation(whole) != 3 {
		t.Fatal("the orientation was not found")
	}
	for n := range whole {
		orientation(whole[:n])
	}
	for _, tiff := range []string{"", "MM\x00*\xFF\xFF\xFF\xFF", "II*\x00\x08\x00\x00\x00\xFF\xFF"} {
		orientationIn([]byte(tiff))
	}
}
