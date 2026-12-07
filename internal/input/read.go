package input

import "io"

// Read parses events from r and sends them to ch until r ends.
func Read(r io.Reader, ch chan<- Event) {
	var buf []byte
	chunk := make([]byte, 4096)
	for {
		n, err := r.Read(chunk)
		buf = append(buf, chunk[:n]...)
		for len(buf) > 0 {
			// A read returns everything the terminal sent at once, so a
			// sequence cut short at the end of it (other than a paste,
			// which may be long) will be finished by the next read.
			ev, used := Parse(buf, false)
			if used == 0 {
				break
			}
			if ev != nil {
				ch <- ev
			}
			buf = buf[used:]
		}
		if err != nil {
			return
		}
	}
}
