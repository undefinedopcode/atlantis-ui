// Package kitty writes Kitty graphics protocol commands: images sent
// inline (t=d), compressed, in chunks, and placed at a cell.
package kitty

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
)

// Chunk is the base64 bytes in each command, as kitty's own clients send.
const Chunk = 4096

// Format is how pixels are laid out.
type Format int

const (
	RGBA Format = 32
	RGB  Format = 24
)

// Encoder writes commands to W, reusing its buffers between calls.
type Encoder struct {
	W     io.Writer
	Level int // zlib level; 0 means zlib.BestSpeed

	z   bytes.Buffer
	zw  *zlib.Writer
	b64 []byte
	out bytes.Buffer
}

// Place transmits pix (w×h, packed rows) as image id and shows it at the
// cursor as placement 1, replacing any image with that id. The cursor
// doesn't move (C=1) and the terminal sends no replies (q=2). It gives the
// bytes written.
func (e *Encoder) Place(id uint32, f Format, w, h int, pix []byte) (int, error) {
	if e.zw == nil {
		lvl := e.Level
		if lvl == 0 {
			lvl = zlib.BestSpeed
		}
		var err error
		if e.zw, err = zlib.NewWriterLevel(&e.z, lvl); err != nil {
			return 0, err
		}
	}
	e.z.Reset()
	e.zw.Reset(&e.z)
	e.zw.Write(pix)
	e.zw.Close()

	n := base64.StdEncoding.EncodedLen(e.z.Len())
	if cap(e.b64) < n {
		e.b64 = make([]byte, n)
	}
	enc := e.b64[:n]
	base64.StdEncoding.Encode(enc, e.z.Bytes())

	e.out.Reset()
	first := true
	for first || len(enc) > 0 {
		k := min(len(enc), Chunk)
		more := 0
		if k < len(enc) {
			more = 1
		}
		if first {
			fmt.Fprintf(&e.out, "\x1b_Ga=T,i=%d,p=1,f=%d,s=%d,v=%d,o=z,C=1,q=2,m=%d;", id, f, w, h, more)
		} else {
			fmt.Fprintf(&e.out, "\x1b_Gq=2,m=%d;", more)
		}
		e.out.Write(enc[:k])
		e.out.WriteString("\x1b\\")
		enc = enc[k:]
		first = false
	}
	return e.W.Write(e.out.Bytes())
}

// DeleteAll is the command that removes every image and frees its data.
const DeleteAll = "\x1b_Ga=d,d=A,q=2\x1b\\"
