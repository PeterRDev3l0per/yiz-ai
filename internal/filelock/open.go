package filelock

// beforeOpen gives tests a deterministic substitution
// point immediately before the platform's atomic no-follow open.
var beforeOpen func(string)

func runBeforeOpen(path string) {
	if hook := beforeOpen; hook != nil {
		hook(path)
	}
}
