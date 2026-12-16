package viewer

import (
	"os/exec"
	"runtime"
	"strings"

	"github.com/andreac998/Git-SySpec/internal/errs"
)

// OpenBrowser launches the user's default browser pointing exclusively to a local 127.0.0.1 viewer URL.
func OpenBrowser(targetURL string) error {
	if !strings.HasPrefix(targetURL, "http://127.0.0.1:") {
		return errs.New(errs.ErrInvalidArgument, "refusing to open non-loopback URL in browser")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
	case "darwin":
		cmd = exec.Command("open", targetURL)
	default:
		cmd = exec.Command("xdg-open", targetURL)
	}
	return cmd.Start()
}
