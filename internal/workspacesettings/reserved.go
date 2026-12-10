package workspacesettings

import "slices"

const (
	EnvironmentModelListKey = "model_list.environment"
	StarterImportKey        = "starter_import"
)

var reservedKeys = []string{EnvironmentModelListKey, StarterImportKey}

func ReservedKeys() []string { return slices.Clone(reservedKeys) }

func IsReservedKey(key string) bool { return slices.Contains(reservedKeys, key) }
