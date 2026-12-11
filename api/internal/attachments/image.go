package attachments

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
)

// Galat gambar.
var (
	ErrImageTooBig  = errors.New("image: dimensi melewati batas")
	ErrImageInvalid = errors.New("image: struktur tidak valid")
)

// MaxReencodePixels: gambar di atas ini tidak di-decode penuh di worker (batas memori 256 MB);
// tetap sah diunggah (sampai 40 MP) tetapi tidak disanitasi sehingga TIDAK boleh dipratinjau inline.
const MaxReencodePixels = 16_000_000

// maxGIFPixelFrames membatasi memori decode GIF animasi (piksel x frame, 1 byte/piksel).
const maxGIFPixelFrames = 64_000_000

// ImageSize membaca dimensi dari HEADER saja (tanpa decode penuh) dan menolak bila melewati
// 8000x8000 atau 40 MP (TC-F05-07, anti decompression bomb).
func ImageSize(path string, k Kind) (w, h int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	switch k {
	case KindPNG, KindJPEG, KindGIF:
		cfg, _, derr := image.DecodeConfig(f)
		if derr != nil {
			return 0, 0, fmt.Errorf("%w: %v", ErrImageInvalid, derr)
		}
		w, h = cfg.Width, cfg.Height
	case KindWebP:
		w, h, err = webpSize(f)
		if err != nil {
			return 0, 0, err
		}
	default:
		return 0, 0, ErrImageInvalid
	}
	if w < 1 || h < 1 {
		return 0, 0, ErrImageInvalid
	}
	if w > MaxImageSide || h > MaxImageSide || int64(w)*int64(h) > MaxImagePixels {
		return w, h, ErrImageTooBig
	}
	return w, h, nil
}

// --- WebP ---

// webpSize membaca dimensi kanvas dari header RIFF/WebP (VP8, VP8L, VP8X).
func webpSize(r io.ReaderAt) (int, int, error) {
	hdr := make([]byte, 30)
	n, _ := r.ReadAt(hdr, 0)
	if n < 30 || string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WEBP" {
		return 0, 0, ErrImageInvalid
	}
	switch string(hdr[12:16]) {
	case "VP8 ":
		// frame tag 3 byte, start code 9d 01 2a, lalu lebar/tinggi 14 bit little-endian.
		if hdr[23] != 0x9d || hdr[24] != 0x01 || hdr[25] != 0x2a {
			return 0, 0, ErrImageInvalid
		}
		return int(binary.LittleEndian.Uint16(hdr[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(hdr[28:30]) & 0x3fff), nil
	case "VP8L":
		if hdr[20] != 0x2f {
			return 0, 0, ErrImageInvalid
		}
		b := binary.LittleEndian.Uint32(hdr[21:25])
		return int(b&0x3fff) + 1, int((b>>14)&0x3fff) + 1, nil
	case "VP8X":
		w := int(hdr[24]) | int(hdr[25])<<8 | int(hdr[26])<<16
		h := int(hdr[27]) | int(hdr[28])<<8 | int(hdr[29])<<16
		return w + 1, h + 1, nil
	}
	return 0, 0, ErrImageInvalid
}

// SanitizeWebP menulis ulang kontainer RIFF hanya dengan chunk gambar (VP8, VP8L, VP8X, ALPH, ANIM, ANMF),
// membuang EXIF/XMP/ICC dan chunk tak dikenal, serta mengosongkan flag metadata di VP8X.
// Piksel tidak di-decode (stdlib tidak punya encoder WebP); struktur divalidasi ketat. Hasil ditulis ke dst.
func SanitizeWebP(srcPath string, dst io.Writer) error {
	data, err := os.ReadFile(srcPath) // <= 25 MB, dibatasi per-file
	if err != nil {
		return err
	}
	if len(data) < 20 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return ErrImageInvalid
	}
	if int(binary.LittleEndian.Uint32(data[4:8]))+8 > len(data) {
		return fmt.Errorf("%w: ukuran RIFF melebihi berkas", ErrImageInvalid)
	}
	end := int(binary.LittleEndian.Uint32(data[4:8])) + 8
	keep := map[string]bool{"VP8 ": true, "VP8L": true, "VP8X": true, "ALPH": true, "ANIM": true, "ANMF": true}
	var body []byte
	pos, hasImage := 12, false
	for pos+8 <= end {
		id := string(data[pos : pos+4])
		sz := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		next := pos + 8 + sz + sz&1
		if sz < 0 || pos+8+sz > end {
			return fmt.Errorf("%w: chunk %q melewati batas", ErrImageInvalid, id)
		}
		if keep[id] {
			chunk := append([]byte(nil), data[pos:min(next, end)]...)
			if id == "VP8X" && sz >= 10 {
				chunk[8] &^= 0x20 | 0x08 | 0x04 // ICC, EXIF, XMP
			}
			if id == "VP8 " || id == "VP8L" || id == "ANMF" {
				hasImage = true
			}
			if sz&1 == 1 && len(chunk) == 8+sz { // padding hilang di akhir berkas
				chunk = append(chunk, 0)
			}
			body = append(body, chunk...)
		}
		pos = next
	}
	if !hasImage {
		return fmt.Errorf("%w: tidak ada data gambar", ErrImageInvalid)
	}
	out := make([]byte, 0, 12+len(body))
	out = append(out, "RIFF"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(4+len(body)))
	out = append(out, "WEBP"...)
	out = append(out, body...)
	_, err = dst.Write(out)
	return err
}

// --- GIF ---

// gifFrames menghitung frame dengan menelusuri blok GIF tanpa decode piksel.
func gifFrames(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	if len(data) < 13 {
		return 0, ErrImageInvalid
	}
	pos := 13
	if data[10]&0x80 != 0 {
		pos += 3 << (uint(data[10]&7) + 1)
	}
	skipSub := func(p int) int {
		for p < len(data) {
			n := int(data[p])
			p++
			if n == 0 {
				return p
			}
			p += n
		}
		return len(data) + 1
	}
	frames := 0
	for pos < len(data) {
		switch data[pos] {
		case 0x3B:
			return frames, nil
		case 0x21:
			pos = skipSub(pos + 2)
		case 0x2C:
			if pos+10 > len(data) {
				return 0, ErrImageInvalid
			}
			frames++
			flags := data[pos+9]
			pos += 10
			if flags&0x80 != 0 {
				pos += 3 << (uint(flags&7) + 1)
			}
			pos = skipSub(pos + 1)
		default:
			return 0, ErrImageInvalid
		}
		if pos > len(data) {
			return 0, ErrImageInvalid
		}
	}
	return frames, nil
}

// Reencode menulis ulang gambar (membuang metadata EXIF/XMP/komentar dan payload yang disisipkan)
// ke dst. Mengembalikan sanitized=false bila gambar terlalu besar untuk di-decode dengan aman di worker
// (> MaxReencodePixels); dalam kasus itu dst tidak ditulis.
func Reencode(srcPath string, k Kind, dst io.Writer) (sanitized bool, err error) {
	w, h, err := ImageSize(srcPath, k)
	if err != nil {
		return false, err
	}
	if k == KindWebP {
		return true, SanitizeWebP(srcPath, dst)
	}
	if int64(w)*int64(h) > MaxReencodePixels {
		return false, nil
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	switch k {
	case KindPNG:
		img, derr := png.Decode(f)
		if derr != nil {
			return false, fmt.Errorf("%w: %v", ErrImageInvalid, derr)
		}
		return true, (&png.Encoder{CompressionLevel: png.DefaultCompression}).Encode(dst, img)
	case KindJPEG:
		img, derr := jpeg.Decode(f)
		if derr != nil {
			return false, fmt.Errorf("%w: %v", ErrImageInvalid, derr)
		}
		return true, jpeg.Encode(dst, img, &jpeg.Options{Quality: 92})
	case KindGIF:
		frames, ferr := gifFrames(srcPath)
		if ferr != nil {
			return false, ferr
		}
		if int64(frames)*int64(w)*int64(h) > maxGIFPixelFrames {
			return false, fmt.Errorf("%w: GIF animasi terlalu besar", ErrImageTooBig)
		}
		g, derr := gif.DecodeAll(f)
		if derr != nil {
			return false, fmt.Errorf("%w: %v", ErrImageInvalid, derr)
		}
		return true, gif.EncodeAll(dst, g)
	}
	return false, ErrImageInvalid
}
