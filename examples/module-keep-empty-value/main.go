package main

import (
	"fmt"

	pptmodule "github.com/pandorafms/pandoraplugintools-go/pkg/module"
)

func main() {
	// Without KeepEmptyValue an empty value becomes "0".
	defaulted, err := pptmodule.New(pptmodule.Config{Name: "ServerVersion", Type: "generic_data_string"})
	if err != nil {
		panic(err)
	}

	// With KeepEmptyValue the empty value is reported as is.
	kept, err := pptmodule.New(pptmodule.Config{Name: "ServerVersion", Type: "generic_data_string", KeepEmptyValue: true})
	if err != nil {
		panic(err)
	}

	fmt.Printf("default=%q kept=%q\n", defaulted.Config.Value, kept.Config.Value)
}
