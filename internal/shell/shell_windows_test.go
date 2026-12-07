//go:build windows

package shell

import "testing"

func TestFormatOpenFolderCmdLine(t *testing.T) {
	cases := []struct {
		abs  string
		want string
	}{
		{`C:\`, `explorer.exe C:\`},
		{`D:\`, `explorer.exe D:\`},
		{`C:\Users\me\Downloads\QuickDrop`, `explorer.exe "C:\Users\me\Downloads\QuickDrop"`},
		{`C:\My Folder\QuickDrop`, `explorer.exe "C:\My Folder\QuickDrop"`},
	}

	for _, tc := range cases {
		if got := formatOpenFolderCmdLine(tc.abs); got != tc.want {
			t.Errorf("formatOpenFolderCmdLine(%q) = %q, want %q", tc.abs, got, tc.want)
		}
	}
}
