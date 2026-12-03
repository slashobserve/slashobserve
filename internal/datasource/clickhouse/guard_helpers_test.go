package clickhouse

func guard(query string) (string, error) { return guardWith(query, nil) }
