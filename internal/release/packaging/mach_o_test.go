package release

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// machOFixture is a Mach-O binary's headers and nothing after them: a 64-bit file header for the processor, then one
// `LC_BUILD_VERSION` for each platform and minimum, laid out as `<mach-o/loader.h>` gives them. The reader was held to
// lipo and vtool over real binaries when it took their place, and the rehearsals stage a real cohere-swift through it.
func machOFixture(processor macho.Cpu, subtype uint32, buildVersions ...[2]uint32) []byte {
	var file bytes.Buffer
	for _, word := range []uint32{
		macho.Magic64, uint32(processor), subtype, uint32(macho.TypeExec), uint32(len(buildVersions)),
		uint32(24 * len(buildVersions)), 0, 0,
	} {
		file.Write(binary.LittleEndian.AppendUint32(nil, word))
	}
	for _, build := range buildVersions {
		for _, word := range []uint32{machOBuildVersion, 24, build[0], build[1], 27 << 16, 0} {
			file.Write(binary.LittleEndian.AppendUint32(nil, word))
		}
	}
	return file.Bytes()
}

const (
	macOs15     = 15 << 16
	macOs27     = 27 << 16
	macOs1441   = 14<<16 | 4<<8 | 1
	iosPlatform = 2
)

func TestMachOHeadersAreReadFromTheBinary(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name string
		file []byte
		want machOHeaders
	}{
		{"arm64", machOFixture(macho.CpuArm64, 0, [2]uint32{machOPlatformMacOs, macOs15}),
			machOHeaders{"arm64", "15.0"}},
		{"x86_64, with a patch", machOFixture(macho.CpuAmd64, 3, [2]uint32{machOPlatformMacOs, macOs1441}),
			machOHeaders{"x86_64", "14.4"}},
		{"a flag beside the subtype", machOFixture(macho.CpuAmd64, 0x80000003, [2]uint32{machOPlatformMacOs, macOs15}),
			machOHeaders{"x86_64", "15.0"}},
		{"arm64e", machOFixture(macho.CpuArm64, 2, [2]uint32{machOPlatformMacOs, macOs15}),
			machOHeaders{"processor 16777228, subtype 2", "15.0"}},
		{"no minimum", machOFixture(macho.CpuArm64, 0), machOHeaders{"arm64", ""}},
		{"another platform's minimum", machOFixture(macho.CpuArm64, 0, [2]uint32{iosPlatform, macOs15}),
			machOHeaders{"arm64", ""}},
	} {
		path := filepath.Join(test.TempDir(), "binary")
		if writeError := os.WriteFile(path, testCase.file, 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		headers, readMachOHeadersError := readMachOHeaders(path)
		if readMachOHeadersError != nil || headers != testCase.want {
			test.Errorf("%s read as %+v (%v), want %+v", testCase.name, headers, readMachOHeadersError, testCase.want)
		}
	}
}

// A cohere-swift built on another machine is staged for the Mac it is for, and refused for the other, for a newer macOS
// than a release promises, for a universal binary, and when it isn't there.
func TestACohereSwiftBuiltElsewhereIsHeldToItsPackage(test *testing.T) {
	test.Parallel()

	universal := append([]byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 2}, make([]byte, 64)...)
	for _, testCase := range []struct {
		name   string
		file   []byte
		target Target
		says   string
	}{
		{"its own", machOFixture(macho.CpuArm64, 0, [2]uint32{machOPlatformMacOs, macOs15}), darwinArm64Target, ""},
		{"the other Mac's", machOFixture(macho.CpuArm64, 0, [2]uint32{machOPlatformMacOs, macOs15}), darwinAmd64Target,
			`is built for "arm64", and its package is for x86_64`},
		{"too new", machOFixture(macho.CpuArm64, 0, [2]uint32{machOPlatformMacOs, macOs27}), darwinArm64Target,
			"requires macOS 27.0"},
		{"no minimum", machOFixture(macho.CpuArm64, 0), darwinArm64Target, "records no minimum macOS"},
		{"universal", universal, darwinArm64Target, "begins with cafebabe"},
		{"missing", nil, darwinArm64Target, "taking the cohere-swift built for darwin/arm64 elsewhere"},
	} {
		built := test.TempDir()
		if testCase.file != nil {
			path := swiftBinaryPathIn(built, testCase.target)
			if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			if writeError := os.WriteFile(path, testCase.file, 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		staged := filepath.Join(test.TempDir(), SwiftBinaryFileName)
		takeSwiftBinaryError := takeSwiftBinary(built, testCase.target, staged)
		if testCase.says != "" {
			if takeSwiftBinaryError == nil || !strings.Contains(takeSwiftBinaryError.Error(), testCase.says) {
				test.Errorf("%s: want a refusal saying %q, got %v", testCase.name, testCase.says, takeSwiftBinaryError)
			}
			continue
		}
		if takeSwiftBinaryError != nil {
			test.Fatalf("%s was refused: %v", testCase.name, takeSwiftBinaryError)
		}
		// Executable whatever mode it arrived with, since an artifact directory drops the bit.
		information, statError := os.Stat(staged)
		if statError != nil || information.Mode().Perm()&0o111 == 0 {
			test.Errorf("%s was staged as %v, %v, where a package's binary is executable", testCase.name, information,
				statError)
		}
	}
}

// What BuildSwift can't honor is refused before it reads or builds anything.
func TestBuildingCohereSwiftAloneRefusesWhatItCantHonor(test *testing.T) {
	test.Parallel()

	mac := []Target{darwinArm64Target}
	for _, refused := range []struct {
		name    string
		options Options
		says    string
	}{
		{"no platform", Options{Version: stampedVersion}, "name the macOS platforms"},
		{"a platform with none", Options{Version: stampedVersion,
			Targets: []Target{{GoOperatingSystem: "linux", GoArchitecture: "amd64"}}}, "ships no cohere-swift"},
		{"a version below the first", Options{Version: "0.0.1", Targets: mac}, "below 0.1.0"},
		{"signing", Options{Version: stampedVersion, Targets: mac, Signing: Signing{Identity: "x"}}, "neither Signing"},
		{"taking one", Options{Version: stampedVersion, Targets: mac, SwiftDirectory: "x"}, "neither Signing"},
	} {
		if _, buildSwiftError := BuildSwift(refused.options); buildSwiftError == nil ||
			!strings.Contains(buildSwiftError.Error(), refused.says) {
			test.Errorf("%s: want a refusal saying %q, got %v", refused.name, refused.says, buildSwiftError)
		}
	}
	requireSwiftBuildError := requireSwiftBuild(Options{Version: stampedVersion, Targets: mac})
	if requireSwiftBuildError != nil {
		test.Errorf("a build of one Mac's cohere-swift was refused: %v", requireSwiftBuildError)
	}
}

// A build that takes its cohere-swift builds none, so a scratch directory beside it is a choice it can't honor.
func TestABuildThatTakesItsCohereSwiftRefusesAScratch(test *testing.T) {
	test.Parallel()

	answer := &givenAnswer{isContained: false}
	_, buildError := build(Options{
		ModuleDirectory:       test.TempDir(),
		OutputDirectory:       test.TempDir(),
		Version:               stampedVersion,
		SwiftDirectory:        "built",
		SwiftScratchDirectory: "scratch",
	}, answer.contains)
	if buildError == nil || !strings.Contains(buildError.Error(), "taken from built isn't built") {
		test.Errorf("want a refusal naming what was taken, got %v", buildError)
	}
}
