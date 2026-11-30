package polo

import (
	"fmt"
	"reflect"
	"sync"
)

// documentStructType is the reflect.Type of the DocumentStruct interface
var documentStructType = reflect.TypeOf((*DocumentStruct)(nil)).Elem()

// docField is an encoded field of a struct in a document: the index of the field and its document key
type docField struct {
	index int
	key   string
}

// structInfo is the document information of a struct type
type structInfo struct {
	// document is set if the type implements DocumentStruct (with a value or a pointer receiver)
	document bool
	// fields are the exported fields that are not skipped, in declaration order
	fields []docField
	// err is the error of the type as a document: a key that is not valid UTF-8, or a key that two fields have
	err error
	// undecodable is the error of the first field with a type that no wire decodes into (see undecodableType).
	// The decoder returns it for a DocumentStruct, also if the document does not have the key of that field.
	// The encoder does not use it: PolorizeDocument encodes the value that a field of an interface type holds
	undecodable error
}

// structInfoCache holds the structInfo of each struct type that was encoded or decoded (reflect.Type -> *structInfo)
var structInfoCache sync.Map

// getStructInfo returns the document information of a struct type. The result is computed once for each type.
func getStructInfo(t reflect.Type) *structInfo {
	if info, ok := structInfoCache.Load(t); ok {
		return info.(*structInfo) //nolint:forcetypeassert // the cache holds only *structInfo
	}

	info, _ := structInfoCache.LoadOrStore(t, newStructInfo(t))

	return info.(*structInfo) //nolint:forcetypeassert // the cache holds only *structInfo
}

// newStructInfo computes the document information of a struct type
func newStructInfo(t reflect.Type) *structInfo {
	info := &structInfo{
		document: t.Implements(documentStructType) || reflect.PointerTo(t).Implements(documentStructType),
		fields:   make([]docField, 0, t.NumField()),
	}

	keys := make(map[string]struct{}, t.NumField())

	for index := 0; index < t.NumField(); index++ {
		field := t.Field(index)

		// Skip the field if it is not exported or if it
		// is manually tagged to be skipped with a '-' tag
		tag := field.Tag.Get("polo")
		if !field.IsExported() || tag == "-" {
			continue
		}

		// The document key is the field name, or the name in the polo tag
		key := field.Name
		if tag != "" {
			key = tag
		}

		if info.err == nil {
			// The document key must be valid UTF-8
			if !validString(key) {
				info.err = invalidUTF8ValueError()
			}

			// Each field must have its own key. Otherwise, the document has one value for two fields
			if _, exists := keys[key]; exists {
				info.err = IncompatibleValueError{msg: fmt.Sprintf("duplicate document key '%v' for struct %v", key, t)}
			}
		}

		keys[key] = struct{}{}
		info.fields = append(info.fields, docField{index: index, key: key})

		if info.undecodable == nil {
			if cause := undecodableType(field.Type); cause != nil {
				info.undecodable = newStructFieldError(t, field, cause)
			}
		}
	}

	return info
}

// undecodableType returns an error if no wire decodes into the type: the decoder does not support the type
// (an interface, a channel, a function or a complex number), or the type is an array or a struct that holds
// such a type. It returns nil for a type with a custom Depolorize method, and for a pointer, a slice and a map,
// because a Null or a pack without elements decodes into them.
//
// The decoder gives the same error when it decodes an element into the type. This function gives it without
// an element, for the field of a DocumentStruct whose key is absent. Without this check, a document that
// leaves out the key decodes into the struct, but no wire that the encoder writes for the struct does.
func undecodableType(t reflect.Type) error {
	if t.Kind() == reflect.Pointer || reflect.PointerTo(t).Implements(depolorizableType) {
		return nil
	}

	switch t.Kind() {
	case reflect.Interface, reflect.Chan, reflect.Func, reflect.Complex64, reflect.Complex128,
		reflect.Uintptr, reflect.UnsafePointer:
		return UnsupportedTypeError(t)

	// An array without elements decodes from a pack without elements
	case reflect.Array:
		if t.Len() == 0 {
			return nil
		}

		return undecodableType(t.Elem())

	// A struct has an element or a document value for each field. A struct type cannot hold itself
	// (only through a pointer, a slice or a map), so this does not recurse without end
	case reflect.Struct:
		if t == bigIntType {
			return nil
		}

		return getStructInfo(t).undecodable

	default:
		return nil
	}
}

// unknownKey returns the smallest key of a Document that is not the key of a field
func (info *structInfo) unknownKey(doc Document) string {
	known := make(map[string]struct{}, len(info.fields))
	for _, field := range info.fields {
		known[field.key] = struct{}{}
	}

	var (
		first string
		found bool
	)

	for key := range doc {
		if _, ok := known[key]; ok {
			continue
		}

		if !found || key < first {
			first, found = key, true
		}
	}

	return first
}
