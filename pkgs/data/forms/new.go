package forms

import (
	"reflect"

	"github.com/waasi/fibril/pkgs/data"
)

func newShape(document reflect.Type) shape {
	return shape{document: document, checkboxes: map[string]bool{}}
}

func newEntries(texts map[string][]string, shape shape) entries {
	return entries{texts: texts, counts: countItems(texts), filled: shape.filledGroups(texts)}
}

func newState(values entries, problems data.FieldErrors) State {
	state := State{values: values, errors: problems, messages: map[string]string{}}
	for _, problem := range state.Problems() {
		if earlier := state.messages[problem.Field]; earlier != "" {
			problem.Message = earlier + " " + problem.Message
		}
		state.messages[problem.Field] = problem.Message
	}
	return state
}
