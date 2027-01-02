package unit_test

import (
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// requireFindingsNamePathAndRule fails unless the check returned at least one finding and every finding names a field
// path and a fixed rule.
func requireFindingsNamePathAndRule(findings []spec.Finding) error {
	if len(findings) == 0 {
		return errors.New("the check returns no finding; want at least one")
	}
	for _, f := range findings {
		if f.Path == "" || f.Rule == "" {
			return fmt.Errorf("finding %+v names no path or no rule", f)
		}
	}
	return nil
}

// modelOf returns the model that the loader built, which a scenario then changes in code.
func modelOf(result spec.Result) (*spec.Spec, error) {
	if result.Spec == nil {
		return nil, fmt.Errorf("the spec is refused:\n%s", text(result))
	}
	return result.Spec, nil
}

// brokenModels are the changes in code that each break one rule of the bundled example, as the Examples name them.
func brokenModels() map[string]func(*spec.Spec) {
	return map[string]func(*spec.Spec){
		"a tree with a max_depth above 64": func(model *spec.Spec) {
			model.Operations[0].Response.Tree = &spec.Tree{
				Children: "/children", ParentField: "parent", DepthField: "depth", MaxDepth: 65,
			}
		},
		"a merge with a list count out of its range": func(model *spec.Spec) {
			model.Operations[0].Response.Merge = &spec.Merge{
				LabelField: "source", Lists: []spec.MergeList{{Items: "/a", Label: "a", Fields: nil}},
			}
		},
		"a nested record with 33 sub-fields": func(model *spec.Spec) {
			object := make(map[string]spec.Field, 33)
			for i := range 33 {
				object[fmt.Sprintf("f%02d", i)] = spec.Field{Pointer: "/x"}
			}
			model.Operations[0].Response.Fields["user"] = spec.Field{Object: object}
		},
		"a merge pair in a response shape": func(model *spec.Spec) {
			model.Operations[0].Response.Merge = &spec.Merge{LabelField: "source", Lists: []spec.MergeList{
				{Items: "/a", Label: "a", Fields: nil}, {Items: "/b", Label: "b", Fields: nil},
			}}
		},
	}
}

// modelChecks are the exported checks of a model, as the feature names them.
func modelChecks() map[string]func(*spec.Spec) []spec.Finding {
	return map[string]func(*spec.Spec) []spec.Finding{
		"the access matrix check":   spec.CheckAccessMatrix,
		"the tree check":            spec.CheckTree,
		"the merge check":           spec.CheckMerge,
		"the object field check":    spec.CheckObjectFields,
		"the response shape check":  spec.CheckResponseShape,
		"the bundled mapping check": spec.CheckBundledMapping,
	}
}

// registerModelSteps binds the steps of the checks of a model built in code.
func (w *world) registerModelSteps(bind *bddsuite.Binder) {
	bind.Given(`^a spec model whose one operation is labelled admin and sent with method GET$`,
		w.changedModel(func(model *spec.Spec) {
			model.Operations[0].Access = "admin"
			model.Operations[0].Method = "GET"
		}))
	bind.Given(`^a spec model whose one operation is a read over POST with no body$`,
		w.changedModel(func(model *spec.Spec) {
			model.Operations[0].Method = "POST"
			model.Operations[0].ReadOverPost = true
			model.Operations[0].Body = nil
		}))
	bind.Given(`^a spec model whose field id sets a fallback pointer and no pointer$`,
		w.changedModel(func(model *spec.Spec) {
			model.Operations[0].Response.Fields["id"] = spec.Field{FallbackPointer: "/other"}
		}))
	bind.Given(`^a spec model that breaks (.+)$`, w.brokenModel)
	bind.Given(`^the spec model of the bundled example connector spec$`, w.changedModel(func(*spec.Spec) {}))
	bind.Given(`^a bundled spec model whose operations break the catalog mapping rule$`, w.brokenMapping)
	bind.When(`^the caller runs (the [a-z ]+ check)$`, w.runCheck)
	bind.Then(`^the check returns one finding$`, w.returnsOneFinding)
	bind.Then(`^the check returns no finding$`, w.returnsNoFinding)
	bind.Then(`^the check returns a finding that names a field path and a fixed rule$`, w.returnsNamedFinding)
}

// changedModel returns the step that builds the model of the bundled example and changes it.
func (w *world) changedModel(edit func(*spec.Spec)) func() error {
	return func() error {
		model, err := modelOf(validate(exampleWiki))
		if err != nil {
			return err
		}
		edit(model)
		w.model = model
		return nil
	}
}

func (w *world) brokenModel(rule string) error {
	edit, err := lookup(brokenModels(), rule)
	if err != nil {
		return err
	}
	return w.changedModel(edit)()
}

// brokenMapping points one operation of a bundled model at a catalog row that does not exist.
func (w *world) brokenMapping() error {
	model, err := modelOf(bundledValidate(bundledJiraStub))
	if err != nil {
		return err
	}
	model.Operations[1].CatalogID = "jira.no-such-operation"
	w.model, w.brokenPath = model, "/operations/1/catalog_id"
	return nil
}

func (w *world) runCheck(name string) error {
	check, err := lookup(modelChecks(), name)
	if err != nil {
		return err
	}
	if w.model == nil {
		return errors.New("no Given built a model")
	}
	w.findings, w.checked = check(w.model), true
	return nil
}

// checkFindings returns what the check of the When returned.
func (w *world) checkFindings() ([]spec.Finding, error) {
	if !w.checked {
		return nil, errors.New("no When ran a check")
	}
	return w.findings, nil
}

func (w *world) returnsOneFinding() error {
	findings, err := w.checkFindings()
	if err != nil {
		return err
	}
	if len(findings) != 1 {
		return fmt.Errorf("findings = %+v; want one", findings)
	}
	return nil
}

func (w *world) returnsNoFinding() error {
	findings, err := w.checkFindings()
	if err != nil {
		return err
	}
	if len(findings) != 0 {
		return fmt.Errorf("findings = %+v; want none", findings)
	}
	return nil
}

// returnsNamedFinding checks that every finding names a path and a rule, and, when the Given broke one known field,
// that a finding names that field.
func (w *world) returnsNamedFinding() error {
	findings, err := w.checkFindings()
	if err != nil {
		return err
	}
	if err = requireFindingsNamePathAndRule(findings); err != nil {
		return err
	}
	if w.brokenPath != "" && !hasFindingPath(findings, w.brokenPath) {
		return fmt.Errorf("findings = %+v; want one at %s", findings, w.brokenPath)
	}
	return nil
}
