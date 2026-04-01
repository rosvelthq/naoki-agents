package tool

const (
	MaxToolOutputLen   = 30_000  // chars — general tool output cap
	MaxFileReadLines   = 2_000   // lines — read_file line cap
	MaxFileReadLineLen = 2_000   // chars per line — read_file line-width cap
	MaxFileReadBytes   = 256_000 // bytes — read_file total size cap
	MaxGrepResults     = 100     // files — search_files result cap
	MaxListDirEntries  = 1_000   // entries — list_dir cap
	MaxErrorLen        = 10_000  // chars — error output cap
)
