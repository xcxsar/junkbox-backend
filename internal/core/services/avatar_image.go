package services

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

// Límites de las fotos de perfil subidas (USER-06).
const (
	// MaxAvatarBytes es el tamaño máximo del archivo subido.
	MaxAvatarBytes = 5 << 20
	// avatarSide es el lado de la foto guardada. Una imagen más chica no se
	// agranda: se guarda en el lado de su recorte.
	avatarSide = 512
	// maxAvatarPixels y maxAvatarDimension se comprueban con las dimensiones
	// de la cabecera, antes de decodificar: una imagen de pocos bytes puede
	// declarar millones de píxeles (bomba de descompresión).
	maxAvatarPixels    = 40_000_000
	maxAvatarDimension = 10_000
	avatarJPEGQuality  = 85
)

const (
	contentTypeJPEG = "image/jpeg"
	contentTypePNG  = "image/png"
)

var (
	errUnsupportedImage = domain.NewValidationError("formato de imagen no admitido; usa JPEG, PNG o WebP")
	errImageTooLarge    = domain.NewValidationError("la imagen es demasiado grande")
)

// AvatarCrop es el recorte cuadrado que pide el cliente, en píxeles de la
// imagen ya orientada (como la muestra el navegador). Se ajusta en silencio
// a los límites de la imagen; con Size <= 0 se usa el cuadrado central.
type AvatarCrop struct {
	X, Y, Size int
}

// processedAvatar es la foto lista para guardar.
type processedAvatar struct {
	ContentType string
	Data        []byte
}

type imageFormat int

const (
	formatUnknown imageFormat = iota
	formatJPEG
	formatPNG
	formatWebP
)

// sniffImage identifica el formato por los primeros bytes, sin fiarse de la
// extensión ni del Content-Type que manda el cliente.
func sniffImage(data []byte) imageFormat {
	switch {
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return formatJPEG
	case len(data) >= 8 && bytes.Equal(data[:8], []byte("\x89PNG\r\n\x1a\n")):
		return formatPNG
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return formatWebP
	}
	return formatUnknown
}

func decodeConfig(f imageFormat, data []byte) (image.Config, error) {
	r := bytes.NewReader(data)
	switch f {
	case formatJPEG:
		return jpeg.DecodeConfig(r)
	case formatPNG:
		return png.DecodeConfig(r)
	default:
		return webp.DecodeConfig(r)
	}
}

func decodeImage(f imageFormat, data []byte) (image.Image, error) {
	r := bytes.NewReader(data)
	switch f {
	case formatJPEG:
		return jpeg.Decode(r)
	case formatPNG:
		// Un PNG animado (APNG) se decodifica como su primer fotograma.
		return png.Decode(r)
	default:
		// x/image/webp no admite WebP animado: devuelve error (→ 400).
		return webp.Decode(r)
	}
}

// processAvatar valida y procesa la imagen subida: aplica la orientación
// EXIF, recorta el cuadrado pedido (o el central), lo reduce a avatarSide y
// lo codifica en JPEG, o en PNG si tiene transparencia. Volver a codificar
// descarta los metadatos (EXIF, GPS).
func processAvatar(data []byte, crop *AvatarCrop) (processedAvatar, error) {
	format := sniffImage(data)
	if format == formatUnknown {
		return processedAvatar{}, errUnsupportedImage
	}
	cfg, err := decodeConfig(format, data)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return processedAvatar{}, errUnsupportedImage
	}
	if cfg.Width > maxAvatarDimension || cfg.Height > maxAvatarDimension || cfg.Width*cfg.Height > maxAvatarPixels {
		return processedAvatar{}, errImageTooLarge
	}
	src, err := decodeImage(format, data)
	if err != nil {
		return processedAvatar{}, errUnsupportedImage
	}
	orientation := 1
	if format == formatJPEG {
		orientation = jpegOrientation(data)
	}

	// El recorte llega en coordenadas de la imagen orientada. Se pasa a las
	// de la imagen guardada, se escala ese cuadrado y se orienta solo el
	// resultado (de hasta 512×512), para no girar la imagen completa.
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if orientation >= 5 {
		ow, oh = h, w
	}
	x, y, side := clampCrop(ow, oh, crop)
	srcRect := orientedToSource(image.Rect(x, y, x+side, y+side), orientation, w, h).Add(b.Min)

	out := min(side, avatarSide)
	dst := image.NewNRGBA(image.Rect(0, 0, out, out))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, srcRect, draw.Src, nil)
	dst = orient(dst, orientation)

	var buf bytes.Buffer
	if dst.Opaque() {
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: avatarJPEGQuality}); err != nil {
			return processedAvatar{}, err
		}
		return processedAvatar{ContentType: contentTypeJPEG, Data: buf.Bytes()}, nil
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, dst); err != nil {
		return processedAvatar{}, err
	}
	return processedAvatar{ContentType: contentTypePNG, Data: buf.Bytes()}, nil
}

// clampCrop ajusta el recorte pedido a una imagen (orientada) de w×h. Sin
// recorte, o con Size <= 0, devuelve el cuadrado central del lado menor.
func clampCrop(w, h int, crop *AvatarCrop) (x, y, side int) {
	if crop == nil || crop.Size <= 0 {
		side = min(w, h)
		return (w - side) / 2, (h - side) / 2, side
	}
	x = min(max(crop.X, 0), w-1)
	y = min(max(crop.Y, 0), h-1)
	side = min(crop.Size, w-x, h-y)
	return x, y, side
}

// orientedToSource convierte un rectángulo de la imagen orientada al de la
// imagen guardada (w×h), según la etiqueta EXIF Orientation (1–8).
func orientedToSource(r image.Rectangle, orientation, w, h int) image.Rectangle {
	m := func(x, y int) image.Point {
		switch orientation {
		case 2:
			return image.Pt(w-x, y)
		case 3:
			return image.Pt(w-x, h-y)
		case 4:
			return image.Pt(x, h-y)
		case 5:
			return image.Pt(y, x)
		case 6:
			return image.Pt(y, h-x)
		case 7:
			return image.Pt(w-y, h-x)
		case 8:
			return image.Pt(w-y, x)
		}
		return image.Pt(x, y)
	}
	a, c := m(r.Min.X, r.Min.Y), m(r.Max.X, r.Max.Y)
	return image.Rect(a.X, a.Y, c.X, c.Y) // image.Rect ordena las esquinas
}

// orient aplica la orientación EXIF a una imagen cuadrada: devuelve cómo se
// ve. Con 1 (o un valor desconocido) la devuelve tal cual.
func orient(img *image.NRGBA, orientation int) *image.NRGBA {
	if orientation < 2 || orientation > 8 {
		return img
	}
	n := img.Bounds().Dx()
	out := image.NewNRGBA(image.Rect(0, 0, n, n))
	last := n - 1
	for y := range n {
		for x := range n {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = last-x, y
			case 3:
				sx, sy = last-x, last-y
			case 4:
				sx, sy = x, last-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, last-x
			case 7:
				sx, sy = last-y, last-x
			case 8:
				sx, sy = last-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], img.Pix[img.PixOffset(sx, sy):][:4])
		}
	}
	return out
}

// jpegOrientation lee la etiqueta Orientation (0x0112) del EXIF de un JPEG.
// Recorre los segmentos hasta el inicio de los datos (SOS) y devuelve 1 si
// no la encuentra o es inválida.
func jpegOrientation(data []byte) int {
	i := 2 // tras SOI
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		if marker == 0xFF { // relleno
			i++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // SOS o EOI: no hay más cabeceras
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[i+2:]))
		if size < 2 || i+2+size > len(data) {
			return 1
		}
		seg := data[i+4 : i+2+size]
		if marker == 0xE1 && len(seg) >= 6 && bytes.Equal(seg[:6], []byte("Exif\x00\x00")) {
			return exifOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 1
}

// exifOrientation busca Orientation en el IFD0 de un bloque TIFF.
func exifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:]) != 42 {
		return 1
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd < 8 || ifd+2 > len(tiff) {
		return 1
	}
	count := int(order.Uint16(tiff[ifd:]))
	for k := range count {
		e := ifd + 2 + 12*k
		if e+12 > len(tiff) {
			return 1
		}
		if order.Uint16(tiff[e:]) != 0x0112 {
			continue
		}
		// Tipo SHORT (3), un valor: va en los 2 primeros bytes del campo.
		if order.Uint16(tiff[e+2:]) != 3 || order.Uint32(tiff[e+4:]) != 1 {
			return 1
		}
		if v := int(order.Uint16(tiff[e+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 1
	}
	return 1
}
