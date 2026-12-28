package main

import "regexp"

var pingerDependency = regexp.MustCompile(`(?m)^\s+Pinger\s+Pinger$`)
