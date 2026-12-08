package main

import (
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetupWizardDryRunDiscoversUserAndSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix sockets and POSIX shell are required")
	}
	temporaryDir, err := os.MkdirTemp("/tmp", "soju-tui-setup-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(temporaryDir)
	// macOS aliases /tmp; installation deliberately rejects symlink ancestors.
	temporaryDir, err = filepath.EvalSymlinks(temporaryDir)
	if err != nil {
		t.Fatal(err)
	}

	socketPath := filepath.Join(temporaryDir, "admin.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	configPath := filepath.Join(temporaryDir, "soju.conf")
	config := "listen unix+admin://" + socketPath + "\n"
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	stubDir := filepath.Join(temporaryDir, "bin")
	if err := os.Mkdir(stubDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(stubDir, "id"), "#!/bin/sh\nif [ \"${1:-}\" = -u ]; then echo 0; fi\nexit 0\n")
	for _, name := range []string{"setfacl", "systemctl", "sojuctl", "chown"} {
		writeExecutable(t, filepath.Join(stubDir, name), "#!/bin/sh\nexit 0\n")
	}
	writeExecutable(t, filepath.Join(stubDir, "runuser"), "#!/bin/sh\nwhile [ \"$#\" -gt 0 ] && [ \"$1\" != -- ]; do shift; done\n[ \"$#\" -gt 0 ] || exit 1\nshift\nif [ -n \"${SOJU_TUI_TEST_EXEC_LOG:-}\" ]; then printf '%s\\n' \"$1\" >>\"$SOJU_TUI_TEST_EXEC_LOG\"; fi\nexec \"$@\"\n")
	writeExecutable(t, filepath.Join(stubDir, "stat"), "#!/bin/sh\ncase \"${2:-}\" in\n'%u') echo 0 ;;\n'%a') echo 755 ;;\n'%u:%g:%a:%h') echo 0:0:755:1 ;;\nesac\n")
	tuiBinary := filepath.Join(temporaryDir, "soju-tui")
	const sourceContents = "#!/bin/sh\nif [ \"${1:-}\" = -version ]; then echo 'test-build (abc123)'; fi\nexit 0\n"
	writeExecutable(t, tuiBinary, sourceContents)
	installPath := filepath.Join(temporaryDir, "installed", "soju-tui")

	repositoryScripts := filepath.Join(temporaryDir, "repository", "scripts")
	if err := os.MkdirAll(repositoryScripts, 0o700); err != nil {
		t.Fatal(err)
	}
	setupSource, err := os.ReadFile(filepath.Join("scripts", "setup.sh"))
	if err != nil {
		t.Fatal(err)
	}
	setupPath := filepath.Join(repositoryScripts, "setup.sh")
	writeExecutable(t, setupPath, string(setupSource))
	writeExecutable(t, filepath.Join(repositoryScripts, "grant-admin-access.sh"), "#!/bin/sh\nfor argument in \"$@\"; do\n  if [ \"$argument\" = --dry-run ]; then echo 'Dry run complete; no system files were changed.'; fi\ndone\nexit 0\n")
	command := exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--install-path", installPath,
		"--dry-run",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("setup dry run failed: %v\n%s", err, output)
	}
	text := string(output)
	for _, expected := range []string{
		"Local administrator: testadmin",
		"Admin socket:        " + socketPath,
		"Installed command:   " + installPath + " (will install)",
		"Dry run complete; no system files were changed.",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("setup output missing %q:\n%s", expected, text)
		}
	}
	if _, err := os.Stat(installPath); !os.IsNotExist(err) {
		t.Fatalf("dry run created install path %q: %v", installPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(installPath), 0o700); err != nil {
		t.Fatal(err)
	}
	const existingContents = "existing unrelated command\n"
	if err := os.WriteFile(installPath, []byte(existingContents), 0o700); err != nil {
		t.Fatal(err)
	}
	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--install-path", installPath,
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	command.Stdin = strings.NewReader("n\n")
	output, err = command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "cancelled before replacing "+installPath) {
		t.Fatalf("setup did not require replacement confirmation: %v\n%s", err, output)
	}
	contents, err := os.ReadFile(installPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != existingContents {
		t.Fatalf("cancelled setup changed existing command: %q", contents)
	}

	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--install-path", installPath,
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	command.Stdin = strings.NewReader("y\n")
	output, err = command.CombinedOutput()
	if err != nil {
		t.Fatalf("setup replacement failed: %v\n%s", err, output)
	}
	for _, expected := range []string{
		"TUI build:           test-build (abc123)",
		"Replace the existing regular file at " + installPath + " now?",
		"Installed command: " + installPath,
		"Verified installed SHA-256:",
	} {
		if !strings.Contains(string(output), expected) {
			t.Fatalf("setup replacement output missing %q:\n%s", expected, output)
		}
	}
	contents, err = os.ReadFile(installPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != sourceContents {
		t.Fatalf("installed command does not match selected source: %q", contents)
	}

	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--no-install",
		"--dry-run",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	output, err = command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Installed command:   disabled (--no-install)") {
		t.Fatalf("setup --no-install dry run failed: %v\n%s", err, output)
	}

	badManifest := filepath.Join(temporaryDir, "SHA256SUMS.bad")
	if err := os.WriteFile(badManifest, []byte(strings.Repeat("0", 64)+"  soju-tui\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	executionLog := filepath.Join(temporaryDir, "candidate-executions")
	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--checksums", badManifest,
		"--no-install",
		"--dry-run",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"), "SOJU_TUI_TEST_EXEC_LOG="+executionLog)
	output, err = command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "does not match "+badManifest) {
		t.Fatalf("setup accepted a checksum mismatch: %v\n%s", err, output)
	}
	if _, err := os.Stat(executionLog); !os.IsNotExist(err) {
		t.Fatalf("setup executed a candidate before verifying its checksum: %v", err)
	}
	goodManifest := filepath.Join(temporaryDir, "SHA256SUMS")
	digest := sha256.Sum256([]byte(sourceContents))
	if err := os.WriteFile(goodManifest, []byte(fmt.Sprintf("%x  soju-tui\n", digest)), 0o600); err != nil {
		t.Fatal(err)
	}
	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--checksums", goodManifest,
		"--no-install",
		"--dry-run",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"), "SOJU_TUI_TEST_EXEC_LOG="+executionLog)
	output, err = command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "Checksums manifest:  "+goodManifest) {
		t.Fatalf("setup rejected a valid checksum manifest: %v\n%s", err, output)
	}

	executions, err := os.ReadFile(executionLog)
	if err != nil || string(executions) != tuiBinary+"\n" {
		t.Fatalf("verified candidate version was not checked: %q %v", executions, err)
	}

	devBinary := filepath.Join(temporaryDir, "soju-tui-dev")
	writeExecutable(t, devBinary, "#!/bin/sh\nif [ \"${1:-}\" = -version ]; then echo '0.2.2-dev (abc123-dirty)'; fi\nexit 0\n")
	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", devBinary,
		"--no-install",
		"--dry-run",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	output, err = command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "development or unverifiable build") {
		t.Fatalf("setup accepted a development build without opt-in: %v\n%s", err, output)
	}
	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", devBinary,
		"--no-install",
		"--dry-run",
		"--allow-development-build",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	output, err = command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "0.2.2-dev (abc123-dirty)") {
		t.Fatalf("setup rejected an explicitly allowed development build: %v\n%s", err, output)
	}

	symlinkPath := filepath.Join(temporaryDir, "linked-command")
	if err := os.Symlink(tuiBinary, symlinkPath); err != nil {
		t.Fatal(err)
	}
	command = exec.Command(setupPath,
		"--user", "testadmin",
		"--config", configPath,
		"--sojuctl", filepath.Join(stubDir, "sojuctl"),
		"--binary", tuiBinary,
		"--install-path", symlinkPath,
		"--dry-run",
	)
	command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	output, err = command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "refusing to replace a symbolic-link install path") {
		t.Fatalf("setup did not reject a symlink install path: %v\n%s", err, output)
	}

	linkedParent := filepath.Join(temporaryDir, "linked-parent")
	if err := os.Symlink(filepath.Dir(installPath), linkedParent); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path, stat, want string }{
		{"symlink ancestor", filepath.Join(linkedParent, "nested", "soju-tui"), "", "symbolic-link install directory"},
		{"dot component", temporaryDir + "/installed/../installed/soju-tui", "", "dot components"},
		{"unowned ancestor", installPath, fmt.Sprintf("if [ \"${2:-}\" = '%%u' ] && [ \"${3:-}\" = %q ]; then echo 1000; exit 0; fi\n", temporaryDir), "must be owned by root"},
		{"writable ancestor", installPath, fmt.Sprintf("if [ \"${2:-}\" = '%%a' ] && [ \"${3:-}\" = %q ]; then echo 777; exit 0; fi\n", temporaryDir), "must not be group- or world-writable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeExecutable(t, filepath.Join(stubDir, "stat"), "#!/bin/sh\n"+tc.stat+"case \"${2:-}\" in\n'%u') echo 0 ;;\n'%a') echo 755 ;;\n'%u:%g:%a:%h') echo 0:0:755:1 ;;\nesac\n")
			command := exec.Command(setupPath, "--user", "testadmin", "--config", configPath,
				"--sojuctl", filepath.Join(stubDir, "sojuctl"), "--binary", tuiBinary,
				"--install-path", tc.path, "--dry-run")
			command.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
			output, err := command.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tc.want) {
				t.Fatalf("unsafe path accepted or wrong error: %v\n%s", err, output)
			}
		})
	}
}

func writeExecutable(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o700); err != nil {
		t.Fatal(err)
	}
}
