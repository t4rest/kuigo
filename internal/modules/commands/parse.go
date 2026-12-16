package commands

import (
	"errors"
	"regexp"
	"strings"

	"github.com/t4rest/kuigo/internal/modules/kubernetes"
)

var usage = errors.New("use kubectl get RESOURCE [NAME] [--context NAME] [-n NAMESPACE | -A] [-l SELECTOR] [-o json|yaml]")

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
	for args = args[1:]; len(args) > 0; {
		arg := args[0]
		args = args[1:]
		if !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		if arg == "-A" || arg == "--all-namespaces" {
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
	if len(positional) < 2 || len(positional) > 3 || positional[0] != "get" {
		return q, usage
	}
	kind, name, joined := strings.Cut(positional[1], "/")
	q.Resource = resources[kind]
	if q.Resource == "" {
		return q, errors.New("choose pods, services, deployments, namespaces or nodes")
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
