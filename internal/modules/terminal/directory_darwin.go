//go:build darwin && cgo

package terminal

/*
#include <libproc.h>
#include <string.h>
static int shell_dir(int pid, char *path) {
    struct proc_vnodepathinfo info;
    if (proc_pidinfo(pid, PROC_PIDVNODEPATHINFO, 0, &info, sizeof(info)) != sizeof(info)) return 0;
    strlcpy(path, info.pvi_cdir.vip_path, MAXPATHLEN);
    return 1;
}
*/
import "C"

// Read the shell process's directory without parsing prompts or injecting commands.
func currentDirectory(pid int) string {
	var path [C.MAXPATHLEN]C.char
	if C.shell_dir(C.int(pid), &path[0]) == 0 {
		return ""
	}
	return C.GoString(&path[0])
}
