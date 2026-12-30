package spec

import (
	"bytes"
	"encoding/json"
	"sort"
)

// withheldName stands in for a field name that is not a plain identifier, so a secret-shaped key never reaches a path.
const withheldName = "(name withheld)"

// fallbackRule is the rule of a failing check that has no fixed rule text of its own.
const fallbackRule = "does not match the rule for this field"

// finding builds a finding of the stable code at a path, with a fixed rule.
func finding(path, rule string) Finding {
	return Finding{Code: CodeSpecInvalid, Path: path, Rule: rule}
}

// Validate reads one spec document of the user folder and returns its model, or the findings that refuse it. It is
// the long-standing name of Parse, which new code calls.
func Validate(data []byte) Result {
	return Parse(data)
}

// Parse reads one spec document of the user folder and returns its model, or the findings that refuse it. The
// document goes through three checks in order: the YAML reader, the JSON Schema, and the Go rules that compare two
// fields. A later check runs only when the earlier one passes, so each finding comes from the first layer that
// refuses the document. Parse refuses the kind of a built-in source and the catalog_id field, which only the loader
// of the embedded specs may take through ParseBundled.
func Parse(data []byte) Result {
	value, findings := parseDocument(data)
	if len(findings) == 0 {
		findings = checkSchema(value)
	}
	if len(findings) == 0 {
		model, modelFs := toModel(value)
		if len(modelFs) == 0 {
			modelFs = semanticFindings(&model)
		}
		if len(modelFs) == 0 {
			modelFs = checkCatalogIDRefused(&model)
		}
		if len(modelFs) == 0 {
			return Result{Spec: &model, Findings: nil}
		}
		findings = modelFs
	}
	return Result{Findings: sortFindings(findings), Spec: nil}
}

// ParseBundled reads one embedded spec document and returns its model, or the findings that refuse it. It runs the
// same three checks as Parse, except that it accepts the kind of a built-in source and the catalog_id field, and it
// checks the ID mapping against the built-in catalog: each catalog_id names one existing row of the same kind, once,
// and an operation that no row names stays off both surfaces. Only the loader of the embedded specs calls it: the
// embedded bytes come from go:embed, so no file, flag, or catalog field reaches the exception.
func ParseBundled(data []byte) Result {
	value, findings := parseDocument(data)
	if len(findings) == 0 {
		findings = checkSchema(value)
	}
	if len(findings) == 0 {
		model, modelFs := toModel(value)
		if len(modelFs) == 0 {
			modelFs = bundledFindings(&model)
		}
		if len(modelFs) == 0 {
			return Result{Spec: &model, Findings: nil}
		}
		findings = modelFs
	}
	return Result{Findings: sortFindings(findings), Spec: nil}
}

// bundledFindings checks a bundled spec: the shared rules that a JSON Schema cannot state, and the ID mapping
// against the built-in catalog rows.
func bundledFindings(s *Spec) []Finding {
	fs := sharedSemanticFindings(s)
	return append(fs, CheckBundledMapping(s)...)
}

// sortFindings orders findings by path and then by rule, and drops a repeat, so one document always gives one list.
func sortFindings(findings []Finding) []Finding {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Path != findings[j].Path {
			return findings[i].Path < findings[j].Path
		}
		return findings[i].Rule < findings[j].Rule
	})
	out := make([]Finding, 0, len(findings))
	for i, f := range findings {
		if i > 0 && f == findings[i-1] {
			continue
		}
		out = append(out, f)
	}
	return out
}

// toModel decodes a checked value into the model. Each number is read as a json.Number, so an integer keeps its digits.
// The model is the zero Spec when the findings refuse the value.
func toModel(value any) (Spec, []Finding) {
	raw, err := json.Marshal(value)
	if err != nil {
		return Spec{}, []Finding{finding("", "is not a value that the spec can hold")}
	}
	var spec Spec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&spec); err != nil {
		return Spec{}, []Finding{finding("", "does not fit the spec model")}
	}
	return spec, nil
}
