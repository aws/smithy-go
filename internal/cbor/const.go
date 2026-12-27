package cbor

type majorType byte

const (
	majorTypeUint   majorType = 0
	majorTypeNegInt majorType = 1
	majorTypeSlice  majorType = 2
	majorTypeString majorType = 3
	majorTypeList   majorType = 4
	majorTypeMap    majorType = 5
	majorTypeTag    majorType = 6
	majorType7      majorType = 7
)

// RFC 8949 tags used for the arbitrary-precision numeric types.
const (
	tagUnsignedBignum  = 2
	tagNegBignum       = 3
	tagDecimalFraction = 4
)

const (
	minorArg1       = 24
	minorArg2       = 25
	minorArg4       = 26
	minorArg8       = 27
	minorIndefinite = 31
)

const (
	major7False     = 20
	major7True      = 21
	major7Nil       = 22
	major7Undefined = 23
	major7Float16   = minorArg2
	major7Float32   = minorArg4
	major7Float64   = minorArg8
)

// maps minor argument indicators (minorArg1..minorArg8) to the number of bytes
// that follow for the argument value
var argSizes = [4]int{1, 2, 4, 8}

// maps minor values (minorArg1..minorArg8) in major type 7 to the number of
// payload bytes that follow
var major7ExtraSizes = [4]int{0, 2, 4, 8}
