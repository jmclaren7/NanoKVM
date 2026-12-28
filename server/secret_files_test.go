package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"NanoKVM-Server/config"
)

func TestSecretFilesOfTheServer(t *testing.T) {
	conf := &config.Config{Cert: config.Cert{Key: "/root/own.key"}, Logger: config.Logger{File: "/data/kvm.log"}}
	files := secretFiles(conf)
	for _, want := range []string{
		config.FilePath(), "/etc/kvm/pwd", "/etc/kvm/mcp.json", "/etc/kvm/application-update.json",
		"/etc/kvm/server.key", "/root/own.key", "/data/kvm.log",
	} {
		if !slices.Contains(files, want) {
			t.Errorf("%s is missing", want)
		}
	}

	conf.Logger.File = "stdout"
	if slices.Contains(secretFiles(conf), "stdout") {
		t.Error("stdout is not a file")
	}
}

func TestRestrictingContinuesAfterAFailure(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "secret")
	if err := os.WriteFile(file, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}

	// A path below a file cannot be looked at, and an empty one names nothing.
	restrictSecretFiles([]string{filepath.Join(file, "below"), "", file})
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}
