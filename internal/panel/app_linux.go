package panel

import (
	"fmt"
	"os"
	"strings"
)

var findApp = func() int {
	return climb(os.Getppid(), func(pid int) (process, bool) {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		line := string(raw)
		from, to := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
		if err != nil || from < 0 || to < from {
			return process{}, false
		}
		p := process{name: line[from+1 : to]}
		var state string
		_, err = fmt.Sscan(line[to+1:], &state, &p.parent)
		return p, err == nil
	})
}
