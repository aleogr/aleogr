// The fechamento component of Loja: a job that runs, finishes and stops.
package main

import (
	"fmt"
	"io"
	"log"
	"os"
)

// run does the work of the job and says what it did.
func run(out io.Writer) error {
	_, err := fmt.Fprintln(out, "fechamento of Loja: nothing to do yet")
	return err
}

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
