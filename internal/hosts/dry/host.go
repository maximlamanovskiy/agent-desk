package dry

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/host"
	"context"
)

type Host struct{}

func (Host) Launch(context.Context, host.Launch) (host.Receipt, error) { return host.Receipt{}, nil }
func (Host) ValidateTarget(s string) error {
	if s != "" {
		return contract.Fail("invalid_request")
	}
	return nil
}
func (Host) ValidateReference(string) error { return contract.Fail("invalid_request") }
