package agterm

import "agent-desk/internal/contract"

func (Host) ValidateReference(ref string) error {
	if !identifier.MatchString(ref) {
		return contract.Fail("invalid_request")
	}
	return nil
}
