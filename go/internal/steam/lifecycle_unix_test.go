//go:build unix

package steam

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestShutdownMustVerifyExit(t *testing.T) {
	if err := finishShutdown(func() bool { return true }, func(time.Duration) {}, func() error { return errors.New("kill failed") }); err == nil {
		t.Fatal("reported running client stopped")
	}
	running := true
	if err := finishShutdown(func() bool { return running }, func(time.Duration) {}, func() error { running = false; return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestRelaunchRetainsCapturedEnvironment(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux shell launcher")
	}
	t.Setenv("TEST_SUITE_RUN", "")
	t.Setenv("PSTESTS", "")
	dir := t.TempDir()
	t.Setenv("MILLENNIUM_STATE_DIR", dir)
	result := filepath.Join(dir, "result")
	sentinel := filepath.Join(dir, "must-not-exist")
	argv := []string{"-srt-logger-opened", "space arg", "quote'arg", "$(touch " + sentinel + ")", "; touch " + sentinel + " #", ""}
	var quoted []string
	for _, arg := range argv {
		quoted = append(quoted, shellQuote(arg))
	}
	display := ":42's display"
	logFolder := "custom logs' folder"
	exe := filepath.Join(dir, "steam")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s\\000' \"$DISPLAY\" \"$STEAM_RUNTIME_LOGGER\" \"$STEAM_CLIENT_LOG_FOLDER\" \"$@\" > "+shellQuote(result)+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DISPLAY", "outer")
	name, home, err := TargetUser()
	if err != nil {
		t.Fatal(err)
	}
	state := RelaunchStateFile(name, home)
	if err := writeRelaunchEnv(state, map[string]string{"DISPLAY": display, "STEAM_RUNTIME_LOGGER": "0", "STEAM_CLIENT_LOG_FOLDER": logFolder}, strings.Join(quoted, " "), false); err != nil {
		t.Fatal(err)
	}
	attempted, err := relaunchFromState(name, home, runSteamCmdWithEnv)
	if !attempted || err != nil {
		t.Fatalf("relaunch %v %v", attempted, err)
	}
	expected := strings.Join(append([]string{display, "0", logFolder}, argv[1:]...), "\x00") + "\x00"
	if b, err := os.ReadFile(result); err != nil || string(b) != expected {
		t.Fatalf("captured environment/arguments lost: %q %v", b, err)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("captured arguments executed as shell commands", err)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatal("successful relaunch retained state")
	}
	if err := writeRelaunchEnv(state, map[string]string{}, "", false); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir) // Steam exists, but no shell/runuser: dispatch fails safely.
	if _, err := relaunchFromState(name, home, runSteamCmdWithEnv); err == nil {
		t.Fatal("missing launcher reported success")
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("failed relaunch lost recovery state")
	}
}

func TestLauncherFailureAndReadiness(t *testing.T) {
	failure := errors.New("launcher rejected executable")
	done := make(chan error, 1)
	done <- failure
	if err := waitForSteamStart(done, func() bool { return false }, time.Second); !errors.Is(err, failure) {
		t.Fatalf("lost launch error: %v", err)
	}
	exited := make(chan error, 1)
	exited <- nil
	if err := waitForSteamStart(exited, func() bool { return false }, time.Millisecond); err == nil {
		t.Fatal("launcher exit without Steam reported success")
	}
	if err := waitForSteamStart(make(chan error), func() bool { return true }, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestFailedExecutableRetainsRelaunchState(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux launcher")
	}
	t.Setenv("TEST_SUITE_RUN", "")
	dir := t.TempDir()
	t.Setenv("MILLENNIUM_STATE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "steam"), []byte("#!/nonexistent/interpreter\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	name, home, err := TargetUser()
	if err != nil {
		t.Fatal(err)
	}
	state := RelaunchStateFile(name, home)
	if err := writeRelaunchEnv(state, nil, "", false); err != nil {
		t.Fatal(err)
	}
	// Execute the same command synchronously to make the dispatch failure
	// deterministic even when an unrelated host Steam process is running.
	if _, err := relaunchFromState(name, home, runSteamCmdWithEnv); err == nil {
		t.Fatal("invalid executable reported successful relaunch")
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("lost failed relaunch state")
	}
}

func TestCaptureEnvPreservesEmptyArguments(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux proc capture")
	}
	root := t.TempDir()
	t.Setenv("MOCK_PROC", root)
	t.Setenv("MILLENNIUM_STATE_DIR", t.TempDir())
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "pgrep"), []byte("#!/bin/sh\nprintf '4242\\n'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	process := filepath.Join(root, "4242")
	if err := os.Mkdir(process, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(process, "cmdline"), []byte("steam\x00-srt-logger-opened\x00\x00"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(process, "environ"), []byte("DISPLAY=:fixture\x00STEAM_RUNTIME_LOGGER=0\x00STEAM_CLIENT_LOG_FOLDER=custom-logs\x00"), 0644); err != nil {
		t.Fatal(err)
	}
	name, home, err := TargetUser()
	if err != nil {
		t.Fatal(err)
	}
	if err := CaptureEnv(name, home); err != nil {
		t.Fatal(err)
	}
	vals, err := ParseRelaunchEnv(RelaunchStateFile(name, home))
	if err != nil {
		t.Fatal(err)
	}
	if vals["STEAM_RUNTIME_LOGGER"] != "0" || vals["STEAM_CLIENT_LOG_FOLDER"] != "custom-logs" {
		t.Fatal("logging preferences lost in capture")
	}
	if got, want := vals["STEAM_ARGS"], "'-srt-logger-opened' '' "; got != want {
		t.Fatalf("args=%q, want %q", got, want)
	}
}

func TestMalformedRelaunchArgumentsPreserveState(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux relaunch arguments")
	}
	t.Setenv("MILLENNIUM_STATE_DIR", t.TempDir())
	name, home, err := TargetUser()
	if err != nil {
		t.Fatal(err)
	}
	state := RelaunchStateFile(name, home)
	if err := writeRelaunchEnv(state, nil, "'unterminated", false); err != nil {
		t.Fatal(err)
	}
	called := false
	attempted, err := relaunchFromState(name, home, func(string, string, map[string]string) error { called = true; return nil })
	if err == nil || attempted || called {
		t.Fatalf("malformed state launched: %v %v %v", attempted, called, err)
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("lost recovery state", err)
	}
}

func TestSteamLaunchScriptOutsideUnitIsDirect(t *testing.T) {
	got := steamLaunchScript("steam -silent", map[string]string{"DISPLAY": ":0"}, false)
	if got != "exec env DISPLAY=':0' steam -silent" {
		t.Fatalf("unexpected direct launch script: %s", got)
	}
}

func TestSteamLaunchScriptLeavesSystemdUnit(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("needs /bin/sh")
	}
	tests := []struct {
		name      string
		busUp     bool
		steamExit int
		want      string
	}{
		{name: "scoped when user manager is reachable", busUp: true, want: "systemd-run steam -silent\n"},
		{name: "direct when user manager is unreachable", busUp: false, want: "steam -silent\n"},
		{name: "steam failure after scoped launch does not relaunch", busUp: true, steamExit: 3, want: "systemd-run steam -silent\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := t.TempDir()
			logFile := filepath.Join(bin, "calls.log")
			busExit := "1"
			if tt.busUp {
				busExit = "0"
			}
			writeScript := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeScript("systemctl", "exit "+busExit+"\n")
			// systemd-run --scope execs the command after registering the scope.
			writeScript("systemd-run", "printf 'systemd-run ' >>\"$CALLS\"\nwhile [ \"$1\" != -- ]; do shift; done\nshift\nexec \"$@\"\n")
			writeScript("steam", "echo \"steam $*\" >>\"$CALLS\"\nexit "+strconv.Itoa(tt.steamExit)+"\n")

			script := steamLaunchScript("steam -silent", nil, true)
			cmd := exec.Command("/bin/sh", "-c", script)
			cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "CALLS=" + logFile}
			err := cmd.Run()
			var exitErr *exec.ExitError
			if tt.steamExit == 0 && err != nil || tt.steamExit != 0 && (!errors.As(err, &exitErr) || exitErr.ExitCode() != tt.steamExit) {
				t.Fatalf("launch exit: %v", err)
			}
			got, err := os.ReadFile(logFile)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("calls %q, want %q", got, tt.want)
			}
		})
	}
}
