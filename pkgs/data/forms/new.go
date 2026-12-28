package forms

import "github.com/waasi/fibril/pkgs/data"

func newEntries(texts map[string][]string) entries {
	return entries{texts: texts, counts: countItems(texts), filled: filledGroups(texts)}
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
