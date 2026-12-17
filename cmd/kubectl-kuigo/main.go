// kubectl-kuigo is a standalone kubectl plugin. It does not replace kubectl-kui.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/t4rest/kuigo/internal/modules/commands"
	"github.com/t4rest/kuigo/internal/modules/launcher"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "kubectl kuigo:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if _, err := commands.LaunchInput(args); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, err = filepath.EvalSymlinks(self)
	if err != nil {
		return err
	}
	bundle := os.Getenv("KUIGO_APP")
	if bundle == "" {
		bundle = filepath.Join(filepath.Dir(self), "kuigo.app")
		if _, err := os.Stat(bundle); os.IsNotExist(err) {
			bundle = "/Applications/KuiGo.app"
		}
	}
	path := filepath.Join(bundle, "Contents", "MacOS", "kuigo")
	cmd := exec.Command(path, append([]string{launcher.Flag}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot launch KuiGo from %s. Set KUIGO_APP to the app bundle: %w", bundle, err)
	}
	return cmd.Process.Release()
}
