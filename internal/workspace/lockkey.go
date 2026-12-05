package workspace

import "context"

// A workspace id has a fixed length and no colon, so no two workspaces can build the same key.
func LockKey(ctx context.Context, name string) string {
	return Field(ctx) + ":" + name
}

func LockKeys(ctx context.Context, names []string) []string {
	keys := make([]string, len(names))
	for i, name := range names {
		keys[i] = LockKey(ctx, name)
	}
	return keys
}
