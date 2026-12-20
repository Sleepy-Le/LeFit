package privacy

import "testing"

func TestProductionProcessors(t *testing.T) {
	defer func() { processors = nil }()
	ConfigureProcessors("prod", "photo")
	if !available("health") || !available("photo") || available("vision") || available("memory") || available("ai") {
		t.Fatal("unexpected processor availability")
	}
}
