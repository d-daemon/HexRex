package main

import (
	"bytes"
	"strings"
	"testing"
)

func runCmd(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	code, out, errOut := runCmd("version")
	if code != 0 || out != "hexrex dev\n" || errOut != "" {
		t.Fatalf("got %d, %q, %q", code, out, errOut)
	}
}

func TestVersionExtraArgument(t *testing.T) {
	code, out, errOut := runCmd("version", "extra")
	if code != 2 || out != "" || !strings.Contains(errOut, "Usage:") {
		t.Fatalf("got %d, %q, %q", code, out, errOut)
	}
}

func TestUnknownCommand(t *testing.T) {
	code, out, errOut := runCmd("nonsense")
	if code != 2 || out != "" || !strings.Contains(errOut, `"nonsense"`) || !strings.Contains(errOut, "Usage:") {
		t.Fatalf("got %d, %q, %q", code, out, errOut)
	}
}

func TestUnknownCommandIsEscaped(t *testing.T) {
	_, _, errOut := runCmd("\x1b]11;red\x07")
	if strings.ContainsAny(errOut, "\x1b\x07") {
		t.Fatalf("control characters reached the output: %q", errOut)
	}
}

// Only wrong flags are tested here. With right ones, these commands would work
// on the home folder of whoever runs the tests.
func TestWrongFlags(t *testing.T) {
	for _, args := range [][]string{
		{"setup", "--purge"}, {"setup", "extra"}, {"setup", "--yes", "--nope"}, {"uninstall", "-y"}, {"uninstall", "--purge", "x"},
		{"doctor", "--yes"}, {"doctor", "--dry-run"}, {"doctor", "x"}, {"restore", "x"},
	} {
		code, out, errOut := runCmd(args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "Usage:") {
			t.Errorf("%v: got %d, %q, %q", args, code, out, errOut)
		}
	}
}

func TestHelpAndVersionFlags(t *testing.T) {
	for _, arg := range []string{"help", "--help", "-h", "--version"} {
		if code, out, errOut := runCmd(arg); code != 0 || out == "" || errOut != "" {
			t.Errorf("%s: %d, %q, %q", arg, code, out, errOut)
		}
	}
}
