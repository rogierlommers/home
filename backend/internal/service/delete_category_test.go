package service

import (
	"context"
	"errors"
	"home/internal/config"
	"home/internal/repository"
	"testing"
)

func TestDeleteCategoryValidationAndMissingMapping(t *testing.T) {
	s := New(repository.NewMemoryStore(), nil, config.Config{})
	defer s.Close()
	for _, id := range []int64{0, -1} {
		if err := s.DeleteCategory(context.Background(), id); !errors.Is(err, ErrInvalidCategoryInput) {
			t.Fatalf("invalid id %d: %v", id, err)
		}
	}
	if err := s.DeleteCategory(context.Background(), 123); !errors.Is(err, ErrCategoryNotFound) {
		t.Fatalf("missing category: %v", err)
	}
}
