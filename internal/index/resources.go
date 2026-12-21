package index

// NodeResources is a dense structure-of-arrays view of node capacity.
type NodeResources struct {
	CPU      []int64
	Memory   []int64
	Headroom []int64
}

func applyHeadroom(v int64, headroom float64) int64 {
	if headroom > 0 && headroom < 1 {
		return int64(float64(v) * (1 - headroom))
	}
	return v
}
