package mcp

import (
	"context"
	"fmt"
	"testing"
)

func TestManagerLoadMcp(t *testing.T) {

	if err := Global().LoadAndConnect(context.Background()); err != nil {
		t.Fatal(err)
	}
	fmt.Println(Global())
}
