package host

type Entry struct {
	ID, Label                       string
	NeedsTarget, Direct, Simulation bool
	SessionHost
}
