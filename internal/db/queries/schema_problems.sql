-- name: ListSchemaProblems :many
SELECT schema_problems()::text AS problem;

-- name: ListSchemaNotes :many
SELECT schema_notes()::text AS note;
