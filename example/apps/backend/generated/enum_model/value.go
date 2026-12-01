package enum_model

import (
	"fmt"
)

type Value string

const (
	Account      Value = "Account"
	Group        Value = "Group"
	Project      Value = "Project"
	Task         Value = "Task"
	TenantRecord Value = "TenantRecord"
	User         Value = "User"
)

func (v Value) ToString() (string, error) {
	switch v {
	case Account:
		return string(v), nil
	case Group:
		return string(v), nil
	case Project:
		return string(v), nil
	case Task:
		return string(v), nil
	case TenantRecord:
		return string(v), nil
	case User:
		return string(v), nil
	default:
		return "", fmt.Errorf("invalid enum_model.Value: %s", v)
	}
}

func Validate(v Value) error {
	switch v {
	case Account:
		return nil
	case Group:
		return nil
	case Project:
		return nil
	case Task:
		return nil
	case TenantRecord:
		return nil
	case User:
		return nil
	default:
		return fmt.Errorf("invalid enum_model.Value: %s", v)
	}
}
