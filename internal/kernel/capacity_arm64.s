//go:build arm64

#include "textflag.h"

// func filterCapacityNEON(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int)
// dst is cleared by the caller.
TEXT ·filterCapacityNEON(SB), NOSPLIT, $0-96
	MOVD dst_base+0(FP), R0
	MOVD remainCPU_base+24(FP), R2
	MOVD remainMem_base+48(FP), R3
	MOVD reqCPU+72(FP), R4
	MOVD reqMem+80(FP), R5
	MOVD n+88(FP), R6
	VDUP R4, V20.D2
	VDUP R5, V21.D2
	MOVD $0, R7  // node index
	MOVD $0, R8  // word index

word_loop:
	CMP  R6, R7
	BGE  filter_done
	MOVD $0, R9  // packed word
	MOVD $0, R10 // bit in word

bit_loop:
	CMP  $64, R10
	BGE  store_word
	CMP  R6, R7
	BGE  store_word

	ADD  $2, R7, R11
	CMP  R6, R11
	BGT  scalar_bit
	ADD  $2, R10, R11
	CMP  $64, R11
	BGT  scalar_bit

	LSL  $3, R7, R11
	ADD  R11, R2, R12
	VLD1 (R12), [V0.D2]
	ADD  R11, R3, R12
	VLD1 (R12), [V1.D2]
	VCMGT V0.D2, V20.D2, V2.D2
	VCMGT V1.D2, V21.D2, V3.D2
	VORR  V2.B16, V3.B16, V4.B16
	VNOT  V4.B16, V4.B16
	VMOV  V4.D[0], R13
	VMOV  V4.D[1], R14
	CBZ   R13, pair_second
	MOVD  $1, R15
	LSL   R10, R15, R15
	ORR   R15, R9, R9
pair_second:
	CBZ   R14, pair_advance
	ADD   $1, R10, R16
	MOVD  $1, R15
	LSL   R16, R15, R15
	ORR   R15, R9, R9
pair_advance:
	ADD  $2, R7
	ADD  $2, R10
	B    bit_loop

scalar_bit:
	MOVD (R2)(R7<<3), R12
	MOVD (R3)(R7<<3), R13
	CMP  R4, R12
	BLT  scalar_next
	CMP  R5, R13
	BLT  scalar_next
	MOVD $1, R15
	LSL  R10, R15, R15
	ORR  R15, R9, R9
scalar_next:
	ADD  $1, R7
	ADD  $1, R10
	B    bit_loop

store_word:
	MOVD R9, (R0)(R8<<3)
	ADD  $1, R8
	B    word_loop

filter_done:
	RET

// func andWordsNEON(dst, src []uint64)
TEXT ·andWordsNEON(SB), NOSPLIT, $0-48
	MOVD dst_base+0(FP), R0
	MOVD dst_len+8(FP), R1
	MOVD src_base+24(FP), R2
	MOVD src_len+32(FP), R3
	CMP  R3, R1
	CSEL LT, R1, R3, R4
	MOVD $0, R5
and_vec:
	ADD  $2, R5, R6
	CMP  R4, R6
	BGT  and_scalar
	LSL  $3, R5, R6
	ADD  R6, R0, R7
	ADD  R6, R2, R8
	VLD1 (R7), [V0.D2]
	VLD1 (R8), [V1.D2]
	VAND V0.B16, V1.B16, V0.B16
	VST1 [V0.D2], (R7)
	ADD  $2, R5
	B    and_vec
and_scalar:
	CMP  R4, R5
	BGE  and_zero_tail
	MOVD (R0)(R5<<3), R6
	MOVD (R2)(R5<<3), R7
	AND  R7, R6, R6
	MOVD R6, (R0)(R5<<3)
	ADD  $1, R5
	B    and_scalar
and_zero_tail:
	CMP  R1, R5
	BGE  and_done
	MOVD $0, (R0)(R5<<3)
	ADD  $1, R5
	B    and_zero_tail
and_done:
	RET

// func andNotWordsNEON(dst, src []uint64)
TEXT ·andNotWordsNEON(SB), NOSPLIT, $0-48
	MOVD dst_base+0(FP), R0
	MOVD dst_len+8(FP), R1
	MOVD src_base+24(FP), R2
	MOVD src_len+32(FP), R3
	CMP  R3, R1
	CSEL LT, R1, R3, R4
	MOVD $0, R5
andnot_vec:
	ADD  $2, R5, R6
	CMP  R4, R6
	BGT  andnot_scalar
	LSL  $3, R5, R6
	ADD  R6, R0, R7
	ADD  R6, R2, R8
	VLD1 (R7), [V0.D2]
	VLD1 (R8), [V1.D2]
	VBIC V1.B16, V0.B16, V0.B16
	VST1 [V0.D2], (R7)
	ADD  $2, R5
	B    andnot_vec
andnot_scalar:
	CMP  R4, R5
	BGE  andnot_done
	MOVD (R0)(R5<<3), R6
	MOVD (R2)(R5<<3), R7
	BIC  R7, R6, R6
	MOVD R6, (R0)(R5<<3)
	ADD  $1, R5
	B    andnot_scalar
andnot_done:
	RET

// func countWordsNEON(src []uint64) int
TEXT ·countWordsNEON(SB), NOSPLIT, $0-32
	MOVD src_base+0(FP), R0
	MOVD src_len+8(FP), R1
	MOVD $0, R2
	MOVD $0, R3
count_vec:
	ADD  $2, R2, R6
	CMP  R1, R6
	BGT  count_scalar
	LSL  $3, R2, R6
	ADD  R6, R0, R7
	VLD1 (R7), [V0.D2]
	VCNT V0.B16, V0.B16
	VUADDLV V0.B16, V1
	VMOV V1.H[0], R5
	ADD  R5, R3, R3
	ADD  $2, R2
	B    count_vec
count_scalar:
	CMP  R1, R2
	BGE  count_done
	MOVD (R0)(R2<<3), R4
	VMOV R4, V0.D[0]
	VEOR V1.B16, V1.B16, V1.B16
	VMOV V1.D[0], V0.D[1]
	VCNT V0.B16, V0.B16
	VUADDLV V0.B16, V1
	VMOV V1.H[0], R5
	ADD  R5, R3, R3
	ADD  $1, R2
	B    count_scalar
count_done:
	MOVD R3, ret+24(FP)
	RET
