package services

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

var (
	red  = color.NRGBA{R: 255, A: 255}
	blue = color.NRGBA{B: 255, A: 255}
)

// halves: mitad izquierda roja y derecha azul.
func halves(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.SetNRGBA(x, y, red)
			} else {
				img.SetNRGBA(x, y, blue)
			}
		}
	}
	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withOrientation inserta un APP1 con EXIF Orientation tras el SOI.
func withOrientation(jpg []byte, orientation uint16, order binary.ByteOrder) []byte {
	tiff := make([]byte, 8+2+12+4)
	if order == binary.LittleEndian {
		copy(tiff, "II")
	} else {
		copy(tiff, "MM")
	}
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	order.PutUint16(tiff[8:], 1)       // una entrada
	order.PutUint16(tiff[10:], 0x0112) // Orientation
	order.PutUint16(tiff[12:], 3)      // SHORT
	order.PutUint32(tiff[14:], 1)      // un valor
	order.PutUint16(tiff[18:], orientation)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func decoded(t *testing.T, p processedAvatar) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(p.Data))
	if err != nil {
		t.Fatalf("la salida no se decodifica: %v", err)
	}
	return img
}

func near(c color.Color, want color.NRGBA) bool {
	r, g, b, _ := c.RGBA()
	d := func(a uint32, b uint8) bool {
		x := int(a>>8) - int(b)
		return x > -40 && x < 40
	}
	return d(r, want.R) && d(g, want.G) && d(b, want.B)
}

func TestProcessAvatarJPEGCentrado(t *testing.T) {
	p, err := processAvatar(encodeJPEG(t, halves(1200, 800)), nil)
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, p)
	if p.ContentType != contentTypeJPEG || img.Bounds().Dx() != 512 || img.Bounds().Dy() != 512 {
		t.Fatalf("salida %s %v", p.ContentType, img.Bounds())
	}
	// Cuadrado central de 800: mitad roja y mitad azul.
	if !near(img.At(100, 256), red) || !near(img.At(400, 256), blue) {
		t.Errorf("recorte central inesperado: %v %v", img.At(100, 256), img.At(400, 256))
	}
}

func TestProcessAvatarNoAgranda(t *testing.T) {
	p, err := processAvatar(encodePNG(t, halves(100, 80)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := decoded(t, p).Bounds(); b.Dx() != 80 || b.Dy() != 80 {
		t.Errorf("tamaño %v, esperaba 80×80", b)
	}
}

func TestProcessAvatarTransparencia(t *testing.T) {
	opaque, err := processAvatar(encodePNG(t, halves(64, 64)), nil)
	if err != nil || opaque.ContentType != contentTypeJPEG {
		t.Errorf("PNG opaco: %s, %v (esperaba JPEG)", opaque.ContentType, err)
	}
	img := halves(64, 64)
	img.SetNRGBA(0, 0, color.NRGBA{})
	clear, err := processAvatar(encodePNG(t, img), nil)
	if err != nil || clear.ContentType != contentTypePNG {
		t.Errorf("PNG con transparencia: %s, %v (esperaba PNG)", clear.ContentType, err)
	}
}

// WebP sin pérdida de 1×1 (Go no codifica WebP).
const tinyWebP = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="

func TestProcessAvatarWebP(t *testing.T) {
	data, _ := base64.StdEncoding.DecodeString(tinyWebP)
	p, err := processAvatar(data, nil)
	if err != nil {
		t.Fatalf("WebP: %v", err)
	}
	if b := decoded(t, p).Bounds(); b.Dx() != 1 || b.Dy() != 1 {
		t.Errorf("tamaño %v", b)
	}
}

func TestProcessAvatarFormatoNoAdmitido(t *testing.T) {
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	for name, data := range map[string][]byte{
		"texto":         []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"),
		"GIF":           gif,
		"PNG truncado":  encodePNG(t, halves(10, 10))[:40],
		"JPEG corrupto": append([]byte{0xFF, 0xD8, 0xFF}, bytes.Repeat([]byte{0x00}, 50)...),
		"WebP corrupto": []byte("RIFF\x10\x00\x00\x00WEBPVP8 \x00\x00"),
		"vacío":         {},
	} {
		if _, err := processAvatar(data, nil); !errors.Is(err, errUnsupportedImage) {
			t.Errorf("%s: err = %v, esperaba formato no admitido", name, err)
		}
	}
}

// pngHeader arma un PNG que solo tiene cabecera (IHDR) con las dimensiones
// dadas: basta para DecodeConfig.
func pngHeader(w, h uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 6 // 8 bits, RGBA
	chunk := append([]byte("IHDR"), ihdr...)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, 13)
	out = append(out, chunk...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(chunk))
}

func TestProcessAvatarDemasiadoGrande(t *testing.T) {
	for _, dims := range [][2]uint32{{20000, 100}, {100, 10001}, {8000, 6000}} {
		var verr *domain.ValidationError
		_, err := processAvatar(pngHeader(dims[0], dims[1]), nil)
		if !errors.As(err, &verr) || verr.Msg != "la imagen es demasiado grande" {
			t.Errorf("%v: err = %v", dims, err)
		}
	}
}

// Con Orientation 6 (girar 90° a la derecha), la mitad izquierda de lo
// guardado se ve arriba.
func TestProcessAvatarOrientacionEXIF(t *testing.T) {
	jpg := encodeJPEG(t, halves(200, 100))
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		p, err := processAvatar(withOrientation(jpg, 6, order), nil)
		if err != nil {
			t.Fatal(err)
		}
		img := decoded(t, p)
		if b := img.Bounds(); b.Dx() != 100 {
			t.Fatalf("tamaño %v", b)
		}
		if !near(img.At(50, 10), red) || !near(img.At(50, 90), blue) {
			t.Errorf("%v: arriba %v, abajo %v (esperaba rojo arriba y azul abajo)", order, img.At(50, 10), img.At(50, 90))
		}
	}
}

// El recorte se pide en coordenadas de la imagen orientada.
func TestProcessAvatarRecorteConOrientacion(t *testing.T) {
	jpg := withOrientation(encodeJPEG(t, halves(200, 100)), 6, binary.BigEndian)
	// Vista: 100×200, roja arriba. El cuadrado de abajo es todo azul.
	p, err := processAvatar(jpg, &AvatarCrop{X: 0, Y: 110, Size: 80})
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, p)
	if !near(img.At(5, 5), blue) || !near(img.At(70, 70), blue) || img.Bounds().Dx() != 80 {
		t.Errorf("recorte inferior: %v %v %v", img.Bounds(), img.At(5, 5), img.At(70, 70))
	}
}

func TestClampCrop(t *testing.T) {
	cases := []struct {
		name       string
		crop       *AvatarCrop
		x, y, side int
	}{
		{"sin recorte", nil, 50, 0, 200},
		{"size 0", &AvatarCrop{X: 10, Y: 10, Size: 0}, 50, 0, 200},
		{"dentro", &AvatarCrop{X: 10, Y: 20, Size: 100}, 10, 20, 100},
		{"se sale por la derecha", &AvatarCrop{X: 250, Y: 0, Size: 200}, 250, 0, 50},
		{"negativo", &AvatarCrop{X: -20, Y: -5, Size: 1000}, 0, 0, 200},
		{"fuera del todo", &AvatarCrop{X: 900, Y: 900, Size: 50}, 299, 199, 1},
	}
	for _, c := range cases {
		x, y, side := clampCrop(300, 200, c.crop)
		if x != c.x || y != c.y || side != c.side {
			t.Errorf("%s: (%d, %d, %d), esperaba (%d, %d, %d)", c.name, x, y, side, c.x, c.y, c.side)
		}
	}
}

func TestJPEGOrientation(t *testing.T) {
	jpg := encodeJPEG(t, halves(8, 8))
	if o := jpegOrientation(jpg); o != 1 {
		t.Errorf("sin EXIF: %d", o)
	}
	for o := uint16(1); o <= 8; o++ {
		if got := jpegOrientation(withOrientation(jpg, o, binary.LittleEndian)); got != int(o) {
			t.Errorf("orientación %d: leí %d", o, got)
		}
	}
	if got := jpegOrientation(withOrientation(jpg, 9, binary.BigEndian)); got != 1 {
		t.Errorf("valor inválido: %d", got)
	}
	if got := jpegOrientation(withOrientation(jpg, 6, binary.BigEndian)[:30]); got != 1 {
		t.Errorf("truncado: %d", got)
	}
}

// Cada orientación, aplicada a un cuadrado con una marca en (0,0), la deja
// en la esquina que corresponde.
func TestOrient(t *testing.T) {
	want := map[int]image.Point{1: {0, 0}, 2: {3, 0}, 3: {3, 3}, 4: {0, 3}, 5: {0, 0}, 6: {3, 0}, 7: {3, 3}, 8: {0, 3}}
	for o, p := range want {
		img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
		img.SetNRGBA(0, 0, red)
		out := orient(img, o)
		if out.NRGBAAt(p.X, p.Y) != red {
			t.Errorf("orientación %d: la marca no está en %v", o, p)
		}
	}
}
