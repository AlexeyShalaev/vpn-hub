//go:build !windows

// Package sealed closes files with a key that the system keeps for the account that writes them. Only Windows has such a
// thing for every program, elsewhere the rights of the folder close them.
package sealed

func Close(open []byte) ([]byte, error)  { return open, nil }
func Open(sealed []byte) ([]byte, error) { return sealed, nil }
