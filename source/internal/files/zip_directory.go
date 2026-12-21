package files

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
)

// Check the actual central records before archive/zip allocates its File slice.
// Require a single, contiguous directory ending at the ZIP or ZIP64 trailer.
// This also bounds variable-length metadata independently of extracted bytes.
func checkZIPDirectory(ctx context.Context, r io.ReaderAt, size, maxFiles int64) error {
	const maxDirectory = 128 << 20
	const endSize = 22
	if size < endSize {
		return zip.ErrFormat
	}
	tail := make([]byte, min(size, endSize+65535))
	if _, err := r.ReadAt(tail, size-int64(len(tail))); err != nil {
		return err
	}
	le := binary.LittleEndian
	i := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if i < 0 || len(tail)-i < endSize {
		return zip.ErrFormat
	}
	end := tail[i:]
	if len(end) != endSize+int(le.Uint16(end[20:])) || le.Uint32(end[4:]) != 0 {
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
