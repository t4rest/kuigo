package commands

import (
	"errors"
	"strings"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

// LaunchInput accepts the same read operations as the graphical prompt.
// Requote each argv item for words, including a selector containing spaces.
func LaunchInput(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if _, err := parse(append([]string{"kubectl"}, args...), kubernetes.Scope{}); err != nil {
		return "", err
	}
	words := []string{"kubectl"}
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, "\x00\r\n") {
			return "", errors.New("invalid argument")
		}
		if strings.ContainsAny(arg, " \t'\"") {
			arg = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		}
		words = append(words, arg)
	}
	return strings.Join(words, " "), nil
}
