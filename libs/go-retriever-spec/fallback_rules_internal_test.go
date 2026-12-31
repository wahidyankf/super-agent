package spec

import "testing"

// TestCheckFallbackRefusesHandBuiltModels checks the Go rule on fallback blocks that bypass the schema: a target
// that is missing or not a read, a chained target, a target with a parameter the first operation does not declare,
// a trigger that names no scalar field, a status outside the HTTP range, and a fill that names no field of either
// operation are each refused at their own path with a fixed rule. A sound fallback passes with no finding.
func TestCheckFallbackRefusesHandBuiltModels(t *testing.T) {
	t.Parallel()

	for _, item := range fallbackCases() {
		t.Run(item.name, func(t *testing.T) {
			t.Parallel()

			findings := CheckFallback(item.spec)
			assertRuleFinding(t, findings, item.path, item.rule, "a sound fallback")
		})
	}
}

// fallbackCase is one hand-built model of the fallback rules: its name, the spec, and the finding it must carry. An
// empty path asks for no finding.
type fallbackCase struct {
	name string
	spec *Spec
	path string
	rule string
}

// fallbackCases returns the hand-built models of the fallback rules, a sound one first.
//
//nolint:funlen // a data table, one hand-built model per fallback rule
func fallbackCases() []fallbackCase {
	fields := map[string]Field{
		"title":    {Pointer: "/title"},
		"markdown": {Pointer: "/markdown"},
	}
	targetFields := map[string]Field{"markdown": {Pointer: "/markdown"}}
	sound := func() *Fallback {
		return &Fallback{
			Operation: "example-wiki.docs.export",
			When:      FallbackWhen{Empty: "markdown"}, Fill: []string{"markdown"},
		}
	}
	params := []Param{{Name: "id", Type: "ID", In: "path", Required: true}}
	target := func(operation Operation) *Spec {
		return &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields}, Fallback: sound(),
			},
			operation,
		}}
	}
	targetOp := func(access string, fb *Fallback, params []Param) Operation {
		return Operation{
			ID: "example-wiki.docs.export", Access: access, Params: params,
			Response: Response{Fields: targetFields}, Fallback: fb,
		}
	}
	return []fallbackCase{
		{"a sound fallback", target(targetOp("read", nil, params)), "", ""},
		{"a missing target", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields}, Fallback: sound(),
			},
			{
				ID: "example-wiki.docs.gone", Access: "read", Params: params,
				Response: Response{Fields: targetFields},
			},
		}}, "/operations/0/fallback/operation", ruleFallbackTarget},
		{"a target that is a write", target(targetOp("write", nil, params)), "/operations/0/fallback/operation", ruleFallbackTarget},
		{"a chained target", target(targetOp("read", sound(), params)), "/operations/0/fallback/operation", ruleFallbackChain},
		{
			"a target with an extra parameter", target(targetOp("read", nil,
				append(append([]Param(nil), params...), Param{Name: "rev", Type: "ID", In: "query"}))),
			"/operations/0/fallback/operation", ruleFallbackParams,
		},
		{"a trigger on no field", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields},
				Fallback: &Fallback{
					Operation: "example-wiki.docs.export",
					When:      FallbackWhen{Empty: "absent"}, Fill: []string{"markdown"},
				},
			},
			targetOp("read", nil, params),
		}}, "/operations/0/fallback/when/empty", ruleFallbackField},
		{"a trigger on an object field", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: map[string]Field{"user": {Object: map[string]Field{
					"name": {Pointer: "/name"},
				}}}},
				Fallback: &Fallback{
					Operation: "example-wiki.docs.export",
					When:      FallbackWhen{Empty: "user"}, Fill: []string{"markdown"},
				},
			},
			{
				ID: "example-wiki.docs.export", Access: "read", Params: params,
				Response: Response{Fields: targetFields},
			},
		}}, "/operations/0/fallback/when/empty", ruleFallbackObject},
		{"a status outside the HTTP range", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields},
				Fallback: &Fallback{
					Operation: "example-wiki.docs.export",
					When:      FallbackWhen{Status: []int{99}}, Fill: []string{"markdown"},
				},
			},
			targetOp("read", nil, params),
		}}, "/operations/0/fallback/when/status/0", ruleFallbackStatus},
		{"a fill on no field of the read", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields},
				Fallback: &Fallback{
					Operation: "example-wiki.docs.export",
					When:      FallbackWhen{Empty: "markdown"}, Fill: []string{"absent"},
				},
			},
			targetOp("read", nil, params),
		}}, "/operations/0/fallback/fill", ruleFallbackFill},
		{"a fill on no field of the target", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields},
				Fallback: &Fallback{
					Operation: "example-wiki.docs.export",
					When:      FallbackWhen{Empty: "markdown"}, Fill: []string{"title"},
				},
			},
			targetOp("read", nil, params),
		}}, "/operations/0/fallback/fill", ruleFallbackFillTarget},
		{"a fallback on a write", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "write", Params: params,
				Response: Response{Fields: fields}, Fallback: sound(),
			},
			targetOp("read", nil, params),
		}}, "/operations/0/fallback", ruleFallbackRead},
		{"a fallback on a paged read", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Items: "/items", Fields: fields}, Fallback: sound(),
			},
			targetOp("read", nil, params),
		}}, "/operations/0/fallback", ruleFallbackShape},
		{"a fallback to a paged read", &Spec{Operations: []Operation{
			{
				ID: "example-wiki.docs.meta", Access: "read", Params: params,
				Response: Response{Fields: fields}, Fallback: sound(),
			},
			{
				ID: "example-wiki.docs.export", Access: "read", Params: params,
				Response: Response{Items: "/items", Fields: targetFields},
			},
		}}, "/operations/0/fallback/operation", ruleFallbackShape},
	}
}
