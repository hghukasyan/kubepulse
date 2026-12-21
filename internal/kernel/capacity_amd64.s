//go:build amd64

#include "textflag.h"

// func filterCapacityAVX2(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int)
// dst is cleared by the caller.
TEXT ·filterCapacityAVX2(SB), NOSPLIT, $0-96
	MOVQ dst_base+0(FP), DI
	MOVQ remainCPU_base+24(FP), SI
	MOVQ remainMem_base+48(FP), R8
	MOVQ reqCPU+72(FP), R9
	MOVQ reqMem+80(FP), R10
	MOVQ n+88(FP), R11
	MOVQ $0, R12
	// Broadcast requests into YMM registers.
	MOVQ R9, X0
	VPBROADCASTQ X0, Y0
	MOVQ R10, X1
	VPBROADCASTQ X1, Y1

avx_quad:
	MOVQ R12, R13
	ADDQ $4, R13
	CMPQ R13, R11
	JG   avx_tail

	VMOVDQU (SI)(R12*8), Y2
	VMOVDQU (R8)(R12*8), Y3
	// Y4 = reqCPU > remainCPU; Y5 = reqMem > remainMem
	VPCMPGTQ Y2, Y0, Y4
	VPCMPGTQ Y3, Y1, Y5
	VPOR     Y4, Y5, Y6
	// feasible lanes are zero after invert of the fail mask
	VPCMPEQD Y7, Y7, Y7
	VPXOR    Y7, Y6, Y6
	VMOVMSKPD Y6, R14

	TESTQ $1, R14
	JZ    avx_n1
	MOVQ  R12, R15
	CALL  setbit<>(SB)
avx_n1:
	TESTQ $2, R14
	JZ    avx_n2
	MOVQ  R12, R15
	ADDQ  $1, R15
	CALL  setbit<>(SB)
avx_n2:
	TESTQ $4, R14
	JZ    avx_n3
	MOVQ  R12, R15
	ADDQ  $2, R15
	CALL  setbit<>(SB)
avx_n3:
	TESTQ $8, R14
	JZ    avx_next
	MOVQ  R12, R15
	ADDQ  $3, R15
	CALL  setbit<>(SB)
avx_next:
	ADDQ $4, R12
	JMP  avx_quad

avx_tail:
	CMPQ R12, R11
	JGE  avx_done
	MOVQ (SI)(R12*8), R13
	MOVQ (R8)(R12*8), R14
	CMPQ R13, R9
	JLT  avx_done_check
	CMPQ R14, R10
	JLT  avx_done_check
	MOVQ R12, R15
	CALL setbit<>(SB)
avx_done_check:
	ADDQ $1, R12
	JMP  avx_tail
avx_done:
	VZEROUPPER
	RET

TEXT setbit<>(SB), NOSPLIT, $0
	MOVQ R15, AX
	SHRQ $6, AX
	MOVQ R15, CX
	ANDQ $63, CX
	MOVQ $1, BX
	SHLQ CL, BX
	ORQ  BX, (DI)(AX*8)
	RET

// func andWordsAVX2(dst, src []uint64)
TEXT ·andWordsAVX2(SB), NOSPLIT, $0-48
	MOVQ dst_base+0(FP), DI
	MOVQ dst_len+8(FP), CX
	MOVQ src_base+24(FP), SI
	MOVQ src_len+32(FP), DX
	CMPQ DX, CX
	JLE  and_len
	MOVQ DX, CX
and_len:
	MOVQ dst_len+8(FP), R8
	MOVQ $0, BX
and_vec:
	MOVQ BX, AX
	ADDQ $4, AX
	CMPQ AX, CX
	JG   and_scalar
	VMOVDQU (DI)(BX*8), Y0
	VMOVDQU (SI)(BX*8), Y1
	VPAND   Y0, Y1, Y0
	VMOVDQU Y0, (DI)(BX*8)
	ADDQ    $4, BX
	JMP     and_vec
and_scalar:
	CMPQ BX, CX
	JGE  and_zero
	MOVQ (DI)(BX*8), AX
	ANDQ (SI)(BX*8), AX
	MOVQ AX, (DI)(BX*8)
	ADDQ $1, BX
	JMP  and_scalar
and_zero:
	CMPQ BX, R8
	JGE  and_done
	MOVQ $0, (DI)(BX*8)
	ADDQ $1, BX
	JMP  and_zero
and_done:
	VZEROUPPER
	RET

// func andNotWordsAVX2(dst, src []uint64)
TEXT ·andNotWordsAVX2(SB), NOSPLIT, $0-48
	MOVQ dst_base+0(FP), DI
	MOVQ dst_len+8(FP), CX
	MOVQ src_base+24(FP), SI
	MOVQ src_len+32(FP), DX
	CMPQ DX, CX
	JLE  andnot_len
	MOVQ DX, CX
andnot_len:
	MOVQ $0, BX
andnot_vec:
	MOVQ BX, AX
	ADDQ $4, AX
	CMPQ AX, CX
	JG   andnot_scalar
	VMOVDQU (DI)(BX*8), Y0
	VMOVDQU (SI)(BX*8), Y1
	// dst &^= src  ==  dst & ~src. Invert then AND so operand order cannot invert the mask.
	VPCMPEQD Y2, Y2, Y2
	VPXOR    Y1, Y2, Y2
	VPAND    Y2, Y0, Y0
	VMOVDQU  Y0, (DI)(BX*8)
	ADDQ    $4, BX
	JMP     andnot_vec
andnot_scalar:
	CMPQ BX, CX
	JGE  andnot_done
	MOVQ (SI)(BX*8), AX
	NOTQ AX
	ANDQ AX, (DI)(BX*8)
	ADDQ $1, BX
	JMP  andnot_scalar
andnot_done:
	VZEROUPPER
	RET

// func countWordsPOPCNT(src []uint64) int
TEXT ·countWordsPOPCNT(SB), NOSPLIT, $0-32
	MOVQ src_base+0(FP), SI
	MOVQ src_len+8(FP), CX
	MOVQ $0, AX
	MOVQ $0, BX
pop_loop:
	CMPQ BX, CX
	JGE  pop_done
	MOVQ (SI)(BX*8), DX
	POPCNTQ DX, DX
	ADDQ DX, AX
	ADDQ $1, BX
	JMP  pop_loop
pop_done:
	MOVQ AX, ret+24(FP)
	RET
