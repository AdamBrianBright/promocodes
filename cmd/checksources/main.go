// Command checksources probes every built-in endpoint without writing app state.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AdamBrianBright/promocodes/internal/scan"
	"github.com/AdamBrianBright/promocodes/internal/source"
	"github.com/AdamBrianBright/promocodes/internal/tracker"
)

func main() {
	details := flag.Bool("details", false, "show active codes and expiry dates")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	results := scan.New().Scan(ctx, source.Sites, nil)
	cancel()
	now := time.Now()
	ok := true
	covered := map[string]bool{}
	for _, r := range results {
		if r.Err != nil {
			fmt.Printf("%-20s failed  %v\n", r.Site.ID, r.Err)
			ok = false
			continue
		}
		active, dated := 0, 0
		for _, x := range r.Items {
			if !x.Active(now) {
				continue
			}
			active++
			end := "unknown"
			if !x.ExpiresAt.IsZero() {
				dated++
				end = x.ExpiresAt.Format(time.RFC3339)
			}
			if *details {
				fmt.Printf("  %s  %s  %s  %s\n", x.Game, x.Code, end, x.Description())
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
	codes := tracker.Preview(results, now)
	dated, shared := 0, 0
	for _, code := range codes {
		if !code.ExpiresAt.IsZero() {
			dated++
		}
		if len(code.Sources) > 1 {
			shared++
		}
	}
	fmt.Printf("Merged defaults: %d active, %d dated, %d listed by multiple sources\n", len(codes), dated, shared)
	if !ok || len(covered) != len(source.Games) {
		os.Exit(1)
	}
}
