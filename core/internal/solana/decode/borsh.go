package decode

import (
	"encoding/binary"
	"errors"
)

// errShort is a read past the end of the payload.
var errShort = errors.New("payload too short")

// reader reads values from a byte slice, little endian.
type reader struct {
	b   []byte
	off int
}

func (r *reader) remaining() int { return len(r.b) - r.off }

func (r *reader) take(n int) ([]byte, error) {
	if n < 0 || r.remaining() < n {
		return nil, errShort
	}
	v := r.b[r.off : r.off+n]
	r.off += n
	return v, nil
}

func (r *reader) u8() (uint8, error) {
	v, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return v[0], nil
}

func (r *reader) u16() (uint16, error) {
	v, err := r.take(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(v), nil
}

func (r *reader) u32() (uint32, error) {
	v, err := r.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(v), nil
}

func (r *reader) pubkey() (string, error) {
	v, err := r.take(32)
	if err != nil {
		return "", err
	}
	return Base58(v), nil
}

// compactU16 reads Solana's short vector length (1 to 3 bytes).
func (r *reader) compactU16() (int, error) {
	v := 0
	for i := 0; i < 3; i++ {
		b, err := r.u8()
		if err != nil {
			return 0, err
		}
		v |= int(b&0x7f) << (7 * i)
		if b&0x80 == 0 {
			return v, nil
		}
	}
	return 0, errors.New("compact-u16 longer than 3 bytes")
}
