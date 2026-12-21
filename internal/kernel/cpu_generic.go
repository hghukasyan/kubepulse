//go:build !amd64 && !arm64

package kernel

func detectAccel() bool { return false }

func filterCapacityAccel(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) bool {
	return false
}

func andWordsAccel(dst, src []uint64) bool { return false }

func andNotWordsAccel(dst, src []uint64) bool { return false }

func countWordsAccel(src []uint64) (int, bool) { return 0, false }
