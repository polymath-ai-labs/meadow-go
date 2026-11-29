package meadow

import "github.com/oapi-codegen/nullable"

// Nullable is an optional field of a request type that the API also accepts
// as null. It has three states, so an update sends only what you set:
//
//   - the zero value is left out of the request, and the server keeps the
//     field as it is;
//   - [Null] sends null, which clears the field;
//   - [NullableValue] sends the value.
//
// Response types do not use it: a nullable response field is a plain
// pointer, nil when the API sent null or left the field out.
//
//	// Rename a key and change nothing else:
//	client.Keys.Update(ctx, keyID, meadow.KeyUpdate{Name: meadow.NullableValue("ci")})
//	// Remove its token limit:
//	client.Keys.Update(ctx, keyID, meadow.KeyUpdate{MaxTokens: meadow.Null[int]()})
type Nullable[T any] = nullable.Nullable[T]

// NullableValue returns a [Nullable] that sends v.
func NullableValue[T any](v T) Nullable[T] { return nullable.NewNullableWithValue(v) }

// Null returns a [Nullable] that sends null.
func Null[T any]() Nullable[T] { return nullable.NewNullNullable[T]() }
