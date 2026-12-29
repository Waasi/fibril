package scaffold

import "strings"

func PublicWrites(routes []byte) []string {
	var entries []string
	for _, match := range registeredWrite.FindAllStringSubmatch(string(routes), -1) {
		entries = append(entries, strings.ToUpper(match[1])+" "+match[2])
	}
	return entries
}
