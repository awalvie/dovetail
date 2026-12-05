// Package catalog reads the schema of a live database.
package catalog

import (
	"context"

	"github.com/awalvie/dovetail/internal/schema"
)

// Reader turns a connection into a schema model.
// There is one Reader per database.
type Reader interface {
	Read(ctx context.Context, connection string) (*schema.Schema, error)
}
