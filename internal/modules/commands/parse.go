package commands

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

var usage = errors.New("use kubectl get RESOURCE [NAME] [--context NAME] [-n NAMESPACE | -A] [-l SELECTOR] [-o json|yaml | -w] or kubectl logs POD [-c CONTAINER] [-p | -f] [--tail=N]")

var resources = map[string]string{
	"pods": "pods", "po": "pods", "pod": "pods",
	"deployments": "deployments", "deploy": "deployments", "deployment": "deployments",
	"services": "services", "service": "services", "svc": "services",
	"namespaces": "namespaces", "namespace": "namespaces", "ns": "namespaces",
	"nodes": "nodes", "node": "nodes", "no": "nodes",
}

var selector = regexp.MustCompile(`^[a-zA-Z0-9_.!/,()=<> -]+$`)

// Support quoted selectors and context names without evaluating shell syntax.
func words(input string) ([]string, error) {
	var args []string
	var word strings.Builder
	var quote rune
	for _, r := range input {
		switch {
		case r == '\n' || r == '\r' || r == 0:
			return nil, usage
		case quote != 0:
			if quote == r {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if word.Len() > 0 {
				args = append(args, word.String())
				word.Reset()
			}
		default:
			word.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote")
	}
	if word.Len() > 0 {
		args = append(args, word.String())
	}
	return args, nil
}

func parse(args []string, defaults kubernetes.Scope) (kubernetes.Query, error) {
	var q kubernetes.Query
	if len(args) < 3 || (args[0] != "kubectl" && args[0] != "k") {
		return q, usage
	}
	var positional []string
	var logs kubernetes.LogOptions
	var tailSet bool
	for args = args[1:]; len(args) > 0; {
		arg := args[0]
		args = args[1:]
		if !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		switch arg {
		case "-w", "--watch":
			if q.Watch {
				return q, usage
			}
			q.Watch = true
			continue
		case "-p", "--previous":
			if logs.Previous {
				return q, usage
			}
			logs.Previous = true
			continue
		case "-f", "--follow":
			if logs.Follow {
				return q, usage
			}
			logs.Follow = true
			continue
		case "-A", "--all-namespaces":
			if q.Namespace != "" {
				return q, usage
			}
			q.Namespace = kubernetes.AllNamespaces
			continue
		}
		flag, value, hasValue := strings.Cut(arg, "=")
		if !hasValue {
			if len(args) == 0 || strings.HasPrefix(args[0], "-") {
				return q, usage
			}
			value, args = args[0], args[1:]
		}
		switch flag {
		case "-c", "--container":
			if logs.Container != "" || !kubernetes.ValidNamespace(value) {
				return q, usage
			}
			logs.Container = value
		case "--tail":
			n, err := strconv.Atoi(value)
			if tailSet || err != nil || n < 1 || n > 10000 {
				return q, usage
			}
			logs.Tail, tailSet = n, true
		case "--context":
			if q.Context != "" || !kubernetes.ValidContext(value) || strings.ContainsAny(value, ";&|`$<>()") {
				return q, usage
			}
			q.Context = value
		case "-n", "--namespace":
			if q.Namespace != "" || !kubernetes.ValidNamespace(value) {
				return q, usage
			}
			q.Namespace = value
		case "-o", "--output":
			if q.Format != "" || (value != "yaml" && value != "json") {
				return q, usage
			}
			q.Format = value
		case "-l", "--selector":
			if q.Selector != "" || strings.HasPrefix(value, "-") || !selector.MatchString(value) {
				return q, usage
			}
			q.Selector = value
		default:
			return q, usage
		}
	}
	if len(positional) == 2 && positional[0] == "logs" {
		if q.Watch || q.Selector != "" || q.Format != "" || logs.Previous && logs.Follow {
			return q, usage
		}
		q.Logs = &logs
		name := strings.TrimPrefix(positional[1], "pod/")
		if !kubernetes.ValidName(name) {
			return q, usage
		}
		positional = []string{"get", "pods", name}
	} else if logs != (kubernetes.LogOptions{}) {
		return q, usage
	}
	if len(positional) < 2 || len(positional) > 3 || positional[0] != "get" {
		return q, usage
	}
	kind, name, joined := strings.Cut(positional[1], "/")
	q.Resource = resources[kind]
	if q.Resource == "" {
		return q, errors.New("choose pods, services, deployments, namespaces or nodes")
	}
	if q.Watch && (q.Resource != "pods" || q.Format != "") {
		return q, errors.New("watch supports pod tables only. Try k get pods -w")
	}
	if len(positional) == 3 {
		if joined {
			return q, usage
		}
		name = positional[2]
	}
	if (joined || name != "") && (!kubernetes.ValidName(name) || q.Selector != "") {
		return q, usage
	}
	q.Name = name
	q.Directory = defaults.Directory
	if q.Context == "" {
		q.Context = defaults.Context
	}
	if q.Namespace == "" && q.Context == defaults.Context {
		q.Namespace = defaults.Namespace
	}
	if kubernetes.ClusterScoped(q.Resource) {
		q.Namespace = ""
	}
	if q.Name != "" && q.Namespace == kubernetes.AllNamespaces {
		return q, errors.New("select a single namespace for a named resource")
	}
	return q, nil
}
