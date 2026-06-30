package python

import (
	"os"
	"strings"
	"testing"
)

func TestBootstrapUsesRuntimeArgsAndFDs(t *testing.T) {
	bootstrap := string(sandbox_fs)

	for _, placeholder := range []string{"{{uid}}", "{{gid}}", "{{enable_network}}", "{{preload}}"} {
		if strings.Contains(bootstrap, placeholder) {
			t.Fatalf("fixed bootstrap should not contain template placeholder %s", placeholder)
		}
	}

	if !strings.Contains(bootstrap, "os.fdopen(3") {
		t.Fatal("expected bootstrap to read code from fd 3")
	}
	if !strings.Contains(bootstrap, "os.fdopen(4") {
		t.Fatal("expected bootstrap to read preload from fd 4")
	}
	if !strings.Contains(bootstrap, "uid = int(sys.argv[2])") {
		t.Fatal("expected bootstrap to read uid from argv")
	}
	if !strings.Contains(bootstrap, "enable_network = sys.argv[4] == \"1\"") {
		t.Fatal("expected bootstrap to read network option from argv")
	}
}

func TestRunnerDisablesGlibcRseqBeforeUserCode(t *testing.T) {
	source, err := os.ReadFile("python.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "GLIBC_TUNABLES=glibc.pthread.rseq=0") {
		t.Fatal("expected Python child env to disable glibc rseq")
	}

	bootstrap := string(sandbox_fs)
	if !strings.Contains(bootstrap, `os.environ.pop("GLIBC_TUNABLES", None)`) {
		t.Fatal("expected bootstrap to hide GLIBC_TUNABLES before preload/user code")
	}
	if strings.Index(bootstrap, `os.environ.pop("GLIBC_TUNABLES", None)`) > strings.Index(bootstrap, "compile(preload") {
		t.Fatal("expected GLIBC_TUNABLES to be removed before preload")
	}
}
