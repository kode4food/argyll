package schemaqualified

type Placed struct {
	Order string `argyll:"urn:acme:billing/order"`
	Total int    `argyll:"urn:acme:billing/total"`
}

//argyll:step
func Place() Placed {
	return Placed{}
}
