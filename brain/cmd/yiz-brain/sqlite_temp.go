package main

// usesLocalSQLite mirrors the case-sensitive command dispatch in main.
func usesLocalSQLite(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "run", "serve", "mcp", "tui", "search", "save", "delete", "timeline", "conflicts", "doctor", "context", "stats", "export", "import", "import-engram", "sync", "obsidian-export", "projects":
		return true
	}
	return false
}
