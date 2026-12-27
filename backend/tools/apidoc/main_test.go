package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/pradiptac/socman/backend/api"
)

func TestDocumentIsUpToDate(t *testing.T) {
	want, err := write(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../" + target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("API.md is out of date: run `make generate`")
	}
}
