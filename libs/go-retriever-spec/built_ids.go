package spec

// The fixed rules of a built ID field. Each names the broken rule, never a value.
const (
	// ruleBuiltSource refuses a field that reads more than one key: one pointer or one built key, never two.
	ruleBuiltSource = "names more than one of pointer, project_key, issue_id, collection_id, and browse_url"
	// ruleBuiltScalar refuses a built field with a scalar keyword of its own: no fallback pointer, no format, and
	// no converter.
	ruleBuiltScalar = "is a built field with a scalar keyword"
)

// CheckBuiltFields returns the findings of the built ID fields of a spec model: a field reads one key only, and a
// built field takes no fallback pointer, format, or converter of its own. The schema states the same shape for
// documents. The validation and the engine constructor both call it, so a model built by hand meets the same
// refusals as a document. Each finding names the field path and a fixed rule. The fields of each list of a merge
// meet the same rules at their own path, and so does each sub-field of a nested record.
func CheckBuiltFields(s *Spec) []Finding {
	return checkEachField(s, checkBuiltField)
}

// checkBuiltField checks one response field for the built ID rules. A scalar field without a built key passes, and
// so do an object field and a bool-map field; only the sub-fields of an object field are checked for the same rules
// at their dotted path.
func checkBuiltField(pointer string, field Field) []Finding {
	if field.Object != nil {
		return checkFieldSet(pointer+"/object", field.Object, checkBuiltField)
	}
	if field.BoolMap {
		return nil
	}
	if builtSources(field) > 1 {
		return []Finding{finding(pointer, ruleBuiltSource)}
	}
	if isBuilt(field) && (field.FallbackPointer != "" || field.Format != "" || field.Convert != "") {
		return []Finding{finding(pointer, ruleBuiltScalar)}
	}
	return nil
}

// builtSources returns how many of the pointer and the built keys a field sets.
func builtSources(field Field) int {
	sources := 0
	for _, source := range []string{field.Pointer, field.ProjectKey, field.IssueID, field.CollectionID, field.BrowseURL} {
		if source != "" {
			sources++
		}
	}
	return sources
}

// isBuilt reports whether a field builds an ID from a key instead of reading its value at a pointer.
func isBuilt(field Field) bool {
	return field.ProjectKey != "" || field.IssueID != "" || field.CollectionID != "" || field.BrowseURL != ""
}
