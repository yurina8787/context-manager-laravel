package jobs

import "app/actions"

// SyncProject exports a project's formal documents to its git directory. The job's code
// is in actions so that actions.RequestProjectSync can queue it without an import cycle.
type SyncProject = actions.SyncProjectJob
