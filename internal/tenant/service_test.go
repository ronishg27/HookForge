package tenant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fakeRepository struct {
	tenant *Tenant
	err    error
}

func (f *fakeRepository) Create(_ context.Context, tenant *Tenant) error {
	if f.err != nil {
		return f.err
	}

	f.tenant = tenant
	return nil
}

func (f *fakeRepository) GetByID(
	_ context.Context,
	_ uuid.UUID,
) (*Tenant, error) {
	return f.tenant, f.err
}

func TestService_Create_Success(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)

	result, err := service.Create(context.Background(), "  HookForge  ")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if result.ID == uuid.Nil {
		t.Fatal("tenant ID should not be nil")
	}

	if result.Name != "HookForge" {
		t.Errorf("name = %q, want HookForge", result.Name)
	}

	if repo.tenant != result {
		t.Fatal("tenant should be persisted through repository")
	}
}

func TestService_Create_InvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		tenantName string
	}{
		{name: "empty name", tenantName: ""},
		{name: "whitespace only", tenantName: "   "},
		{name: "name too long", tenantName: strings.Repeat("a", 101)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}
			service := NewService(repo)

			result, err := service.Create(
				context.Background(),
				tt.tenantName,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("error = %v, want ErrInvalidInput", err)
			}

			if result != nil {
				t.Fatal("result should be nil")
			}

			if repo.tenant != nil {
				t.Fatal("repository should not be called")
			}
		})
	}
}

func TestService_Create_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database connection failed")

	repo := &fakeRepository{
		err: expectedErr,
	}
	service := NewService(repo)

	result, err := service.Create(
		context.Background(),
		"HookForge",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("error = %v, want %v", err, expectedErr)
	}

	if result != nil {
		t.Fatal("result should be nil")
	}
}
