//go:build wasm32
// +build wasm32

// The wasm32 rules, which a build line names since Go 1.27 builds for no wasm32 and so a `_wasm32.s` name would
// constrain nothing: 4-byte pointers and integers beside 8-byte aligned int64s, results aligned to a pointer, an
// 8-byte slot for the return address, instructions named in mixed case, and CallImport as writing the result.

TEXT ·quads(SB),0,$0-28
	MOVW	x_lo+0(FP), R0
	MOVW	x_hi+4(FP), R0
	MOVW	x+0(FP), R0
	I64Load	x+0(FP)
	I64Load32U	x+0(FP)
	MOVD	d+16(FP), R0
	F32Load	d+16(FP)
	I32Load	p+24(FP)
	I64Load	p+24(FP)
	MOVW	4(SP), R0
	MOVW	8(SP), R0
	MOVW	12(SP), R0
	MOVW	32(SP), R0
	MOVW	36(SP), R0
	RET

TEXT ·machine(SB),0,$16-8
	MOVW	x+0(FP), R0
	MOVD	y+4(FP), R0
	MOVW	20(SP), R0
	MOVW	24(SP), R0
	MOVW	28(SP), R0
	RET

TEXT ·words(SB),0,$0-4
	I32Load16S	x+0(FP)
	I64Load16U	y+2(FP)
	I32Store16	y+2(FP)
	I32Load8U	x+0(FP)
	F32Store	y+2(FP)
	I64Store8	x+0(FP)
	callmacro(x+0(FP))
	RET

TEXT ·unnamedResult(SB),0,$0-8
	MOVW	x+0(FP), R0
	MOVW	R0, ret+4(FP)
	MOVW	R0, ret+8(FP)
	RET

TEXT ·unnamedResult(SB),0,$0-16
	I32Store	ret+4(FP)
	RET

TEXT ·namedResults(SB),0,$0-9
	I32Store	sum+4(FP)
	I32Store8	ok+8(FP)
	I64Store	ok+8(FP)
	RET

TEXT ·returnsStruct(SB),0,$0-16
	MOVB	ret_low+0(FP), R0
	MOVD	ret_wide+8(FP), R0
	MOVW	ret_wide+4(FP), R0
	RET

TEXT ·wasmImport(SB),NOSPLIT,$0-4
	CallImport
	RET

TEXT ·wasmImport(SB),NOSPLIT,$0-4
	MOVW	$1, R0
	RET
