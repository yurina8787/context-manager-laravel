package jobs

import "app/actions"

// SyncGitHubTasks refreshes a project's task board from its GitHub repository. The job's code
// is in actions so that actions.RequestGitHubTasksSync can queue it without an import cycle.
type SyncGitHubTasks = actions.SyncGitHubTasksJob
