package lmacho

import (
	"debug/macho"
	"fmt"
	"strings"
)

type SubCpu = uint32
type Cpu = macho.Cpu

// IsSupportedCpu reports whether v is a known architecture flag.
func IsSupportedCpu(v string) bool {
	_, ok := cpuNameSet[v]
	return ok
}

// ToCpu returns the cputype and cpusubtype of the architecture flag v.
func ToCpu(v string) (cpu Cpu, sub SubCpu, ok bool) {
	cs, ok := cpuNameSet[v]
	if ok {
		return Cpu(cs.t), cs.s, true
	}
	return 0, 0, false
}

// SameArch reports whether the two architectures are the same.
// The capability bits of cpusubtype are ignored.
func SameArch(c1 Cpu, s1 SubCpu, c2 Cpu, s2 SubCpu) bool {
	return c1 == c2 && (s1 & ^MaskSubCpuType) == (s2 & ^MaskSubCpuType)
}

// ArchNameIfKnown returns the name of the architecture if known.
func ArchNameIfKnown(cpu Cpu, subCpu SubCpu) (string, bool) {
	cs, ok := cpuIDSet[id(uint32(cpu), subCpu)]
	if !ok {
		return "", false
	}
	return cs.v, true
}

// ToCpuString returns the name of the architecture used by -archs.
func ToCpuString(cpu Cpu, subCpu SubCpu) string {
	if v, ok := ArchNameIfKnown(cpu, subCpu); ok {
		return v
	}
	return fmt.Sprintf("unknown(%d,%d)", uint32(cpu), subCpu & ^MaskSubCpuType)
}

// ArchNameFromTypes returns the name of the architecture used by "Non-fat file" messages.
func ArchNameFromTypes(cpu Cpu, subCpu SubCpu) string {
	if v, ok := ArchNameIfKnown(cpu, subCpu); ok {
		return v
	}
	return fmt.Sprintf("cputype %d cpusubtype %d", uint32(cpu), subCpu & ^MaskSubCpuType)
}

// CpuNames returns the canonical names of known architectures.
// Aliases (e.g. i686 for pentpro) are not included.
func CpuNames() []string {
	cpus := []string{}
	for _, c := range cpuNames {
		if cpuIDSet[id(c.t, c.s)].v == c.v {
			cpus = append(cpus, c.v)
		}
	}
	return cpus
}

type cpuName struct {
	t uint32
	s uint32
	v string
}

var (
	cpuNameSet = map[string]*cpuName{}
	cpuIDSet   = map[uint64]*cpuName{}
)

func init() {
	for i := range cpuNames {
		cpuNameSet[cpuNames[i].v] = &cpuNames[i]
		id := id(cpuNames[i].t, cpuNames[i].s)
		// the first entry wins like apple lipo
		if _, ok := cpuIDSet[id]; !ok {
			cpuIDSet[id] = &cpuNames[i]
		}
	}
}

func id(t, s uint32) uint64 {
	s &= ^MaskSubCpuType
	return (uint64(t) << 32) | uint64(s)
}

// the order must be the same as apple lipo
var cpuNames = []cpuName{
	{t: uint32(TypeAny), s: SubTypeMultiple, v: "any"},
	{t: uint32(TypeAny), s: SubTypeLittleEndian, v: "little"},
	{t: uint32(TypeAny), s: SubTypeBigEndian, v: "big"},
	// 64-bit families
	{t: uint32(TypePpc64), s: SubTypePpcAll, v: "ppc64"},
	{t: uint32(TypeX86_64), s: SubTypeX86_64All, v: "x86_64"},
	{t: uint32(TypeX86_64), s: SubTypeX86_64H, v: "x86_64h"},
	{t: uint32(TypeArm64), s: SubTypeArm64All, v: "arm64"},
	// 64-bit implementations
	{t: uint32(TypePpc64), s: SubTypePpc970, v: "ppc970-64"},
	{t: uint32(TypeArm64_32), s: SubTypeArm64_32V8, v: "arm64_32"},
	{t: uint32(TypeArm64), s: SubTypeArm64E, v: "arm64e"},
	// 32-bit families
	{t: uint32(TypePpc), s: SubTypePpcAll, v: "ppc"},
	{t: uint32(TypeI386), s: SubTypeX86All, v: "i386"},
	{t: uint32(TypeMC680x0), s: SubTypeMC680x0All, v: "m68k"},
	{t: uint32(TypeHppa), s: SubTypeHppaAll, v: "hppa"},
	{t: uint32(TypeSparc), s: SubTypeSparcAll, v: "sparc"},
	{t: uint32(TypeMC88000), s: SubTypeMC88000All, v: "m88k"},
	{t: uint32(TypeI860), s: SubTypeI860All, v: "i860"},
	{t: uint32(TypeVeo), s: SubTypeVeoAll, v: "veo"},
	{t: uint32(TypeArm), s: SubTypeArmAll, v: "arm"},
	// 32-bit implementations
	{t: uint32(TypePpc), s: SubTypePpc601, v: "ppc601"},
	{t: uint32(TypePpc), s: SubTypePpc603, v: "ppc603"},
	{t: uint32(TypePpc), s: SubTypePpc603e, v: "ppc603e"},
	{t: uint32(TypePpc), s: SubTypePpc603ev, v: "ppc603ev"},
	{t: uint32(TypePpc), s: SubTypePpc604, v: "ppc604"},
	{t: uint32(TypePpc), s: SubTypePpc604e, v: "ppc604e"},
	{t: uint32(TypePpc), s: SubTypePpc750, v: "ppc750"},
	{t: uint32(TypePpc), s: SubTypePpc7400, v: "ppc7400"},
	{t: uint32(TypePpc), s: SubTypePpc7450, v: "ppc7450"},
	{t: uint32(TypePpc), s: SubTypePpc970, v: "ppc970"},
	{t: uint32(TypeI386), s: SubType486, v: "i486"},
	{t: uint32(TypeI386), s: SubType486SX, v: "i486SX"},
	{t: uint32(TypeI386), s: SubTypePent, v: "pentium"},
	{t: uint32(TypeI386), s: SubType586, v: "i586"},
	{t: uint32(TypeI386), s: SubTypePentPro, v: "pentpro"},
	{t: uint32(TypeI386), s: SubTypePentPro, v: "i686"},
	{t: uint32(TypeI386), s: SubTypePentIIM3, v: "pentIIm3"},
	{t: uint32(TypeI386), s: SubTypePentIIM5, v: "pentIIm5"},
	{t: uint32(TypeI386), s: SubTypePentium4, v: "pentium4"},
	{t: uint32(TypeMC680x0), s: SubTypeMC68030Only, v: "m68030"},
	{t: uint32(TypeMC680x0), s: SubTypeMC68040, v: "m68040"},
	{t: uint32(TypeHppa), s: SubTypeHppa7100LC, v: "hppa7100LC"},
	{t: uint32(TypeVeo), s: SubTypeVeo1, v: "veo1"},
	{t: uint32(TypeVeo), s: SubTypeVeo2, v: "veo2"},
	{t: uint32(TypeVeo), s: SubTypeVeo3, v: "veo3"},
	{t: uint32(TypeVeo), s: SubTypeVeo4, v: "veo4"},
	{t: uint32(TypeArm), s: SubTypeArmV4T, v: "armv4t"},
	{t: uint32(TypeArm), s: SubTypeArmV5TEJ, v: "armv5"},
	{t: uint32(TypeArm), s: SubTypeArmXScale, v: "xscale"},
	{t: uint32(TypeArm), s: SubTypeArmV6, v: "armv6"},
	{t: uint32(TypeArm), s: SubTypeArmV6M, v: "armv6m"},
	{t: uint32(TypeArm), s: SubTypeArmV7, v: "armv7"},
	{t: uint32(TypeArm), s: SubTypeArmV7F, v: "armv7f"},
	{t: uint32(TypeArm), s: SubTypeArmV7S, v: "armv7s"},
	{t: uint32(TypeArm), s: SubTypeArmV7K, v: "armv7k"},
	{t: uint32(TypeArm), s: SubTypeArmV7M, v: "armv7m"},
	{t: uint32(TypeArm), s: SubTypeArmV7EM, v: "armv7em"},
	{t: uint32(TypeArm), s: SubTypeArmV8MMain, v: "armv8m.main"},
	{t: uint32(TypeArm), s: SubTypeArmV8MBase, v: "armv8m.base"},
	{t: uint32(TypeArm), s: SubTypeArmV81MMain, v: "armv8.1m.main"},
	{t: uint32(TypeArm64), s: SubTypeArm64V8, v: "arm64v8"},
}

// /Library/Developer/CommandLineTools/SDKs/MacOSX.sdk/usr/include/mach/machine.h
const CPUArch64 = 0x01000000 /* 64 bit ABI */
const cpuArch64_32 = 0x02000000

const (
	TypeAny      Cpu = 0xffffffff // -1
	TypeMC680x0  Cpu = 6
	TypeX86      Cpu = 7
	TypeI386     Cpu = TypeX86
	TypeX86_64   Cpu = TypeI386 | CPUArch64
	TypeHppa     Cpu = 11
	TypeArm      Cpu = 12
	TypeArm64    Cpu = TypeArm | CPUArch64
	TypeArm64_32 Cpu = TypeArm | cpuArch64_32
	TypeMC88000  Cpu = 13
	TypeSparc    Cpu = 14
	TypeI860     Cpu = 15
	TypePpc      Cpu = 18
	TypePpc64    Cpu = TypePpc | CPUArch64
	TypeVeo      Cpu = 255
	// Deprecated: wrong value, use TypePpc64
	CTypePpc64 Cpu = TypePpc | 64
)

const MaskSubCpuType SubCpu = 0xff000000

// capability bits
const (
	SubTypeLib64              SubCpu = 0x80000000
	SubTypeArm64EVersionedABI SubCpu = 0x80000000
	SubTypeArm64EKernelABI    SubCpu = 0x40000000
)

const (
	SubTypeMultiple     SubCpu = 0xffffffff // -1
	SubTypeLittleEndian SubCpu = 0
	SubTypeBigEndian    SubCpu = 1
)

// CPU_SUBTYPE_INTEL(f, m) = f + (m << 4)
const (
	SubTypeX86All    SubCpu = 3
	SubTypeX86_64All SubCpu = 3
	SubTypeX86Arch1  SubCpu = 4
	SubTypeX86_64H   SubCpu = 8
	SubType486       SubCpu = 4
	SubType486SX     SubCpu = 4 + (8 << 4)
	SubType586       SubCpu = 5
	SubTypePent      SubCpu = 5
	SubTypePentPro   SubCpu = 6 + (1 << 4)
	SubTypePentIIM3  SubCpu = 6 + (3 << 4)
	SubTypePentIIM5  SubCpu = 6 + (5 << 4)
	SubTypePentium4  SubCpu = 10
)

const (
	SubTypeMC680x0All  SubCpu = 1
	SubTypeMC68040     SubCpu = 2
	SubTypeMC68030Only SubCpu = 3
	SubTypeHppaAll     SubCpu = 0
	SubTypeHppa7100LC  SubCpu = 1
	SubTypeMC88000All  SubCpu = 0
	SubTypeMC88110     SubCpu = 2
	SubTypeSparcAll    SubCpu = 0
	SubTypeI860All     SubCpu = 0
	SubTypeI860_860    SubCpu = 1
	SubTypeVeo1        SubCpu = 1
	SubTypeVeo2        SubCpu = 2
	SubTypeVeo3        SubCpu = 3
	SubTypeVeo4        SubCpu = 4
	SubTypeVeoAll      SubCpu = SubTypeVeo2
)

const (
	SubTypePpcAll   SubCpu = 0
	SubTypePpc601   SubCpu = 1
	SubTypePpc603   SubCpu = 3
	SubTypePpc603e  SubCpu = 4
	SubTypePpc603ev SubCpu = 5
	SubTypePpc604   SubCpu = 6
	SubTypePpc604e  SubCpu = 7
	SubTypePpc750   SubCpu = 9
	SubTypePpc7400  SubCpu = 10
	SubTypePpc7450  SubCpu = 11
	SubTypePpc970   SubCpu = 100
)

const (
	SubTypeArmAll      SubCpu = 0
	SubTypeArmV4T      SubCpu = 5
	SubTypeArmV6       SubCpu = 6
	SubTypeArmV5TEJ    SubCpu = 7
	SubTypeArmXScale   SubCpu = 8
	SubTypeArmV7       SubCpu = 9
	SubTypeArmV7F      SubCpu = 10
	SubTypeArmV7S      SubCpu = 11
	SubTypeArmV7K      SubCpu = 12
	SubTypeArmV6M      SubCpu = 14
	SubTypeArmV7M      SubCpu = 15
	SubTypeArmV7EM     SubCpu = 16
	SubTypeArmV8MMain  SubCpu = 17
	SubTypeArmV8MBase  SubCpu = 18
	SubTypeArmV81MMain SubCpu = 19
	// Deprecated: use SubTypeArmV8MMain
	SubTypeArmV8M SubCpu = SubTypeArmV8MMain
)

const (
	SubTypeArm64_32V8 SubCpu = 1
)

const (
	SubTypeArm64All SubCpu = 0
	SubTypeArm64V8  SubCpu = 1
	SubTypeArm64E   SubCpu = 2
)

type archDesc struct {
	cpu, sub uint32
	// name printed by print_arch
	name string
	// constant names printed by print_cputype
	cpuConst, subConst string
	// rawSub means print_arch compares cpusubtype without masking capability bits
	rawSub bool
	// indent of print_cputype
	indent string
}

var archDescs = func() []archDesc {
	d := func(cpu Cpu, sub SubCpu, name, cpuConst, subConst string) archDesc {
		return archDesc{cpu: uint32(cpu), sub: sub, name: name, cpuConst: cpuConst, subConst: subConst, indent: "    "}
	}
	arm := func(sub SubCpu, name, subConst string) archDesc {
		v := d(TypeArm, sub, name, "CPU_TYPE_ARM", subConst)
		v.rawSub = true
		return v
	}
	// apple lipo has a different indent for them
	armWide := func(sub SubCpu, name, subConst string) archDesc {
		v := arm(sub, name, subConst)
		v.indent = "     "
		return v
	}
	return []archDesc{
		d(TypeMC680x0, SubTypeMC680x0All, "m68k", "CPU_TYPE_MC680x0", "CPU_SUBTYPE_MC680x0_ALL"),
		d(TypeMC680x0, SubTypeMC68030Only, "m68030", "CPU_TYPE_MC680x0", "CPU_SUBTYPE_MC68030_ONLY"),
		d(TypeMC680x0, SubTypeMC68040, "m68040", "CPU_TYPE_MC680x0", "CPU_SUBTYPE_MC68040"),
		d(TypePpc, SubTypePpcAll, "ppc", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_ALL"),
		d(TypePpc, SubTypePpc601, "ppc601", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_601"),
		d(TypePpc, SubTypePpc603, "ppc603", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_603"),
		d(TypePpc, SubTypePpc603e, "ppc603e", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_603e"),
		d(TypePpc, SubTypePpc603ev, "ppc603ev", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_603ev"),
		d(TypePpc, SubTypePpc604, "ppc604", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_604"),
		d(TypePpc, SubTypePpc604e, "ppc604e", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_604e"),
		d(TypePpc, SubTypePpc750, "ppc750", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_750"),
		d(TypePpc, SubTypePpc7400, "ppc7400", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_7400"),
		d(TypePpc, SubTypePpc7450, "ppc7450", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_7450"),
		d(TypePpc, SubTypePpc970, "ppc970", "CPU_TYPE_POWERPC", "CPU_SUBTYPE_POWERPC_970"),
		d(TypePpc64, SubTypePpcAll, "ppc64", "CPU_TYPE_POWERPC64", "CPU_SUBTYPE_POWERPC_ALL"),
		d(TypePpc64, SubTypePpc970, "ppc970-64", "CPU_TYPE_POWERPC64", "CPU_SUBTYPE_POWERPC_970"),
		d(TypeVeo, SubTypeVeo1, "veo1", "CPU_TYPE_VEO", "CPU_SUBTYPE_VEO_1"),
		d(TypeVeo, SubTypeVeo2, "veo2", "CPU_TYPE_VEO", "CPU_SUBTYPE_VEO_2"),
		d(TypeVeo, SubTypeVeo3, "veo3", "CPU_TYPE_VEO", "CPU_SUBTYPE_VEO_3"),
		d(TypeVeo, SubTypeVeo4, "veo4", "CPU_TYPE_VEO", "CPU_SUBTYPE_VEO_4"),
		d(TypeMC88000, SubTypeMC88000All, "m88k", "CPU_TYPE_MC88000", "CPU_SUBTYPE_MC88000_ALL"),
		d(TypeMC88000, SubTypeMC88110, "m88k", "CPU_TYPE_MC88000", "CPU_SUBTYPE_MC88110"),
		d(TypeI386, SubTypeX86All, "i386", "CPU_TYPE_I386", "CPU_SUBTYPE_I386_ALL"),
		d(TypeI386, SubType486, "i486", "CPU_TYPE_I386", "CPU_SUBTYPE_486"),
		d(TypeI386, SubType486SX, "i486SX", "CPU_TYPE_I386", "CPU_SUBTYPE_486SX"),
		d(TypeI386, SubTypePent, "pentium", "CPU_TYPE_I386", "CPU_SUBTYPE_PENT"),
		d(TypeI386, SubTypePentPro, "pentpro", "CPU_TYPE_I386", "CPU_SUBTYPE_PENTPRO"),
		d(TypeI386, SubTypePentIIM3, "pentIIm3", "CPU_TYPE_I386", "CPU_SUBTYPE_PENTII_M3"),
		d(TypeI386, SubTypePentIIM5, "pentIIm5", "CPU_TYPE_I386", "CPU_SUBTYPE_PENTII_M5"),
		d(TypeX86_64, SubTypeX86_64All, "x86_64", "CPU_TYPE_X86_64", "CPU_SUBTYPE_X86_64_ALL"),
		d(TypeX86_64, SubTypeX86_64H, "x86_64h", "CPU_TYPE_X86_64", "CPU_SUBTYPE_X86_64_H"),
		d(TypeI860, SubTypeI860All, "i860", "CPU_TYPE_I860", "CPU_SUBTYPE_I860_ALL"),
		d(TypeI860, SubTypeI860_860, "i860", "CPU_TYPE_I860", "CPU_SUBTYPE_I860_860"),
		d(TypeHppa, SubTypeHppaAll, "hppa", "CPU_TYPE_HPPA", "CPU_SUBTYPE_HPPA_ALL"),
		d(TypeHppa, SubTypeHppa7100LC, "hppa", "CPU_TYPE_HPPA", "CPU_SUBTYPE_HPPA_7100LC"),
		d(TypeSparc, SubTypeSparcAll, "sparc", "CPU_TYPE_SPARC", "CPU_SUBTYPE_SPARC_ALL"),
		arm(SubTypeArmAll, "arm", "CPU_SUBTYPE_ARM_ALL"),
		arm(SubTypeArmV4T, "armv4t", "CPU_SUBTYPE_ARM_V4T"),
		armWide(SubTypeArmV5TEJ, "armv5", "CPU_SUBTYPE_ARM_V5TEJ"),
		armWide(SubTypeArmXScale, "xscale", "CPU_SUBTYPE_ARM_XSCALE"),
		arm(SubTypeArmV6, "armv6", "CPU_SUBTYPE_ARM_V6"),
		arm(SubTypeArmV6M, "armv6m", "CPU_SUBTYPE_ARM_V6M"),
		arm(SubTypeArmV7, "armv7", "CPU_SUBTYPE_ARM_V7"),
		arm(SubTypeArmV7F, "armv7f", "CPU_SUBTYPE_ARM_V7F"),
		arm(SubTypeArmV7S, "armv7s", "CPU_SUBTYPE_ARM_V7S"),
		arm(SubTypeArmV7K, "armv7k", "CPU_SUBTYPE_ARM_V7K"),
		arm(SubTypeArmV7M, "armv7m", "CPU_SUBTYPE_ARM_V7M"),
		arm(SubTypeArmV7EM, "armv7em", "CPU_SUBTYPE_ARM_V7EM"),
		// NOTE: apple lipo prints "armv8m.main\n" with an extra new line by print_arch. it is not reproduced.
		arm(SubTypeArmV8MMain, "armv8m.main", "CPU_SUBTYPE_ARM_V8M_MAIN"),
		arm(SubTypeArmV8MBase, "armv8m.base", "CPU_SUBTYPE_ARM_V8M_BASE"),
		arm(SubTypeArmV81MMain, "armv8.1m.main", "CPU_SUBTYPE_ARM_V8_1M_MAIN"),
		d(TypeArm64, SubTypeArm64All, "arm64", "CPU_TYPE_ARM64", "CPU_SUBTYPE_ARM64_ALL"),
		d(TypeArm64, SubTypeArm64V8, "arm64v8", "CPU_TYPE_ARM64", "CPU_SUBTYPE_ARM64_V8"),
		d(TypeArm64, SubTypeArm64E, "arm64e", "CPU_TYPE_ARM64", "CPU_SUBTYPE_ARM64E"),
		d(TypeArm64_32, SubTypeArm64_32V8, "arm64_32", "CPU_TYPE_ARM64_32", "CPU_SUBTYPE_ARM64_32_V8"),
		// NOTE: "any" is never printed by apple lipo since it compares the masked cpusubtype (0x00ffffff)
		// with CPU_SUBTYPE_MULTIPLE (-1). it is printed as an unknown architecture.
		d(TypeAny, SubTypeLittleEndian, "little", "CPU_TYPE_ANY", "CPU_SUBTYPE_LITTLE_ENDIAN"),
		d(TypeAny, SubTypeBigEndian, "big", "CPU_TYPE_ANY", "CPU_SUBTYPE_BIG_ENDIAN"),
	}
}()

func lookupArchDesc(cpu Cpu, sub SubCpu, allowRaw bool) (archDesc, bool) {
	for _, d := range archDescs {
		if d.cpu != uint32(cpu) {
			continue
		}
		if allowRaw && d.rawSub {
			if d.sub == sub {
				return d, true
			}
			continue
		}
		if d.sub&^MaskSubCpuType == sub&^MaskSubCpuType {
			return d, true
		}
	}
	return archDesc{}, false
}

// PrintArch returns the name of the architecture used by -info and -detailed_info.
func PrintArch(cpu Cpu, sub SubCpu) string {
	if d, ok := lookupArchDesc(cpu, sub, true); ok {
		return d.name
	}
	return fmt.Sprintf("(cputype (%d) cpusubtype (%d))", int32(cpu), sub & ^MaskSubCpuType)
}

// PrintCpuType returns the cputype, cpusubtype and capabilities lines used by -detailed_info.
func PrintCpuType(cpu Cpu, rawSub SubCpu) string {
	var b strings.Builder
	// print_cputype masks the capability bits before comparing
	if d, ok := lookupArchDesc(cpu, rawSub, false); ok {
		fmt.Fprintf(&b, "%scputype %s\n%scpusubtype %s\n", d.indent, d.cpuConst, d.indent, d.subConst)
	} else {
		fmt.Fprintf(&b, "    cputype (%d)\n    cpusubtype cpusubtype (%d)\n", int32(cpu), rawSub & ^MaskSubCpuType)
	}

	switch {
	case (cpu == TypeX86_64 || cpu == TypePpc64) && rawSub&MaskSubCpuType == SubTypeLib64:
		b.WriteString("    capabilities CPU_SUBTYPE_LIB64\n")
	case cpu == TypeArm64 && rawSub&SubTypeArm64EVersionedABI != 0:
		b.WriteString("    capabilities PTR_AUTH_VERSION")
		if rawSub&SubTypeArm64EKernelABI != 0 {
			b.WriteString(" KERNEL")
		} else {
			b.WriteString(" USERSPACE")
		}
		// NOTE: apple lipo evaluates `rawsubtype & CPU_SUBTYPE_ARM64E_KERNEL_ABI_MASK >> 24`
		// and `>>` has higher precedence than `&`.
		fmt.Fprintf(&b, " %d\n", rawSub&(SubTypeArm64EKernelABI>>24))
	default:
		fmt.Fprintf(&b, "    capabilities 0x%x\n", (rawSub&MaskSubCpuType)>>24)
	}
	return b.String()
}
