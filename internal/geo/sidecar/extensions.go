package sidecar

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Extensions retain JSON members this build does not interpret. This parse
// bookkeeping is immutable, so history and edit copies can share it.
type extensions interface {
	apply(next any) (any, error)
}

type objectExtensions struct {
	fields   map[string]any
	children map[string]extensions
}

type arrayExtensions struct {
	previous []any
	children map[int]extensions
}

var errUnknownFields = errors.New("this edit would detach unrecognized sidecar fields; keep their entries or use a build that understands them")

func readExtensions(data []byte, known File) (extensions, error) {
	original, err := jsonValue(data)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(known)
	if err != nil {
		return nil, err
	}
	baseline, err := jsonValue(encoded)
	if err != nil {
		return nil, err
	}
	return collectExtensions(original, baseline, reflect.TypeFor[File]()), nil
}

func jsonValue(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

func collectExtensions(raw, known any, shape reflect.Type) extensions {
	switch raw := raw.(type) {
	case map[string]any:
		previous, _ := known.(map[string]any)
		return objectExtras(raw, previous, shape)
	case []any:
		previous, _ := known.([]any)
		return arrayExtras(raw, previous, indirect(shape))
	}
	return nil
}

func objectExtras(raw, previous map[string]any, shape reflect.Type) extensions {
	out := objectExtensions{fields: make(map[string]any), children: make(map[string]extensions)}
	for key, value := range raw {
		name, childShape := jsonMember(shape, key)
		if childShape == nil {
			out.fields[key] = value
		} else if extra := collectExtensions(value, previous[name], childShape); extra != nil {
			out.children[name] = extra
		}
	}
	if len(out.fields)+len(out.children) == 0 {
		return nil
	}
	return out
}

func arrayExtras(raw, previous []any, shape reflect.Type) extensions {
	if shape.Kind() != reflect.Slice && shape.Kind() != reflect.Array || len(raw) != len(previous) {
		return nil
	}
	out := arrayExtensions{previous: previous, children: make(map[int]extensions)}
	for index, value := range raw {
		if extra := collectExtensions(value, previous[index], shape.Elem()); extra != nil {
			out.children[index] = extra
		}
	}
	if len(out.children) == 0 {
		return nil
	}
	return out
}

func indirect(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func jsonMember(shape reflect.Type, key string) (string, reflect.Type) {
	shape = indirect(shape)
	type customShape interface{ JSONShape() any }
	if shape.Implements(reflect.TypeFor[customShape]()) {
		shape = reflect.TypeOf(reflect.Zero(shape).Interface().(customShape).JSONShape())
	}
	if shape.Kind() == reflect.Map {
		return key, shape.Elem()
	}
	if shape.Kind() != reflect.Struct {
		return "", nil
	}
	for _, field := range reflect.VisibleFields(shape) {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if !field.IsExported() || name == "-" || name == "" && field.Anonymous {
			continue
		}
		if name == "" {
			name = field.Name
		}
		if strings.EqualFold(name, key) {
			return name, field.Type
		}
	}
	return "", nil
}

func (extra objectExtensions) apply(next any) (any, error) {
	object, ok := next.(map[string]any)
	if !ok {
		return nil, errUnknownFields
	}
	for key, value := range extra.fields {
		object[key] = value
	}
	for key, child := range extra.children {
		value, err := child.apply(object[key])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		object[key] = value
	}
	return object, nil
}

func (extra arrayExtensions) apply(next any) (any, error) {
	current, ok := next.([]any)
	if !ok {
		return nil, errUnknownFields
	}
	indexes, err := matchEntries(extra.previous, current)
	if err != nil {
		return nil, err
	}
	for oldIndex, child := range extra.children {
		newIndex, found := indexes[oldIndex]
		if !found {
			return nil, fmt.Errorf("entry %d: %w", oldIndex+1, errUnknownFields)
		}
		value, err := child.apply(current[newIndex])
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", oldIndex+1, err)
		}
		current[newIndex] = value
	}
	return current, nil
}

func matchEntries(previous, current []any) (map[int]int, error) {
	matched := make(map[int]int, len(previous))
	if reflect.DeepEqual(previous, current) {
		for index := range previous {
			matched[index] = index
		}
		return matched, nil
	}
	before, err := entryPositions(previous)
	if err != nil {
		return nil, err
	}
	after, err := entryPositions(current)
	if err != nil {
		return nil, err
	}
	used := make(map[int]bool, len(current))
	for key, old := range before {
		if new := after[key]; len(old) == 1 && len(new) == 1 {
			matched[old[0]] = new[0]
			used[new[0]] = true
		}
	}
	if len(previous)-len(matched) == 1 && len(current)-len(used) == 1 {
		for old := range previous {
			if _, found := matched[old]; !found {
				for new := range current {
					if !used[new] {
						matched[old] = new
						break
					}
				}
			}
		}
	}
	return matched, nil
}

func entryPositions(entries []any) (map[string][]int, error) {
	positions := make(map[string][]int, len(entries))
	for index, entry := range entries {
		data, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		key := string(data)
		positions[key] = append(positions[key], index)
	}
	return positions, nil
}

func (f File) encode() ([]byte, error) {
	if f.unknown == nil {
		return json.MarshalIndent(f, "", "  ")
	}
	data, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	value, err := jsonValue(data)
	if err != nil {
		return nil, err
	}
	value, err = f.unknown.apply(value)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(value, "", "  ")
}

// Clone copies edit values independently and shares immutable parse metadata.
func (f File) Clone() File {
	data, err := json.Marshal(f)
	if err != nil {
		return f
	}
	var copied File
	if json.Unmarshal(data, &copied) != nil {
		return f
	}
	copied.unknown = f.unknown
	return copied
}
