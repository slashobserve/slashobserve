-- name: ListSchemaProblems :many
SELECT schema_problems()::text AS problem;
