package polo

import (
	"fmt"
	"log"
	"math/big"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ExampleDepolorizer is an example for using the Depolorizer to decode the fields of a Fruit object
// using a Depolorizer which allows sequential decoding of data from a read-only buffer
func ExampleDepolorizer() {
	wire := []byte{
		14, 79, 6, 99, 142, 1, 111, 114, 97, 110, 103, 101, 1, 44, 63, 6, 150, 1, 116,
		97, 110, 103, 101, 114, 105, 110, 101, 109, 97, 110, 100, 97, 114, 105, 110,
	}

	// Create a new instance of Fruit
	object := new(Fruit)

	// Create a new Depolorizer from the data
	depolorizer, err := NewDepolorizer(wire)
	if err != nil {
		log.Fatalln("invalid wire:", err)
	}

	depolorizer, err = depolorizer.DepolorizePacked()
	if err != nil {
		log.Fatalln("invalid wire:", err)
	}

	// Decode the Name field as a string
	object.Name, err = depolorizer.DepolorizeString()
	if err != nil {
		log.Fatalln("invalid field 'Name':", err)
	}

	// Decode the Cost field as a string
	Cost, err := depolorizer.DepolorizeInt64()
	if err != nil {
		log.Fatalln("invalid field 'Cost':", err)
	}

	object.Cost = int(Cost)

	// Decode a new Depolorizer to deserialize the Alias field (slice)
	aliases, err := depolorizer.DepolorizePacked()
	if err != nil {
		log.Fatalln("invalid field 'Alias':", err)
	}

	// Decode each element from the Alias decoder as a string
	for !aliases.Done() {
		alias, err := aliases.DepolorizeString()
		if err != nil {
			log.Fatalln("invalid field element 'Alias':", err)
		}

		object.Alias = append(object.Alias, alias)
	}

	// Print the deserialized object
	fmt.Println(object)

	// Output:
	// &{orange 300 [tangerine mandarin]}
}

func TestNewDepolorizer(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		err  string
		buf  *Depolorizer
	}{
		{
			"null wire",
			[]byte{0},
			"",
			&Depolorizer{data: readbuffer{WireNull, []byte{}}},
		},
		{
			"posint wire",
			[]byte{3, 1, 44},
			"",
			&Depolorizer{data: readbuffer{WirePosInt, []byte{1, 44}}},
		},
		{
			"pack wire",
			[]byte{14, 47, 3, 35, 1, 44, 250},
			"",
			&Depolorizer{data: readbuffer{WirePack, []byte{47, 3, 35, 1, 44, 250}}},
		},
		{
			"malformed wire",
			[]byte{175},
			"malformed tag: varint terminated prematurely",
			nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			depolorizer, err := NewDepolorizer(test.data)
			assert.Equal(t, test.buf, depolorizer)

			if test.err != "" {
				assert.EqualError(t, err, test.err)
			} else {
				assert.Nil(t, err)
			}
		})
	}
}

func TestDepolorizer_DepolorizeNull(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 63, 0, 2, 0})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	err = depolorizer.DepolorizeNull()
	assert.Nil(t, err)
	assert.False(t, depolorizer.Done())

	err = depolorizer.DepolorizeNull()
	assert.EqualError(t, err, "incompatible wire: unexpected wiretype 'true'. expected one of: {null}")
	assert.False(t, depolorizer.Done())

	err = depolorizer.DepolorizeNull()
	assert.Nil(t, err)
	assert.True(t, depolorizer.Done())

	err = depolorizer.DepolorizeNull()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeAny(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 79, 6, 54, 96, 101, 102, 111, 111, 98, 97, 114, 6, 102, 111, 111})
	require.NoError(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.NoError(t, err)

	wire, err := depolorizer.DepolorizeAny()
	require.NoError(t, err)
	require.Equal(t, wire, Any{6, 102, 111, 111})
	require.False(t, depolorizer.Done())

	wire, err = depolorizer.DepolorizeAny()
	require.NoError(t, err)
	require.Equal(t, wire, Any{6, 98, 97, 114})
	require.False(t, depolorizer.Done())

	// A WireNull is Any{0}: the Any holds the Null element
	wire, err = depolorizer.DepolorizeAny()
	require.NoError(t, err)
	require.Equal(t, Any{0}, wire)
	require.False(t, depolorizer.Done())

	wire, err = depolorizer.DepolorizeAny()
	require.NoError(t, err)
	require.Equal(t, wire, Any{5, 6, 102, 111, 111})
	require.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeAny()
	require.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeRaw(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 63, 5, 64, 65, 6, 102, 111, 111})
	require.NoError(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.NoError(t, err)

	wire, err := depolorizer.DepolorizeRaw()
	require.NoError(t, err)
	require.Equal(t, wire, Raw{6, 102, 111, 111})
	require.False(t, depolorizer.Done())

	// A WireNull is not a WireRaw: a Raw cannot be nil
	wire, err = depolorizer.DepolorizeRaw()
	require.ErrorIs(t, err, ErrNullValue)
	require.Nil(t, wire)
	require.False(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeRaw()
	require.EqualError(t, err, "incompatible wire: unexpected wiretype 'false'. expected one of: {raw}")
	require.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeRaw()
	require.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeBool(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 2, 1})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value bool

	value, err = depolorizer.DepolorizeBool()
	assert.Nil(t, err)
	assert.Equal(t, true, value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeBool()
	assert.Nil(t, err)
	assert.Equal(t, false, value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeBool()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeString(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 6, 54, 102, 111, 111, 98, 97, 114})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	_, err = depolorizer.DepolorizeString()
	assert.Nil(t, err)
	assert.False(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeString()
	assert.Nil(t, err)
	assert.True(t, depolorizer.Done())
}

func TestDepolorizer_DepolorizeBytes(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 6, 70, 1, 1, 1, 1, 2, 2, 2, 2})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	_, err = depolorizer.DepolorizeBytes()
	assert.Nil(t, err)
	assert.False(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeBytes()
	assert.Nil(t, err)
	assert.True(t, depolorizer.Done())
}

func TestDepolorizer_DepolorizeUint(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 35, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value uint

	value, err = depolorizer.DepolorizeUint()
	assert.Nil(t, err)
	assert.Equal(t, uint(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeUint()
	assert.Nil(t, err)
	assert.Equal(t, uint(250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeUint()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeUint64(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 35, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value uint64

	value, err = depolorizer.DepolorizeUint64()
	assert.Nil(t, err)
	assert.Equal(t, uint64(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeUint64()
	assert.Nil(t, err)
	assert.Equal(t, uint64(250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeUint64()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeUint32(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 35, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value uint32

	value, err = depolorizer.DepolorizeUint32()
	assert.Nil(t, err)
	assert.Equal(t, uint32(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeUint32()
	assert.Nil(t, err)
	assert.Equal(t, uint32(250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeUint32()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeUint16(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 35, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value uint16

	value, err = depolorizer.DepolorizeUint16()
	assert.Nil(t, err)
	assert.Equal(t, uint16(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeUint16()
	assert.Nil(t, err)
	assert.Equal(t, uint16(250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeUint16()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeUint8(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 31, 3, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value uint8

	value, err = depolorizer.DepolorizeUint8()
	assert.Nil(t, err)
	assert.Equal(t, uint8(250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeUint8()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeInt(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 36, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value int

	value, err = depolorizer.DepolorizeInt()
	assert.Nil(t, err)
	assert.Equal(t, 300, value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeInt()
	assert.Nil(t, err)
	assert.Equal(t, -250, value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeInt()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeInt64(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 36, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value int64

	value, err = depolorizer.DepolorizeInt64()
	assert.Nil(t, err)
	assert.Equal(t, int64(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeInt64()
	assert.Nil(t, err)
	assert.Equal(t, int64(-250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeInt64()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeInt32(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 36, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value int32

	value, err = depolorizer.DepolorizeInt32()
	assert.Nil(t, err)
	assert.Equal(t, int32(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeInt32()
	assert.Nil(t, err)
	assert.Equal(t, int32(-250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeInt32()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeInt16(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 36, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value int16

	value, err = depolorizer.DepolorizeInt16()
	assert.Nil(t, err)
	assert.Equal(t, int16(300), value)
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeInt16()
	assert.Nil(t, err)
	assert.Equal(t, int16(-250), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeInt16()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeInt8(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 31, 4, 100})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value int8

	value, err = depolorizer.DepolorizeInt8()
	assert.Nil(t, err)
	assert.Equal(t, int8(-100), value)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeInt8()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeFloat32(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 7, 71, 66, 246, 233, 121, 194, 199, 250, 225})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	_, err = depolorizer.DepolorizeFloat32()
	assert.Nil(t, err)
	assert.False(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeFloat32()
	assert.Nil(t, err)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeFloat32()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeFloat64(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 63, 7, 135, 1, 64, 94, 221, 47, 26, 159, 190, 119, 192, 88, 255, 92, 40, 245, 194, 143}) //nolint:lll
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	_, err = depolorizer.DepolorizeFloat64()
	assert.Nil(t, err)
	assert.False(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeFloat64()
	assert.Nil(t, err)
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeFloat64()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizeBigInt(t *testing.T) {
	depolorizer, err := NewDepolorizer([]byte{14, 47, 3, 36, 1, 44, 250})
	require.Nil(t, err)

	depolorizer, err = depolorizer.DepolorizePacked()
	require.Nil(t, err)

	var value *big.Int

	value, err = depolorizer.DepolorizeBigInt()
	assert.Nil(t, err)
	assert.Equal(t, value, big.NewInt(300))
	assert.False(t, depolorizer.Done())

	value, err = depolorizer.DepolorizeBigInt()
	assert.Nil(t, err)
	assert.Equal(t, value, big.NewInt(-250))
	assert.True(t, depolorizer.Done())

	_, err = depolorizer.DepolorizeBigInt()
	assert.EqualError(t, err, "insufficient data in wire for decode")
}

func TestDepolorizer_DepolorizePacked(t *testing.T) {
	t.Run("Insufficient", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{3, 1, 44})
		require.Nil(t, err)

		_, err = depolorizer.DepolorizeInt64()
		assert.Nil(t, err)
		assert.True(t, depolorizer.Done())

		_, err = depolorizer.DepolorizePacked()
		assert.EqualError(t, err, "insufficient data in wire for decode")
	})

	t.Run("Malformed", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{14, 47, 14, 142, 31, 3, 1, 44})
		require.Nil(t, err)

		depolorizer, err = depolorizer.DepolorizePacked()
		require.Nil(t, err)

		_, err = depolorizer.DepolorizePacked()
		assert.EqualError(t, err, "malformed tag: varint terminated prematurely")
	})

	t.Run("Malformed Load", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{14, 47})
		require.Nil(t, err)

		_, err = depolorizer.DepolorizePacked()
		assert.EqualError(t, err, "load convert fail: missing head: insufficient data in reader")
	})

	t.Run("NullPack", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{0})
		require.Nil(t, err)

		// A WireNull is a nil Depolorizer, which has no elements
		pack, err := depolorizer.DepolorizePacked()
		require.NoError(t, err)
		require.Nil(t, pack)
		assert.True(t, depolorizer.Done())

		assert.True(t, pack.Done())
		assert.False(t, pack.IsNull())

		_, err = pack.DepolorizeString()
		assert.ErrorIs(t, err, ErrInsufficientWire)

		_, err = pack.DepolorizePacked()
		assert.ErrorIs(t, err, ErrInsufficientWire)

		assert.ErrorIs(t, pack.Depolorize(new(*uint64)), ErrInsufficientWire)
	})

	t.Run("Incompatible", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{3, 1, 44})
		require.Nil(t, err)

		_, err = depolorizer.DepolorizePacked()
		assert.EqualError(t, err, "incompatible wire: unexpected wiretype 'posint'. expected one of: {null, pack, document}")
	})
}

// TestDepolorizer_Size checks that the Depolorizer stays in the 80-byte size class of the allocator.
// Each decode allocates a Depolorizer for the wire and one for each pack, so a larger Depolorizer
// makes all decodes slower (a 96-byte Depolorizer costs 3 % more instructions to decode a Document).
func TestDepolorizer_Size(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the size is checked for 64-bit platforms only")
	}

	require.LessOrEqual(t, unsafe.Sizeof(Depolorizer{}), uintptr(80))
}

func TestDepolorizer_depolorizeInner(t *testing.T) {
	t.Run("Insufficient", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{14, 47, 0, 3, 5})
		require.Nil(t, err)

		depolorizer, err = depolorizer.DepolorizePacked()
		require.Nil(t, err)

		// The inner Depolorizer inherits the nesting depth of
		// its parent, and it tracks the packs that are unpacked from it
		inner, err := depolorizer.depolorizeInner()
		assert.Nil(t, err)

		expected := &Depolorizer{data: readbuffer{WireNull, []byte{}}, depth: depolorizer.depth}
		expected.track = expected
		assert.Equal(t, expected, inner)
		assert.Same(t, inner, inner.track)

		inner, err = depolorizer.depolorizeInner()
		assert.Nil(t, err)

		expected = &Depolorizer{data: readbuffer{WirePosInt, []byte{5}}, depth: depolorizer.depth}
		expected.track = expected
		assert.Equal(t, expected, inner)

		_, err = depolorizer.depolorizeInner()
		assert.EqualError(t, err, "insufficient data in wire for decode")
	})

	t.Run("Malformed", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{14, 47, 6, 134})
		require.Nil(t, err)

		depolorizer, err = depolorizer.DepolorizePacked()
		require.Nil(t, err)

		_, err = depolorizer.depolorizeInner()
		assert.EqualError(t, err, "malformed tag: varint terminated prematurely")
	})
}

func TestDepolorizer_NullIntoValue(t *testing.T) {
	type Object struct {
		A string
		B string
	}

	// A WireNull element cannot be decoded into a struct value (only into a pointer)
	t.Run("Slice", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{14, 63, 14, 144, 1, 47, 6, 54, 112, 98, 98, 112, 98, 98})
		require.Nil(t, err)

		err = depolorizer.Depolorize(new([]Object))
		require.ErrorIs(t, err, ErrNullValue)

		// The same wire decodes into a slice of pointers
		depolorizer, err = NewDepolorizer([]byte{14, 63, 14, 144, 1, 47, 6, 54, 112, 98, 98, 112, 98, 98})
		require.Nil(t, err)

		var pointers []*Object

		require.NoError(t, depolorizer.Depolorize(&pointers))
		assert.Equal(t, []*Object{{"pbb", "pbb"}, nil}, pointers)
	})

	t.Run("Array", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{14, 63, 14, 144, 1, 47, 6, 54, 112, 98, 98, 112, 98, 98})
		require.Nil(t, err)

		err = depolorizer.Depolorize(new([2]Object))
		require.ErrorIs(t, err, ErrNullValue)
	})

	t.Run("Map", func(t *testing.T) {
		// The value is a WireNull with data, which is never canonical
		depolorizer, err := NewDepolorizer([]byte{14, 47, 6, 0, 98, 112, 112})
		require.Nil(t, err)

		err = depolorizer.Depolorize(new(map[string]Object))
		require.EqualError(t, err, "incompatible wire: unexpected data for wiretype 'null'")

		// The map value is a WireNull
		depolorizer, err = NewDepolorizer([]byte{14, 47, 6, 0})
		require.Nil(t, err)

		err = depolorizer.Depolorize(new(map[string]Object))
		require.ErrorIs(t, err, ErrNullValue)
	})

	t.Run("Struct", func(t *testing.T) {
		depolorizer, err := NewDepolorizer([]byte{0})
		require.Nil(t, err)

		err = depolorizer.Depolorize(new(Object))
		require.ErrorIs(t, err, ErrNullValue)
		require.EqualError(t, err, "incompatible wire: nil value")

		var wireErr IncompatibleWireError

		require.ErrorAs(t, err, &wireErr)
	})
}

func TestDepolorizer_IsNull(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		unpack   bool
		expected bool
	}{
		{"NonPacked_Null", []byte{0}, false, true},
		{"NonPacked_NotNull", []byte{3, 1, 44}, false, false},
		{"Packed_Null", []byte{14, 31, 0}, true, true},
		{"Packed_NotNull", []byte{14, 47, 3, 1, 44}, true, false},
		{"Packed_Empty", []byte{14, 15}, true, false},
		// A reserved wire type is not a WireNull
		{"NonPacked_Reserved8", []byte{8}, false, false},
		{"NonPacked_Reserved9", []byte{9}, false, false},
		{"NonPacked_Reserved10", []byte{10}, false, false},
		{"NonPacked_Reserved11", []byte{11}, false, false},
		{"NonPacked_Reserved12", []byte{12}, false, false},
		{"Packed_Reserved8", []byte{14, 31, 8}, true, false},
		{"Packed_Reserved12", []byte{14, 31, 12}, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			depolorizer, err := NewDepolorizer(tt.data)
			require.Nil(t, err)

			if tt.unpack {
				depolorizer, err = depolorizer.Unpacked()
				require.Nil(t, err)
			}

			isNull := depolorizer.IsNull()
			assert.Equal(t, tt.expected, isNull)
		})
	}
}

func TestInsufficientWire(t *testing.T) {
	tests := []struct {
		name   string
		object any
		buffer *Depolorizer
	}{
		{"bool", new(bool), &Depolorizer{data: readbuffer{}, done: true}},
		{"[]byte", new([]byte), &Depolorizer{data: readbuffer{}, done: true}},
		{"string", new(string), &Depolorizer{data: readbuffer{}, done: true}},
		{"uint64", new(uint64), &Depolorizer{data: readbuffer{}, done: true}},
		{"uint32", new(uint32), &Depolorizer{data: readbuffer{}, done: true}},
		{"uint16", new(uint16), &Depolorizer{data: readbuffer{}, done: true}},
		{"uint8", new(uint8), &Depolorizer{data: readbuffer{}, done: true}},
		{"int64", new(int64), &Depolorizer{data: readbuffer{}, done: true}},
		{"int32", new(int32), &Depolorizer{data: readbuffer{}, done: true}},
		{"int16", new(int16), &Depolorizer{data: readbuffer{}, done: true}},
		{"int8", new(int8), &Depolorizer{data: readbuffer{}, done: true}},
		{"float32", new(float32), &Depolorizer{data: readbuffer{}, done: true}},
		{"float64", new(float64), &Depolorizer{data: readbuffer{}, done: true}},
		{"big.Int", new(big.Int), &Depolorizer{data: readbuffer{}, done: true}},
		{"Raw", new(Raw), &Depolorizer{data: readbuffer{}, done: true}},
		{"Document", new(Document), &Depolorizer{data: readbuffer{}, done: true}},
		{"[]float64", new([]float64), &Depolorizer{data: readbuffer{}, done: true}},
		{"[2]string", new([2]string), &Depolorizer{data: readbuffer{}, done: true}},
		{"map[string]string", new(map[string]string), &Depolorizer{data: readbuffer{}, done: true}},
		{"IntegerObject", new(IntegerObject), &Depolorizer{data: readbuffer{}, done: true}},
		{"CustomEncodeObject", new(CustomEncodeObject), &Depolorizer{data: readbuffer{}, done: true}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.buffer.Depolorize(test.object)
			assert.EqualError(t, err, ErrInsufficientWire.Error())
		})
	}
}
