package main

import (
	"context"
	"fmt"

	pptdiscovery "github.com/pandorafms/pandoraplugintools-go/pkg/discovery"
)

func main() {
	targets := []string{"db-a", "db-b", "db-c"}

	// Workers only collect data. Results come back ordered like the targets,
	// so a single goroutine can feed the non thread-safe Discovery state.
	results := pptdiscovery.RunPool(context.Background(), targets, 2,
		func(_ context.Context, _ int, target string) (int, error) {
			if target == "db-b" {
				return 0, fmt.Errorf("%s is unreachable", target)
			}
			return len(target), nil
		})

	d := pptdiscovery.New()
	for i, r := range results {
		if r.Err != nil {
			d.SetErrorLevel(1)
			d.AddInfo(fmt.Sprintf("%s: %v\n", targets[i], r.Err))
			continue
		}
		_ = d.AddSummaryValue("targets up", 1)
	}

	out, _ := d.OutputJSON()
	fmt.Println(out)
}
