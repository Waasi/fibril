package forms

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

func compact(values map[string][]string) map[string][]string {
	result := map[string][]string{}
	lists := map[string]map[int]map[string][]string{}
	for name, entered := range values {
		parts := listItem.FindStringSubmatch(name)
		if parts == nil {
			if !strings.Contains(name, "[") {
				result[name] = entered
			}
			continue
		}
		index, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}
		if lists[parts[1]] == nil {
			lists[parts[1]] = map[int]map[string][]string{}
		}
		if lists[parts[1]][index] == nil {
			lists[parts[1]][index] = map[string][]string{}
		}
		lists[parts[1]][index][parts[3]] = entered
	}
	for prefix, rows := range lists {
		position := 0
		for _, index := range slices.Sorted(maps.Keys(rows)) {
			row := compact(rows[index])
			if isBlank(row) {
				continue
			}
			for rest, entered := range row {
				result[itemName(prefix, position)+rest] = entered
			}
			position++
		}
	}
	return result
}

func countItems(values map[string][]string) map[string]int {
	counts := map[string]int{}
	for name := range values {
		for start := 0; ; {
			open := strings.IndexByte(name[start:], '[')
			if open < 0 {
				break
			}
			open += start
			length := strings.IndexByte(name[open:], ']')
			if length < 0 {
				break
			}
			if index, err := strconv.Atoi(name[open+1 : open+length]); err == nil {
				counts[name[:open]] = max(counts[name[:open]], index+1)
			}
			start = open + length
		}
	}
	return counts
}

func filledGroups(values map[string][]string) map[string]bool {
	filled := map[string]bool{}
	for name, entered := range values {
		if isBlank(map[string][]string{name: entered}) {
			continue
		}
		for index, char := range name {
			if char == '.' {
				filled[name[:index]] = true
			}
		}
	}
	return filled
}

func isBlank(values map[string][]string) bool {
	for _, entered := range values {
		for _, text := range entered {
			if text != "" && text != "false" {
				return false
			}
		}
	}
	return true
}

func itemName(list string, index int) string {
	return list + "[" + strconv.Itoa(index) + "]"
}
