package weakness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ianflanagan1/guardrail-integrity/internal/policy"
)

// member is a key of a JSON object and its value's JSON.
type member = struct {
	key   string
	value string
}

// lines gives the text's lines, ended by a newline alone, as grep reads them.
func lines(text string) iter.Seq[string] {
	if text == "" {
		return slices.Values([]string{})
	}
	return strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n")
}

// with gives values and the value under one more name.
func with(values map[string]string, name string, value string) map[string]string {
	filled := maps.Clone(values)
	filled[name] = value
	return filled
}

// field gives the JSON of the member the pointer leads to in the JSON text, and
// null when the text isn't JSON or has no such member.
func field(text string, pointer policy.Pointer) string {
	value := text
	for _, key := range pointer.Keys() {
		value = memberNamed(value, key)
	}
	return value
}

func memberNamed(text string, key string) string {
	// The last of a repeated key counts, as in PHP and JavaScript
	for _, found := range slices.Backward(members(text)) {
		if found.key == key {
			return found.value
		}
	}
	return "null"
}

// members gives the members of a JSON object in its order, and none when the
// text isn't one.
func members(text string) []member {
	found := []member{}
	if !json.Valid([]byte(text)) || !strings.HasPrefix(strings.TrimSpace(text), "{") {
		return found
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	nextToken(decoder)
	for decoder.More() {
		key := fmt.Sprint(nextToken(decoder))
		var value json.RawMessage
		decode(decoder, &value)
		found = append(found, member{key: key, value: string(bytes.TrimSpace(value))})
	}
	return found
}

// nextToken reads a token of JSON already known to be valid.
func nextToken(decoder *json.Decoder) json.Token {
	token, err := decoder.Token()
	if err != nil {
		panic(fmt.Sprintf("valid JSON has no next token: %v", err))
	}
	return token
}

// decode reads a value of JSON already known to be valid, and of target's type.
func decode(decoder *json.Decoder, target any) {
	if err := decoder.Decode(target); err != nil {
		panic(fmt.Sprintf("valid JSON doesn't decode: %v", err))
	}
}

// entries gives the keys of a JSON object, or the indexes of an array.
func entries(text string) []string {
	var elements []json.RawMessage
	if strings.HasPrefix(text, "[") {
		decode(json.NewDecoder(strings.NewReader(text)), &elements)
	}
	found := make([]string, 0, len(elements))
	for i := range elements {
		found = append(found, strconv.Itoa(i))
	}
	for _, entry := range members(text) {
		found = append(found, entry.key)
	}
	return found
}

// shown gives a JSON value as text: a string as it is, nothing for null and
// false, and anything else as JSON.
func shown(text string) string {
	if text == "null" || text == "false" {
		return ""
	}
	if !strings.HasPrefix(text, `"`) {
		return text
	}
	var value string
	decode(json.NewDecoder(strings.NewReader(text)), &value)
	return value
}
