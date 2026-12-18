package contract

import "errors"

type Result map[string]any

func Fail(code string) error { return errors.New(code) }
