package platform

import (
	"naokiagents/adapters/toolprovider/platform/fs"
	"naokiagents/adapters/toolprovider/platform/git"
	"naokiagents/adapters/toolprovider/platform/shell"
)

// RegisterAllTools registers all platform tools (filesystem, git, shell).
func RegisterAllTools(p *Provider) error {
	root := p.root
	runner := p.runner

	// Register filesystem tools
	if err := p.Register(fs.ReadFileDefinition(), fs.NewReadFileHandler(root)); err != nil {
		return err
	}
	if err := p.Register(fs.WriteFileDefinition(), fs.NewWriteFileHandler(root)); err != nil {
		return err
	}
	if err := p.Register(fs.EditFileDefinition(), fs.NewEditFileHandler(root)); err != nil {
		return err
	}
	if err := p.Register(fs.ListDirDefinition(), fs.NewListDirHandler(root)); err != nil {
		return err
	}
	if err := p.Register(fs.SearchFilesDefinition(), fs.NewSearchFilesHandler(root)); err != nil {
		return err
	}
	if err := p.Register(fs.FindFilesDefinition(), fs.NewFindFilesHandler(root)); err != nil {
		return err
	}

	// Register git tools
	if err := p.Register(git.StatusDefinition(), git.NewStatusHandler(root, runner)); err != nil {
		return err
	}
	if err := p.Register(git.DiffDefinition(), git.NewDiffHandler(root, runner)); err != nil {
		return err
	}
	if err := p.Register(git.CommitDefinition(), git.NewCommitHandler(root, runner)); err != nil {
		return err
	}
	if err := p.Register(git.LogDefinition(), git.NewLogHandler(root, runner)); err != nil {
		return err
	}
	if err := p.Register(git.CheckoutDefinition(), git.NewCheckoutHandler(root, runner)); err != nil {
		return err
	}
	if err := p.Register(git.BranchDefinition(), git.NewBranchHandler(root, runner)); err != nil {
		return err
	}

	// Register shell tool
	if err := p.Register(shell.ExecDefinition(), shell.NewExecHandler(root, runner)); err != nil {
		return err
	}

	return nil
}
