package meadow

import (
	"context"
	"fmt"
	"net/http"

	"github.com/polymath-ai-labs/meadow-go/internal/apigen"
)

// KeysService holds the API key operations. Get it from [Client].
type KeysService struct{ c *Client }

// CreatedKey is a key as [KeysService.Create] returns it: the key and its
// secret, which is shown once.
type CreatedKey struct {
	Key
	// Secret is the key itself, starting with mdw_. Store it now: it is not
	// returned again.
	Secret *string `json:"secret,omitempty"`
}

// Format prints the key with its secret as [redacted]. encoding/json still
// writes the secret.
func (k CreatedKey) Format(f fmt.State, _ rune) {
	type plain CreatedKey
	apigen.FormatRedacted(f, "meadow.CreatedKey", plain(k), "secret")
}

// String prints the key with its secret as [redacted].
func (k CreatedKey) String() string { return fmt.Sprint(k) }

// GoString prints the key with its secret as [redacted].
func (k CreatedKey) GoString() string { return fmt.Sprint(k) }

// RotatedKey is a key as [KeysService.Rotate] returns it: the key and its
// new secret, which is shown once. It has the fields of [CreatedKey].
type RotatedKey struct {
	Key
	// Secret is the new key itself, starting with mdw_. Store it now: it is
	// not returned again.
	Secret *string `json:"secret,omitempty"`
}

// Format prints the key with its secret as [redacted]. encoding/json still
// writes the secret.
func (k RotatedKey) Format(f fmt.State, _ rune) {
	type plain RotatedKey
	apigen.FormatRedacted(f, "meadow.RotatedKey", plain(k), "secret")
}

// String prints the key with its secret as [redacted].
func (k RotatedKey) String() string { return fmt.Sprint(k) }

// GoString prints the key with its secret as [redacted].
func (k RotatedKey) GoString() string { return fmt.Sprint(k) }

// Create mints a key (createKey). It is sent once on a 5xx or a lost
// connection: list the keys before you mint again.
func (s *KeysService) Create(ctx context.Context, body KeyCreate, opts ...RequestOption) (*CreatedKey, error) {
	params := &apigen.CreateKeyParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	return callJSON[CreatedKey](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewCreateKeyRequest(server, params, body)
	}})
}

// Get reads a key (getKey).
func (s *KeysService) Get(ctx context.Context, keyID string, opts ...RequestOption) (*Key, error) {
	if err := pathIDs("keyID", keyID); err != nil {
		return nil, err
	}
	return callJSON[Key](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewGetKeyRequest(server, keyID)
	}})
}

// GetCurrent reads the key the client calls with (getCurrentKey).
func (s *KeysService) GetCurrent(ctx context.Context, opts ...RequestOption) (*Key, error) {
	return callJSON[Key](ctx, s.c, call{opts: opts, safe: true, build: apigen.NewGetCurrentKeyRequest})
}

// List returns the first page of keys (listKeys).
func (s *KeysService) List(ctx context.Context, params *ListKeysParams, opts ...RequestOption) (*Page[Key], error) {
	return getPage[Key](ctx, s.c, params, opts, apigen.NewListKeysRequest,
		func(p *ListKeysParams, cursor *string) { p.Cursor = cursor })
}

// Update changes the fields of a key that body sets (updateKey).
func (s *KeysService) Update(ctx context.Context, keyID string, body KeyUpdate, opts ...RequestOption) (*Key, error) {
	if err := pathIDs("keyID", keyID); err != nil {
		return nil, err
	}
	return callJSON[Key](ctx, s.c, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewUpdateKeyRequest(server, keyID, body)
	}})
}

// Revoke revokes a key (revokeKey).
func (s *KeysService) Revoke(ctx context.Context, keyID string, opts ...RequestOption) error {
	if err := pathIDs("keyID", keyID); err != nil {
		return err
	}
	return s.c.doJSON(ctx, call{opts: opts, safe: true, build: func(server string) (*http.Request, error) {
		return apigen.NewRevokeKeyRequest(server, keyID)
	}}, nil)
}

// Rotate replaces the secret of a key and returns the new one, which is shown
// once (rotateKey). Set GracePeriodSeconds to keep the old secret working for
// a while. It sends an Idempotency-Key, as [KeysService.Create] does: the
// one from [WithIdempotencyKey], else a random one, and none on a client with
// a session token. It is still sent once on a 5xx or a lost connection, as a
// repeat would rotate again: read the key before you rotate again.
func (s *KeysService) Rotate(ctx context.Context, keyID string, body KeyRotate, opts ...RequestOption) (*RotatedKey, error) {
	if err := pathIDs("keyID", keyID); err != nil {
		return nil, err
	}
	params := &apigen.RotateKeyParams{IdempotencyKey: s.c.idempotencyKey(nil, opts)}
	return callJSON[RotatedKey](ctx, s.c, call{opts: opts, build: func(server string) (*http.Request, error) {
		return apigen.NewRotateKeyRequest(server, keyID, params, body)
	}})
}
