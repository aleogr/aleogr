package main

import (
	"bytes"
	"testing"
)

func TestTheJobEndsWell(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Error("the job said nothing")
	}
}
