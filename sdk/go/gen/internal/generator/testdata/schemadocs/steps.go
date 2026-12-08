package schemadocs

type (
	Settlement struct {
		Receipt Receipt
		Refund  *Refund
		Other   Undocumented
		Count   int
	}

	// Refund records returned money
	Refund struct {
		ID string
	}

	Undocumented struct {
		ID string
	}
)

// Receipt records a completed charge
type Receipt struct {
	ID string
}

//argyll:step
func Settle() Settlement {
	return Settlement{}
}
