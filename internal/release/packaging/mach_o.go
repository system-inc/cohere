package release

import (
	"debug/macho"
	"fmt"
)

// machOHeaders is what a release holds a staged cohere-swift to, read from the binary itself.
type machOHeaders struct {
	// architecture is Apple's name for the processor it runs on, "arm64" or "x86_64".
	architecture string

	// minimumMacOs is the oldest macOS the loader runs it on, like "15.0", or empty when it records none.
	minimumMacOs string
}

const (
	// machOBuildVersion is `LC_BUILD_VERSION`, the load command naming the platform a binary is for and the oldest
	// release of it that runs the binary. debug/macho names it nowhere and hands its bytes over whole.
	machOBuildVersion = 0x32

	// machOPlatformMacOs is macOS among the platforms that command can name, which are iOS and the rest.
	machOPlatformMacOs = 1

	// machOSubtypeArm64 and machOSubtypeAmd64 are the processors our two Mac packages are for. The same type with
	// another subtype is `arm64e` or a newer Intel alone, which most of those Macs can't run.
	machOSubtypeArm64 = 0
	machOSubtypeAmd64 = 3

	// machOSubtypeFlags are the bits of a subtype that say something other than the processor.
	machOSubtypeFlags = 0xff000000
)

// readMachOHeaders reads the headers of the Mach-O binary at path, on any machine, since the one that packs a Mac
// package isn't always a Mac (#hhxxbsy). A universal binary, which holds one program for each processor, isn't a
// Mach-O file itself, and is refused.
func readMachOHeaders(path string) (machOHeaders, error) {
	file, openError := macho.Open(path)
	if openError != nil {
		return machOHeaders{}, fmt.Errorf("reading the Mach-O headers of %s: %w", path, openError)
	}
	defer file.Close() // Ignored: the binary was only read, so a failed close loses nothing.

	headers := machOHeaders{architecture: machOArchitecture(file.Cpu, file.SubCpu)}
	for _, load := range file.Loads {
		command := load.Raw()
		if len(command) < 16 || file.ByteOrder.Uint32(command) != machOBuildVersion ||
			file.ByteOrder.Uint32(command[8:]) != machOPlatformMacOs {
			continue
		}
		// Packed as xxxx.yy.zz, a byte each for the minor and the patch.
		version := file.ByteOrder.Uint32(command[12:])
		headers.minimumMacOs = fmt.Sprintf("%d.%d", version>>16, version>>8&0xff)
	}
	return headers, nil
}

// machOArchitecture names a processor as `lipo -archs` does for the two a package is for, and any other by its numbers.
func machOArchitecture(processor macho.Cpu, subtype uint32) string {
	switch unflagged := subtype &^ machOSubtypeFlags; {
	case processor == macho.CpuArm64 && unflagged == machOSubtypeArm64:
		return "arm64"
	case processor == macho.CpuAmd64 && unflagged == machOSubtypeAmd64:
		return "x86_64"
	default:
		return fmt.Sprintf("processor %d, subtype %d", uint32(processor), unflagged)
	}
}
