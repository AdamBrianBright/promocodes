// Command checksources probes every built-in endpoint without writing app state.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/source"
)

func main() {
	details := flag.Bool("details", false, "show active codes and expiry dates")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	ok := true
	covered := map[string]bool{}
	for _, r := range source.NewClient().Scan(ctx, source.Sites, nil) {
		if r.Err != nil {
			fmt.Printf("%-20s failed  %v\n", r.Site.ID, r.Err)
			ok = false
			continue
		}
		active, dated := 0, 0
		for _, x := range r.Items {
			if x.Expired || (!x.ExpiresAt.IsZero() && !x.ExpiresAt.After(time.Now())) {
				continue
			}
			active++
			end := "unknown"
			if !x.ExpiresAt.IsZero() {
				dated++
				end = x.ExpiresAt.Format(time.RFC3339)
			}
			if *details {
				fmt.Printf("  %s  %s  %s  %s\n", x.Game, x.Code, end, x.Rewards)
			}
		}
		fmt.Printf("%-20s %3d active  %3d dated  %s\n", r.Site.ID, active, dated, strings.Join(r.Site.Games, ", "))
		if !r.Site.Optional {
			for _, g := range r.Site.Games {
				covered[g] = true
			}
		}
	}
	fmt.Printf("Reached sources for %d/%d games\n", len(covered), len(source.Games))
	if !ok || len(covered) != len(source.Games) {
		os.Exit(1)
	}
}
