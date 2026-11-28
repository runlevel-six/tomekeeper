package store

// StreamSQL exposes the query Stream runs, so the integration tests can EXPLAIN
// exactly what a list executes rather than a copy of it that could drift.
func StreamSQL(userID UserID, q StreamQuery) (string, []any) {
	return q.streamSQL(userID)
}
