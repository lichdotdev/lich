package routes

import (
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/commitmsg"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/rpc"
)

// Project exposes the project service as api declares it.
func Project(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectShowCode, s.ShowCode)
	rpc.Handle(d, api.ProjectCheckLog, s.CheckLog)
	rpc.Handle(d, api.ProjectJobLog, s.JobLog)
	projectFiles(d, s)
	projectChanges(d, s)
	projectCommits(d, s)
	projectBranches(d, s)
	projectPullRequests(d, s)
	projectPullRequestWrites(d, s)
	rpc.Handle(d, api.ProjectChannelDeliveries, s.ChannelDeliveries)
}

func projectFiles(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectOpen, s.Open)
	rpc.Handle(d, api.ProjectHome, s.Home)
	rpc.Handle(d, api.ProjectRelocate, s.Relocate)
	rpc.Handle(d, api.ProjectRelocateTo, s.RelocateTo)
	rpc.Handle(d, api.ProjectExists, s.Exists)
	rpc.Handle(d, api.ProjectMissing, s.Missing)
	rpc.Handle(d, api.ProjectFolders, s.Folders)
	rpc.Handle(d, api.ProjectPickFile, s.PickFile)
	rpc.Handle(d, api.ProjectPickDirectory, s.PickDirectory)
	rpc.Handle(d, api.ProjectPickSaveFile, s.PickSaveFile)
	rpc.Handle(d, api.ProjectTree, s.Tree)
	rpc.Handle(d, api.ProjectSearch, s.Search)
	rpc.Handle(d, api.ProjectReadFile, s.ReadFile)
	rpc.Handle(d, api.ProjectReadFileAt, s.ReadFileAt)
	rpc.Handle(d, api.ProjectWriteFile, s.WriteFile)
	rpc.Handle(d, api.ProjectFileLines, s.FileLines)
}

func projectChanges(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectDiff, s.Diff)
	rpc.Handle(d, api.ProjectDiffText, s.DiffText)
	rpc.Handle(d, api.ProjectDiscardFile, s.DiscardFile)
	rpc.Handle(d, api.ProjectRevertLines, s.RevertLines)
	rpc.Handle(d, api.ProjectRestoreLines, s.RestoreLines)
	rpc.Handle(d, api.ProjectCarryUncommitted, s.CarryUncommitted)
	rpc.Handle(d, api.ProjectCommitIdentity, s.CommitIdentity)
}

func projectCommits(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectGitChanges, s.GitChanges)
	rpc.Handle(d, api.ProjectGitStage, s.GitStage)
	rpc.Handle(d, api.ProjectGitUnstage, s.GitUnstage)
	rpc.Handle(d, api.ProjectGitCreateCommit, s.GitCreateCommit)
	rpc.Handle(d, api.ProjectGitPush, s.GitPush)
	rpc.Handle(d, api.ProjectGitPublish, s.GitPublish)
	rpc.Handle(d, api.ProjectGitPull, s.GitPull)
}

// CommitMessage exposes the agent that writes a commit message, a project
// method in api that lives outside the project service: it runs a provider.
func CommitMessage(d *rpc.Handler, s *commitmsg.Service) {
	rpc.Handle(d, api.ProjectGitWriteMessage, s.GitWriteMessage)
	rpc.Handle(d, api.ProjectGitWritePullRequest, s.GitWritePullRequest)
}

func projectBranches(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectBranchesOf, s.BranchesOf)
	rpc.Handle(d, api.ProjectBaseStatus, s.BaseStatus)
	rpc.Handle(d, api.ProjectBaseFreshness, s.BaseFreshness)
	rpc.Handle(d, api.ProjectBranchRules, s.BranchRules)
	rpc.Handle(d, api.ProjectListBranches, s.ListBranches)
	rpc.Handle(d, api.ProjectGitLog, s.GitLog)
	rpc.Handle(d, api.ProjectGitAuthors, s.GitAuthors)
	rpc.Handle(d, api.ProjectGitRefs, s.GitRefs)
	rpc.Handle(d, api.ProjectGitCommit, s.GitCommit)
	rpc.Handle(d, api.ProjectGitCommitDiff, s.GitCommitDiff)
	rpc.Handle(d, api.ProjectGitCheckout, s.GitCheckout)
	rpc.Handle(d, api.ProjectGitMergePreview, s.GitMergePreview)
	rpc.Handle(d, api.ProjectGitMerge, s.GitMerge)
	rpc.Handle(d, api.ProjectGitMergeUndo, s.GitMergeUndo)
	rpc.Handle(d, api.ProjectGitConflict, s.GitConflict)
	rpc.Handle(d, api.ProjectGitResolveFile, s.GitResolveFile)
	rpc.Handle(d, api.ProjectGitBlame, s.GitBlame)
	rpc.Handle(d, api.ProjectGitMergeAbort, s.GitMergeAbort)
	rpc.Handle(d, api.ProjectGitMergeCommit, s.GitMergeCommit)
	rpc.Handle(d, api.ProjectGitMarkResolved, s.GitMarkResolved)
	rpc.Handle(d, api.ProjectGitCreateBranch, s.GitCreateBranch)
	rpc.Handle(d, api.ProjectGitRenameBranch, s.GitRenameBranch)
	rpc.Handle(d, api.ProjectGitBranchOnly, s.GitBranchOnly)
	rpc.Handle(d, api.ProjectGitDeleteBranch, s.GitDeleteBranch)
	rpc.Handle(d, api.ProjectListCheckouts, s.ListCheckouts)
	rpc.Handle(d, api.ProjectCreateWorktree, s.CreateWorktree)
	rpc.Handle(d, api.ProjectCreateWorktreeFromPR, s.CreateWorktreeFromPR)
	rpc.Handle(d, api.ProjectRemoveWorktree, s.RemoveWorktree)
	rpc.Handle(d, api.ProjectWorktreeDirty, s.WorktreeDirty)
	rpc.Handle(d, api.ProjectUncommittedFiles, s.UncommittedFiles)
	rpc.Handle(d, api.ProjectWorktreeAdopted, s.WorktreeAdopted)
	rpc.Handle(d, api.ProjectNestedWorktree, s.NestedWorktree)
	rpc.Handle(d, api.ProjectWorktrees, s.Worktrees)
	rpc.Handle(d, api.ProjectCleanUpWorktree, s.CleanUpWorktree)
	rpc.Handle(d, api.ProjectWorktreeSize, s.WorktreeSize)
}

func projectPullRequests(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectGitHubAccounts, s.GitHubAccounts)
	rpc.Handle(d, api.ProjectGitLabAccounts, s.GitLabAccounts)
	rpc.Handle(d, api.ProjectGlobalCommitIdentity, s.GlobalCommitIdentity)
	rpc.Handle(d, api.ProjectSetGlobalCommitIdentity, s.SetGlobalCommitIdentity)
	rpc.Handle(d, api.ProjectGitHubAccountOf, s.GitHubAccountOf)
	rpc.Handle(d, api.ProjectForge, s.Forge)
	rpc.Handle(d, api.ProjectIssue, s.Issue)
	rpc.Handle(d, api.ProjectReference, s.Reference)
	rpc.Handle(d, api.ProjectReferences, s.References)
	rpc.Handle(d, api.ProjectRecheckPullRequest, s.RecheckPullRequest)
	rpc.Handle(d, api.ProjectLinkPullRequest, s.LinkPullRequest)
	rpc.Handle(d, api.ProjectUnlinkPullRequest, s.UnlinkPullRequest)
	rpc.Handle(d, api.ProjectSessionPullRequests, s.SessionPullRequests)
	rpc.Handle(d, api.ProjectMergedPullRequests, s.MergedPullRequests)
	rpc.Handle(d, api.ProjectListPullRequests, s.ListPullRequests)
	rpc.Handle(d, api.ProjectPullRequestDetail, s.PullRequestDetail)
	rpc.Handle(d, api.ProjectPullRequestConversation, s.PullRequestConversation)
	rpc.Handle(d, api.ProjectPullRequestAvatar, s.PullRequestAvatar)
	rpc.Handle(d, api.ProjectPullRequestDiff, s.PullRequestDiff)
	rpc.Handle(d, api.ProjectPullRequestMergeBase, s.PullRequestMergeBase)
	rpc.Handle(d, api.ProjectCommitRangeDiff, s.CommitRangeDiff)
	rpc.Handle(d, api.ProjectPullRequestConflicts, s.PullRequestConflicts)
	rpc.Handle(d, api.ProjectCreatePullRequest, s.CreatePullRequest)
	rpc.Handle(d, api.ProjectPullRequestForm, s.PullRequestForm)
	rpc.Handle(d, api.ProjectSubmitPullRequest, s.SubmitPullRequest)
	rpc.Handle(d, api.ProjectMergePullRequest, s.MergePullRequest)
}

func projectPullRequestWrites(d *rpc.Handler, s *project.Service) {
	rpc.Handle(d, api.ProjectEditPullRequestTitle, s.EditPullRequestTitle)
	rpc.Handle(d, api.ProjectEditPullRequestBody, s.EditPullRequestBody)
	rpc.Handle(d, api.ProjectCommentOnPullRequest, s.CommentOnPullRequest)
	rpc.Handle(d, api.ProjectEditPullRequestComment, s.EditPullRequestComment)
	rpc.Handle(d, api.ProjectDeletePullRequestComment, s.DeletePullRequestComment)
	rpc.Handle(d, api.ProjectSubmitReview, s.SubmitReview)
	rpc.Handle(d, api.ProjectEditReviewBody, s.EditReviewBody)
	rpc.Handle(d, api.ProjectEditReviewComment, s.EditReviewComment)
	rpc.Handle(d, api.ProjectDeleteReviewComment, s.DeleteReviewComment)
	rpc.Handle(d, api.ProjectReplyToReviewThread, s.ReplyToReviewThread)
	rpc.Handle(d, api.ProjectResolveReviewThread, s.ResolveReviewThread)
	rpc.Handle(d, api.ProjectAwaitThreadFix, s.AwaitThreadFix)
	rpc.Handle(d, api.ProjectMarkThreadFixed, s.MarkThreadFixed)
	rpc.Handle(d, api.ProjectThreadFixes, s.ThreadFixes)
}
