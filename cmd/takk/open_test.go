package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestChooseBoard(t *testing.T) {
	boards := []board.Board{
		{ID: 3, Name: "alpha"}, {ID: 4, Name: "Demo board"}, {ID: 7, Name: "dup"}, {ID: 8, Name: "DUP"}, {ID: 9, Name: "x", Title: "Shown title"},
	}
	for _, tc := range []struct {
		ref  string
		want int64
		err  string
	}{
		{"3", 3, ""},
		{"demo BOARD", 4, ""},
		{"shown title", 9, ""},
		{"99", 0, "no board"},
		{"missing", 0, "no board"},
		{"dup", 0, "2 boards are named"},
	} {
		got, err := chooseBoard(boards, tc.ref)
		if tc.err == "" && (err != nil || got != tc.want) {
			t.Errorf("%q = %d, %v; want %d", tc.ref, got, err, tc.want)
		}
		if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%q error = %v; want %q", tc.ref, err, tc.err)
		}
	}
}

func TestOpenRejectsPositionalArguments(t *testing.T) {
	err := openCommand(context.Background(), []string{"extra"}, &bytes.Buffer{}, &bytes.Buffer{}, func(context.Context, string) bool {
		t.Fatal("opener ran")
		return false
	})
	if err == nil || !strings.Contains(err.Error(), "no positional") {
		t.Fatalf("error = %v", err)
	}
}
