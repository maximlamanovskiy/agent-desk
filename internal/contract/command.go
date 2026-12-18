package contract

type Command struct {
	Op, Actor, Key string
	Fields         map[string]string
}
