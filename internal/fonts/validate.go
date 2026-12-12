package fonts

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"sort"

	"golang.org/x/image/font/opentype"
)

// Validate اعتبارسنجی فایل فونت هنگام آپلود (جلوگیری از فونت خراب در اسلات).
func Validate(data []byte, ext string) error {
	switch ext {
	case ".ttf", ".otf":
		if _, err := opentype.Parse(data); err != nil {
			return fmt.Errorf("فونت معتبر نیست (TTF/OTF): %v", err)
		}
		return nil
	case ".woff":
		sfnt, err := unwrapWOFF(data)
		if err != nil {
			return err
		}
		if _, err := opentype.Parse(sfnt); err != nil {
			return fmt.Errorf("فونت WOFF معتبر نیست: %v", err)
		}
		return nil
	case ".woff2":
		// WOFF2 به brotli نیاز دارد؛ فعلاً فقط امضای فایل بررسی می‌شود.
		if len(data) < 4 || string(data[:4]) != "wOF2" {
			return fmt.Errorf("فایل WOFF2 معتبر نیست")
		}
		return nil
	default:
		return fmt.Errorf("فرمت فونت پشتیبانی نمی‌شود")
	}
}

// unwrapWOFF بازسازی sfnt از WOFF (جداول zlib) بدون وابستگی خارجی.
func unwrapWOFF(data []byte) ([]byte, error) {
	if len(data) < 44 || string(data[:4]) != "wOFF" {
		return nil, fmt.Errorf("فایل WOFF معتبر نیست")
	}
	n := int(binary.BigEndian.Uint16(data[12:14]))
	if n == 0 || n > 1024 || 44+20*n > len(data) {
		return nil, fmt.Errorf("جدول فونت WOFF ناقص است")
	}
	flavor := data[4:8]
	p := 1
	for p*2 <= n {
		p *= 2
	}
	searchRange := p * 16
	entrySelector := 0
	for q := p; q > 1; q >>= 1 {
		entrySelector++
	}
	rangeShift := n*16 - searchRange

	type entry struct {
		tag      [4]byte
		checksum [4]byte
		raw      []byte
	}
	entries := make([]entry, 0, n)
	for i := 0; i < n; i++ {
		base := 44 + 20*i
		off := int(binary.BigEndian.Uint32(data[base+4 : base+8]))
		compLen := int(binary.BigEndian.Uint32(data[base+8 : base+12]))
		origLen := int(binary.BigEndian.Uint32(data[base+12 : base+16]))
		if off < 0 || compLen < 0 || off+compLen > len(data) || compLen > origLen {
			return nil, fmt.Errorf("جدول فونت WOFF خراب است")
		}
		raw := data[off : off+compLen]
		if compLen < origLen {
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				return nil, fmt.Errorf("بازگشایی جدول WOFF: %v", err)
			}
			dec, err := io.ReadAll(zr)
			zr.Close()
			if err != nil || len(dec) != origLen {
				return nil, fmt.Errorf("اندازه جدول WOFF نادرست است")
			}
			raw = dec
		}
		var e entry
		copy(e.tag[:], data[base:base+4])
		copy(e.checksum[:], data[base+16:base+20])
		e.raw = raw
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		return string(entries[i].tag[:]) < string(entries[j].tag[:])
	})

	out := make([]byte, 12, 12+16*n+len(data))
	copy(out[0:4], flavor)
	binary.BigEndian.PutUint16(out[4:6], uint16(n))
	binary.BigEndian.PutUint16(out[6:8], uint16(searchRange))
	binary.BigEndian.PutUint16(out[8:10], uint16(entrySelector))
	binary.BigEndian.PutUint16(out[10:12], uint16(rangeShift))

	offset := 12 + 16*n
	var body []byte
	for _, e := range entries {
		dir := make([]byte, 16)
		copy(dir[0:4], e.tag[:])
		copy(dir[4:8], e.checksum[:])
		binary.BigEndian.PutUint32(dir[8:12], uint32(offset))
		binary.BigEndian.PutUint32(dir[12:16], uint32(len(e.raw)))
		out = append(out, dir...)
		body = append(body, e.raw...)
		pad := (4 - len(e.raw)%4) % 4
		for k := 0; k < pad; k++ {
			body = append(body, 0)
		}
		offset += len(e.raw) + pad
	}
	out = append(out, body...)
	return out, nil
}