package app

import (
	"context"
	"testing"
)

func TestHelpCommand(t *testing.T) {
	t.Parallel()

	if code := New().Run(context.Background(), []string{"help"}); code != 0 {
		t.Fatalf("Run(help) = %d", code)
	}
}

func TestUnknownCommand(t *testing.T) {
	t.Parallel()

	if code := New().Run(context.Background(), []string{"unknown"}); code != 2 {
		t.Fatalf("Run(unknown) = %d", code)
	}
}
