package schematypes

type (
	Shapes struct {
		Count  uint
		Ratio  float64
		Maybe  *bool
		Nested Inner
		Labels []string
		Limits map[string]int
	}

	Inner struct {
		Label string
	}
)

//argyll:step
func Shape() Shapes {
	return Shapes{}
}

//argyll:step
func Silent() error {
	return nil
}
