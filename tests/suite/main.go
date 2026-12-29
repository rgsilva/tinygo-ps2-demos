// The ps2go test suite. Build with `make tests`, run with `make check`.
package main

import "github.com/rgsilva/ps2go/harness"

func main() {
	cases := []harness.Case{
		{Name: "hello", Fn: hello},
		{Name: "gc-floor", Fn: testGCFloor},
		// Early: stacks are scanned conservatively, and words the later cases
		// leave behind (deep frames of the big-number and certificate code)
		// pin dead buffers, which is not what this case measures.
		{Name: "gc-reclaim", Fn: testGCReclaim},
		{Name: "strings", Fn: testStrings},
		{Name: "slices-maps", Fn: testSlicesMaps},
		{Name: "interfaces-closures", Fn: testInterfacesClosures},
		{Name: "int64-mul", Fn: testInt64Mul},
		{Name: "int64-div", Fn: testInt64Div},
		{Name: "select-cmov", Fn: testSelect},
		{Name: "float32-compare", Fn: testFloat32Compare},
		{Name: "float64-compare", Fn: testFloat64Compare},
		{Name: "float32-arith", Fn: testFloat32Arith},
		{Name: "float64-arith", Fn: testFloat64Arith},
		{Name: "float-int-conv", Fn: testFloatIntConv},
		{Name: "atomics", Fn: testAtomics},
		{Name: "cgo-abi", Fn: testCgoABI},
		{Name: "cgo-cfile", Fn: testCFile},
		{Name: "embed", Fn: testEmbed},
		{Name: "irx-load", Fn: testIRX},
		{Name: "rtc", Fn: testRTC},
		{Name: "rtc-after-iop-reset", Fn: testRTCAfterIOPReset},
		{Name: "math-rand", Fn: testMathRand},
		{Name: "memory-layout", Fn: testMemoryLayout},
		{Name: "libc-heap-cap", Fn: testLibcHeapCap},
		{Name: "json-marshal-struct", Fn: testMarshalStruct},
		{Name: "json-unmarshal-struct", Fn: testUnmarshalStruct},
		{Name: "json-unmarshal-interface", Fn: testUnmarshalInterface},
		{Name: "json-unmarshal-map-slice", Fn: testUnmarshalMapSlice},
		{Name: "json-custom-marshaler", Fn: testCustomMarshaler},
		{Name: "json-decoder-stream", Fn: testDecoderStream},
		{Name: "json-indent", Fn: testIndent},
		{Name: "reflect-basics", Fn: testReflectBasics},
		{Name: "big-arith", Fn: testBigArith},
		{Name: "big-perf", Fn: testBigPerf},
		{Name: "crypto-symmetric", Fn: testCryptoSymmetric},
		{Name: "crypto-ecdh", Fn: testCryptoECDH},
		{Name: "crypto-signatures", Fn: testCryptoSignatures},
		{Name: "crypto-x509", Fn: testCryptoX509},
		{Name: "gs-layout", Fn: testGsLayout},
		{Name: "gs-registers", Fn: testGsRegisters},
		{Name: "gskit-alloc", Fn: testGsKitAlloc},
		{Name: "gc-stress", Fn: testGCStress},
		{Name: "memstats", Fn: testMemStats},
		{Name: "gc-roots", Fn: testGCRoots},
		{Name: "gc-large", Fn: testGCLarge},
		{Name: "gc-natural", Fn: testGCNatural},
		{Name: "gc-finalizer", Fn: testGCFinalizer},
		{Name: "gc-sweep-time", Fn: testGCSweepTime},
		{Name: "gc-interior-pointers", Fn: testGCInteriorPointers},
	}
	cases = append(cases,
		harness.Case{Name: "timer", Fn: testTimer},
		harness.Case{Name: "interrupts", Fn: testInterrupts},
		harness.Case{Name: "panic-recover", Fn: testRecover},
		// Goroutines (tasks scheduler).
		harness.Case{Name: "goroutines", Fn: testGoroutines},
		harness.Case{Name: "channels", Fn: testChannels},
		harness.Case{Name: "sleep-goroutines", Fn: testSleepGoroutines},
		harness.Case{Name: "timers", Fn: testTimers},
		harness.Case{Name: "gc-goroutine-stacks", Fn: testGCGoroutineStacks},
		harness.Case{Name: "callee-saved", Fn: testCalleeSaved},
		harness.Case{Name: "producer-consumer", Fn: testProducerConsumer},
	)
	harness.Run(cases)
}

func hello() error {
	harness.Log("hello from ps2go")
	return nil
}
