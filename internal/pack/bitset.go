package pack

// Bitset is a dense candidate filter over node indexes.
type Bitset []uint64

func NewBitset(n int) Bitset {
	return make(Bitset, (n+63)/64)
}

func (b Bitset) Set(i int) {
	b[i/64] |= 1 << (uint(i) % 64)
}

func (b Bitset) Clear(i int) {
	b[i/64] &^= 1 << (uint(i) % 64)
}

func (b Bitset) Has(i int) bool {
	return b[i/64]&(1<<(uint(i)%64)) != 0
}

func (b Bitset) And(o Bitset) {
	for i := range b {
		if i < len(o) {
			b[i] &= o[i]
		} else {
			b[i] = 0
		}
	}
}

func (b Bitset) Next(from int) int {
	for i := from; i < len(b)*64; i++ {
		if b.Has(i) {
			return i
		}
	}
	return -1
}
