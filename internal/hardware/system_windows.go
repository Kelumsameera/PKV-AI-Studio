package hardware

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func systemInfo() (s System) {
	s.CPU = readString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")

	var mem struct {
		length, load                                                 uint32
		total, avail, totalPage, availPage, totalVirt, availVirt, ex uint64
	}
	mem.length = uint32(unsafe.Sizeof(mem))
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	if ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&mem))); ok != 0 {
		s.RAMBytes = mem.total
	}

	// The display adapter device class.
	const class = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, class, registry.ENUMERATE_SUB_KEYS); err == nil {
		defer k.Close()
		names, _ := k.ReadSubKeyNames(-1)
		for _, n := range names {
			if name := readString(class+`\`+n, "DriverDesc"); name != "" {
				s.GPUs = append(s.GPUs, GPU{Name: name, Driver: readString(class+`\`+n, "DriverVersion")})
			}
		}
	}
	return s
}

func readString(path, value string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(value)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}
