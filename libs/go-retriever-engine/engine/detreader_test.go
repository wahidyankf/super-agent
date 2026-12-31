package engine_test

import (
	"crypto/sha256"
	"encoding/binary"
)

// detReader is a deterministic io.Reader for test key material. Its bytes are the SHA-256 of a counter, so a test that
// makes a key gets the same bytes each run and reads no random source.
type detReader struct{ n uint64 }

// Read fills p with the next bytes of the counter stream.
func (r *detReader) Read(buf []byte) (int, error) {
	for filled := 0; filled < len(buf); {
		var counter [8]byte
		binary.BigEndian.PutUint64(counter[:], r.n)
		r.n++
		sum := sha256.Sum256(counter[:])
		filled += copy(buf[filled:], sum[:])
	}
	return len(buf), nil
}
