package workspacesettings

import "slices"

const EnvironmentModelListKey = "model_list.environment"

var reservedKeys = []string{EnvironmentModelListKey}

func ReservedKeys() []string { return slices.Clone(reservedKeys) }

func IsReservedKey(key string) bool { return slices.Contains(reservedKeys, key) }
