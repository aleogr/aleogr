// The fechamento component of Loja: a job that runs, finishes and stops.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
)

// run does the work of the job and says what it did. It has nothing to do
// yet: it says whether the database answers, and ends well either way.
func run(out io.Writer) error {
	if _, err := fmt.Fprintln(out, "fechamento of Loja: nothing to do yet"); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, database(context.Background()))
	return err
}

func main() {
	if err := run(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
