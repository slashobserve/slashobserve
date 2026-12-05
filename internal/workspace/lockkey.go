package workspace

import "context"

// The default workspace keeps the bare name, which is what servers before workspaces locked on, so old and new servers still exclude each other.
// A workspace id has a fixed length and no colon, so no two other workspaces can build the same key.
func Qualify(workspaceID, name string) string {
	if workspaceID == "" || workspaceID == DefaultID {
		return name
	}
	return workspaceID + ":" + name
}

func LockKey(ctx context.Context, name string) string {
	return Qualify(Field(ctx), name)
}

func LockKeys(ctx context.Context, names []string) []string {
	keys := make([]string, len(names))
	for i, name := range names {
		keys[i] = Qualify(Field(ctx), name)
	}
	return keys
}
