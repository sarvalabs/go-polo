package polo

// Any is some raw POLO encoded data: one complete element that is not decoded.
// The data of Any can have each WireType that a target type can decode, thus not a reserved wire type
// and not WireLoad. The decoder and the encoder check the tag of an Any, but not the data after it.
// The canonical rules apply to that data when the Any is decoded into a typed target.
//
// A Null element is Any{0}. The decoder gives Any{0} for a Null, so an Any that the decoder read from
// an element is a wire that can be decoded later. The encoder writes a nil Any and Any{0} as the same Null.
//
// The zero value of an Any is nil, and a nil Any is not a wire. The field of a DocumentStruct whose key is
// absent keeps its zero value, so check such an Any for nil before a later decode.
type Any []byte

// Raw is a container for raw POLO encoded data: the data of a WireRaw element, which is the bytes
// after the tag 05. The data is usually a POLO wire that is decoded later, but it is not examined:
// it can be any bytes, also none.
//
//	05       Raw{}    an empty Raw. It holds no wire, so it does not decode later
//	05 00    Raw{0}   a Raw that holds a Null
//	00                a Null. It is not a WireRaw, so it is an error for a Raw
//
// The empty Raw and the Raw that holds a Null are different values with different wires. The decoder
// rejects a Null (00) for a Raw with an error that matches ErrNullValue. Use a *Raw for a Raw that is optional.
//
// The encoder writes a nil Raw as Raw{0} (05 00), and an empty Raw{} as 05. The decoder gives a nil Raw
// only as the zero value of a DocumentStruct field whose key is absent.
type Raw []byte

// Polorizable is an interface for an object that serialize into a Polorizer.
//
// If the Polorizer that the method returns has an error (see Polorizer.Err), the encoder returns that error.
//
// The method can have a value receiver or a pointer receiver. A method with a pointer receiver also encodes
// a value that is not a pointer (for example, a struct field of type T, with the method on *T). The encoder
// calls it on the address of the value, or on a copy if the value has no address. Thus, a T and a *T have
// the same wire, and the encoder uses the method for the same types as the decoder, which calls the
// Depolorize method of *T for a target of type T.
type Polorizable interface {
	Polorize() (*Polorizer, error)
}

// Polorize serializes an object into its POLO byte form.
// Returns an error if object is an unsupported type such as functions or channels.
func Polorize(object any) ([]byte, error) {
	// Create a new polorizer
	polorizer := NewPolorizer()

	// Polorize the object
	if err := polorizer.Polorize(object); err != nil {
		return nil, err
	}

	// Return the bytes of the writebuffer
	return polorizer.wb.bytes(), nil
}

// Depolorizable is an interface for an object that deserialize its contents from a Depolorizer.
//
// The Depolorize method must read all the data that the Polorize method of the type writes, and no less.
// Data that the method does not read can have any content, so different wires would decode into the same
// value. The decoder returns an error if the method returns without an error and did not read:
//   - the element in the Depolorizer. The only exception is a WireNull, which has no data.
//   - all the elements of each pack that it unpacked with DepolorizePacked or Unpacked.
//
// An element that did not decode is not read. If a method of the Depolorizer (or of a pack that is unpacked
// from it) consumes an element and returns an error, the Depolorize method must return an error too.
// If it returns no error, the decoder returns one. ErrInsufficientWire of a Depolorizer that has no elements
// left is not such an error, because it consumes no element.
//
// This rule has no exception for a Null. A method that accepts a Null must test for it (IsNull) before
// the read. It cannot read the Null with a typed method and ignore the error that matches ErrNullValue.
//
// The decoder cannot check a Depolorize method that the application calls itself. Such code must check Done.
type Depolorizable interface {
	Depolorize(*Depolorizer) error
}

// DocumentStruct is an interface for a struct type that is encoded as a document, not as a pack.
// The method has no function: it only marks the type. It can have a value or a pointer receiver.
//
//	type Transfer struct {
//		Beneficiary [32]byte `polo:"beneficiary"`
//		Amount      uint64   `polo:"amount"`
//	}
//
//	func (Transfer) PoloDocument() {}
//
// The form is a property of the type. Thus, a document struct is a document at all levels: at the top level,
// in a field of another struct, in a map value and in a slice element. The decoder accepts only a document
// for it, and rejects a pack. A struct without this method is a pack, and the decoder rejects a document.
//
// The document has one key for each exported field that is not skipped: the field name, or the name in the
// polo tag of the field. The encoder writes all the fields, also the fields with zero values. The decoder:
//   - rejects a key that is not the key of a field.
//   - gives the zero value to the field of an absent key. An encoder that has a value without
//     a field value (for example, a class with a field that is not set) can leave out the key.
//     The zero value of an Any and of a Raw is nil.
//   - rejects the struct type if a field has a type that no wire decodes into: an interface, a channel,
//     a function or a complex number, or an array or a struct that holds one. The error does not depend
//     on the document, so it is also returned if the key of that field is absent. A struct that is
//     a pack has the same result, because a pack has an element for each field.
//
// Two fields with the same key are an error, on encode and on decode. A custom Polorize or Depolorize
// method of the type has precedence over this interface. A struct that embeds a DocumentStruct is a
// DocumentStruct too, because Go promotes the method to it.
type DocumentStruct interface {
	PoloDocument()
}

// Depolorize deserializes a POLO encoded byte slice into an object.
// Throws an error if the wire cannot be parsed or if the object is not a pointer.
//
// The decoded value overwrites the object. The decoder makes this value from the type of the object only:
// it does not read the value that the object holds before the decode (see the package documentation).
func Depolorize(object any, data []byte) error {
	// Create a new depolorizer from the data
	depolorizer, err := NewDepolorizer(data)
	if err != nil {
		return err
	}

	// Depolorize the object from the depolorizer
	if err = depolorizer.Depolorize(object); err != nil {
		return err
	}

	return nil
}
