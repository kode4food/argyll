package schemarecursive

type Node struct {
	Name     string
	Children []Node
	Next     *Node
}

//argyll:step
func Walk(args struct{ Root Node }) struct{ Root Node } {
	return args
}
