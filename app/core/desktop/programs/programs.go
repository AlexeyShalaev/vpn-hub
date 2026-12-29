// Package programs lists the programs that a person can choose on this computer. The window and the command line show the
// same ones. It runs on behalf of the person and not of the service, which has all rights.
package programs

// Program has the id that the core knows it by: a file name on Windows, a folder or a file on the others.
type Program struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
