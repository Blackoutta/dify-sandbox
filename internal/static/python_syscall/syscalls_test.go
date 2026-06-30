package python_syscall

import (
	"os"
	"strings"
	"testing"
)

func TestAllowSyscallsIncludesWritev(t *testing.T) {
	for _, file := range []string{"syscalls_arm64.go", "syscalls_amd64.go"} {
		t.Run(file, func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "SYS_WRITEV") {
				t.Fatal("ALLOW_SYSCALLS must include SYS_WRITEV for Python buffered output")
			}
		})
	}
}
