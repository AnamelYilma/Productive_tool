Copy of git.sr.ht/~jackmordaunt/go-toast/v2 v2.0.3 (see LICENSE), with only the native Windows notifications.

The PowerShell way of showing them is removed, because the app does not use it. It needs text/template, which makes
the Go linker keep every unused method in the program: about 2.4 MB.
