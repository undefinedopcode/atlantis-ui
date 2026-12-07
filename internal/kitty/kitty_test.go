package kitty

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"strings"
	"testing"
)

func TestPlaceChunksAndRoundTrips(t *testing.T) {
	pix := make([]byte, 300*200*4)
	for i := range pix {
		x := uint32(i)*2654435761 + 12345
		pix[i] = byte(x >> 13)
	}
	var out bytes.Buffer
	e := Encoder{W: &out}
	if _, err := e.Place(9, RGBA, 300, 200, pix); err != nil {
		t.Fatal(err)
	}
	cmds := strings.Split(strings.TrimSuffix(out.String(), "\x1b\\"), "\x1b\\")
	if len(cmds) < 2 {
		t.Fatalf("%d commands; want several chunks", len(cmds))
	}
	var enc strings.Builder
	for i, c := range cmds {
		head, payload, ok := strings.Cut(strings.TrimPrefix(c, "\x1b_G"), ";")
		if !ok || len(payload) > Chunk || len(payload)%4 != 0 {
			t.Fatalf("chunk %d: %q, %d bytes", i, head, len(payload))
		}
		want := "q=2,m=1"
		switch {
		case i == 0:
			want = "a=T,i=9,p=1,f=32,s=300,v=200,o=z,C=1,q=2,m=1"
		case i == len(cmds)-1:
			want = "q=2,m=0"
		}
		if head != want {
			t.Fatalf("chunk %d: %q, want %q", i, head, want)
		}
		enc.WriteString(payload)
	}
	z, err := base64.StdEncoding.DecodeString(enc.String())
	if err != nil {
		t.Fatal(err)
	}
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	if !bytes.Equal(got, pix) {
		t.Fatal("pixels differ after the round trip")
	}

	// Again with the same encoder: buffers are reused, not mixed.
	out.Reset()
	e.Place(9, RGB, 1, 1, []byte{1, 2, 3})
	if strings.Count(out.String(), "\x1b_G") != 1 || !strings.Contains(out.String(), "f=24,s=1,v=1") {
		t.Fatalf("small image: %q", out.String())
	}
}
