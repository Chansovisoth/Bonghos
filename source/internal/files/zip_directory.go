package files

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
)

// CheckZIPDirectory checks the actual central records before archive/zip
// allocates its File slice. Require a single, contiguous directory ending
// at the ZIP or ZIP64 trailer. This also bounds variable-length metadata
// independently of extracted bytes. Callers that inspect a zip before
// extraction must run this first, with the extraction entry limit.
func CheckZIPDirectory(ctx context.Context, r io.ReaderAt, size, maxFiles int64) error {
	return checkZIPDirectory(ctx, r, size, maxFiles, false)
}

// CheckZIPDirectoryAllowTrailing is CheckZIPDirectory for jars with
// bytes appended after the end-of-directory record (tampered or
// self-extracting jars): the declared directory must still be
// contiguous and every actual record is counted before archive/zip
// allocates, so an understated trailer cannot bypass the limit.
func CheckZIPDirectoryAllowTrailing(ctx context.Context, r io.ReaderAt, size, maxFiles int64) error {
	return checkZIPDirectory(ctx, r, size, maxFiles, true)
}

func checkZIPDirectory(ctx context.Context, r io.ReaderAt, size, maxFiles int64, allowTrailing bool) error {
	const maxDirectory = 128 << 20
	const endSize = 22
	if size < endSize {
		return zip.ErrFormat
	}
	le := binary.LittleEndian
	// Replicate archive/zip readDirectoryEnd exactly: search the
	// last 1 KiB, then the last 65 KiB; within a window the last
	// signature wins, a truncated comment stops that window, and
	// a comment that fits (not necessarily reaching EOF) selects.
	findInBlock := func(b []byte) int {
		for i := len(b) - endSize; i >= 0; i-- {
			if b[i] == 'P' && b[i+1] == 'K' && b[i+2] == 0x05 && b[i+3] == 0x06 {
				n := int(le.Uint16(b[i+20:]))
				if n+endSize+i > len(b) {
					return -1
				}
				return i
			}
		}
		return -1
	}
	var end []byte
	for _, bLen := range []int64{1024, 65 * 1024} {
		if bLen > size {
			bLen = size
		}
		buf := make([]byte, int(bLen))
		if _, err := r.ReadAt(buf, size-bLen); err != nil {
			return err
		}
		if i := findInBlock(buf); i >= 0 {
			end = buf[i:]
			break
		}
		if bLen == size {
			break
		}
	}
	if end == nil && allowTrailing {
		// Go cannot open this; still bound the last complete
		// trailer for appended-bytes jar inspection.
		tail := make([]byte, min(size, endSize+65535))
		if _, err := r.ReadAt(tail, size-int64(len(tail))); err != nil {
			return err
		}
		for search := tail; ; {
			i := bytes.LastIndex(search, []byte("PK\x05\x06"))
			if i < 0 {
				break
			}
			candidate := tail[i:]
			if len(candidate) >= endSize &&
				len(candidate) > endSize+int(le.Uint16(candidate[20:])) {
				end = candidate
				break
			}
			if i == 0 {
				break
			}
			search = tail[:i]
		}
	}
	if end == nil || le.Uint32(end[4:]) != 0 {
		return zip.ErrFormat
	}
	// Extraction keeps its stricter rule: no bytes after the
	// trailer comment. Only jar inspection tolerates trailing.
	if !allowTrailing && len(end) != endSize+int(le.Uint16(end[20:])) {
		return zip.ErrFormat
	}
	stop := size - int64(len(end))
	count := uint64(le.Uint16(end[10:]))
	length := uint64(le.Uint32(end[12:]))
	start := uint64(le.Uint32(end[16:]))
	if count == 0xffff || length == 0xffffffff || start == 0xffffffff {
		var loc [20]byte
		if stop < 20 {
			return zip.ErrFormat
		}
		if _, err := r.ReadAt(loc[:], stop-20); err != nil {
			return err
		}
		if le.Uint32(loc[:]) == 0x07064b50 {
			off := int64(le.Uint64(loc[8:]))
			if le.Uint32(loc[4:]) != 0 || le.Uint32(loc[16:]) != 1 || off < 0 || off > stop-76 {
				return zip.ErrFormat
			}
			var ext [56]byte
			if _, err := r.ReadAt(ext[:], off); err != nil {
				return err
			}
			if le.Uint32(ext[:]) != 0x06064b50 || le.Uint64(ext[4:]) != uint64(stop-off-32) || le.Uint64(ext[16:]) != 0 {
				return zip.ErrFormat
			}
			stop = off
			count = le.Uint64(ext[32:])
			length = le.Uint64(ext[40:])
			start = le.Uint64(ext[48:])
		}
	}
	if maxFiles > 0 && count > uint64(maxFiles) {
		return ErrTooMany
	}
	if length > maxDirectory {
		return ErrTooLarge
	}
	if length > uint64(stop) || start != uint64(stop)-length {
		return zip.ErrFormat
	}
	rd := bufio.NewReader(io.NewSectionReader(r, int64(start), int64(length)))
	var header [46]byte
	var seen uint64
	for length > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		seen++
		if maxFiles > 0 && seen > uint64(maxFiles) {
			return ErrTooMany
		}
		if seen > count {
			return zip.ErrFormat
		}
		if _, err := io.ReadFull(rd, header[:]); err != nil || le.Uint32(header[:]) != 0x02014b50 {
			return zip.ErrFormat
		}
		skip := int(le.Uint16(header[28:])) + int(le.Uint16(header[30:])) + int(le.Uint16(header[32:]))
		record := uint64(len(header) + skip)
		if record > length {
			return zip.ErrFormat
		}
		if _, err := rd.Discard(skip); err != nil {
			return err
		}
		length -= record
	}
	if seen != count {
		return zip.ErrFormat
	}
	return nil
}
