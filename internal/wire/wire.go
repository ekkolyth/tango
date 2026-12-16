package wire

// DateTimePattern is the accepted date-time grammar. It is valid in both Go's
// regexp and JavaScript's RegExp.
const DateTimePattern = `^\d{4}-\d{2}-\d{2}T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(\.\d{1,9})?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`

// DatePattern is the accepted date grammar, valid in both Go's regexp and
// JavaScript's RegExp; the root package keeps a copy that date_test.go pins to this one
const DatePattern = `^\d{4}-\d{2}-\d{2}$`

const UUIDPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

// bounds of integers a JavaScript number represents exactly
const (
	MaxSafeInteger = 9007199254740991
	MinSafeInteger = -9007199254740991
)

// MaxDepth is the deepest nesting of a JSON value that a recursive type
// accepts. A scalar is depth 0, an object or array is 1 plus its deepest
// member, and an empty one is 1.
const MaxDepth = 64
