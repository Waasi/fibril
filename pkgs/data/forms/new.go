package forms

func newEntries(texts map[string][]string) entries {
	return entries{texts: texts, counts: countItems(texts), filled: filledGroups(texts)}
}
