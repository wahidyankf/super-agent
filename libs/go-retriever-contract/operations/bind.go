package operations

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// standardInputMarker is the whole value of a text parameter that asks to read standard input. Retriever does not read
// standard input, so the marker is refused.
const standardInputMarker = "-"

// issueKeyPattern is the shape of a Jira issue key: an upper-case project key of 2 to 20 characters,
// a dash, and a number with no leading zero of at most 9 digits. Retriever never corrects a key that does not match it.
var issueKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,19}-[1-9][0-9]{0,8}$`)

// SourceParam is the name of the argument that selects the source. It is on every operation, so Bind accepts it on
// every row, and the use case reads it before the binder runs.
const SourceParam = "source"

// Bind turns the raw arguments of one call into the validated Args of row. The CLI passes flag and positional text,
// and MCP passes the decoded JSON values; both go through here, so a value is checked the same way on every surface.
// A parameter the caller does not set takes its default. An argument the row does not declare is refused, and so is a
// missing required argument. Bind makes no call.
func Bind(row Row, raw map[string]any) (contract.Args, error) {
	if err := checkDeclared(row, raw); err != nil {
		return contract.Args{}, err
	}
	values := map[string]any{}
	for _, param := range row.Params {
		value, set, err := paramValue(param, raw)
		if err != nil {
			return contract.Args{}, err
		}
		if !set {
			continue
		}
		out, err := convert(param, value)
		if err != nil {
			return contract.Args{}, err
		}
		values[param.Name] = out
	}
	if err := checkOneOf(row, values); err != nil {
		return contract.Args{}, err
	}
	if err := checkAnyOf(row, values); err != nil {
		return contract.Args{}, err
	}
	if err := checkNotSame(row, values); err != nil {
		return contract.Args{}, err
	}
	return contract.NewArgs(values), nil
}

// checkNotSame refuses a pair of parameters that name the same document, such as a document moved under itself. Two values
// match when they are equal text, or the same canonical UUID in another letter case. Other spellings of one document, such
// as a URL slug and its UUID, are not resolved here: they pass, and the server decides. A pair with a value that is not
// text, such as the top of a collection, is not compared.
func checkNotSame(row Row, values map[string]any) error {
	for _, pair := range row.NotSame {
		first, okFirst := values[pair[0]].(string)
		second, okSecond := values[pair[1]].(string)
		if okFirst && okSecond && sameDocument(first, second) {
			return contract.ErrSameDocument
		}
	}
	return nil
}

// sameDocument reports whether two checked IDs are one ID: equal text, or the same canonical UUID in any letter case.
func sameDocument(first, second string) bool {
	if first == second {
		return true
	}
	return contract.ValidateUUID(first) == nil && contract.ValidateUUID(second) == nil && strings.EqualFold(first, second)
}

// checkDeclared refuses an argument that the row does not declare. The source argument is on every operation, so it
// always passes.
func checkDeclared(row Row, raw map[string]any) error {
	for name := range raw {
		if name == SourceParam {
			continue
		}
		if _, ok := row.Param(name); !ok {
			return contract.ErrUnknownArgument
		}
	}
	return nil
}

// paramValue returns the raw value of param, or its default when the caller did not set it. The second result is
// false when the parameter is unset and has no default. A required parameter that is unset is ErrMissingArgument.
func paramValue(param Param, raw map[string]any) (any, bool, error) {
	value, ok := raw[param.Name]
	if ok && value != nil {
		return value, true, nil
	}
	if param.Required {
		return nil, false, contract.ErrMissingArgument
	}
	if param.Default == nil {
		return nil, false, nil
	}
	return param.Default, true, nil
}

// checkOneOf checks a row's exactly-one rule against the set values: one of the named parameters must be set, and no
// more than one. A row with no such rule passes.
func checkOneOf(row Row, values map[string]any) error {
	if len(row.OneOf) == 0 {
		return nil
	}
	set := 0
	for _, name := range row.OneOf {
		if _, ok := values[name]; ok {
			set++
		}
	}
	if set != 1 {
		return contract.ErrExactlyOneArgument
	}
	return nil
}

// checkAnyOf checks a row's at-least-one rule against the set values: one of the named parameters must be set. A row with
// no such rule passes, and a row whose named parameters are all unset is refused with ErrMissingArgument.
func checkAnyOf(row Row, values map[string]any) error {
	if len(row.AnyOf) == 0 {
		return nil
	}
	for _, name := range row.AnyOf {
		if _, ok := values[name]; ok {
			return nil
		}
	}
	return contract.ErrMissingArgument
}

// Validate checks the values of an Args again, with the rules of row. The use case and the Outline adapter both call
// it before a value goes into a request, so a value that reaches the wire has passed the catalog's rules.
func Validate(row Row, args contract.Args) error {
	_, err := Bind(row, args.Values())
	return err
}

// convert checks one value against its parameter and returns it in its Go type: string, int, bool, or []string.
func convert(param Param, value any) (any, error) {
	check, ok := converters()[param.Kind]
	if !ok {
		return nil, contract.ErrUnsupportedOperation
	}
	return check(param, value)
}

// converter checks one value of a parameter kind and returns it in its Go type.
type converter func(param Param, value any) (any, error)

// converters returns the converter of every parameter kind.
func converters() map[Kind]converter {
	return map[Kind]converter{
		KindID:             textValidated(contract.ErrInvalidID, contract.ValidateID),
		KindCollectionID:   textChecked(contract.ErrInvalidCollectionID, checkCollectionID),
		KindDocumentID:     textChecked(contract.ErrInvalidDocumentID, checkDocumentID),
		KindIssueKey:       textChecked(contract.ErrInvalidDocumentID, checkIssueKey),
		KindCollectionUUID: textChecked(contract.ErrInvalidCollectionID, checkCollectionUUID),
		KindQuery:          convertQuery,
		KindLimit:          convertLimit,
		KindOffset:         convertOffset,
		KindInt:            convertInt,
		KindBool:           convertBool,
		KindName:           textValidated(contract.ErrInvalidName, contract.ValidateName),
		KindText:           convertText,
		KindReason:         textValidated(contract.ErrInvalidReason, contract.ValidateReason),
		KindEnum:           convertEnum,
		KindIDList:         convertIDList,
		KindEventList:      listValidated(contract.ErrInvalidName, contract.ValidateEventList),
		KindURLList:        listValidated(contract.ErrInvalidURL, contract.ValidateURLList),
		KindUUID:           textValidated(contract.ErrInvalidUUID, contract.ValidateUUID),
		KindShareID:        textValidated(contract.ErrInvalidShareID, contract.ValidateShareID),
		KindUUIDList:       convertUUIDList,
		KindEnumList:       convertEnumList,
		KindTime:           textValidated(contract.ErrInvalidTime, contract.ValidateTime),
		KindURL:            textValidated(contract.ErrInvalidURL, contract.ValidateURL),
		KindIndex:          textValidated(contract.ErrInvalidIndex, contract.ValidateIndex),
		KindColor:          textValidated(contract.ErrInvalidColor, contract.ValidateColor),
		KindEmail:          textValidated(contract.ErrInvalidEmail, contract.ValidateEmail),
		KindIcon:           textValidated(contract.ErrInvalidIcon, contract.ValidateIcon),
		KindScore:          convertScore,
		KindDirection:      convertDirection,
		KindParentUUID:     convertParentUUID,
	}
}

// textValidated returns the converter of a text kind that one validator checks: a value that is not text is the bad
// error, and the text returns with the validator's verdict.
func textValidated(bad error, validate func(string) error) converter {
	return func(_ Param, value any) (any, error) {
		text, err := asText(value, bad)
		if err != nil {
			return nil, err
		}
		return text, validate(text)
	}
}

// textChecked returns the converter of a text kind that check refuses with its own error: a refused text returns
// nothing.
func textChecked(bad error, check func(string) error) converter {
	return func(_ Param, value any) (any, error) {
		text, err := asText(value, bad)
		if err != nil {
			return nil, err
		}
		if err := check(text); err != nil {
			return nil, err
		}
		return text, nil
	}
}

// listValidated returns the converter of a list kind that one validator checks: a value that is not a list of text
// is the bad error, and the list returns with the validator's verdict.
func listValidated(bad error, validate func([]string) error) converter {
	return func(_ Param, value any) (any, error) {
		items, err := asStrings(value, bad)
		if err != nil {
			return nil, err
		}
		return items, validate(items)
	}
}

// checkCollectionID refuses text that is not a collection ID.
func checkCollectionID(text string) error {
	_, err := contract.NewCollectionID(text)
	return err
}

// checkDocumentID refuses text that is not a document ID.
func checkDocumentID(text string) error {
	_, err := contract.NewDocumentID(text)
	return err
}

// checkIssueKey refuses text that is not a Jira issue key, as an invalid document ID.
func checkIssueKey(text string) error {
	if !issueKeyPattern.MatchString(text) {
		return contract.ErrInvalidDocumentID
	}
	return nil
}

// checkCollectionUUID refuses text that is not a canonical UUID, as an invalid collection ID.
func checkCollectionUUID(text string) error {
	if contract.ValidateUUID(text) != nil {
		return contract.ErrInvalidCollectionID
	}
	return nil
}

// convertQuery returns a search query.
func convertQuery(_ Param, value any) (any, error) {
	text, err := asText(value, contract.ErrInvalidQuery)
	if err != nil {
		return nil, err
	}
	return contract.NewSearchQuery(text)
}

// convertLimit returns a page size from 1 to the page limit.
func convertLimit(_ Param, value any) (any, error) {
	count, err := asInt(value, contract.ErrInvalidLimit)
	if err != nil {
		return nil, err
	}
	if count < 1 || count > contract.MaxPageLimit {
		return nil, contract.ErrInvalidLimit
	}
	return count, nil
}

// convertOffset returns a page offset of 0 or more.
func convertOffset(_ Param, value any) (any, error) {
	count, err := asInt(value, contract.ErrInvalidOffset)
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, contract.ErrInvalidOffset
	}
	return count, nil
}

// convertInt returns an integer in the range of the parameter.
func convertInt(param Param, value any) (any, error) {
	count, err := asInt(value, contract.ErrInvalidInt)
	if err != nil {
		return nil, err
	}
	if count < param.Min || count > param.Max {
		// The message names the parameter, so a refused --limit says "limit", as every other refusal of a number does.
		return nil, fmt.Errorf("%s: %w", param.Name, contract.ErrInvalidInt)
	}
	return count, nil
}

// convertBool returns a boolean.
func convertBool(_ Param, value any) (any, error) {
	return asBool(value)
}

// convertText returns a text of at most 1 MiB. Retriever reads no standard input, so a dash is refused rather than
// sent as the literal text (finding B1).
func convertText(_ Param, value any) (any, error) {
	text, err := asText(value, contract.ErrInvalidText)
	if err != nil {
		return nil, err
	}
	if text == standardInputMarker {
		return nil, contract.ErrStandardInputUnsupported
	}
	return text, contract.ValidateText(text)
}

// convertEnum returns one of the values of the parameter.
func convertEnum(param Param, value any) (any, error) {
	text, err := asText(value, contract.ErrInvalidEnum)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(param.Values, text) {
		return nil, contract.ErrInvalidEnum
	}
	return text, nil
}

// convertIDList returns a list of IDs.
func convertIDList(_ Param, value any) (any, error) {
	ids, err := asIDs(value)
	if err != nil {
		return nil, err
	}
	return ids, contract.ValidateIDList(ids)
}

// convertUUIDList returns a list of at most MaxIDList canonical UUIDs.
func convertUUIDList(_ Param, value any) (any, error) {
	ids, err := asStrings(value, contract.ErrInvalidUUID)
	if err != nil {
		return nil, err
	}
	if len(ids) > contract.MaxIDList {
		return nil, contract.ErrInvalidUUID
	}
	for _, id := range ids {
		if err := contract.ValidateUUID(id); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// convertEnumList returns a list of values of the parameter. A list holds each value at most once, so it is never
// longer than the values it may pick from. A repeated value is sent once, in its first position.
func convertEnumList(param Param, value any) (any, error) {
	items, err := asStrings(value, contract.ErrInvalidEnum)
	if err != nil {
		return nil, err
	}
	if len(items) > len(param.Values) {
		return nil, contract.ErrInvalidEnum
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.Contains(param.Values, item) {
			return nil, contract.ErrInvalidEnum
		}
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out, nil
}

// convertScore returns a number from -1 to 1.
func convertScore(_ Param, value any) (any, error) {
	number, err := asNumber(value, contract.ErrInvalidScore)
	if err != nil {
		return nil, err
	}
	return number, contract.ValidateScore(number)
}

// asText returns v as text. Any other type is the bad error.
func asText(v any, bad error) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", bad
	}
	return s, nil
}

// asInt returns v as an integer. It accepts an int, a whole JSON number, or a decimal text, and any other value is the
// bad error.
func asInt(v any, bad error) (int, error) {
	switch typed := v.(type) {
	case int:
		return typed, nil
	case float64:
		if typed != math.Trunc(typed) || typed > math.MaxInt32 || typed < math.MinInt32 {
			return 0, bad
		}
		return int(typed), nil
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, bad
		}
		return parsed, nil
	}
	return 0, bad
}

// asNumber returns v as a number. It accepts a float or an int, or the decimal text of one, as the command line gives it.
// Any other value is the bad error. A NaN or an infinity is returned as it parses, and the validator refuses it.
func asNumber(v any, bad error) (float64, error) {
	switch typed := v.(type) {
	case float64:
		return typed, nil
	case int:
		return float64(typed), nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, bad
		}
		return parsed, nil
	}
	return 0, bad
}

// asBool returns v as a boolean. It accepts a bool or the text true or false.
func asBool(v any) (bool, error) {
	switch b := v.(type) {
	case bool:
		return b, nil
	case string:
		switch b {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}
	return false, contract.ErrInvalidBool
}

// asIDs returns v as a list of IDs. Any other value is ErrInvalidIDList.
func asIDs(v any) ([]string, error) {
	return asStrings(v, contract.ErrInvalidIDList)
}

// asStrings returns v as a list of text: a list of text, or one text of comma-separated items with the spaces around
// each item removed. Any other value, or a list with an item that is not text, is the bad error.
func asStrings(v any, bad error) ([]string, error) {
	switch list := v.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, bad
			}
			out = append(out, s)
		}
		return out, nil
	case string:
		parts := strings.Split(list, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			out = append(out, strings.TrimSpace(part))
		}
		return out, nil
	}
	return nil, bad
}
