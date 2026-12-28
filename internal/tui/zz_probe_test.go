package tui

import (
	"fmt"
	"testing"
)

func TestZZProbeStyled(t *testing.T) {
	m := styledReader()
	fmt.Println("===FRAME===")
	fmt.Println(m.render())
	fmt.Println("===END===")
}
