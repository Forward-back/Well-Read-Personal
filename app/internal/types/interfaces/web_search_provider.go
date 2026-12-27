package interfaces

import (
	"context"

	"gaze/internal/types"
)

// WebSearchProviderRepository defines the repository interface for web search provider CRUD
type WebSearchProviderRepository interface {
	// Create creates a new web search provider
	Create(ctx context.Context, provider *types.WebSearchProviderEntity) error
	// GetByID retrieves a web search provider by ID within a tenant scope
	GetByID(ctx context.Context, tenantID uint64, id string) (*types.WebSearchProviderEntity, error)
	// GetDefault retrieves the default provider (is_default=true) for a tenant, or nil if none.
	GetDefault(ctx context.Context, tenantID uint64) (*types.WebSearchProviderEntity, error)
	// List lists all web search providers for a tenant
	List(ctx context.Context, tenantID uint64) ([]*types.WebSearchProviderEntity, error)
	// Update updates a web search provider
	Update(ctx context.Context, provider *types.WebSearchProviderEntity) error
	// Delete deletes a web search provider (soft delete)
	Delete(ctx context.Context, tenantID uint64, id string) error
	// ClearDefault clears the default flag for all providers of a tenant, optionally excluding one
	ClearDefault(ctx context.Context, tenantID uint64, excludeID string) error
}
