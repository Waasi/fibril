package forms

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

func (shape shape) compact(values map[string][]string, parent string) map[string][]string {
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
			row := shape.compact(rows[index], parent+prefix)
			if shape.isBlankRow(row, parent+prefix) {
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

func (shape shape) filledGroups(values map[string][]string) map[string]bool {
	filled := map[string]bool{}
	for name, entered := range values {
		if shape.isBlank(name, entered) {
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

func (shape shape) isBlankRow(row map[string][]string, list string) bool {
	hasOnlyCheckboxes := len(row) > 0
	for name, entered := range row {
		if !shape.isBlank(list+name, entered) {
			return false
		}
		hasOnlyCheckboxes = hasOnlyCheckboxes && shape.isCheckbox(list+name)
	}
	return !hasOnlyCheckboxes
}

func (shape shape) isBlank(name string, entered []string) bool {
	for _, text := range entered {
		if text != "" && (text != "false" || !shape.isCheckbox(name)) {
			return false
		}
	}
	return true
}

func (shape shape) isCheckbox(name string) bool {
	path := listIndex.ReplaceAllString(name, "")
	result, isKnown := shape.checkboxes[path]
	if !isKnown {
		result = isPlainBool(shape.document, path)
		shape.checkboxes[path] = result
	}
	return result
}

func isPlainBool(target reflect.Type, path string) bool {
	for name := range strings.SplitSeq(path, ".") {
		for target.Kind() == reflect.Pointer || target.Kind() == reflect.Slice {
			target = target.Elem()
		}
		if !isGroup(target) {
			return false
		}
		fields := fieldsOf(target)
		position := slices.IndexFunc(fields, func(field field) bool { return field.name == name })
		if position < 0 {
			return false
		}
		target = target.FieldByIndex(fields[position].index).Type
	}
	return target.Kind() == reflect.Bool
}

func itemName(list string, index int) string {
	return list + "[" + strconv.Itoa(index) + "]"
}
