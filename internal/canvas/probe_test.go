package canvas

import (
	"fmt"
	"testing"

	"github.com/nulab/autog"
	"github.com/nulab/autog/graph"
)

func TestProbe(t *testing.T) {
	l := autog.Layout(graph.EdgeSlice{{"a", "b"}, {"a", "c"}, {"b", "a"}, {"c", "d"}, {"x", "y"}, {"b", "b"}, {"a", "b"}},
		autog.WithNodeFixedSize(10, 4), autog.WithLayerSpacing(6), autog.WithNodeSpacing(4))
	for _, n := range l.Nodes {
		fmt.Println(n.ID, n.X, n.Y, n.W, n.H)
	}
}
