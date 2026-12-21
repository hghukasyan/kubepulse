package bits

import "math/bits"

// Set is a dense bitset over integer node IDs.
type Set []uint64

func New(n int) Set {
	if n <= 0 {
		return Set{}
	}
	return make(Set, (n+63)/64)
}

func (b Set) Clone() Set {
	out := make(Set, len(b))
	copy(out, b)
	return out
}

func (b Set) CopyFrom(o Set) {
	n := len(b)
	if len(o) < n {
		n = len(o)
	}
	copy(b[:n], o[:n])
	for i := n; i < len(b); i++ {
		b[i] = 0
	}
}

func (b Set) Fill(n int) {
	for i := range b {
		b[i] = ^uint64(0)
	}
	if extra := n % 64; extra != 0 && len(b) > 0 {
		b[len(b)-1] &= (uint64(1) << extra) - 1
	}
}

func (b Set) ClearAll() {
	for i := range b {
		b[i] = 0
	}
}

func (b Set) SetBit(i int) {
	b[i/64] |= 1 << (uint(i) % 64)
}

func (b Set) ClearBit(i int) {
	b[i/64] &^= 1 << (uint(i) % 64)
}

func (b Set) Has(i int) bool {
	return i >= 0 && i/64 < len(b) && b[i/64]&(1<<(uint(i)%64)) != 0
}

func (b Set) And(o Set) {
	for i := range b {
		if i < len(o) {
			b[i] &= o[i]
		} else {
			b[i] = 0
		}
	}
}

func (b Set) Or(o Set) {
	for i := range b {
		if i < len(o) {
			b[i] |= o[i]
		}
	}
}

func (b Set) AndNot(o Set) {
	for i := range b {
		if i < len(o) {
			b[i] &^= o[i]
		}
	}
}

func (b Set) Count() int {
	n := 0
	for _, w := range b {
		n += bits.OnesCount64(w)
	}
	return n
}

func (b Set) Next(from int) int {
	if from < 0 {
		from = 0
	}
	if len(b) == 0 || from >= len(b)*64 {
		return -1
	}
	i := from / 64
	w := b[i] >> (uint(from) % 64)
	if w != 0 {
		return from + bits.TrailingZeros64(w)
	}
	for i++; i < len(b); i++ {
		if b[i] != 0 {
			return i*64 + bits.TrailingZeros64(b[i])
		}
	}
	return -1
}
