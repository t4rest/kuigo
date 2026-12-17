//go:build !darwin || !cgo

package terminal

import (
	"os"
	"strconv"
)

func currentDirectory(pid int) string {
	path, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	return path
}
