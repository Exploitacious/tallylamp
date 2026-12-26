package apk

// An app's manifest is compiled XML: chunks of a type, a header size and a size, little endian.
// A pool holds the strings, a map says which of them are Android's own attributes, and the
// first element is <manifest> with the version on it (frameworks/base, ResourceTypes.h).

import (
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

const (
	chunkXML     = 0x0003
	chunkStrings = 0x0001
	chunkIDs     = 0x0180
	chunkElement = 0x0102

	idVersionCode = 0x0101021b
	idVersionName = 0x0101021c

	typeString = 0x03
	typeDec    = 0x10
	typeHex    = 0x11
)

var errManifest = errors.New("apk: the manifest can't be read")

var le = binary.LittleEndian

// u32 reads at an offset that may be anything; ok is false outside the bytes.
func u32(b []byte, at int) (uint32, bool) {
	if at < 0 || at > len(b)-4 {
		return 0, false
	}
	return le.Uint32(b[at:]), true
}

func u16(b []byte, at int) (uint16, bool) {
	if at < 0 || at > len(b)-2 {
		return 0, false
	}
	return le.Uint16(b[at:]), true
}

// version is the versionCode and versionName of a compiled manifest. The name is "" when the
// manifest only points to it.
func version(b []byte) (code int64, name string, err error) {
	kind, ok1 := u16(b, 0)
	head, ok2 := u16(b, 2)
	if !ok1 || !ok2 || kind != chunkXML {
		return 0, "", errManifest
	}
	var pool, ids []byte
	for at := int(head); ; {
		kind, ok1 := u16(b, at)
		head, ok2 := u16(b, at+2)
		size, ok3 := u32(b, at+4)
		if !ok1 || !ok2 || !ok3 || int64(size) < 8 || int64(size) > int64(len(b)-at) || uint32(head) > size {
			return 0, "", errManifest
		}
		chunk := b[at : at+int(size)]
		switch kind {
		case chunkStrings:
			pool = chunk
		case chunkIDs:
			ids = chunk[head:]
		case chunkElement:
			return element(chunk, int(head), pool, ids)
		}
		at += int(size)
	}
}

// element reads the attributes of the first element, which has to be <manifest>.
func element(chunk []byte, head int, pool, ids []byte) (code int64, name string, err error) {
	tag, ok1 := u32(chunk, head+4)
	start, ok2 := u16(chunk, head+8)
	each, ok3 := u16(chunk, head+10)
	count, ok4 := u16(chunk, head+12)
	if !ok1 || !ok2 || !ok3 || !ok4 || each < 20 || str(pool, tag) != "manifest" {
		return 0, "", errManifest
	}
	for i := range int(count) {
		at := head + int(start) + i*int(each)
		of, ok1 := u32(chunk, at+4)
		raw, ok2 := u32(chunk, at+8)
		typ, ok3 := u16(chunk, at+14)
		value, ok4 := u32(chunk, at+16)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return 0, "", errManifest
		}
		var id uint32
		if int64(of) < int64(len(ids)/4) {
			id, _ = u32(ids, int(of)*4)
		}
		// The high byte is the type; the low one is zero.
		switch typ >>= 8; {
		case id == idVersionCode && (typ == typeDec || typ == typeHex):
			code = int64(value)
		case id == idVersionName && typ == typeString:
			name = str(pool, value)
		case id == idVersionName:
			name = str(pool, raw) // "" unless it was kept beside the value
		}
	}
	if code <= 0 {
		return 0, "", errors.New("apk: the app has no version code")
	}
	return code, name, nil
}

// str is a string of the pool, "" for one there is not.
func str(pool []byte, i uint32) string {
	count, ok1 := u32(pool, 8)
	flags, ok2 := u32(pool, 16)
	first, ok3 := u32(pool, 20)
	head, ok4 := u16(pool, 2)
	if !ok1 || !ok2 || !ok3 || !ok4 || i >= count {
		return ""
	}
	offset, ok := u32(pool, int(head)+int(i)*4)
	at := int64(first) + int64(offset)
	if !ok || at >= int64(len(pool)) {
		return ""
	}
	b := pool[at:]
	if flags&0x100 != 0 { // UTF-8: the length in UTF-16 units, then in bytes, each of one byte or two
		n := 0
		for range 2 {
			if len(b) == 0 {
				return ""
			}
			n, b = int(b[0]), b[1:]
			if n&0x80 != 0 {
				if len(b) == 0 {
					return ""
				}
				n, b = (n&0x7f)<<8|int(b[0]), b[1:]
			}
		}
		if n > len(b) {
			return ""
		}
		return string(b[:n])
	}
	n, ok := u16(b, 0)
	if !ok || n&0x8000 != 0 { // no name is 32,768 letters long
		return ""
	}
	units := make([]uint16, n)
	for k := range units {
		if units[k], ok = u16(b, 2+2*k); !ok {
			return ""
		}
	}
	return string(utf16.Decode(units))
}
