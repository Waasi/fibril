package models

import "regexp"

var (
	snakeName  = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	routeShape = regexp.MustCompile(`^(GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS) (/\S*)$`)

	routeParameter = regexp.MustCompile(`:\w+(<([^>]*)>)?\??|[*+]`)

	allFormats = []Format{HTML, JSON, XML}

	reservedResources = map[string]bool{
		"conventions": true,
		"deps":        true,
		"errorpages":  true,
		"fiber":       true,
		"handlers":    true,
		"internal":    true,
		"mailers":     true,
		"main":        true,
		"middlewares": true,
		"routers":     true,
		"testdata":    true,
		"types":       true,
		"vendor":      true,
		"views":       true,
	}

	reservedActions = map[string]bool{
		"constants":   true,
		"conventions": true,
		"errors":      true,
		"fiber":       true,
		"init":        true,
		"main":        true,
		"new":         true,
		"types":       true,
		"vars":        true,
		"views":       true,
	}

	buildConstraintSuffixes = map[string]bool{
		"386": true, "aix": true, "amd64": true, "android": true, "arm": true, "arm64": true,
		"darwin": true, "dragonfly": true, "freebsd": true, "illumos": true, "ios": true,
		"js": true, "linux": true, "loong64": true, "mips": true, "mips64": true,
		"mips64le": true, "mipsle": true, "netbsd": true, "openbsd": true, "plan9": true,
		"ppc64": true, "ppc64le": true, "riscv64": true, "s390x": true, "solaris": true,
		"test": true, "wasip1": true, "wasm": true, "windows": true,
	}

	conventionalActions = map[string]conventionalAction{
		"index":   {view: "Index", method: "GET"},
		"list":    {view: "Index", method: "GET"},
		"show":    {view: "Show", method: "GET", member: true},
		"get":     {view: "Show", method: "GET", member: true},
		"create":  {view: "Create", method: "POST"},
		"update":  {view: "Update", method: "PUT", member: true},
		"delete":  {view: "Delete", method: "DELETE", member: true},
		"destroy": {view: "Delete", method: "DELETE", member: true},
	}
)
