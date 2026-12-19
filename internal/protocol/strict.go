package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Strict decodes exactly one JSON value into dst. json/v2 already rejects
// duplicate names, unknown and case-aliased members, invalid UTF-8, bad
// escapes, wrong types and trailing data. A token pre-pass adds what it
// accepts silently: nulls, and nesting deeper than maxDepth, which is
// bounded before any value is built. Errors name fields and byte offsets,
// never the caller's text.
func Strict(data []byte, dst any, maxDepth int, known ...string) error {
	if !utf8.Valid(data) {
		return errors.New("input is not valid UTF-8")
	}
	if err := prewalk(data, maxDepth); err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst, json.RejectUnknownMembers(true)); err != nil {
		return describe(err, known)
	}
	return nil
}

func prewalk(data []byte, maxDepth int) error {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.ReadToken()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return describe(err, nil)
		}
		if dec.StackDepth() > maxDepth {
			return fmt.Errorf("nesting deeper than %d levels", maxDepth)
		}
		if tok.Kind() == 'n' {
			return fmt.Errorf("%s is null", place(dec.StackPointer()))
		}
		if dec.StackDepth() == 0 {
			return trailing(dec)
		}
	}
}

func trailing(dec *jsontext.Decoder) error {
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("unexpected data after the JSON value at byte %d", dec.InputOffset())
	}
	return nil
}

// describe rewrites a json/v2 error without the input bytes it may quote.
func describe(err error, known []string) error {
	if errors.Is(err, json.ErrUnknownName) {
		if se, ok := errors.AsType[*json.SemanticError](err); ok {
			return unknownField(se.JSONPointer, known)
		}
	}
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		if errors.Is(err, jsontext.ErrDuplicateName) {
			return fmt.Errorf("duplicate field %s", place(se.JSONPointer))
		}
		return fmt.Errorf("malformed JSON at byte %d", se.ByteOffset)
	}
	if se, ok := errors.AsType[*json.SemanticError](err); ok {
		if se.JSONKind == '0' && se.GoType != nil && strings.HasPrefix(se.GoType.String(), "int") {
			return fmt.Errorf("%s must be an integer in range", place(se.JSONPointer))
		}
		return fmt.Errorf("%s has the wrong type", place(se.JSONPointer))
	}
	return errors.New("malformed JSON")
}

func unknownField(ptr jsontext.Pointer, known []string) error {
	name := ptr.LastToken()
	for _, k := range known {
		if strings.EqualFold(k, name) {
			return fmt.Errorf("field %s is a case alias of %s", quote(name), quote(k))
		}
	}
	return fmt.Errorf("unknown field %s", place(ptr))
}

// place renders a JSON pointer for an error message.
func place(ptr jsontext.Pointer) string {
	if ptr == "" {
		return "the request"
	}
	return "field " + quote(string(ptr))
}

// quote shows at most a short ASCII-escaped prefix of a member name.
func quote(name string) string {
	const limit = 40
	if len(name) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut] + "…"
	}
	return strconv.QuoteToASCII(name)
}
